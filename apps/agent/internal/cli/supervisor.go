package cli

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/diskspace"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lease"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

func supervise(parent context.Context, version string, log *journal.Journal) error {
	if !enabled() {
		return nil
	}
	dir := filepath.Join(config.Dir(), "agent")
	// On Windows an upgrade ends the last supervisor by force and starts this one
	// at once, while that one's lease still stands (upgrade_handoff.go).
	owned, e := lease.AcquireWhenLeft(parent, dir, "supervisor")
	if e != nil || owned == nil {
		return e
	}
	defer owned.Release()
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	go func() {
		select {
		case <-owned.Lost():
			cancel()
		case <-ctx.Done():
		}
	}()
	executable, e := os.Executable()
	if e != nil {
		return e
	}
	delay := time.Second
	for ctx.Err() == nil && enabled() {
		var out, errOut *os.File
		// The worker's logs rotate before each start; on a full disk the
		// supervisor waits rather than exiting.
		e = diskspace.Retry(ctx, dir, diskFullWait(log), func() error {
			if err := os.MkdirAll(log.Dir, 0700); err != nil {
				return err
			}
			stdout, stderr := filepath.Join(log.Dir, "agent.log"), filepath.Join(log.Dir, "agent-error.log")
			diskspace.RotateLog(stdout)
			diskspace.RotateLog(stderr)
			var err error
			if out, err = os.OpenFile(stdout, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err != nil {
				return err
			}
			if errOut, err = os.OpenFile(stderr, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600); err != nil {
				out.Close()
				return err
			}
			return nil
		})
		if e != nil {
			return e
		}
		cmd := exec.Command(executable, "--agent")
		hide(cmd)
		cmd.Stdout = out
		cmd.Stderr = errOut
		started := time.Now()
		e = cmd.Start()
		out.Close()
		errOut.Close()
		if e == nil {
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			select {
			case e = <-done:
			case <-ctx.Done():
				stopCtx, stop := context.WithTimeout(context.Background(), 5*time.Second)
				status, _ := control.Request(stopCtx, dir, "GET", "/status")
				if pid, ok := status["pid"].(float64); ok && int(pid) == cmd.Process.Pid {
					_, _ = control.Request(stopCtx, dir, "POST", "/stop")
				}
				stop()
				select {
				case <-done:
				case <-time.After(10 * time.Second):
					_ = cmd.Process.Kill()
					<-done
				}
				return ctx.Err()
			}
		}
		if ctx.Err() != nil || !enabled() {
			break
		}
		log.Log("warn", fmt.Sprintf("Go worker exited; recovery retry in %ds.", int(delay/time.Second)))
		if wait(ctx, delay) != nil {
			break
		}
		if time.Since(started) > 60*time.Second {
			delay = time.Second
		} else {
			delay = min(delay*2, 30*time.Second)
		}
	}
	return nil
}
