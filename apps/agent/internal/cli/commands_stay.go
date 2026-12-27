package cli

import (
	"context"
	"os"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/release"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/stopreason"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// Background commands go on when another release takes the Agent's place
// (agent/commands.go). This is what the ways to end an Agent need for that.

func stopAs(end context.CancelCauseFunc, why error) func() { return func() { end(why) } }

// stopLocally is what the control channel does for POST /stop.
func stopLocally(end context.CancelCauseFunc) func(replaced bool) {
	return func(replaced bool) {
		if replaced {
			end(stopreason.Replaced)
		} else {
			end(stopreason.LocalRequest)
		}
	}
}

// takesCommands reports whether version finds the commands that another left.
func takesCommands(version string) bool { return !release.Older(version, execution.WatchersSince) }

// worker is the process of a running Agent.
type worker struct{ process *os.Process }

func workerOf(ctx context.Context, dir string) worker {
	status, err := control.Request(ctx, dir, "GET", "/status")
	pid, _ := status["pid"].(float64)
	if err != nil || pid < 1 {
		return worker{}
	}
	process, err := os.FindProcess(int(pid))
	if err != nil {
		return worker{}
	}
	return worker{process}
}

// waitForEnd: an Agent lets go of its lease shortly before its process ends. Until
// then a watcher on Windows is still in the tree of its supervisor, which is about to
// be ended with all that is in it (Controller.StopSupervision).
func (w worker) waitForEnd(ctx context.Context) {
	if w.process == nil {
		return
	}
	defer w.process.Release()
	ended := make(chan struct{})
	go func() { defer close(ended); waitForProcess(w.process) }()
	select {
	case <-ended:
	case <-ctx.Done():
	case <-time.After(5 * time.Second):
	}
}
