package desktop

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// oneThread runs one job at a time, as the thread for questions does.
func oneThread(t *testing.T) func(func() error) error {
	jobs := make(chan func())
	t.Cleanup(func() { close(jobs) })
	go func() {
		for job := range jobs {
			job()
		}
	}()
	return func(job func() error) error {
		done := make(chan error, 1)
		jobs <- func() { done <- job() }
		return <-done
	}
}

func TestAnAnswerComesBackAsItIs(t *testing.T) {
	var busy atomic.Bool
	do := oneThread(t)
	for range 3 {
		if got, err := ask(&busy, do, time.Minute, func(func() bool) (int, error) { return 7, nil }); got != 7 || err != nil {
			t.Fatalf("got %d, %v", got, err)
		}
	}
	failed := errors.New("no such window")
	if _, err := ask(&busy, do, time.Minute, func(func() bool) (int, error) { return 0, failed }); err != failed {
		t.Fatalf("got %v", err)
	}
}

func TestAProgramThatDoesNotAnswerIsGivenUp(t *testing.T) {
	var busy atomic.Bool
	do := oneThread(t)
	answer, brought := make(chan struct{}), make(chan bool, 1)
	_, err := ask(&busy, do, 20*time.Millisecond, func(late func() bool) (int, error) {
		<-answer
		brought <- !late()
		return 7, nil
	})
	if err != errNoAnswer {
		t.Fatalf("got %v", err)
	}
	// The next question does not wait behind the one that hangs.
	if _, err := ask(&busy, do, time.Hour, func(func() bool) (int, error) { return 8, nil }); err != errStillWaiting {
		t.Fatalf("got %v", err)
	}
	close(answer)
	if <-brought {
		t.Fatal("a question nobody waits for any more still did what it was asked")
	}
	for end := time.Now().Add(10 * time.Second); busy.Load(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the thread stays busy after the program answered")
		}
	}
	if got, err := ask(&busy, do, time.Minute, func(func() bool) (int, error) { return 9, nil }); got != 9 || err != nil {
		t.Fatalf("got %d, %v", got, err)
	}
}

// hungApp is a computer whose app in front does not answer when it is asked for
// its controls, until answer is closed.
type hungApp struct {
	*fakePlatform
	busy   atomic.Bool
	do     func(func() error) error
	answer chan struct{}
}

func (p *hungApp) Elements(w Window, limit int) ([]Element, bool, error) {
	elements, err := ask(&p.busy, p.do, 20*time.Millisecond, func(func() bool) ([]Element, error) {
		<-p.answer
		elements, _, err := p.fakePlatform.Elements(w, limit)
		return elements, err
	})
	return elements, false, err
}

func TestASnapshotOfAnAppThatDoesNotAnswerIsStillGood(t *testing.T) {
	m, f, _ := fixture(t)
	p := &hungApp{fakePlatform: f, do: oneThread(t), answer: make(chan struct{})}
	m.p = p
	for _, want := range []error{errNoAnswer, errStillWaiting} {
		out := snap(t, m, map[string]any{})
		if said, _ := out["elements_error"].(string); !strings.HasPrefix(said, want.Error()) || !strings.Contains(said, "the rest of this snapshot is valid") {
			t.Fatalf("the AI is told %q", said)
		}
		if out["screenshot"] == nil || len(out["elements"].([]map[string]any)) != 0 {
			t.Fatalf("got %v", out)
		}
		// The AI can go on by what the screenshot shows.
		if _, err := act(m, map[string]any{"snapshot_id": out["snapshot_id"], "action": "click", "x": 10.0, "y": 10.0}); err != nil {
			t.Fatal(err)
		}
	}
	close(p.answer)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(time.Millisecond) {
		out := snap(t, m, map[string]any{})
		if out["elements_error"] == nil && len(out["elements"].([]map[string]any)) > 0 {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("the app answers again, but the AI is told %v", out["elements_error"])
		}
	}
}
