package desktop

import (
	"context"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// desktop_act action=open and action=quit (docs/live-computer.md, "Opening
// and quitting apps"). Open starts an installed app by its name or opens a
// web address in the default browser, so the AI does not have to find a
// launcher and type into it. It never runs a path, a program or a file: the
// name must be one of the apps the system lists as installed, and an address
// must be http or https. Quit asks an app to close its windows, as Quit in its
// menu would, so it can still ask to save; it never ends a process, and never
// touches the system's own apps, Remote Arc itself or a protected app. Open
// never starts Remote Arc itself or a protected app.

// App is one installed app: the name people see, other names it goes by
// (translations of it), and what the platform starts it with (a bundle path
// on macOS, an AppUserModelID on Windows, a .desktop file on Linux).
type App struct {
	Name    string
	Aliases []string
	ID      string
}

// appLauncher is a platform that can start installed apps and open web
// addresses; appQuitter one that can ask an app's windows to close.
type appLauncher interface {
	InstalledApps() ([]App, error)
	Launch(app App) error
	OpenURL(address string) error
}

type appQuitter interface {
	Quit(windows []Window) error
}

// AppsAvailable reports whether desktop_act can open and quit apps here
// (open, quit, wait_for and actions; desktop_actions_v2).
func (m *Manager) AppsAvailable() bool {
	if m == nil {
		return false
	}
	_, opens := m.p.(appLauncher)
	_, quits := m.p.(appQuitter)
	return opens && quits
}

// remoteArcApps are Remote Arc itself, which an AI never opens or quits.
var remoteArcApps = map[string]bool{
	"remotearc": true, "remote arc": true, "remotelink": true, "remote-arc": true,
}

// systemApps are never quit: the desktop itself and its shell.
var systemApps = map[string]bool{
	"finder": true, "dock": true, "systemuiserver": true, "windowserver": true,
	"controlcenter": true, "notificationcenter": true, "spotlight": true,
	"explorer": true, "dwm": true, "winlogon": true, "csrss": true, "sihost": true,
	"shellexperiencehost": true, "startmenuexperiencehost": true, "searchhost": true,
	"gnome-shell": true, "plasmashell": true, "kwin_x11": true, "xfwm4": true,
	"xfce4-panel": true, "xfdesktop": true, "xorg": true, "nautilus-desktop": true,
	"desktop": true,
}

// appKey is a name compared loosely: lower case, single spaces, without
// ".app", ".exe" or zero-width spaces.
func appKey(name string) string {
	name = strings.ReplaceAll(name, "\u200b", "") // Edge writes "Microsoft\u200b Edge"
	name = strings.ToLower(strings.Join(strings.Fields(name), " "))
	return strings.TrimSuffix(strings.TrimSuffix(name, ".app"), ".exe")
}

func protectedApp(name string) bool {
	key := appKey(name)
	return protected(key) || protected(key+".exe") || protected(strings.ToLower(name))
}

// openRefusal is why open must not start app, by any of its names, or "".
func openRefusal(app App) string {
	for _, name := range append([]string{app.Name}, app.Aliases...) {
		switch {
		case protectedApp(name):
			return app.Name + " is protected: Remote Arc never opens or types into password managers. Ask the user to do this step."
		case remoteArcApps[appKey(name)]:
			return app.Name + " is Remote Arc itself, which an AI never opens. Ask the user to do this step."
		}
	}
	return ""
}

// webAddress is target as an http or https address, or "" when it is not one.
// "youtube.com" counts, as people say it.
func webAddress(target string) (string, error) {
	if strings.ContainsAny(target, " \t\n") {
		return "", nil
	}
	lower := strings.ToLower(target)
	if !strings.Contains(lower, "://") {
		host := strings.SplitN(lower, "/", 2)[0]
		if !strings.Contains(host, ".") || strings.HasSuffix(host, ".app") || strings.HasSuffix(host, ".exe") {
			return "", nil
		}
		target = "https://" + target
	}
	u, err := url.Parse(target)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", fail(ErrInvalidRequest, "open takes an installed app's name or an http or https address")
	}
	return u.String(), nil
}

// openWait is how long open waits for an app to come to the front.
var openWait = 4 * time.Second

// browserApps are browsers by their app or process name (appKey): one in
// front after a web address was handed over has it.
var browserApps = map[string]bool{
	"safari": true, "google chrome": true, "chrome": true, "google-chrome": true,
	"microsoft edge": true, "msedge": true, "firefox": true, "firefox-esr": true,
	"arc": true, "brave browser": true, "brave": true, "opera": true, "vivaldi": true,
	"chromium": true, "chromium-browser": true,
}

