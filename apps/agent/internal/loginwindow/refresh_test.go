//go:build !windows

package loginwindow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
)

// afterRestart is the console after a restart, at the login window, as the
// owner's Mac reported it: one console session of a system account (uid
// 88, "unknown") whose login is not done. The UUID is made up.
var afterRestart = []byte(`  | "IOConsoleUsers" = ({"kCGSSessionOnConsoleKey"=Yes,` +
	`"CGSSessionUniqueSessionUUID"="0D1C2B3A-4E5F-4A6B-8C7D-9E0F1A2B3C4D",` +
	`"kCGSessionLongUserNameKey"="Unknown User","kCGSessionLoginDoneKey"=No,` +
	`"kCGSSessionUserIDKey"=88,"kCGSSessionGroupIDKey"=88,"kCGSSessionUserNameKey"="unknown"})`)

// installedAgent records an Agent app of version in a fresh home as the
// account's background service does, and returns the home and the app.
func installedAgent(t *testing.T, version string) (string, string) {
	t.Helper()
	home := t.TempDir()
	app := filepath.Join(home, ".remotearc", "agent", "bin", "go-"+version, "Remote Arc.app")
	program := filepath.Join(app, "Contents", "MacOS", "remotelink")
	if err := os.MkdirAll(filepath.Dir(program), 0o755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		program: "program", filepath.Join(app, "Contents", "Info.plist"): "plist",
		filepath.Join(home, ".remotearc", "agent", "go-runtime.json"): `{"engine":"go","binary":"` + program + `","version":"` + version + `"}`,
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home, app
}

// helperCopy is the helper's copy of the app: the version on disk.
type helperCopy struct {
	mu      sync.Mutex
	version string
}

func (c *helperCopy) get(context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.version, nil
}

func (c *helperCopy) set(version string) {
	c.mu.Lock()
	c.version = version
	c.mu.Unlock()
}

func refresher(version, home string, client *Client, copied *helperCopy, logs *[]string) *Refresher {
	return &Refresher{
		Version:   version,
		Installed: func() (string, string, error) { return InstalledApp(home) },
		Update:    client.Update,
		Copied:    copied.get,
		Retry:     time.Hour,
		Log:       func(message string) { *logs = append(*logs, message) },
	}
}

// The owner's Mac after a restart: the helper and the before-login Agent
// run 0.9.2-dev, copied at install, while the account's Agent is 0.9.5. The
// before-login Agent has the helper update from the account's app over the
// account's own socket (no sudo, nobody at the computer), the helper stops
// so launchd starts the new copy, and the before-login Agent restarts from
// it. From then on nothing is updated again.
func TestBeforeLoginBringsAStaleHelperUpToTheAccountsAgent(t *testing.T) {
	ctx := context.Background()
	if !desktop.ConsoleShowsLoginWindow(afterRestart) || desktop.ConsoleHasSession(afterRestart, 501) {
		t.Fatal("the console after a restart is not the login window with nobody signed in")
	}
	home, app := installedAgent(t, "0.9.5")
	copied := &helperCopy{version: "0.9.2-dev"}
	mac := &fakeMac{atLogin: []bool{desktop.ConsoleShowsLoginWindow(afterRestart)}}
	mac.onUpdate = func(from string) {
		if from == app {
			copied.set("0.9.5")
		}
	}
	client := start(t, os.Getuid(), mac)
	var logs []string

	stale := refresher("0.9.2-dev", home, client, copied, &logs)
	if !stale.Check(ctx) {
		t.Fatalf("the stale before-login Agent did not restart: %v", logs)
	}
	mac.mu.Lock()
	updates := append([]string(nil), mac.updates...)
	mac.mu.Unlock()
	if len(updates) != 1 || updates[0] != app {
		t.Fatalf("the helper updated from %v, not the account's app %s", updates, app)
	}
	waitFor(t, func() bool { mac.mu.Lock(); defer mac.mu.Unlock(); return mac.exits == 1 })
	if len(logs) != 1 || !strings.Contains(logs[0], "from v0.9.2-dev to v0.9.5") {
		t.Fatalf("log %v", logs)
	}

	// launchd starts both from the new copy: it is current, and still shows
	// the login window to the owner.
	current := refresher("0.9.5", home, client, copied, &logs)
	if current.Check(ctx) {
		t.Fatal("the current before-login Agent restarted again")
	}
	if png, err := client.Frame(ctx); err != nil || len(png) == 0 {
		t.Fatalf("frame at the login window after the update: %v", err)
	}
	mac.mu.Lock()
	defer mac.mu.Unlock()
	if len(mac.updates) != 1 {
		t.Fatalf("updated again: %v", mac.updates)
	}
}

// Until the helper answers, nothing happens and it is asked again; an app
// the helper refuses is not asked for again until Retry has passed, and the
// before-login Agent keeps running; a copy that did not change is not run.
func TestBeforeLoginRefreshWaitsAndBacksOff(t *testing.T) {
	ctx := context.Background()
	home, app := installedAgent(t, "0.9.5")
	var asked []string
	var answer error = ErrNotInstalled
	copied := &helperCopy{version: "0.9.2"}
	now := time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)
	var logs []string
	r := &Refresher{
		Version:   "0.9.2",
		Installed: func() (string, string, error) { return InstalledApp(home) },
		Update:    func(_ context.Context, from string) error { asked = append(asked, from); return answer },
		Copied:    copied.get,
		Retry:     30 * time.Minute,
		Log:       func(message string) { logs = append(logs, message) },
		Now:       func() time.Time { return now },
	}
	if r.Check(ctx) || r.Check(ctx) || len(asked) != 2 || len(logs) != 0 {
		t.Fatalf("while the helper is not running: asked %v, logs %v", asked, logs)
	}
	answer = &Error{Code: ErrUpdateFailed, Message: "the app is not signed by Remote Arc"}
	if r.Check(ctx) || r.Check(ctx) || len(asked) != 3 || len(logs) != 1 {
		t.Fatalf("after a refusal: asked %v, logs %v", asked, logs)
	}
	now = now.Add(31 * time.Minute)
	answer = nil
	if r.Check(ctx) || len(asked) != 4 || len(logs) != 2 {
		t.Fatalf("a copy that stayed at v0.9.2 was run: asked %v, logs %v", asked, logs)
	}
	now = now.Add(31 * time.Minute)
	copied.set("0.9.5")
	if !r.Check(ctx) || len(asked) != 5 || asked[4] != app {
		t.Fatalf("after Retry: asked %v, logs %v", asked, logs)
	}
}

