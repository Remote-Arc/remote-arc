package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"sync/atomic"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

const (
	// maxCalls is how many calls the Agent works on at once.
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

// callStopWait is how long the end of the Agent waits for its calls: a command
// it stops needs up to about 3.5 seconds. Tests shorten it.
var callStopWait = 5 * time.Second

// lastWord is how long the Agent's end waits for answers to arrive.
const lastWord = time.Second

// The Relay knows both by their start, so keep it: the first never ran, and the
// second is a result nobody may assume, which nothing repeats by itself.
var (
	errCallExpired    = errors.New("DEVICE_CALL_EXPIRED: the Relay deadline passed before dispatch; no operation was started")
	errCallUnfinished = errors.New("device call timed out: the computer started the operation and it has not finished. It may still finish later, so its result is unknown. Check its effects before you repeat it.")
	// The same, for a file call that a Mac may hold up until a person answers.
	errCallAtMacPrompt = fmt.Errorf("%w "+execution.MacPromptMayWait, errCallUnfinished)
)

// mayWaitForMac is execution.MayWaitForMac. Tests ask as a Mac would.
var mayWaitForMac = execution.MayWaitForMac

// deviceCalls is one connection's side of the calls (callBook has them all). A
// call the system never lets finish, such as a read from a drive that is gone,
// costs the others nothing: it is answered in time, gives its place back and does
// not keep the connection from being made again.
type deviceCalls struct {
	agent  *Agent
	ctx    context.Context // the connection's
	parent context.Context // the Agent's
	cancel func()          // ends the connection
	send   func(any) error
	// sendResult is relayWriter's.
	sendResult func(id string, answer json.RawMessage, deadline time.Time, begins func()) error
	reply      func(any) // sends without waiting, for accept
	revoked    chan<- struct{}

	// handsOver is what the Relay said last: it can ask about the calls of this
	// connection on a later one, so they may outlive it.
	handsOver atomic.Bool
	greeted   bool // had its first clock; only the loop that reads touches it
	told      bool // the Relay knows what became of earlier calls; callBook's lock
}

// performFunc does an admitted call's work.
type performFunc func(ctx context.Context, call protocol.Call, remaining time.Duration) (any, error)

type callOutcome struct {
	result any
	err    error
}

// ok says that a call did what was asked, however it reports an error.
func (o callOutcome) ok() bool {
	result, is := o.result.(protocol.Result)
	return o.err == nil && !(is && result.IsError)
}

// accept starts a call, or says that this computer takes no more. The loop that
// reads from the Relay calls it, so it never waits.
func (d *deviceCalls) accept(call protocol.Call) {
	book, now := &d.agent.calls, d.agent.wallNow()
	until, err := time.Parse(time.RFC3339Nano, call.ExpiresAt)
	if err != nil {
		until = now.Add(noDeadline)
	}
	ctx, stop := context.WithCancel(d.parent)
	held := book.enter(call.ID, until, now, d, endsWithLine(call.Tool), stop)
	if held == nil {
		stop()
		return
	}
	refused := ""
	if stuck := d.agent.stuckCalls.Load(); stuck >= maxStuckCalls {
		refused = fmt.Sprintf("Too many concurrent device calls. %d earlier operations on this computer have not ended, so nothing was started. Restart RemoteArc on the computer if this goes on.", stuck)
	} else if !book.place() {
		refused = "Too many concurrent device calls."
	}
	if refused != "" {
		stop()
		answer := answerOf(call.ID, callOutcome{err: errors.New(refused)})
		if book.finish(held, answer, false) != nil {
			d.reply(answer)
			if !d.handsOver.Load() {
				book.arrived(held.id)
			}
		}
		return
	}
	book.workers.Go(func() { defer stop(); d.answer(ctx, call, held) })
}

func answerOf(id string, outcome callOutcome) json.RawMessage {
	response := map[string]any{"type": "result", "id": id}
	if outcome.err != nil {
		response["error"] = outcome.err.Error()
	} else {
		response["result"] = outcome.result
	}
	data, err := json.Marshal(response)
	if err != nil {
		data, _ = json.Marshal(map[string]any{"type": "result", "id": id, "error": "The result could not be encoded: " + err.Error()})
	}
	return data
}

func (d *deviceCalls) answer(ctx context.Context, call protocol.Call, held *heldCall) {
	a, started := d.agent, time.Now()
	outcome := d.run(ctx, call)
	took := time.Since(started).Milliseconds()
	// A completed call must free capacity BEFORE its result allows the client
	// to submit the next full batch. Otherwise back-to-back batches of 32 calls
	// can spuriously hit the admission limit.
	a.calls.free()
	if ctx.Err() != nil {
		// It was stopped, so what it answers says nothing about what it did.
		a.calls.abandon(held)
	} else if line := a.calls.finish(held, answerOf(call.ID, outcome), outcome.ok()); line != nil {
		line.deliver(held)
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

// deliver sends a finished call's answer over this connection.
func (d *deviceCalls) deliver(held *heldCall) {
	book := &d.agent.calls
	answer, until := book.answer(held)
	if answer == nil {
		return // dropped meanwhile, to make room
	}
	deadline := time.Now().Add(until.Sub(d.agent.wallNow()))
	switch err := d.sendResult(held.id, answer, deadline, func() { book.begun(held) }); {
	case errors.Is(err, errGivenUp): // it was sent the short answer instead
		d.agent.log("warn", fmt.Sprintf("tool.result %s · too large for the connection; the AI was told", held.id))
	case errors.Is(err, errTooLate):
		book.arrived(held.id) // there is no use in keeping it
		return
	case err != nil:
		d.cancel()
		return
	}
	if !d.handsOver.Load() {
		book.arrived(held.id) // this Relay does not say when it has it
	}
}

// clock takes what the Relay's clock message says about calls. Every one says
// whether the Relay can hand them over; only the first of a connection asks about
// earlier calls (waiting, nil when this Relay does not). The loop that reads calls
// it, so what there is to send goes out beside it.
func (d *deviceCalls) clock(handover bool, waiting *[]string) {
	d.handsOver.Store(handover)
	if d.greeted {
		return
	}
	d.greeted = true
	var asked []string
	if waiting != nil {
		asked = (*waiting)[:min(len(*waiting), maxKnownCalls)]
	}
	states := d.agent.calls.answerFor(d, asked, d.agent.wallNow())
	d.agent.calls.workers.Go(func() {
		if len(states) > 0 && d.send(map[string]any{"type": "call_states", "states": states}) != nil {
			d.cancel()
			return
		}
		for _, held := range d.agent.calls.told(d) {
			d.deliver(held)
		}
	})
}

// goodbye tells the Relay that this Agent ends, after the answers it already
// has: what still runs is stopped with it and has none. A line that is dead
// holds the end up for lastWord.
func (d *deviceCalls) goodbye() {
	if !d.handsOver.Load() {
		return
	}
	reason := "stop"
	if d.agent.updating.Load() {
		reason = "update"
	}
	said := make(chan struct{})
	go func() {
		defer close(said)
		for end := time.Now().Add(lastWord * 3 / 4); d.agent.calls.owes(d) && time.Now().Before(end); {
			time.Sleep(10 * time.Millisecond)
		}
		_ = d.send(map[string]string{"type": "bye", "reason": reason})
	}()
	select {
	case <-said:
	case <-time.After(lastWord):
	}
}

// soon shortens the wait before the next connection while the Relay may still
// wait for something: it does so for ten seconds after it knows that the line is
// gone. Not all computers at once, when the Relay itself was away.
func (b *callBook) soon(wait time.Duration, now time.Time) time.Duration {
	if !b.waited(now) {
		return wait
	}
	return min(wait, aSecond+rand.N(aSecond))
}

// run does the call's work and returns its outcome, or what is known when the
// Relay is about to stop waiting: nothing was done only if the work had not
// begun, and then it never begins, because the AI may send the call again.
func (d *deviceCalls) run(ctx context.Context, call protocol.Call) callOutcome {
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
		perform := a.perform
		if a.performs != nil {
			perform = a.performs
		}
		result, err := perform(ctx, call, remaining)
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
	case <-ctx.Done():
		// Nobody hears an answer now. What was stopped gets a moment to stop.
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
	if mayWaitForMac(call.Tool, call.Arguments) {
		return callOutcome{err: errCallAtMacPrompt}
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