// openLocked starts an installed app or opens a web address, then waits up
// to openWait for it to come to the front. It returns the window that came
// to the front for it, if one did. last says nothing follows in this call:
// a voice command's "打开 YouTube" is done once the browser in front has the
// address, without waiting for the page to load and the screen to settle.
// Before keys in a batch, open waits for the new tab, as they go to it.
func (m *Manager) openLocked(ctx context.Context, args map[string]any, last bool) (map[string]any, *Window, error) {
	target := strings.TrimSpace(protocol.OptionalString(args, "target"))
	if target == "" || len([]rune(target)) > 300 {
		return nil, nil, fail(ErrInvalidRequest, "open needs target: an installed app's name, such as Safari, or a web address")
	}
	l, ok := m.p.(appLauncher)
	if !ok {
		return nil, nil, fail(ErrUnsupported, "this computer cannot open apps directly. Use the keyboard: the system's search, then the app's name.")
	}
	address, err := webAddress(target)
	if err != nil {
		return nil, nil, err
	}
	var app *App
	if address != "" && !strings.Contains(target, "://") {
		// "Paint.NET" and "draw.io" are also installed apps' own names.
		if apps, err := m.installedApps(ctx, l); err == nil {
			if app = exactApp(apps, target); app != nil {
				address = ""
			}
		}
	}
	result := map[string]any{"action": "open", "done": true}
	before := m.front()
	var w Window
	var met bool
	if address != "" {
		if err := m.aiPausedErr(); err != nil {
			return nil, nil, err
		}
		if err := l.OpenURL(address); err != nil {
			return nil, nil, fmt.Errorf("could not open %s: %v", address, err)
		}
		result["address"] = address
		// The browser is in front once the window in front is a new one, or
		// the same browser window showing a new tab.
		if last {
			w, met = m.waitBrowser(ctx, before, openWait)
		} else {
			w, met = m.waitChange(ctx, before, openWait)
		}
	} else {
		if app == nil {
			apps, err := m.installedApps(ctx, l)
			if err != nil {
				return nil, nil, err
			}
			var close []string
			if app, close = matchApp(apps, target); app == nil {
				msg := "no installed app is named " + target + "."
				if len(close) > 0 {
					msg += " Installed apps with close names: " + strings.Join(close, ", ") + "."
				}
				return nil, nil, fail(ErrInvalidRequest, msg+" Use the app's name as the system shows it, in English where it has one.")
			}
		}
		if why := openRefusal(*app); why != "" {
			return nil, nil, fail(ErrAppBlocked, why)
		}
		if err := m.aiPausedErr(); err != nil {
			return nil, nil, err
		}
		if err := l.Launch(*app); err != nil {
			return nil, nil, fmt.Errorf("could not open %s: %v", app.Name, err)
		}
		front := append([]string{app.Name}, app.Aliases...)
		result["app"] = app.Name
		w, met = m.waitFront(ctx, front, "", openWait)
		if !met && ctx.Err() == nil && !m.AIPaused() {
			// It opened behind another window, as Windows does for a program
			// that is not in front itself: bring it forward.
			if windows, err := m.p.Windows(); err == nil {
				if mine := appWindows(windows, front); len(mine) > 0 && m.aiTurn() == nil && m.p.Focus(mine[0]) == nil {
					w, met = m.waitFront(ctx, front, "", time.Second)
				}
			}
		}
	}
	result["in_front"] = met
	if w.Handle != 0 && !protectedApp(w.App) {
		result["foreground"] = map[string]any{"app": w.App, "title": clip(w.Title, 120)}
	}
	if !met {
		return result, nil, nil
	}
	return result, &w, nil
}

