package cli

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/diskspace"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lease"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// A full disk makes the Agent wait inside its process rather than exit: a
// service manager answers an exit by relaunching it every few seconds, which
// is how a Mac with a full disk dropped offline on 2026-12-20.

// prepareServiceDisk rotates a service Agent's stdout and stderr logs, which
// launchd, systemd or the supervisor write and nothing else rotates, and keeps
// the reserve it can free when the disk fills.
func prepareServiceDisk(dir string, log *journal.Journal) {
	diskspace.RotateLog(filepath.Join(log.Dir, "agent.log"))
	diskspace.RotateLog(filepath.Join(log.Dir, "agent-error.log"))
	diskspace.KeepReserve(dir)
}

// acquireExecution takes the execution lease, waiting out a full disk. A
// service Agent first rotates its logs and keeps its reserve.
func acquireExecution(ctx context.Context, service bool, dir string, log *journal.Journal) (owned *lease.Lease, e error) {
	if service {
		prepareServiceDisk(dir, log)
	}
	e = diskspace.Retry(ctx, dir, diskFullWait(log), func() (err error) {
		owned, err = lease.Acquire(dir, "execution")
		return err
	})
	return owned, e
}

// startControl starts the local control server, waiting out a full disk.
func startControl(ctx context.Context, log *journal.Journal, version string, status func() any, stop func(replaced bool), pauseAI func(bool)) (local *control.Server, e error) {
	dir := filepath.Join(config.Dir(), "agent")
	e = diskspace.Retry(ctx, dir, diskFullWait(log), func() (err error) {
		local, err = control.Start(dir, version, status, stop, pauseAI)
		return err
	})
	return local, e
}

// diskFullWait tells the person, once per wait, why the Agent is not starting.
func diskFullWait(log *journal.Journal) func(time.Duration) {
	return func(delay time.Duration) {
		log.Log("warn", fmt.Sprintf("The disk is full · Remote Arc will try again in %s. Free some space on this computer.", delay))
	}
}
