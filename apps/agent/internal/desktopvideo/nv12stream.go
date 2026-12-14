//go:build windows || linux

package desktopvideo

import (
	"image"
	"sync"
	"time"
)

// ScreenStream is a display as a stream of NV12 pictures in the Agent's own
// memory, as Windows (screenstream_windows.go) and Linux
// (screenstream_linux.go) capture it. The capture fills a free picture and
// offers it; Live Desktop takes the newest with Next, and a picture goes back
// to be filled again when its frame is released.
type ScreenStream struct {
	width, height int
	interval      time.Duration
	free          chan []byte

	mu      sync.Mutex
	pending *nv12Surface
	stopped bool
	ready   chan struct{}
	quit    chan struct{}
	done    chan struct{}
	stop    sync.Once
}

// streamBuffers is how many NV12 pictures a stream keeps for reuse: the one
// being filled, the newest, the one being encoded and the one Live Desktop
// keeps to send again.
const streamBuffers = 4

func newScreenStream(fps int) *ScreenStream {
	return &ScreenStream{
		interval: time.Second / time.Duration(fps),
		free:     make(chan []byte, streamBuffers),
		ready:    make(chan struct{}, 1),
		quit:     make(chan struct{}),
		done:     make(chan struct{}),
	}
}

// buffer is an NV12 picture to fill, reused when one is free.
func (s *ScreenStream) buffer() []byte {
	select {
	case b := <-s.free:
		return b
	default:
		return make([]byte, s.width*s.height*3/2)
	}
}

func (s *ScreenStream) put(b []byte) {
	select {
	case s.free <- b:
	default:
	}
}

// Size is the frames' size in pixels.
func (s *ScreenStream) Size() (width, height int) { return s.width, s.height }

// Next waits up to wait for a frame newer than the last one taken, or
// returns nil, at once when the capture has ended. The caller releases the
// frame.
func (s *ScreenStream) Next(wait time.Duration) Surface {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-s.ready:
	case <-s.done:
	case <-timer.C:
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		return nil
	}
	frame := s.pending
	s.pending = nil
	return frame
}

// Ended reports whether the capture has stopped, by itself or by Stop: no
// frame comes after the one Next has not taken yet. It stops by itself when
// the display can no longer be read, or changes size or rotation.
func (s *ScreenStream) Ended() bool {
	select {
	case <-s.done:
		return true
	default:
		return false
	}
}

// Stop ends the stream and gives back any frame not taken.
func (s *ScreenStream) Stop() {
	s.stop.Do(func() {
		close(s.quit)
		<-s.done
		s.mu.Lock()
		s.stopped = true
		if s.pending != nil {
			s.pending.Release()
			s.pending = nil
		}
		s.mu.Unlock()
	})
}

// offer keeps frame as the newest, giving back one that was not taken.
func (s *ScreenStream) offer(frame *nv12Surface) {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		frame.Release()
		return
	}
	if s.pending != nil {
		s.pending.Release()
	}
	s.pending = frame
	s.mu.Unlock()
	select {
	case s.ready <- struct{}{}:
	default:
	}
}

// nv12Surface is one frame: an NV12 picture in the Agent's memory, and when
// it was on the screen (HostTime's clock).
type nv12Surface struct {
	stream        *ScreenStream
	nv12          []byte
	width, height int
	at            uint64
	release       sync.Once
}

func (s *nv12Surface) Size() (int, int) { return s.width, s.height }

// At is when the picture was on the screen, on HostTime's clock.
func (s *nv12Surface) At() uint64 { return s.at }

// Paint fills each rectangle with the mask colour in the frame's picture.
func (s *nv12Surface) Paint(rects []image.Rectangle) error {
	paintNV12(s.nv12, s.width, s.height, rects, maskNV12)
	return nil
}

func (s *nv12Surface) Release() { s.release.Do(func() { s.stream.put(s.nv12) }) }
