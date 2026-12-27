package codingagent

import (
	"fmt"
	"io"
	"testing"
	"time"
)

// The first words after a pause do not wait for the pace; those after them do.
func TestTheFirstWordsAfterAPauseGoAtOnce(t *testing.T) {
	m := New()
	m.pace = time.Hour
	s := &session{id: "as_1", tag: "ar_0123456789ab"}
	s.speaker = &claudeCode{a: &s.activity, id: s.id}
	out, prints := io.Pipe()
	go m.readOut(s, out)
	defer prints.Close()
	says := func(n int) {
		t.Helper()
		fmt.Fprintf(prints, "{\"n\":%d}\n", n)
		for kept := 0; kept < n; time.Sleep(time.Millisecond) {
			s.mu.Lock()
			kept = len(s.lines)
			s.mu.Unlock()
		}
	}
	says(1)
	if got := events(t, m, func(l []string, _ Event) bool { return len(l) > 0 }); len(got) != 1 {
		t.Fatalf("the first line is pushed by itself, got %q", got)
	}
	says(2)
	says(3)
	// The hour is not over: what comes next waits, and then goes in one piece.
	if len(m.Events()) != 0 {
		t.Fatal("a second push came within the pace")
	}
	m.flush(s, false)
	if e := <-m.Events(); e.From != 1 || len(e.Lines) != 2 {
		t.Fatalf("got %+v", e)
	}
}

func TestAPushWaitsNoLongerThanThePace(t *testing.T) {
	m := New()
	s := &session{}
	if wait := m.untilPushLocked(s); wait != pushFirst {
		t.Errorf("before the first push: %v", wait)
	}
	s.pushedAt = time.Now().Add(-pushEvery)
	if wait := m.untilPushLocked(s); wait != pushFirst {
		t.Errorf("after a pause: %v", wait)
	}
	s.pushedAt = time.Now().Add(time.Minute)
	if wait := m.untilPushLocked(s); wait <= pushFirst {
		t.Errorf("while it goes on printing: %v", wait)
	}
}
