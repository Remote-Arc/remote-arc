//go:build darwin

package desktop

import (
	"errors"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/mackeys"
)

// The owner's password goes into the macOS lock screen from this process,
// one key at a time (internal/mackeys). It is never on the clipboard, in a
// command line or in another process.

// WakeDisplay keeps the display on while the owner watches the lock screen.
func (p *macPlatform) WakeDisplay() error { return mackeys.Wake("10") }

// SessionLocked is true only while this process's own session is on the
// screen and macOS says its screen is locked (cgSessionLocked). A running
// screen saver alone is not a lock screen: its first key goes away with it,
// and the rest would reach the app in front.
func (p *macPlatform) SessionLocked() bool { return cgSessionLocked() }

// UnlockScreen types the password into this user's own lock screen and
// presses Return, asking locked before every key: it stops at once,
// returning errNoLongerLocked, if the lock screen goes away while it types.
func (p *macPlatform) UnlockScreen(password string, locked func() bool) error {
	if err := mackeys.Load(); err != nil {
		return err
	}
	if err := mackeys.Wake("5"); err != nil {
		return err
	}
	time.Sleep(mackeys.WakeSettle)
	if err := mackeys.TypePassword(password, locked); err != nil {
		if errors.Is(err, mackeys.ErrStopped) {
			return errNoLongerLocked
		}
		return err
	}
	return nil
}

// LockScreen locks this user's screen with Control-Command-Q.
func (p *macPlatform) LockScreen() error {
	if err := mackeys.Load(); err != nil {
		return err
	}
	return mackeys.LockScreen()
}
