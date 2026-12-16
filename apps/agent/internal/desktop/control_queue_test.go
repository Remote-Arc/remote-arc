package desktop

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// heldQueue is a queue whose first job waits until release is closed, so
// the test decides what is waiting behind it. ran lists the jobs run.
type heldQueue struct {
	*inputQueue
	busy, release chan struct{}
	mu            sync.Mutex
	ran           []string
	// typed is the text of each text job run.
	typed []string
}

func newHeldQueue(limit int) *heldQueue {
	h := &heldQueue{busy: make(chan struct{}), release: make(chan struct{})}
	var first sync.Once
	h.inputQueue = newInputQueue(limit, func(job *inputJob) {
		first.Do(func() { close(h.busy); <-h.release })
		h.mu.Lock()
		defer h.mu.Unlock()
		h.ran = append(h.ran, label(job))
		if typed, ok := job.text(); ok {
			h.typed = append(h.typed, typed)
		}
	})
	return h
}

func label(job *inputJob) string {
	if job.end {
		return fmt.Sprintf("%s:end", job.session)
	}
	return fmt.Sprintf("%s:%d:%s", job.session, job.seq, job.event["kind"])
}

// result waits until want jobs ran, and returns them.
func (h *heldQueue) result(t *testing.T, want int) []string {
	t.Helper()
	var ran []string
	for deadline := time.Now().Add(2 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		h.mu.Lock()
		ran = append([]string{}, h.ran...)
		h.mu.Unlock()
		if len(ran) >= want || time.Now().After(deadline) {
			return ran
		}
	}
}

func job(session string, seq int64, kind string) *inputJob {
	return &inputJob{session: session, seq: seq, event: map[string]any{"kind": kind}}
}

func TestQueuedMovesCollapseOnlyIntoTheMoveLastInLine(t *testing.T) {
	q := newHeldQueue(inputQueueSize)
	q.add(job("s1", 1, "move"))
	<-q.busy
	for _, j := range []*inputJob{
		job("s1", 2, "move"), job("s1", 3, "move"), // collapse into 3
		job("s1", 4, "down"),
		job("s1", 5, "move"), job("s1", 6, "move"), // after the press, into 6
		job("s2", 1, "move"),                       // another viewer's own move
		job("s1", 7, "move"),                       // not merged across s2
		job("s1", 8, "move"), job("s1", 2, "move"), // a replayed move never replaces a newer one
		job("s1", 9, "key"), job("s1", 10, "key"), // keys are never merged
		job("s1", 11, "scroll"), job("s1", 12, "scroll"),
		job("s1", 13, "text"),
		{session: "s1", end: true},
		job("s1", 14, "move"),
	} {
		if !q.add(j) {
			t.Fatalf("%s was refused", label(j))
		}
	}
	// A move from before the connection dropped is not merged into one after.
	q.add(&inputJob{session: "s1", seq: 15, event: map[string]any{"kind": "move"}, generation: 1})
	close(q.release)
	want := []string{
		"s1:1:move", "s1:3:move", "s1:4:down", "s1:6:move", "s2:1:move", "s1:8:move",
		"s1:9:key", "s1:10:key", "s1:11:scroll", "s1:12:scroll", "s1:13:text", "s1:end",
		"s1:14:move", "s1:15:move",
	}
	if got := q.result(t, len(want)); !reflect.DeepEqual(got, want) {
		t.Fatalf("ran\n%v\nwant\n%v", got, want)
	}
}

func TestAFullQueueRefusesInputButStillTakesTheNewestMove(t *testing.T) {
	q := newHeldQueue(3)
	q.add(job("s1", 1, "down"))
	<-q.busy
	for _, j := range []*inputJob{job("s1", 2, "up"), job("s1", 3, "down"), job("s1", 4, "move")} {
		if !q.add(j) {
			t.Fatalf("%s was refused with room left", label(j))
		}
	}
	if q.add(job("s1", 5, "up")) {
		t.Fatal("a press beyond the limit is refused")
	}
	if !q.add(job("s1", 6, "move")) {
		t.Fatal("a move that replaces the one waiting needs no room")
	}
	// An end waits for room instead of being refused.
	ended := make(chan struct{})
	go func() {
		if !q.add(&inputJob{session: "s1", end: true}) {
			t.Error("an end is never refused")
		}
		close(ended)
	}()
	select {
	case <-ended:
		t.Fatal("the end found room in a full queue")
	case <-time.After(50 * time.Millisecond):
	}
	close(q.release)
	<-ended
	want := []string{"s1:1:down", "s1:2:up", "s1:3:down", "s1:6:move", "s1:end"}
	if got := q.result(t, len(want)); !reflect.DeepEqual(got, want) {
		t.Fatalf("ran %v, want %v", got, want)
	}
}

func text(session string, seq int64, typed string) *inputJob {
	return &inputJob{session: session, seq: seq, event: map[string]any{"kind": "text", "text": typed}}
}

// Typing never falls behind a computer that takes its time with text: text
// waiting its turn joins the text before it, in order, but never across a
// key, another viewer, a dropped connection or the length one message may
// have, and a replay never joins.
func TestQueuedTextJoinsTheTextBeforeIt(t *testing.T) {
	q := newHeldQueue(inputQueueSize)
	q.add(text("s1", 1, "h"))
	<-q.busy
	for _, j := range []*inputJob{
		text("s1", 2, "e"), text("s1", 3, "l"), text("s1", 4, "l"), // one "ell"
		job("s1", 5, "key"),
		text("s1", 6, "o"), text("s1", 5, "!"), // a replay is not joined
		text("s2", 1, "a"), // another viewer's own
		text("s1", 7, "b"), // not across it
		{session: "s1", seq: 8, event: map[string]any{"kind": "text", "text": "z"}, generation: 1},
	} {
		if !q.add(j) {
			t.Fatalf("%s was refused", label(j))
		}
	}
	close(q.release)
	want := []string{"s1:1:text", "s1:4:text", "s1:5:key", "s1:6:text", "s1:5:text", "s2:1:text", "s1:7:text", "s1:8:text"}
	got := q.result(t, len(want))
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ran\n%v\nwant\n%v", got, want)
	}
	q.mu.Lock()
	typed := q.typed
	q.mu.Unlock()
	if !reflect.DeepEqual(typed, []string{"h", "ell", "o", "!", "a", "b", "z"}) {
		t.Fatalf("typed %q", typed)
	}

	// Joined text is never longer than one message may be: the limit's
	// worth joins, and the rest waits as its own.
	q = newHeldQueue(inputQueueSize)
	q.add(text("s1", 1, "start"))
	<-q.busy
	almost := strings.Repeat("x", maxRemoteText-1)
	for _, j := range []*inputJob{text("s1", 2, almost), text("s1", 3, "y"), text("s1", 4, "z")} {
		q.add(j)
	}
	close(q.release)
	q.result(t, 3)
	q.mu.Lock()
	typed = q.typed
	q.mu.Unlock()
	if !reflect.DeepEqual(typed, []string{"start", almost + "y", "z"}) {
		t.Fatalf("typed %d pieces, want the limit's worth then the rest", len(typed))
	}
}
