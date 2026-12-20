package desktop

import (
	"errors"
	"fmt"
	"image"
	"slices"
)

// errCaptureLocked means the computer locked or showed a secure prompt while
// the screen was being captured; the pixels must not be used.
var errCaptureLocked = errors.New(ErrLocked + ": the computer locked during capture")

// captureMasked captures one display for an AI and paints over every
// protected window. A protected window can appear while a slow capture runs,
// so the windows listed just before (before) and again after the capture are
// both masked. If the second list cannot be read, or the computer locked
// meanwhile, no pixels are returned: nothing is sent that might show what
// should be hidden.
func (m *Manager) captureMasked(display Rect, before []Window) (*image.RGBA, []maskedWindow, error) {
	return m.captureMaskedAs(display, before, "", forAI)
}

// captureMaskedAs is captureMasked for who, of a screen that must still be in
// the lock state want after the capture: "" for the desktop, or LockScreen
// for this user's own lock screen (live_lock.go). Any change drops the pixels.
func (m *Manager) captureMaskedAs(display Rect, before []Window, want string, who audience) (*image.RGBA, []maskedWindow, error) {
	pixels, err := m.p.Capture(display)
	if err != nil {
		return nil, nil, fmt.Errorf("could not capture the screen: %v", err)
	}
	if m.lockReason() != want {
		return nil, nil, errCaptureLocked
	}
	after, err := m.p.Windows()
	if err != nil {
		return nil, nil, fmt.Errorf("could not list windows: %v", err)
	}
	// A window that did not change is listed once; one that moved is masked
	// at both places but listed once.
	seen := map[Window]bool{}
	union := []Window{}
	for _, w := range append(before, after...) {
		if !seen[w] {
			seen[w] = true
			union = append(union, w)
		}
	}
	if want == LockScreen {
		// This user's own lock screen is loginwindow's window: it is the
		// picture. Every other protected window is still painted over.
		union = slices.DeleteFunc(union, func(w Window) bool { return w.App == lockScreenApp })
	}
	return pixels, maskWindows(pixels, display, union, who), nil
}
