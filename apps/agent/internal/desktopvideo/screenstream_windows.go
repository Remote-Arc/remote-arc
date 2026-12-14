package desktopvideo

import (
	"errors"
	"image"
	"runtime"
	"time"
	"unsafe"
)

// On Windows, DXGI Desktop Duplication hands over the desktop image whenever
// it changes, the graphics card scales it and makes it NV12
// (dxgi_capture_windows.go), and the picture goes to Media Foundation without
// another conversion. Frames come at most fps a second however fast the
// display refreshes. The mouse pointer is not in the image: Live Desktop
// draws it.

const (
	// dxgiWait is how long one wait for a desktop image lasts, so a stop is
	// seen soon.
	dxgiWait = 100
	// dxgiAgain is how long the stream waits before duplicating again after
	// Windows took the desktop image away (a full-screen game, a display
	// change).
	dxgiAgain = 250 * time.Millisecond
)

// ScreenStreamAvailable reports whether this Windows can stream its screen:
// Direct3D 11 and DXGI load.
func ScreenStreamAvailable() bool { return d3dLoad() == nil }

// StartScreenStream streams the display with these bounds, in physical
// pixels as the desktop reports them, at its own resolution scaled down to
// at most maxWidth pixels wide, and up to fps frames a second.
func StartScreenStream(bounds image.Rectangle, maxWidth, fps int) (*ScreenStream, error) {
	if err := d3dLoad(); err != nil {
		return nil, err
	}
	if bounds.Empty() || maxWidth < minSide || fps <= 0 {
		return nil, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	s := newScreenStream(fps)
	started := make(chan error, 1)
	go s.run(bounds, maxWidth, fps, started)
	if err := <-started; err != nil {
		<-s.done
		return nil, err
	}
	return s, nil
}

// run owns the capture on one locked thread until the stream stops.
func (s *ScreenStream) run(bounds image.Rectangle, maxWidth, fps int, started chan<- error) {
	defer close(s.done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// Physical pixels, as the desktop reports displays.
	if procSetThreadDpiAwarenessContext.Find() == nil {
		procSetThreadDpiAwarenessContext.Call(dpiPerMonitorAwareV2)
	}
	c, err := openCapture(bounds, maxWidth, fps)
	if err != nil {
		started <- err
		return
	}
	defer c.close()
	s.width, s.height = c.width, c.height
	started <- nil
	next := time.Now()
	for {
		select {
		case <-s.quit:
			return
		default:
		}
		// The display may refresh faster than the stream's rate: wait, and
		// the next image holds every change since.
		if wait := time.Until(next); wait > 0 {
			time.Sleep(wait)
		}
		buffer := s.buffer()
		at, err := c.grab(dxgiWait, buffer)
		switch {
		case errors.Is(err, errAccessLost):
			s.put(buffer)
			if !s.again(c) {
				return
			}
		case err != nil:
			s.put(buffer)
			return // Ended: the live loop stops the stream and captures instead
		case at == 0:
			s.put(buffer)
		default:
			next = paceNext(next, c.acquired, s.interval)
			s.offer(&nv12Surface{stream: s, nv12: buffer, width: c.width, height: c.height, at: at})
		}
	}
}

// again duplicates the display again after Windows took the image away,
// until it works with the same size or the stream stops.
func (s *ScreenStream) again(c *dxgiCapture) bool {
	for {
		select {
		case <-s.quit:
			return false
		case <-time.After(dxgiAgain):
		}
		if c.duplicate() != nil {
			continue
		}
		var desc duplDesc
		comCall(c.dupl, dGetDesc, uintptr(unsafe.Pointer(&desc)))
		// Another size or rotation is another stream; the live loop starts it.
		return int(desc.Width) == c.srcW && int(desc.Height) == c.srcH &&
			(desc.Rotation == rotationIdentity || desc.Rotation == rotationUnspecified)
	}
}
