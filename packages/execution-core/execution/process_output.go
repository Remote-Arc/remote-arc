package execution

import (
	"sync"
	"unicode/utf8"
)

const MaxCaptureBytes = 2 * 1024 * 1024

type cappedBuffer struct {
	mu        sync.Mutex
	b         []byte
	truncated bool
	grew      chan struct{} // closes at the next write, for whoever asked (more)
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	n := len(p)
	space := MaxCaptureBytes - len(b.b)
	if len(p) > space {
		b.truncated = true
		p = p[:max(0, space)]
	}
	b.b = append(b.b, p...)
	if b.grew != nil {
		close(b.grew)
		b.grew = nil
	}
	return n, nil
}
func (b *cappedBuffer) Text() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	s := decodeOutput(b.b)
	if b.truncated {
		s += "\n… output truncated …"
	}
	return s
}

// utf8Prefix drops an incomplete rune left at the end by truncation or a
// still-running process, so it is not mistaken for a legacy code page.
func utf8Prefix(b []byte) []byte {
	for i := len(b) - 1; i >= 0 && i >= len(b)-utf8.UTFMax; i-- {
		if utf8.RuneStart(b[i]) {
			if !utf8.FullRune(b[i:]) {
				return b[:i]
			}
			break
		}
	}
	return b
}

func (b *cappedBuffer) Size() int { b.mu.Lock(); defer b.mu.Unlock(); return len(b.b) }

// more is closed at the next write.
func (b *cappedBuffer) more() <-chan struct{} {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.grew == nil {
		b.grew = make(chan struct{})
	}
	return b.grew
}

// after returns up to most bytes that come after the first n, and whether the
// command printed more than is kept.
func (b *cappedBuffer) after(n, most int) ([]byte, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte{}, b.b[n:min(len(b.b), n+most)]...), b.truncated
}

// take adds what a watcher sent.
func (b *cappedBuffer) take(data []byte, cut bool) {
	_, _ = b.Write(data)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.truncated = b.truncated || cut
}

// full reports whether some of the output may be missing.
func (b *cappedBuffer) full() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.truncated || len(b.b) >= MaxCaptureBytes
}
