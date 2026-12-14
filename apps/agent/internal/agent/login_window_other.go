//go:build !darwin

package agent

import "github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"

// newDesktop is this computer's desktop. Only a Mac has a login window
// helper (login_window_darwin.go).
func newDesktop() *desktop.Manager { return desktop.New() }
