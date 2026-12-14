//go:build windows && (amd64 || arm64)

package desktop

import (
	"image"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// Windows streams Live Desktop through DXGI Desktop Duplication
// (live_stream.go).

// StreamDisplay streams a display, in physical pixels, at its own resolution.
func (p *windowsPlatform) StreamDisplay(display Rect, maxWidth, fps int) (screenStream, error) {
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

// StreamCheck reads whether the normal desktop is on the screen, unlocked
// and with no secure prompt, and which windows are on it. A list that
// cannot be read is not usable.
func (p *windowsPlatform) StreamCheck() streamCheck {
	check := streamCheck{from: desktopvideo.HostTime()}
	locked := p.Locked()
	windows, err := p.Windows()
	displays, displaysErr := p.Displays()
	check.to = desktopvideo.HostTime()
	if err != nil || displaysErr != nil || locked || check.from == 0 {
		return check
	}
	check.usable, check.windows, check.displays = true, windows, displayBounds(displays)
	return check
}
