package service

import (
	"context"
	"strings"
)

// On Linux, systemd stops a user's services when their last session ends, unless linger is
// on for them.

// LogoutWarning explains, with the command to fix it, that recovery on this
// device stops at logout, or is empty. The log has it, so the shell says who.
func (s Status) LogoutWarning() string {
	if s.Linger == nil || *s.Linger || s.LingerCommand == "" {
		return ""
	}
	return "Background recovery stops when you log out, because systemd linger is off for this user. To keep it running after logout and start it at boot, run: sudo loginctl enable-linger $USER"
}

func (c *Controller) loginUser() string {
	if c.User != "" {
		return c.User
	}
	return c.UID
}

// linger reads systemd-logind's Linger flag for the user. Without it, logind
// stops user@UID.service, and every user unit in it, when the user's last
// session ends, and does not start it at boot.
func (c *Controller) linger(ctx context.Context) *bool {
	out, e := c.Run(ctx, "loginctl", "show-user", c.loginUser(), "--property=Linger", "--value")
	if e != nil {
		return nil
	}
	var on bool
	switch strings.TrimSpace(out) {
	case "yes":
		on = true
	case "no":
		on = false
	default:
		return nil
	}
	return &on
}

// ensureLinger turns linger on when it is not already on. Root may always do
// this, and the default polkit policy on most distributions lets users do it
// for themselves. A refusal is not an install failure: Status then reports
// Linger false with the command to run.
func (c *Controller) ensureLinger(ctx context.Context) {
	if on := c.linger(ctx); on != nil && *on {
		return
	}
	_, _ = c.Run(ctx, "loginctl", "--no-ask-password", "enable-linger", c.loginUser())
}
