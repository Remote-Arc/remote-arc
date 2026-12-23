package journal

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// heldWriter takes no text while held is locked, as a console window does
// while text is selected in it.
type heldWriter struct {
	held  sync.Mutex
	shown bytes.Buffer
}

func (w *heldWriter) Write(b []byte) (int, error) {
	w.held.Lock()
	defer w.held.Unlock()
	return w.shown.Write(b)
}

// within fails the test when work waits for a writer that takes nothing.
func within(t *testing.T, what string, work func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); work() }()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatalf("%s waits for a writer that takes nothing", what)
	}
}

func patience(t *testing.T, wait, pause time.Duration) {
	t.Helper()
	usualWait, usualPause := writePatience, writePause
	t.Cleanup(func() { writePatience, writePause = usualWait, usualPause })
	writePatience, writePause = wait, pause
}

func logged(t *testing.T, j *Journal) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(j.Dir, "events.log"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestAPausedWindowHoldsNoCallUp(t *testing.T) {
	patience(t, 20*time.Millisecond, 10*time.Millisecond)
	window := &heldWriter{}
	j := &Journal{Dir: t.TempDir(), Output: window}
	window.held.Lock()
	within(t, "the log", func() {
		for i := range 3 {
			j.Log("event", fmt.Sprintf("call %d", i))
		}
	})
	if file := logged(t, j); strings.Count(file, "call ") != 3 {
		t.Fatalf("the file waits for the window: %q", file)
	}
	window.held.Unlock()
	j.window.settle(20 * time.Second)
	j.file.settle(20 * time.Second)
	shown := window.shown.String()
	if first, last := strings.Index(shown, "call 0"), strings.Index(shown, "call 2"); first < 0 || last < first {
		t.Fatalf("the window does not catch up in order: %q", shown)
	}
	// So the next report of a silent computer comes with its cause.
	const note = "The Agent's window took no text for"
	if file := logged(t, j); !strings.Contains(file, note) || !strings.Contains(shown, note) {
		t.Fatalf("the pause is not explained:\nfile %q\nwindow %q", file, shown)
	}
}

// Only the first message waits. Thousands of calls would each wait otherwise.
func TestAPauseIsWaitedForOnce(t *testing.T) {
	patience(t, time.Millisecond, time.Hour)
	window := &heldWriter{}
	j := &Journal{Dir: t.TempDir(), Output: window}
	window.held.Lock()
	defer func() { window.held.Unlock(); j.window.settle(20 * time.Second) }()
	j.Log("event", "first")
	writePatience = time.Hour
	within(t, "a second message", func() { j.window.put("second\n", false) })
}

func TestAFileThatTakesNothingHoldsNoCallUp(t *testing.T) {
	patience(t, time.Millisecond, time.Hour)
	j := &Journal{Dir: t.TempDir()}
	j.Log("info", "opened")
	held := make(chan struct{})
	j.file.write = func(lines []byte) { <-held; j.appendFile(lines) }
	const calls = 5000
	within(t, "the log", func() {
		for i := range calls {
			j.Log("event", fmt.Sprintf("call %d", i))
		}
	})
	j.Log("error", "what went wrong")
	j.file.mu.Lock()
	kept := len(j.file.waiting)
	j.file.mu.Unlock()
	if kept > 2*writeBacklog {
		t.Fatalf("%d bytes are kept for a file that takes nothing", kept)
	}
	close(held)
	j.file.settle(20 * time.Second)
	file := logged(t, j)
	written := strings.Count(file, " call ")
	if written == 0 || written == calls {
		t.Fatalf("%d of %d messages written", written, calls)
	}
	if note := fmt.Sprintf("calls went on. %d messages are missing there.", calls-written); !strings.Contains(file, "The log file took no text for") || !strings.Contains(file, note) {
		t.Fatalf("the file does not say %q", note)
	}
	if !strings.Contains(file, "what went wrong") {
		t.Fatal("the error is left out like any other line")
	}
	j.Log("info", "after")
	if !strings.HasSuffix(logged(t, j), "after\n") {
		t.Fatal("a file that takes text again is not written at once")
	}
}

// A file that takes its text gets every line, however many calls log at once.
func TestNothingIsLeftOutOfAFileThatTakesItsText(t *testing.T) {
	j := &Journal{Dir: t.TempDir()}
	const callers, lines = 64, 200
	var all sync.WaitGroup
	for caller := range callers {
		all.Go(func() {
			for line := range lines {
				j.Log("event", fmt.Sprintf("call %d/%d.", caller, line))
			}
		})
	}
	all.Wait()
	j.Settle()
	file := logged(t, j)
	for caller := range callers {
		for line := range lines {
			if want := fmt.Sprintf("call %d/%d.", caller, line); strings.Count(file, want) != 1 {
				t.Fatalf("%q is there %d times", want, strings.Count(file, want))
			}
		}
	}
}

// The last lines say why the Agent stopped.
func TestASlowFileGetsItsLastLines(t *testing.T) {
	patience(t, time.Millisecond, time.Hour)
	j := &Journal{Dir: t.TempDir()}
	j.Log("info", "opened")
	j.file.settle(20 * time.Second)
	j.file.write = func(lines []byte) { time.Sleep(200 * time.Millisecond); j.appendFile(lines) }
	j.Log("info", "stopping")
	j.Settle()
	if file := logged(t, j); !strings.Contains(file, "stopping") {
		t.Fatalf("the file ends before the Agent does: %q", file)
	}
}

// Its note is a write too: explained in turn, it would never end.
func TestAWriterThatStaysSlowIsExplainedOnce(t *testing.T) {
	patience(t, time.Hour, 0) // every write is slow enough to tell about
	window := &heldWriter{}
	j := &Journal{Dir: t.TempDir(), Output: window}
	within(t, "the log", func() { j.Log("info", "only this") })
	if shown := window.shown.String(); strings.Count(shown, "took no text") != 1 {
		t.Fatalf("the window shows %q", shown)
	}
}

// A pause nobody would notice leaves no line behind.
func TestAnOrdinaryWriteIsNotExplained(t *testing.T) {
	window := &heldWriter{}
	j := &Journal{Dir: t.TempDir(), Output: window}
	j.Log("info", "only this")
	if shown := window.shown.String(); strings.Count(shown, "\n") != 1 || strings.Count(logged(t, j), "\n") != 1 {
		t.Fatalf("more than the message was written: %q", shown)
	}
}
