//go:build darwin

package beforelogin

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/cli"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/loginwindow"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// Command runs `remotelink before-login`, which launchd starts at boot as
// the owner's account. Its log is ~/.remotearc/logs/before-login.log, which
// it opens itself as that account.
func Command(ctx context.Context, version string) error {
	if os.Geteuid() == 0 {
		return fmt.Errorf("before-login runs as the account it serves, never as root")
	}
	out := io.Writer(os.Stderr)
	logs := filepath.Join(config.Dir(), "logs")
	if err := os.MkdirAll(logs, 0o700); err == nil {
		if file, err := os.OpenFile(filepath.Join(logs, "before-login.log"), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600); err == nil {
			defer file.Close()
			out = file
		}
	}
	uid := os.Getuid()
	logf := func(message string) {
		fmt.Fprintln(out, time.Now().Format(time.RFC3339)+" Remote Arc before login: "+message)
	}
	client := loginwindow.NewClient(uid)
	refresher := &loginwindow.Refresher{
		Version:   version,
		Installed: func() (string, string, error) { return loginwindow.InstalledApp(config.Home()) },
		Update:    client.Update,
		Copied:    copiedVersion,
		Retry:     loginwindow.DefaultRefreshRetry,
		Log:       logf,
	}
	err := Runner{
		HasSession: func() (bool, error) {
			if desktop.OwnSessionOpen() {
				// Live Desktop shows the owner's own session, which this
				// Agent opened beside another person's: it serves it until
				// Live Desktop closes it, and then hands over.
				return false, nil
			}
			return desktop.HasSession(uid)
		},
		Agent: func(ctx context.Context) error {
			return cli.Main(ctx, []string{"--agent"}, version, os.Stdin, out, out)
		},
		Poll: DefaultPoll, Grace: DefaultGrace, Rest: DefaultRest,
		Log:          logf,
		Refresh:      refresher.Check,
		RefreshEvery: DefaultRefreshEvery,
	}.Run(ctx)
	if errors.Is(err, ErrRestart) {
		// launchd (KeepAlive) starts this service again, from the new copy.
		return nil
	}
	return err
}

// copiedVersion is the version of the program this service runs from, the
// helper's copy of the app, as it is on disk now.
func copiedVersion(ctx context.Context) (string, error) {
	program, err := os.Executable()
	if err != nil {
		return "", err
	}
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(probe, program, "--version").Output()
	return strings.TrimSpace(string(out)), err
}
