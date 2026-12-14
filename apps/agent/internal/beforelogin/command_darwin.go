//go:build darwin

package beforelogin

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/cli"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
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
	return Runner{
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
		Log: func(message string) {
			fmt.Fprintln(out, time.Now().Format(time.RFC3339)+" Remote Arc before login: "+message)
		},
	}.Run(ctx)
}