// Only a newer Agent installed as an app is copied: not the same version,
// an older one, a bare binary or a record that cannot be read.
func TestBeforeLoginRefreshCopiesOnlyANewerApp(t *testing.T) {
	ctx := context.Background()
	update := func(context.Context, string) error { return errors.New("asked") }
	for name, installed := range map[string]func() (string, string, error){
		"same":   func() (string, string, error) { return "/x/Remote Arc.app", "0.9.5", nil },
		"older":  func() (string, string, error) { return "/x/Remote Arc.app", "0.9.4", nil },
		"no app": func() (string, string, error) { return "", "0.9.6", nil },
		"error":  func() (string, string, error) { return "", "", errors.New("unreadable") },
	} {
		r := &Refresher{Version: "0.9.5", Installed: installed, Update: update}
		if r.Check(ctx) {
			t.Fatalf("%s: restarted", name)
		}
	}

	home, app := installedAgent(t, "0.9.5")
	if got, version, err := InstalledApp(home); err != nil || got != app || version != "0.9.5" {
		t.Fatalf("installed app %q %q %v", got, version, err)
	}
	record := filepath.Join(home, ".remotearc", "agent", "go-runtime.json")
	for _, body := range []string{
		`{"engine":"go","binary":"` + filepath.Join(home, "remotelink") + `","version":"0.9.6"}`,
		`{"engine":"go","binary":"relative/Remote Arc.app/Contents/MacOS/remotelink","version":"0.9.6"}`,
		`{"engine":"go","binary":"` + filepath.Join(app, "Contents", "MacOS", "remotelink") + `"}`,
		`not json`,
	} {
		if err := os.WriteFile(record, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if got, _, err := InstalledApp(home); err == nil {
			t.Fatalf("%s gave app %q", body, got)
		}
	}
	if _, _, err := InstalledApp(t.TempDir()); err == nil {
		t.Fatal("a home with no Agent gave an app")
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("timed out")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
