//go:build linux

package desktopvideo

import (
	"errors"
	"image"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// On Linux an X11 display is read through shared memory whenever part of it
// changes (x11capture_linux.go), converted to NV12 in the Agent, and encoded
// as VP8 by the Agent itself (vp8_encoder.go). Frames come at most fps a
// second. The mouse pointer is not in the picture: Live Desktop draws it.

// ScreenStreamAvailable reports whether there is an X11 display to stream.
func ScreenStreamAvailable() bool { return os.Getenv("DISPLAY") != "" }

// HostTime is the monotonic clock in nanoseconds, the clock Linux stream
// frames and Live Desktop's checks of the screen are stamped with.
func HostTime() uint64 {
	var ts unix.Timespec
	if unix.ClockGettime(unix.CLOCK_MONOTONIC, &ts) != nil {
		return 0
	}
	return uint64(ts.Nano())
}

// StartScreenStream streams the display with these bounds, in screen pixels,
// at its own resolution scaled down to at most maxWidth pixels wide, and up
// to fps frames a second.
func StartScreenStream(bounds image.Rectangle, maxWidth, fps int) (*ScreenStream, error) {
	if bounds.Empty() || maxWidth < minSide || fps <= 0 {
		return nil, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	c, err := openX11Capture(bounds, maxWidth)
	if err != nil {
		return nil, err
	}
	s := newScreenStream(fps)
	s.width, s.height = c.width, c.height
	go s.run(c)
	return s, nil
}

// run reads the display until the stream stops or the X server goes.
func (s *ScreenStream) run(c *x11Capture) {
	defer close(s.done)
	defer c.close()
	timer := time.NewTimer(0)
	defer timer.Stop()
	next := time.Now()
	for {
		timer.Reset(time.Until(next))
		select {
		case <-s.quit:
			return
		case <-timer.C:
		}
		buffer := s.buffer()
		at, err := c.grab(buffer)
		switch {
		case err != nil:
			s.put(buffer)
			return // Ended: the live loop stops the stream and captures instead
		case at == 0:
			// Nothing changed: look again a frame later.
			s.put(buffer)
			next = time.Now().Add(s.interval)
		default:
			next = paceNext(next, c.acquired, s.interval)
			s.offer(&nv12Surface{stream: s, nv12: buffer, width: c.width, height: c.height, at: at})
		}
	}
}
