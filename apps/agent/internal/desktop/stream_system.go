//go:build darwin || (windows && (amd64 || arm64)) || linux

package desktop

import (
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// systemStream is a desktopvideo.ScreenStream as Live Desktop takes it
// (live_stream.go): macOS ScreenCaptureKit, Windows Desktop Duplication or an
// X11 display read through shared memory on Linux.
type systemStream struct{ s *desktopvideo.ScreenStream }

func (m systemStream) Size() (int, int) { return m.s.Size() }

func (m systemStream) Stop() { m.s.Stop() }

func (m systemStream) Ended() bool { return m.s.Ended() }

func (m systemStream) Next(wait time.Duration) streamFrame {
	surface := m.s.Next(wait)
	if surface == nil {
		return nil
	}
	frame, ok := surface.(streamFrame)
	if !ok {
		surface.Release()
		return nil
	}
	return frame
}
