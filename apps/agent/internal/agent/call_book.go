package agent

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// bigAnswer is what may break a poor line again each time it is sent, so it
	// goes out once more and no further. One that was still waiting for its turn
	// when the line broke has not gone out. The same is true of one that the
	// writer gave up: a line that dies looks slower and slower before it is known
	// to be dead, and the next one may be well. If it was only slow, the Relay has
	// the short answer in its place and does not ask again.
	bigAnswer = 64 * 1024
	// maxAnswers is how much the answers that the Relay has not got may take.
	maxAnswers = 32 << 20
	// maxKnownCalls and knownFor are how many calls are remembered, and for how
	// long after the Relay stopped waiting. Whoever is asked about one that is
	// not among them says that it never came only while none was forgotten early.
	// One that is worked on is never forgotten; there are maxCalls of them.
	maxKnownCalls = 4096
	knownFor      = 5 * time.Minute
	// noDeadline stands for the deadline of a call that has none.
	noDeadline = 10 * time.Minute
)

type callState string

const (
	callRunning callState = "running"
	callDone    callState = "done"  // answered; whether the Relay has the answer is another matter
	callGone    callState = "gone"  // it came, and there is no answer to give
	callNever   callState = "never" // the Relay was told that it never came, so it must not run if it does
)

// heldCall is one call that this Agent has read.
type heldCall struct {
	id    string
	until time.Time          // when the Relay stops waiting, by this computer's clock
	ends  time.Time          // the same by the steady clock: until then it may be asked about
	state callState          //
	stop  context.CancelFunc // ends its work
	// line is the connection its answer goes over: the one that brought it, or a
	// later one that the Relay asked on. nil while there is none.
	line    *deviceCalls
	brought *deviceCalls
	stays   bool // ends with its connection, whatever the Relay can do
	answer  json.RawMessage
	sent    *deviceCalls // the connection its answer went out over last
	tries   int          // how often its answer began to go out
	ok      bool         // it did what was asked: its answer is not an error
}

// callBook is every call this run of the Agent has read, whichever connection
// brought it. A line can be cut while a call is worked on: the call goes on, and
// the next connection tells the Relay what became of it. The book must be right
// about one thing above all. "never" lets the Relay send a call again, so it is
// said only of one that certainly was not read, and that will not run if it
// comes after all.
//
// So nothing is forgotten by the computer's clock, which somebody may set, or
// which corrects itself, by minutes or hours: a call the Relay still waits for
// would look long over. The steady clock (ends) only counts on. While a computer
// sleeps it can stand still, and then calls are only remembered for longer.
//
// Everything is in memory only: results can hold what nobody else may see, and
// a new run of the Agent knows nothing of the calls of the one before.
type callBook struct {
	mu        sync.Mutex
	run       string // names this start of the Agent
	calls     map[string]*heldCall
	order     []*heldCall
	bytes     int       // of the answers kept
	forgotten time.Time // the last end of a call that was forgotten early, by the steady clock
	working   int       // calls that hold one of maxCalls places
	workers   sync.WaitGroup
	steady    func() time.Time // tests set it; nil is time.Now, whose monotonic reading counts
}

func (b *callBook) steadyNow() time.Time {
	if b.steady != nil {
		return b.steady()
	}
	return time.Now()
}

// id names this start of the Agent for the Relay (call_handover_v1).
func (b *callBook) id() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.run == "" {
		random := make([]byte, 16)
		rand.Read(random)
		b.run = base64.RawURLEncoding.EncodeToString(random) // 22 characters
	}
	return b.run
}

// enter notes a call before anything is done for it. It is nil for one that must
// not run: the Relay was told that it never came, or it is here already.
func (b *callBook) enter(id string, until, now time.Time, line *deviceCalls, stays bool, stop context.CancelFunc) *heldCall {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.calls[id] != nil {
		return nil
	}
	c := &heldCall{id: id, until: until, state: callRunning, stop: stop, line: line, brought: line, stays: stays}
	b.note(c, now)
	return c
}

