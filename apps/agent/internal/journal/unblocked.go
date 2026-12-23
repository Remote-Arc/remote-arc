package journal

import (
	"io"
	"sync"
	"time"
)

// writeBacklog is how much text is kept for a writer that takes none. Errors
// and warnings have as much again, so they are the last to be left out.
const writeBacklog = 64 * 1024

// Tests change both.
var (
	// writePatience is how long a message waits for the writer to take it.
	writePatience = time.Second
	// writePause is a pause long enough to tell about.
	writePause = 5 * time.Second
)

// unblocked hands messages to a writer that may stop taking them, and lets
// nobody wait for it. Windows holds every write to a console window while text
// is selected in it, and one click selects; antivirus or a disk can hold a
// file. The Agent logs around each call, so either one stopped every call
// while the computer still looked online.
type unblocked struct {
	write func([]byte)
	// resumed is told how long the writer took nothing, and how many messages
	// were left out because too much was waiting. What it returns is written.
	resumed func(held time.Duration, left int) string

	mu      sync.Mutex
	waiting []byte
	left    int
	drained chan struct{} // closed once nothing waits; nil while nothing is written
	paused  bool          // a message has waited writePatience in vain
}

// put returns once the message is written, or after writePatience. While the
// writer is known to be paused it returns at once.
func (u *unblocked) put(message string, important bool) {
	limit := writeBacklog
	if important {
		limit *= 2
	}
	u.mu.Lock()
	if len(u.waiting) > 0 && len(u.waiting)+len(message) > limit {
		u.left++
	} else {
		u.waiting = append(u.waiting, message...)
	}
	drained, paused := u.drained, u.paused
	if drained == nil {
		drained = make(chan struct{})
		u.drained = drained
		go u.drain()
	}
	u.mu.Unlock()
	if paused {
		return
	}
	timer := time.NewTimer(writePatience)
	defer timer.Stop()
	select {
	case <-drained:
	case <-timer.C:
		u.mu.Lock()
		u.paused = u.drained == drained
		u.mu.Unlock()
	}
}

// settle waits at most limit until everything is written.
func (u *unblocked) settle(limit time.Duration) {
	u.mu.Lock()
	drained := u.drained
	u.mu.Unlock()
	if drained == nil {
		return
	}
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case <-drained:
	case <-timer.C:
	}
}

// drain writes what waits until nothing does.
func (u *unblocked) drain() {
	explained := false
	for {
		u.mu.Lock()
		if len(u.waiting) == 0 {
			close(u.drained)
			u.drained, u.paused = nil, false
			u.mu.Unlock()
			return
		}
		next := u.waiting
		u.waiting = nil
		u.mu.Unlock()
		began := time.Now()
		u.write(next)
		held := time.Since(began)
		u.mu.Lock()
		left := u.left
		if !explained {
			u.left = 0
		}
		u.mu.Unlock()
		// The write after a note carries it, and gets none: on a writer that
		// stays slow, notes would otherwise follow each other for ever.
		explained = !explained && (held >= writePause || left > 0)
		if explained {
			note := u.resumed(held, left)
			u.mu.Lock()
			u.waiting = append([]byte(note), u.waiting...)
			u.mu.Unlock()
		}
	}
}

// Unblocked is w for text that must hold nobody up, such as what Go's own log
// package prints: while w takes nothing, its text waits, and what is too much
// is left out.
func Unblocked(w io.Writer) io.Writer {
	return &writer{unblocked{
		write:   func(b []byte) { _, _ = w.Write(b) },
		resumed: func(time.Duration, int) string { return "" },
	}}
}

type writer struct{ unblocked }

func (w *writer) Write(b []byte) (int, error) {
	w.put(string(b), false)
	return len(b), nil
}
