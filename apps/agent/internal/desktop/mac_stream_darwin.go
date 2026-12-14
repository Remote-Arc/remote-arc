//go:build darwin

package desktop

import (
	"image"
	"strings"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// A Mac streams Live Desktop through ScreenCaptureKit (live_stream.go).

// StreamDisplay streams a display, in points, at its own resolution.
func (p *macPlatform) StreamDisplay(display Rect, maxWidth, fps int) (screenStream, error) {
	if !desktopvideo.ScreenStreamAvailable() {
		return nil, desktopvideo.ErrUnsupported
	}
	bounds := image.Rect(display.X, display.Y, display.X+display.W, display.Y+display.H)
	stream, err := desktopvideo.StartScreenStream(bounds, maxWidth, fps)
	if err != nil {
		return nil, err
	}
	return systemStream{stream}, nil
}

// StreamCheck reads, in-process, whether this user's own unlocked desktop is
// on the screen and which windows are on it. The screen saver counts as
// locked, as in LockReason. A list that cannot be read is not usable.
func (p *macPlatform) StreamCheck() streamCheck {
	check := streamCheck{from: desktopvideo.HostTime()}
	usable := cgSessionUsable()
	raw, err := cgWindows()
	displays, displaysErr := cgDisplays()
	check.to = desktopvideo.HostTime()
	if err != nil || displaysErr != nil || !usable || check.from == 0 {
		return check
	}
	for _, w := range raw {
		if strings.EqualFold(w.Owner, screenSaverName) {
			return check
		}
	}
	check.usable, check.windows, check.displays = true, macWindowsFrom(raw), displayBounds(displays)
	return check
}