// note adds a call, and forgets those that nobody can ask about any more. Look up
// everything you need before.
func (b *callBook) note(c *heldCall, now time.Time) {
	if b.calls == nil {
		b.calls = map[string]*heldCall{}
	}
	steady := b.steadyNow()
	c.ends = steady.Add(min(max(c.until.Sub(now), 0), noDeadline))
	b.calls[c.id] = c
	b.order = append(b.order, c)
	b.order = slices.DeleteFunc(b.order, func(old *heldCall) bool {
		if old.state == callRunning || steady.Before(old.ends.Add(knownFor)) {
			return false
		}
		b.forget(old)
		return true
	})
	for len(b.order) > maxKnownCalls {
		at := slices.IndexFunc(b.order, func(c *heldCall) bool { return c.state != callRunning })
		if at < 0 {
			break
		}
		oldest := b.order[at]
		b.order = slices.Delete(b.order, at, at+1)
		b.forget(oldest)
		if oldest.ends.After(b.forgotten) {
			b.forgotten = oldest.ends
		}
	}
}

func (b *callBook) forget(c *heldCall) {
	b.drop(c)
	delete(b.calls, c.id)
}

// keep puts a call's answer in the place of the one it had, and drop lets go of it.
func (b *callBook) keep(c *heldCall, answer json.RawMessage) {
	b.bytes += len(answer) - len(c.answer)
	c.answer = answer
}

func (b *callBook) drop(c *heldCall) { b.keep(c, nil) }

// place takes one of the places for calls that are worked on at once. They are
// the Agent's and not the connection's: calls that outlive a connection still
// take theirs.
func (b *callBook) place() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.working >= maxCalls {
		return false
	}
	b.working++
	return true
}

func (b *callBook) free() {
	b.mu.Lock()
	b.working--
	b.mu.Unlock()
}

// finish keeps a call's answer until the Relay has it, and returns the
// connection it goes out over now. That is nil when there is none, when the
// Relay must first hear what became of the earlier calls (told sends it then),
// and for a call that was stopped, of which nobody may hear anything else.
func (b *callBook) finish(c *heldCall, answer json.RawMessage, ok bool) *deviceCalls {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c.state != callRunning {
		return nil
	}
	c.state, c.ok = callDone, ok
	b.keep(c, answer)
	for _, old := range b.order {
		if b.bytes <= maxAnswers {
			break
		}
		if old == c || old.answer == nil {
			continue
		}
		if len(old.answer) > bigAnswer {
			b.keep(old, tooLargeAnswer(old.id, len(old.answer)))
		} else {
			b.drop(old)
			old.state = callGone
		}
	}
	if c.line == nil || !c.line.told && c.line != c.brought {
		return nil
	}
	c.sent = c.line
	return c.line
}

// answer is what a call is answered with and until when the Relay waits for it.
func (b *callBook) answer(c *heldCall) (json.RawMessage, time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return c.answer, c.until
}

// begun counts that a call's answer goes out now.
func (b *callBook) begun(c *heldCall) {
	b.mu.Lock()
	defer b.mu.Unlock()
	c.tries++
}

// arrived is called when the Relay says that it has the answer, and when it was
// sent to a Relay that never says so.
func (b *callBook) arrived(id string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c := b.calls[id]; c != nil && c.state == callDone {
		b.drop(c)
	}
}

// left is called when a connection is over. Its calls go on if the Relay can
// ask about them later (goOn); what is not to go on is stopped, and is gone.
func (b *callBook) left(line *deviceCalls, goOn bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.order {
		if c.line != line {
			continue
		}
		c.line = nil
		if !goOn || c.state == callRunning && c.stays {
			b.giveUp(c)
		}
	}
}

// giveUp stops a call that still runs and lets go of the answer of one that does
// not. Either way there is nothing to tell of it any more.
func (b *callBook) giveUp(c *heldCall) {
	if c.state == callNever {
		return
	}
	c.stop()
	b.drop(c)
	c.state = callGone
}

