package agent

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/power"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

const (
	// maxCalls is how many calls one connection works on at once.
	maxCalls = 32
	// maxStuckCalls is how many calls may go on after they were answered as
	// unfinished. Each can hold a thread for as long as the system does.
	maxStuckCalls = 64
)

// callReplyMargin is how long before the Relay stops waiting an unfinished call
// is answered, so that the answer still arrives. Keep it well below
// execution.StopReplyMargin: a command that does not stop in time is reported
// with its output then, which is lost when this answer comes first. Tests
// shorten it.
var callReplyMargin = time.Second

// callStopWait is how long the end of a connection waits for its calls: a
// command it stops needs up to about 3.5 seconds. Tests shorten it.
var callStopWait = 5 * time.Second

// The Relay knows both by their start, so keep it: the first never ran, and the
// second is a result nobody may assume, which nothing repeats by itself.
var (
	errCallExpired    = errors.New("DEVICE_CALL_EXPIRED: the Relay deadline passed before dispatch; no operation was started")
	errCallUnfinished = errors.New("device call timed out: the computer started the operation and it has not finished. It may still finish later, so its result is unknown. Check its effects before you repeat it.")
)

// deviceCalls runs the calls of one connection. A call the system never lets
// finish, such as a read from a drive that is gone, costs the others nothing:
// it is answered in time, gives its place back and does not keep the connection
// from being made again.
type deviceCalls struct {
	agent  *Agent
	ctx    context.Context // the connection's
	cancel func()          // ends the connection
	send   func(any) error
	// sendResult is relayWriter's.
	sendResult func(id string, response map[string]any, deadline time.Time) error
	reply      func(any) // sends without waiting, for accept
	revoked    chan<- struct{}
	awake      *power.Manager
	places     chan struct{}
	workers    sync.WaitGroup
}

type callOutcome struct {
	result any
	err    error
}

// accept starts a call, or says that this computer takes no more. The loop that
// reads from the Relay calls it, so it never waits.
func (d *deviceCalls) accept(call protocol.Call) {
	refused := ""
	if stuck := d.agent.stuckCalls.Load(); stuck >= maxStuckCalls {
		refused = fmt.Sprintf("Too many concurrent device calls. %d earlier operations on this computer have not ended, so nothing was started. Restart Remote Arc on the computer if this goes on.", stuck)
	} else {
		select {
		case d.places <- struct{}{}:
		default:
			refused = "Too many concurrent device calls."
		}
	}
	if refused != "" {
		d.reply(map[string]any{"type": "result", "id": call.ID, "error": refused})
		return
	}
	d.workers.Go(func() { d.answer(call) })
}

func (d *deviceCalls) answer(call protocol.Call) {
	a, started := d.agent, time.Now()
	outcome := d.run(call)
	took := time.Since(started).Milliseconds()
	response := map[string]any{"type": "result", "id": call.ID}
	if outcome.err != nil {
		response["error"] = outcome.err.Error()
	} else {
		response["result"] = outcome.result
	}
	// A completed call must free capacity BEFORE its result allows the client
	// to submit the next full batch. Otherwise back-to-back batches of 32 calls
	// can spuriously hit the admission limit.
	<-d.places
	var deadline time.Time
	if left, ok := a.callLeft(call); ok {
		deadline = time.Now().Add(left)
	}
	switch err := d.sendResult(call.ID, response, deadline); {
	case errors.Is(err, errGivenUp):
		a.log("warn", fmt.Sprintf("tool.result %s · %s · too large for the connection; the AI was told", call.Tool, call.ID))
	case err != nil:
		d.cancel()
	}
	// After the answer, which must not wait for the log.
	if outcome.err != nil {
		a.log("error", fmt.Sprintf("tool.error %s · %s · %dms · %s", call.Tool, call.ID, took, failureClass(outcome.err)))
		return
	}
	a.log("success", fmt.Sprintf("tool.done %s · %s · %dms", call.Tool, call.ID, took))
	if call.Tool == "set_background_agent" || call.Tool == "set_device_runtime" || setsUp(call.Tool, call.Arguments) {
		_ = d.send(a.hello(d.ctx))
		if errors.Is(a.heartbeat(d.ctx), ErrRevoked) {
			select {
			case d.revoked <- struct{}{}:
			default:
			}
			d.cancel()
		}
	}
}

// run does the call's work and returns its outcome, or what is known when the
// Relay is about to stop waiting: nothing was done only if the work had not
// begun, and then it never begins, because the AI may send the call again.
func (d *deviceCalls) run(call protocol.Call) callOutcome {
	a := d.agent
	var decided atomic.Bool // the work began, or was given up before it could
	done := make(chan callOutcome, 1)
	go func() {
		a.log("event", "tool.call "+call.Tool+" · "+call.ID)
		remaining, err := a.admit(call)
		if err == nil && !decided.CompareAndSwap(false, true) {
			err = errCallExpired
		}
		if err != nil {
			done <- callOutcome{err: err}
			return
		}
		result, err := a.perform(d.ctx, call, d.awake, remaining)
		done <- callOutcome{result, err}
	}()
	var late <-chan time.Time
	if wait, ok := a.callWait(call); ok {
		timer := time.NewTimer(wait)
		defer timer.Stop()
		late = timer.C
	}
	select {
	case outcome := <-done:
		return outcome
	case <-late:
	case <-d.ctx.Done():
		// Nobody hears an answer now. What the end of the connection stops
		// gets a moment to stop.
		timer := time.NewTimer(callStopWait)
		defer timer.Stop()
		select {
		case outcome := <-done:
			return outcome
		case <-timer.C:
		}
	}
	a.stuckCalls.Add(1)
	began := time.Now()
	go func() {
		<-done
		a.stuckCalls.Add(-1)
		a.log("warn", fmt.Sprintf("tool.late %s · %s · ended %dms after its answer was due", call.Tool, call.ID, time.Since(began).Milliseconds()))
	}()
	if decided.CompareAndSwap(false, true) {
		return callOutcome{err: errCallExpired}
	}
	return callOutcome{err: errCallUnfinished}
}

// callWait is how long a call may take before it is answered as it stands, and
// false when the Relay set no deadline or one that dispatch refuses.
func (a *Agent) callWait(call protocol.Call) (time.Duration, bool) {
	left, ok := a.callLeft(call)
	return max(left-callReplyMargin, left/2), ok && left > 0
}

// callLeft is how long the Relay still waits for a call, and false when it set
// no deadline.
func (a *Agent) callLeft(call protocol.Call) (time.Duration, bool) {
	deadline, err := time.Parse(time.RFC3339Nano, call.ExpiresAt)
	if err != nil {
		return 0, false
	}
	return deadline.Sub(a.wallNow()), true
}