// waitChange waits up to d for a window other than before, or before with
// a new title, to be in front, then for the screen to settle.
func (m *Manager) waitChange(ctx context.Context, before Window, d time.Duration) (Window, bool) {
	end := time.Now().Add(d)
	for {
		w := m.front()
		if w.Handle != 0 && (w.Handle != before.Handle || w.Title != before.Title) {
			return m.settled(ctx), true
		}
		if !time.Now().Before(end) || ctx.Err() != nil || m.AIPaused() {
			return w, false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// waitBrowser waits up to d for a browser, or any window new since before,
// to be in front once the address was handed over. A browser that was in
// front already has it in a new tab, whatever that tab's title.
func (m *Manager) waitBrowser(ctx context.Context, before Window, d time.Duration) (Window, bool) {
	end := time.Now().Add(d)
	for {
		w := m.front()
		if w.Handle != 0 && (w.Handle != before.Handle || w.Title != before.Title || browserApps[appKey(w.App)]) {
			return w, true
		}
		if !time.Now().Before(end) || ctx.Err() != nil || m.AIPaused() {
			return w, false
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// quitLocked asks every window of the named app to close, or with ref=w#
// every window of that window's process (only that window for Windows' own
// apps, which share one process), and waits up to three seconds for them to
// go. Windows of the system, Remote Arc or a protected app are never asked.
func (m *Manager) quitLocked(ctx context.Context, snap *snapshot, args map[string]any) (map[string]any, error) {
	q, ok := m.p.(appQuitter)
	if !ok {
		return nil, fail(ErrUnsupported, "this computer cannot quit apps directly. Bring the app to the front and use its Quit shortcut.")
	}
	windows, err := m.p.Windows()
	if err != nil {
		return nil, fmt.Errorf("could not list windows: %v", err)
	}
	target := strings.TrimSpace(protocol.OptionalString(args, "target"))
	var pick func([]Window) []Window
	if ref := protocol.OptionalString(args, "ref"); ref != "" && snap != nil {
		w, err := snap.window(ref)
		if err != nil {
			return nil, err
		}
		target, pick = w.App, func(windows []Window) []Window { return sameProcess(windows, w) }
	} else if target != "" {
		names := []string{target}
		if len(appWindows(windows, names)) == 0 {
			if l, ok := m.p.(appLauncher); ok {
				// The app may go by another name on screen: 照片 for Photos.
				if apps, err := m.installedApps(ctx, l); err == nil {
					if app, _ := matchApp(apps, target); app != nil {
						names = append([]string{app.Name}, app.Aliases...)
					}
				}
			}
		}
		pick = func(windows []Window) []Window { return appWindows(windows, names) }
	}
	if pick == nil {
		return nil, fail(ErrInvalidRequest, "quit needs target, the app's name, or ref=w# from a snapshot")
	}
	mine, refused := []Window{}, ""
	for _, w := range pick(windows) {
		switch key := appKey(w.App); {
		case systemApps[key] || remoteArcApps[key]:
			refused = w.App + " is part of the system or Remote Arc and is never quit."
		case protectedApp(w.App):
			refused = w.App + " is protected. Ask the user to do this step."
		default:
			mine = append(mine, w)
		}
	}
	if len(mine) == 0 {
		if refused != "" {
			return nil, fail(ErrAppBlocked, refused)
		}
		return map[string]any{"action": "quit", "done": true, "app": target, "was_open": false}, nil
	}
	app := mine[0].App
	if err := m.aiPausedErr(); err != nil {
		return nil, err
	}
	if err := q.Quit(mine); err != nil {
		return nil, fmt.Errorf("could not quit %s: %v", app, err)
	}
	closed := m.waitGone(ctx, pick, 3*time.Second)
	result := map[string]any{"action": "quit", "done": true, "app": app, "closed": closed}
	if !closed {
		result["next_action"] = "A window of the app is still open, perhaps asking to save. Take desktop_snapshot to see it."
	}
	return result, nil
}

// sameProcess are the windows of w's process, or only w for a process that
// several apps share (Windows' own apps) or one the platform did not name.
func sameProcess(windows []Window, w Window) []Window {
	mine := []Window{}
	for _, other := range windows {
		if other.Handle == w.Handle ||
			(w.PID != 0 && other.PID == w.PID && appKey(w.App) != "applicationframehost") {
			mine = append(mine, other)
		}
	}
	return mine
}

// appWindows are the windows of the app one of names means: its process
// name, then a process name the name holds ("chrome" in "Google Chrome"),
// then windows titled with the name or ending with it, as Windows titles do
// ("Calculator", "Document - Word", "Chat | Microsoft Teams"). Title matches
// stay with those windows:
// several apps can share one process, as Windows' own apps do.
func appWindows(windows []Window, names []string) []Window {
	tiers := [3][]Window{}
	for _, w := range windows {
		app, title, tier := appKey(w.App), appKey(w.Title), 3
		for _, name := range names {
			want := appKey(name)
			switch {
			case want == "":
			case app == want || strings.TrimPrefix(app, "microsoft.") == want:
				tier = 0
			case len(app) > 3 && strings.Contains(want, app) && tier > 1:
				tier = 1
			case (title == want || strings.HasSuffix(title, " - "+want) || strings.HasSuffix(title, " — "+want) || strings.HasSuffix(title, " | "+want)) && tier > 2:
				tier = 2
			}
		}
		if tier < 3 {
			tiers[tier] = append(tiers[tier], w)
		}
	}
	for _, list := range tiers {
		if len(list) > 0 {
			return list
		}
	}
	return nil
}

// window is snapshot window ref=w#.
func (s *snapshot) window(ref string) (Window, error) {
	var n int
	if _, err := fmt.Sscanf(ref, "w%d", &n); err != nil || n < 1 || n > len(s.windows) {
		return Window{}, fail(ErrInvalidRequest, "ref "+ref+" is not a window of snapshot "+s.id)
	}
	return s.windows[n-1], nil
}

// runQuick runs a system tool that returns at once, for at most ten seconds.
func runQuick(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%v %s", err, clip(string(out), 200))
	}
	return nil
}
