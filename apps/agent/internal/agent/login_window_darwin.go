//go:build darwin

package agent

import (
	"os"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/loginwindow"
)

// newDesktop is this Mac's desktop. Where the login window helper was
// installed for this account (sudo remotelink login-window install), Live
// Desktop shows the login window through it and the owner can sign in there
// (desktop/login_window.go), including right after a restart, when this
// Agent runs before anyone signs in.
func newDesktop() *desktop.Manager {
	m := desktop.New()
	if data, err := os.ReadFile(loginwindow.ConfigPath); err == nil {
		if cfg, err := loginwindow.ParseConfig(data); err == nil && cfg.Serves(os.Getuid()) {
			m.UseLoginWindow(loginwindow.NewClient(os.Getuid()))
		}
	}
	return m
}
