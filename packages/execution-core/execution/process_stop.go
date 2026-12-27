package execution

import (
	"context"
	"time"
)

// StopReplyMargin is how long before a call's deadline a foreground command
// that passed its time limit is reported on, whether or not it has ended. The
// Relay waits 5 seconds longer than the longest time limit. Stopping a command
// takes 3 of them when a helper it started keeps its output open, and that still
// counts as ended. The Agent gives up on any call one second before the
// deadline, without its output, so keep this well above that second.
const StopReplyMargin = 1500 * time.Millisecond

// stopTree ends a command and what it started. Tests hold it up.
var stopTree = terminateTree

// stopAndWait stops a command that has not ended. One that has may have given its
// process id to another program.
func (m *managed) stopAndWait() {
	select {
	case <-m.done:
		return
	default:
	}
	go m.kill()
	select {
	case <-m.done:
	case <-time.After(10 * time.Second):
	}
}

// answerBy ends when a command's caller must have its answer. Without a
// deadline, or with one too close to tell the command from its stop, it only
// ends when it is canceled.
func answerBy(ctx context.Context) (context.Context, context.CancelFunc) {
	free := context.WithoutCancel(ctx)
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) <= 2*StopReplyMargin {
		return context.WithCancel(free)
	}
	return context.WithDeadline(free, deadline.Add(-StopReplyMargin))
}

// stopBefore stops the command and reports whether it had ended when the answer
// was due. The stop goes on either way.
func (m *managed) stopBefore(answer context.Context) bool {
	stopped := make(chan struct{})
	go func() { defer close(stopped); m.kill(); <-m.done }()
	select {
	case <-stopped:
		return true
	case <-answer.Done():
		return false
	}
}

// stillStopping is the answer about a foreground command that was told to stop
// and has not ended. It stays listed, so its process_id can be asked about.
func (m *managed) stillStopping() map[string]any {
	s := m.status()
	return map[string]any{"command": m.command, "cwd": s["cwd"], "exit_code": s["exit_code"], "signal": s["signal"],
		"stdout": m.text(&m.out), "stderr": m.text(&m.err), "duration_ms": s["duration_ms"], "timed_out": true,
		"process_id": m.id, "status": s["status"],
		"note": "The command ran until its time limit and is being stopped, but had not ended when this answer was due. The output is what it printed until now. Check it with process_status before you run it again."}
}
