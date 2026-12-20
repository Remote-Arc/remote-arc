//go:build !windows

package loginwindow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/macapp"
)

// The before-login Agent runs from the helper's copy of the app, and the
// helper serves the login window from it. Neither changes when the owner's
// Agent updates, and the helper runs only while the login window shows, when
// the owner's usual Agent is not running. The before-login Agent is the one
// process alive beside it then, so it keeps the copy current: when the
// account's installed Agent is newer than itself, it has the helper update
// from that app, as `remotelink login-window update` does, without sudo,
// and then restarts from the new copy. The helper still copies only an app
// signed by Remote Arc and no older than its own.

// DefaultRefreshRetry is how long a refused update waits before it is tried
// again for the same version.
const DefaultRefreshRetry = 30 * time.Minute

// Refresher keeps the helper's copy at the account's Agent version.
type Refresher struct {
	// Version is the running before-login Agent's version.
	Version string
	// Installed returns the account's installed Agent app and its version
	// (InstalledApp).
	Installed func() (app, version string, err error)
	// Update has the helper copy app (Client.Update).
	Update func(ctx context.Context, app string) error
	// Copied is the version of the helper's copy on disk now.
	Copied func(ctx context.Context) (string, error)
	// Retry is the wait after a refused update. Log reports what happened.
	Retry time.Duration
	Log   func(message string)
	Now   func() time.Time

	refused   string
	refusedAt time.Time
}

// Check brings the helper's copy up to the account's Agent and reports
// whether this process should now restart to run the new copy.
func (r *Refresher) Check(ctx context.Context) bool {
	app, version, err := r.Installed()
	if err != nil || app == "" || !olderVersion(r.Version, version) {
		return false
	}
	if version == r.refused && r.now().Sub(r.refusedAt) < r.Retry {
		return false
	}
	if err := r.Update(ctx, app); err != nil {
		if errors.Is(err, ErrNotInstalled) {
			// The login window is not showing yet, or the helper is starting.
			return false
		}
		r.refuse(version, fmt.Sprintf("Could not update the login window helper to v%s: %v", version, err))
		return false
	}
	copied, err := r.Copied(ctx)
	if err != nil || !olderVersion(r.Version, copied) {
		r.refuse(version, fmt.Sprintf("The login window helper's copy did not move past v%s after its update to v%s", r.Version, version))
		return false
	}
	r.log(fmt.Sprintf("Updated the login window helper from v%s to v%s; restarting from it.", r.Version, copied))
	return true
}

func (r *Refresher) refuse(version, message string) {
	r.refused, r.refusedAt = version, r.now()
	r.log(message)
}

func (r *Refresher) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

func (r *Refresher) log(message string) {
	if r.Log != nil {
		r.Log(message)
	}
}

// InstalledApp reads the Agent the account installed, as its background
// service records it in ~/.remotearc/agent/go-runtime.json, and returns its
// app and version. An Agent installed as a bare binary has no app, and the
// helper runs only from one.
func InstalledApp(home string) (string, string, error) {
	data, err := os.ReadFile(filepath.Join(home, ".remotearc", "agent", "go-runtime.json"))
	if err != nil {
		return "", "", err
	}
	var installed struct {
		Binary  string `json:"binary"`
		Version string `json:"version"`
	}
	if err := json.Unmarshal(data, &installed); err != nil {
		return "", "", err
	}
	if !filepath.IsAbs(installed.Binary) || installed.Version == "" {
		return "", "", errors.New("the installed Agent is not recorded")
	}
	app := macapp.EnclosingApp(installed.Binary)
	if app == "" {
		return "", "", errors.New("the installed Agent is not an app")
	}
	return app, installed.Version, nil
}
