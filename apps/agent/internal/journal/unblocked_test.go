package journal

import (
	"bytes"
	"fmt"
	"io"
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
	held    sync.Mutex
	reached chan struct{} // told of a write before it waits; nil if no test asks
	shown   bytes.Buffer
}

func (w *heldWriter) Write(b []byte) (int, error) {
	select {
	case w.reached <- struct{}{}:
	default:
	}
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

// newJournal logs to a folder of its own. However the test ends, the last write
// ends before the folder goes and before patience restores the usual waits. A
// test that holds a writer lets go of it in a defer, which runs before this.
func newJournal(t *testing.T, window io.Writer) *Journal {
	t.Helper()
	j := &Journal{Dir: t.TempDir(), Output: window}
	t.Cleanup(func() {
		j.window.settle(20 * time.Second) // may still log to the file
		j.file.settle(20 * time.Second)
	})
	return j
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
	window := &heldWriter{reached: make(chan struct{}, 1)}
	j := newJournal(t, window)
	window.held.Lock()
	release := sync.OnceFunc(window.held.Unlock)
	defer release()
	within(t, "the log", func() {
		for i := range 3 {
			j.Log("event", fmt.Sprintf("call %d", i))
		}
	})
	j.file.settle(20 * time.Second) // a slow file, with the window still held
	if file := logged(t, j); strings.Count(file, "call ") != 3 {
		t.Fatalf("the file waits for the window: %q", file)
	}
	<-window.reached
	time.Sleep(writePause) // from here on, long enough to tell about
	release()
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
	j := newJournal(t, window)
	window.held.Lock()
	defer window.held.Unlock()
	j.Log("event", "first")
	writePatience = time.Hour
	within(t, "a second message", func() { j.window.put("second\n", false) })
}

func TestAFileThatTakesNothingHoldsNoCallUp(t *testing.T) {
	usual := writePatience
	patience(t, time.Millisecond, time.Hour)
	j := newJournal(t, nil)
	j.Log("info", "opened")
	j.file.settle(20 * time.Second) // its writer changes now
	held := make(chan struct{})
	release := sync.OnceFunc(func() { close(held) })
	defer release()
	// Once it takes text again, the file is slow, as on a busy computer: a
	// message that does not wait for it is not there yet.
	j.file.write = func(lines []byte) {
		<-held
		time.Sleep(50 * time.Millisecond)
		j.appendFile(lines)
	}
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
	release()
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
	writePatience = usual
	j.Log("info", "after")
	if !strings.HasSuffix(logged(t, j), "after\n") {
		t.Fatal("a file that takes text again is not written at once")
	}
}

// A file that takes its text gets every line, however many calls log at once.
// The calls wait for it as long as it needs: on a busy computer one write can
// take longer than the usual second, and lines are then left out on purpose.
func TestNothingIsLeftOutOfAFileThatTakesItsText(t *testing.T) {
	patience(t, time.Minute, time.Minute)
	j := newJournal(t, nil)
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
	j := newJournal(t, nil)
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
	j := newJournal(t, window)
	within(t, "the log", func() { j.Log("info", "only this") })
	if shown := window.shown.String(); strings.Count(shown, "took no text") != 1 {
		t.Fatalf("the window shows %q", shown)
	}
}

// A pause nobody would notice leaves no line behind.
func TestAnOrdinaryWriteIsNotExplained(t *testing.T) {
	window := &heldWriter{}
	j := newJournal(t, window)
	j.Log("info", "only this")
	if shown := window.shown.String(); strings.Count(shown, "\n") != 1 || strings.Count(logged(t, j), "\n") != 1 {
		t.Fatalf("more than the message was written: %q", shown)
	}
}