// abandon is giveUp for a call whose work was stopped.
func (b *callBook) abandon(c *heldCall) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.giveUp(c)
}

// expire gives up what the Relay no longer waits for, by the wall clock: other
// clocks can stand still while the computer sleeps.
func (b *callBook) expire(now time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.order {
		if c.line == nil && !now.Before(c.until) {
			b.giveUp(c)
		}
	}
}

// waited says whether the Relay may still get something out of an earlier
// connection, so that the next one should not be long in coming.
func (b *callBook) waited(now time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.ContainsFunc(b.order, func(c *heldCall) bool {
		return now.Before(c.until) && (c.state == callRunning || c.answer != nil)
	})
}

type toldState struct {
	ID    string    `json:"id"`
	State callState `json:"state"`
	// OK is told with callDone. When the answer does not arrive in time either, the
	// Relay says of a call that it was done only with this.
	OK bool `json:"ok,omitempty"`
}

// answerFor says what became of the calls the Relay asks about, on a new
// connection and after the older one is no longer read. They belong to this
// connection now. What the Relay does not ask about, nobody waits for.
func (b *callBook) answerFor(line *deviceCalls, waiting []string, now time.Time) []toldState {
	b.mu.Lock()
	defer b.mu.Unlock()
	// All are looked up before any is noted, which can forget others.
	known := make([]*heldCall, len(waiting))
	for i, id := range waiting {
		known[i] = b.calls[id]
	}
	unknown := callNever
	if b.steadyNow().Before(b.forgotten) {
		unknown = callGone // it may have been one of those
	}
	for i, id := range waiting {
		if known[i] == nil && b.calls[id] == nil && unknown == callNever {
			b.note(&heldCall{id: id, until: now.Add(noDeadline), state: callNever, stop: func() {}}, now)
		}
	}
	states := make([]toldState, 0, len(waiting))
	for i, id := range waiting {
		c := known[i]
		if c == nil {
			states = append(states, toldState{ID: id, State: unknown})
			continue
		}
		told := toldState{ID: id, State: c.state}
		switch {
		case c.state == callDone && c.answer == nil:
			told.State = callGone // sent to a Relay that did not say whether it came
		case c.state == callDone && len(c.answer) > bigAnswer && c.tries > 1:
			b.keep(c, tooLargeAnswer(id, len(c.answer)))
		}
		told.OK = told.State == callDone && c.ok
		c.line = line
		states = append(states, told)
	}
	for _, c := range b.order {
		if c.line == nil {
			b.giveUp(c)
		}
	}
	return states
}

// told is called once the Relay has been told. It returns the answers that
// follow, the small ones first: a big one can break the line again.
func (b *callBook) told(line *deviceCalls) []*heldCall {
	b.mu.Lock()
	defer b.mu.Unlock()
	line.told = true
	var due []*heldCall
	for _, c := range b.order {
		if c.line == line && c.answer != nil && c.sent != line {
			c.sent = line
			due = append(due, c)
		}
	}
	slices.SortStableFunc(due, func(a, b *heldCall) int { return cmp.Compare(len(a.answer), len(b.answer)) })
	return due
}

// owes says whether an answer that went out over this connection has not arrived.
func (b *callBook) owes(line *deviceCalls) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.ContainsFunc(b.order, func(c *heldCall) bool { return c.sent == line && c.answer != nil })
}

// stopAll stops every call and lets go of every answer: this computer may not
// work for the Relay any more, or this is the Agent's end.
func (b *callBook) stopAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.order {
		b.giveUp(c)
	}
}

// close stops every call and waits for them to end. A call that does not stop is
// given up after callStopWait.
func (b *callBook) close() {
	b.stopAll()
	b.workers.Wait()
}

// endsWithLine says whether a tool acts where its owner looks on: in Live
// Desktop or a browser task. Without the line nobody can see it or stop it.
func endsWithLine(tool string) bool {
	return strings.HasPrefix(tool, "desktop_") || strings.HasPrefix(tool, "browser_")
}
