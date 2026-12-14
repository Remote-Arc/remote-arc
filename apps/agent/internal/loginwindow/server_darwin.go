//go:build darwin

package loginwindow

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/mackeys"
)

// selectSettle is how long the login window takes to show the password
// field after the owner's account is chosen.
const selectSettle = 800 * time.Millisecond

// serve runs the helper. launchd starts it as root in each login window
// session (Plist) and stops it when someone signs in.
func serve(ctx context.Context) error {
	if os.Geteuid() != 0 {
		return errors.New("the login window helper runs as root, started by launchd")
	}
	data, err := os.ReadFile(ConfigPath)
	if err != nil {
		return fmt.Errorf("the login window helper is not installed: %v", err)
	}
	cfg, err := ParseConfig(data)
	if err != nil {
		return err
	}
	if err := prepareRunDir(); err != nil {
		return err
	}
	// Sockets of accounts it no longer serves go; the rest are made anew.
	stale, _ := filepath.Glob(RunDir + "/login-window*.sock")
	for _, path := range stale {
		_ = os.Remove(path)
	}
	owners := cfg.Owners()
	defer func() {
		for _, owner := range owners {
			_ = os.Remove(SocketFor(owner))
		}
	}()
	return serveOwners(ctx, owners, listenFor, func(owner int) *server {
		return &server{owner: owner, b: macBackend{owner: owner}, peer: peerUID, extra: extraOps, exit: func() { os.Exit(0) }}
	})
}

// listenFor listens on the account owner's socket. Only that account (and
// root) may connect; each connection is checked again by its kernel
// credentials (peerUID).
func listenFor(owner int) (net.Listener, error) {
	path := SocketFor(owner)
	listener, err := net.Listen("unix", path)
	if err != nil {
		return nil, err
	}
	err = os.Chmod(path, 0o600)
	if err == nil {
		err = os.Chown(path, owner, 0)
	}
	if err != nil {
		_ = listener.Close()
		return nil, err
	}
	return listener, nil
}

// prepareRunDir makes RunDir root's own, writable by root alone.
func prepareRunDir() error {
	if err := os.Mkdir(RunDir, 0o755); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(RunDir)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !info.IsDir() || !ok || stat.Uid != 0 {
		return fmt.Errorf("%s is not root's folder", RunDir)
	}
	return os.Chmod(RunDir, 0o755)
}

type macBackend struct{ owner int }

// AtLoginWindow reads the console users (desktop.LoginWindowShowing).
// /dev/console is not enough: it stayed root's on macOS 27 after the owner's
// locked session came back to the screen.
func (macBackend) AtLoginWindow() bool { return desktop.LoginWindowShowing() }

// Capture takes the main display into a folder only root can read, and
// deletes it.
func (macBackend) Capture(ctx context.Context) ([]byte, error) {
	dir, err := os.MkdirTemp(RunDir, "frame-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "frame.png")
	run, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(run, "/usr/sbin/screencapture", "-x", "-m", "-t", "png", file).CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("screencapture failed: %v %s", err, clip(string(out)))
	}
	return os.ReadFile(file)
}

// SignIn chooses the owner's account on the login window, then types the
// password into its password field. It types nothing unless it found and
// chose the owner's account, so the password never goes into another
// person's field.
func (b macBackend) SignIn(ctx context.Context, password string) error {
	if err := mackeys.Load(); err != nil {
		return err
	}
	if err := mackeys.Wake("5"); err != nil {
		return err
	}
	time.Sleep(mackeys.WakeSettle)
	names, err := accountNames(ctx, b.owner)
	if err != nil {
		return err
	}
	if err := chooseAccount(names); err != nil {
		return err
	}
	if !b.AtLoginWindow() {
		return errors.New("someone signed in at the screen")
	}
	// Since macOS 26.6.2 the login window drops posted key events.
	return enterPassword(password)
}

// accountNames are the owner's short and full names, as the login window
// may label their account with either.
func accountNames(ctx context.Context, uid int) ([]string, error) {
	short, err := exec.CommandContext(ctx, "/usr/bin/id", "-un", fmt.Sprint(uid)).Output()
	if err != nil {
		return nil, fmt.Errorf("could not find the owner's account: %v", err)
	}
	names := []string{strings.TrimSpace(string(short))}
	if full, err := exec.CommandContext(ctx, "/usr/bin/id", "-F", names[0]).Output(); err == nil {
		if name := strings.TrimSpace(string(full)); name != "" && name != names[0] {
			names = append(names, name)
		}
	}
	return names, nil
}

func clip(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 300 {
		return s[:300]
	}
	return s
}
