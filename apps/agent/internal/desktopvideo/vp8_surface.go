//go:build windows || linux

package desktopvideo

import "errors"

// EncodeSurface encodes a frame of a screen stream (nv12stream.go).
func (e *vp8Encoder) EncodeSurface(s Surface, key bool) (Frame, error) {
	frame, ok := s.(*nv12Surface)
	if !ok || frame.width != e.cfg.Width || frame.height != e.cfg.Height {
		return Frame{}, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.encodeLocked(frame.nv12, key)
}
