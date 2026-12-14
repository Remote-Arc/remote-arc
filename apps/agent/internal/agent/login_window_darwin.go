//go:build darwin

package agent

import (
	"context"
	"os"
	"os/user"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/loginwindow"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/screensharing"
)

// newDesktop is this Mac's desktop. Where the login window helper was
// installed for this account (sudo remotelink login-window install), Live
// Desktop shows the login window through it and the owner can sign in there
// (desktop/login_window.go), including right after a restart, when this
// Agent runs before anyone signs in. While another person is at the screen,
// the owner can open their own session beside theirs through the Mac's
// Screen Sharing (desktop/own_session.go).
func newDesktop() *desktop.Manager {
	m := desktop.New()
	if data, err := os.ReadFile(loginwindow.ConfigPath); err == nil {
		if cfg, err := loginwindow.ParseConfig(data); err == nil && cfg.Serves(os.Getuid()) {
			m.UseLoginWindow(loginwindow.NewClient(os.Getuid()))
		}
	}
	if account, err := user.Current(); err == nil && os.Getuid() != 0 {
		m.UseOwnSession(func(ctx context.Context, password string) (desktop.OwnSession, error) {
			own, err := screensharing.OpenOwn(ctx, screensharing.Addr, account.Username, password)
			if err != nil {
				return nil, err
			}
			return own, nil
		})
	}
	return m
}
