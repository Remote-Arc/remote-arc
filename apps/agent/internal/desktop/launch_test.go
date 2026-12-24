package desktop

import (
	"strings"
	"sync"
	"testing"
	"time"
)

// launchPlatform is the fake desktop with installed apps. Launch brings up
// a window of the app in front, unless slow is set; Quit closes windows.
type launchPlatform struct {
	*fakePlatform
	apps     []App
	listed   int
	launched []string
	opened   []string
	quit     []uintptr
	slow     bool
	newTab   string
	lmu      sync.Mutex
}

func (l *launchPlatform) InstalledApps() ([]App, error) {
	l.lmu.Lock()
	defer l.lmu.Unlock()
	l.listed++
	return l.apps, nil
}

func (l *launchPlatform) Launch(app App) error {
	l.launched = append(l.launched, app.Name)
	if !l.slow {
		l.bringUp(Window{Handle: 50, Title: "Library", App: strings.ToLower(append(app.Aliases, app.Name)[0]), PID: 50, Bounds: Rect{0, 0, 900, 600}})
	}
	return nil
}

func (l *launchPlatform) OpenURL(address string) error {
	l.opened = append(l.opened, address)
	if l.newTab != "" {
		l.windows[0].Title = l.newTab // the browser in front shows it in a new tab
		return nil
	}
	if !l.slow {
		l.bringUp(Window{Handle: 80, Title: "YouTube - Google Chrome", App: "chrome.exe", PID: 80, Bounds: Rect{0, 0, 900, 600}})
	}
	return nil
}

func (l *launchPlatform) Quit(windows []Window) error {
	gone := map[uintptr]bool{}
	for _, w := range windows {
		l.quit = append(l.quit, w.Handle)
		gone[w.Handle] = true
	}
	kept := []Window{}
	for _, w := range l.windows {
		if !gone[w.Handle] {
			kept = append(kept, w)
		}
	}
	l.windows = kept
	return nil
}

func (l *launchPlatform) bringUp(w Window) {
	w.Foreground = true
	for i := range l.windows {
		l.windows[i].Foreground = false
	}
	l.windows = append([]Window{w}, l.windows...)
	l.at = w
}

func (l *launchPlatform) Focus(w Window) error {
	for i := range l.windows {
		l.windows[i].Foreground = l.windows[i].Handle == w.Handle
	}
	return l.fakePlatform.Focus(w)
}

func launchFixture(t *testing.T) (*Manager, *launchPlatform) {
	t.Helper()
	m, f, _ := fixture(t)
	l := &launchPlatform{fakePlatform: f, apps: []App{
		{Name: "Photos", Aliases: []string{"照片"}, ID: "/System/Applications/Photos.app"},
		{Name: "Photo Booth", ID: "/System/Applications/Photo Booth.app"},
		{Name: "Notepad", ID: "notepad"},
		{Name: "Google Chrome", Aliases: []string{"chrome"}, ID: "Chrome"},
		{Name: "1Password", ID: "1password"},
		{Name: "Paint.NET", ID: "paintdotnet"},
		{Name: "Passwords and Keys", Aliases: []string{"seahorse"}, ID: "org.gnome.seahorse.Application.desktop"},
		{Name: "Remote Arc", ID: "remotearc"},
	}}
	m.p = l
	oldWait, oldSettle, oldMax := openWait, settle, settleMax
	openWait, settle, settleMax = 300*time.Millisecond, 20*time.Millisecond, 100*time.Millisecond
	t.Cleanup(func() { openWait, settle, settleMax = oldWait, oldSettle, oldMax })
	return m, l
}

func TestMatchAppPrefersTheClosestName(t *testing.T) {
	apps := []App{
		{Name: "Photo Booth"}, {Name: "Photos", Aliases: []string{"照片"}},
		{Name: "Microsoft Word"}, {Name: "Visual Studio Code"}, {Name: "Code Helper Tool"},
	}
	for target, want := range map[string]string{
		"photos":                     "Photos", // the same name
		"Photos.app":                 "Photos", // as a Mac names it
		"照片":                         "Photos", // its translation
		"photo":                      "Photos", // starts with it: the shortest
		"word":                       "Microsoft Word",
		"  Visual  studio":           "Visual Studio Code",
		"open Microsoft Word please": "Microsoft Word", // holds the name
	} {
		app, _ := matchApp(apps, target)
		if app == nil || app.Name != want {
			t.Fatalf("%q: want %s, got %+v", target, want, app)
		}
	}
	if app, _ := matchApp(apps, "o"); app != nil {
		t.Fatalf("one letter matches no app: %+v", app)
	}
	app, close := matchApp(apps, "Photoshop")
	if app != nil || len(close) == 0 || close[0] != "Photo Booth" && close[0] != "Photos" {
		t.Fatalf("no app is Photoshop; close names are offered: %+v %v", app, close)
	}
}

func TestWebAddressTakesOnlyHTTP(t *testing.T) {
	for target, want := range map[string]string{
		"youtube.com":               "https://youtube.com",
		"https://example.com/a?b=1": "https://example.com/a?b=1",
		"http://localhost:3000":     "http://localhost:3000",
		"Safari":                    "",
		"Notes.app":                 "",
		"notepad.exe":               "",
		"Google Chrome":             "",
	} {
		got, err := webAddress(target)
		if err != nil || got != want {
			t.Fatalf("%q: want %q, got %q %v", target, want, got, err)
		}
	}
	for _, target := range []string{"file:///etc/passwd", "javascript://x", "https://user:pw@example.com", "ftp://example.com"} {
		if _, err := webAddress(target); err == nil {
			t.Fatalf("%q is refused", target)
		}
	}
}

func TestAppWindowsNeverReachAnotherApp(t *testing.T) {
	windows := []Window{
		{Handle: 1, App: "chrome.exe", Title: "Notes - Google Docs - Google Chrome", PID: 1},
		{Handle: 2, App: "applicationframehost.exe", Title: "Calculator", PID: 2},
		{Handle: 3, App: "applicationframehost.exe", Title: "Settings", PID: 2},
		{Handle: 4, App: "winword.exe", Title: "Report - Word", PID: 4},
		{Handle: 5, App: "microsoft.photos.exe", Title: "Photos", PID: 5},
		{Handle: 6, App: "msedge.exe", Title: "News - Personal - Microsoft\u200b Edge", PID: 6},
	}
	for name, want := range map[string][]uintptr{
		"Google Chrome":  {1}, // the process the name holds
		"chrome":         {1},
		"Calculator":     {2}, // by its title, without Settings in the same process
		"word":           {4}, // "- Word" ends the title
		"Photos":         {5},
		"Microsoft Edge": {6},
		"Notes":          nil, // a tab's title is not an app
		"Settings app":   nil,
	} {
		got := []uintptr{}
		for _, w := range appWindows(windows, []string{name}) {
			got = append(got, w.Handle)
		}
		if len(got) != len(want) || (len(want) > 0 && got[0] != want[0]) {
			t.Fatalf("%q: want %v, got %v", name, want, got)
		}
	}
}

func TestOpenStartsAnInstalledAppWithoutASnapshot(t *testing.T) {
	m, l := launchFixture(t)
	if plain, _, _ := fixture(t); !m.AppsAvailable() || plain.AppsAvailable() || (*Manager)(nil).AppsAvailable() {
		t.Fatal("desktop_actions_v2 is offered only where apps can be opened and quit")
	}
	out, err := act(m, map[string]any{"action": "open", "target": "照片"})
	if err != nil || out["done"] != true || out["app"] != "Photos" || out["in_front"] != true {
		t.Fatalf("open: %v %v", out, err)
	}
	if len(l.launched) != 1 || l.launched[0] != "Photos" {
		t.Fatalf("launched %v", l.launched)
	}
	front, _ := out["foreground"].(map[string]any)
	if front["app"] != "照片" {
		t.Fatalf("the window that came up is reported: %v", out)
	}
	// The list is read once and kept.
	act(m, map[string]any{"action": "open", "target": "notepad"})
	time.Sleep(20 * time.Millisecond)
	l.lmu.Lock()
	defer l.lmu.Unlock()
	if l.listed != 1 {
		t.Fatalf("the installed apps were listed %d times", l.listed)
	}
}

func TestOpenRefusesWhatItMustNotStart(t *testing.T) {
	m, l := launchFixture(t)
	_, err := act(m, map[string]any{"action": "open", "target": "1password"})
	wantCode(t, err, ErrAppBlocked)
	_, err = act(m, map[string]any{"action": "open", "target": "Photoshop"})
	wantCode(t, err, ErrInvalidRequest)
	if !strings.Contains(err.Error(), "Photo") {
		t.Fatalf("close names are offered: %v", err)
	}
	for _, target := range []string{"", "/bin/sh", "file:///etc/passwd"} {
		_, err = act(m, map[string]any{"action": "open", "target": target})
		wantCode(t, err, ErrInvalidRequest)
	}
	if len(l.launched) != 0 || len(l.opened) != 0 {
		t.Fatalf("nothing started: %v %v", l.launched, l.opened)
	}
	// A platform without a launcher says so.
	m2, _, _ := fixture(t)
	_, err = act(m2, map[string]any{"action": "open", "target": "Photos"})
	wantCode(t, err, ErrUnsupported)
}

func TestOpenAWebAddressAndAnAppThatOpensBehind(t *testing.T) {
	m, l := launchFixture(t)
	out, err := act(m, map[string]any{"action": "open", "target": "youtube.com"})
	if err != nil || out["address"] != "https://youtube.com" || len(l.opened) != 1 || out["in_front"] != true {
		t.Fatalf("open address: %v %v %v", out, err, l.opened)
	}
	// The browser in front with a new tab is the address opened too.
	l.newTab = "GitHub - Google Chrome"
	if out, err = act(m, map[string]any{"action": "open", "target": "github.com"}); err != nil || out["in_front"] != true {
		t.Fatalf("a new tab in the browser in front: %v %v", out, err)
	}
	// A browser that never came up is not in front, so a batch types nothing.
	m, l = launchFixture(t)
	snap(t, m, map[string]any{})
	l.slow = true
	out, err = act(m, map[string]any{"snapshot_id": "d1", "actions": []any{
		map[string]any{"action": "open", "target": "github.com/new"},
		map[string]any{"action": "type", "text": "my-repo"},
	}})
	if err != nil || out["done"] != false || out["completed"] != 1 || len(l.sent) != 0 {
		t.Fatalf("the address had not opened: %v %v %q", out, err, typed(l.sent))
	}
	// An app that opened behind another window is brought forward.
	m, l = launchFixture(t)
	l.slow = true
	l.windows = append(l.windows, Window{Handle: 60, Title: "New Tab - Google Chrome", App: "chrome.exe", PID: 60, Bounds: Rect{0, 0, 500, 400}})
	out, err = act(m, map[string]any{"action": "open", "target": "Google Chrome"})
	if err != nil || out["in_front"] != true || l.focused != 60 {
		t.Fatalf("brought forward: %v %v focused %d", out, err, l.focused)
	}
}

func TestQuitClosesOnlyThatAppAndNeverTheSystem(t *testing.T) {
	m, l := launchFixture(t)
	out, err := act(m, map[string]any{"action": "quit", "target": "Notepad"})
	if err != nil || out["closed"] != true || len(l.quit) != 1 || l.quit[0] != 1 {
		t.Fatalf("quit: %v %v %v", out, err, l.quit)
	}
	out, err = act(m, map[string]any{"action": "quit", "target": "Notepad"})
	if err != nil || out["was_open"] != false {
		t.Fatalf("quitting an app that is not open: %v %v", out, err)
	}
	_, err = act(m, map[string]any{"action": "quit", "target": "1Password"})
	wantCode(t, err, ErrAppBlocked)
	l.windows = append(l.windows, Window{Handle: 70, Title: "Downloads", App: "finder", PID: 70}, Window{Handle: 71, Title: "Remote Arc", App: "remotearc", PID: 71})
	for _, target := range []string{"finder", "Remote Arc"} {
		_, err = act(m, map[string]any{"action": "quit", "target": target})
		wantCode(t, err, ErrAppBlocked)
	}
	if len(l.quit) != 1 {
		t.Fatalf("only Notepad was asked to quit: %v", l.quit)
	}
	// An app on screen under its translated name is found by its own name.
	l.windows = append(l.windows, Window{Handle: 72, Title: "Library", App: "照片", PID: 72})
	out, err = act(m, map[string]any{"action": "quit", "target": "Photos"})
	if err != nil || out["closed"] != true || l.quit[len(l.quit)-1] != 72 {
		t.Fatalf("quit by its translated name: %v %v %v", out, err, l.quit)
	}
}

func TestWaitFor(t *testing.T) {
	m, l := launchFixture(t)
	out, err := act(m, map[string]any{"action": "wait_for", "app": "notepad", "ms": 200.0})
	if err != nil || out["done"] != true {
		t.Fatalf("already in front: %v %v", out, err)
	}
	out, err = act(m, map[string]any{"action": "wait_for", "title": "Save As", "ms": 200.0})
	if err != nil || out["done"] != false || out["foreground"] == nil {
		t.Fatalf("a wait that runs out is not an error: %v %v", out, err)
	}
	l.windows = l.windows[1:]
	out, err = act(m, map[string]any{"action": "wait_for", "app": "notepad", "gone": true, "ms": 200.0})
	if err != nil || out["done"] != true {
		t.Fatalf("gone: %v %v", out, err)
	}
	_, err = act(m, map[string]any{"action": "wait_for"})
	wantCode(t, err, ErrInvalidRequest)
}

func TestOpenWaitsForTheAppNotAWindowNamingIt(t *testing.T) {
	m, l := launchFixture(t)
	l.slow = true
	l.bringUp(Window{Handle: 81, Title: "Google Photos - Google Chrome", App: "chrome.exe", PID: 81, Bounds: Rect{0, 0, 900, 600}})
	out, err := act(m, map[string]any{"action": "open", "target": "Photos"})
	if err != nil || out["in_front"] != false {
		t.Fatalf("a browser tab about Photos is not Photos: %v %v", out, err)
	}
	for _, c := range []struct {
		w    Window
		name string
		want bool
	}{
		{Window{App: "bash", Title: "build.sh"}, "sh", false},
		{Window{App: "chrome.exe", Title: "Inbox - Gmail - Google Chrome"}, "Mail", false},
		{Window{App: "code", Title: "Release notes - Visual Studio Code"}, "Notes", false},
		{Window{App: "ms-teams.exe", Title: "Chat | Microsoft Teams"}, "Microsoft Teams", true},
		{Window{App: "winword.exe", Title: "Report - Word"}, "Word", true},
		{Window{App: "照片", Title: "Library"}, "照片", true},
	} {
		if got := windowMatches(c.w, []string{c.name}, ""); got != c.want {
			t.Fatalf("%q in %+v: want %v", c.name, c.w, c.want)
		}
	}
}

func TestOpenTakesAnAppNamedLikeAnAddressAndProtectsEveryName(t *testing.T) {
	m, l := launchFixture(t)
	out, err := act(m, map[string]any{"action": "open", "target": "Paint.NET"})
	if err != nil || out["app"] != "Paint.NET" || len(l.opened) != 0 {
		t.Fatalf("the installed app, not paint.net: %v %v %v", out, err, l.opened)
	}
	for _, target := range []string{"seahorse", "Passwords and Keys", "Remote Arc"} {
		_, err := act(m, map[string]any{"action": "open", "target": target})
		wantCode(t, err, ErrAppBlocked)
	}
	if len(l.launched) != 1 {
		t.Fatalf("only Paint.NET started: %v", l.launched)
	}
}

func TestQuitByRefClosesOnlyThatWindowsApp(t *testing.T) {
	m, l := launchFixture(t)
	l.windows = []Window{
		{Handle: 2, Title: "Calculator", App: "applicationframehost.exe", PID: 2, Bounds: Rect{0, 0, 400, 500}, Foreground: true},
		{Handle: 3, Title: "Settings", App: "applicationframehost.exe", PID: 2, Bounds: Rect{500, 0, 600, 500}},
		{Handle: 4, Title: "News - Google Chrome", App: "chrome.exe", PID: 4, Bounds: Rect{0, 600, 600, 400}},
		{Handle: 5, Title: "Mail - Google Chrome", App: "chrome.exe", PID: 4, Bounds: Rect{700, 600, 600, 400}},
	}
	l.at = l.windows[0]
	shot := snap(t, m, map[string]any{})
	ref := func(title string) string {
		for _, w := range shot["windows"].([]map[string]any) {
			if w["title"] == title {
				return w["ref"].(string)
			}
		}
		t.Fatalf("no %s in %v", title, shot["windows"])
		return ""
	}
	out, err := act(m, map[string]any{"action": "quit", "snapshot_id": "d1", "ref": ref("Calculator")})
	if err != nil || out["closed"] != true || len(l.quit) != 1 || l.quit[0] != 2 {
		t.Fatalf("only Calculator, not Settings in the same process: %v %v %v", out, err, l.quit)
	}
	out, err = act(m, map[string]any{"action": "quit", "snapshot_id": "d1", "ref": ref("News - Google Chrome")})
	if err != nil || len(l.quit) != 3 || l.quit[1] != 4 || l.quit[2] != 5 {
		t.Fatalf("both of Chrome's windows: %v %v %v", out, err, l.quit)
	}
}

func TestQuitNeverReachesTheSystemThroughAnotherWindow(t *testing.T) {
	m, l := launchFixture(t)
	l.windows = []Window{
		{Handle: 10, Title: "Notes", App: "textedit", PID: 10},
		{Handle: 11, Title: "Notes", App: "finder", PID: 11},
	}
	out, err := act(m, map[string]any{"action": "quit", "target": "Notes"})
	if err != nil || len(l.quit) != 1 || l.quit[0] != 10 {
		t.Fatalf("Finder's window titled Notes is never asked: %v %v %v", out, err, l.quit)
	}
	_, err = act(m, map[string]any{"action": "quit", "target": "Notes"})
	wantCode(t, err, ErrAppBlocked)
	if len(l.quit) != 1 {
		t.Fatalf("Finder was asked to quit: %v", l.quit)
	}
}

func TestWaitForATitleToGoMatchesItAsTheWaitToAppearDoes(t *testing.T) {
	m, l := launchFixture(t)
	l.bringUp(Window{Handle: 92, Title: "Save As", App: "notepad.exe", Bounds: Rect{100, 100, 400, 300}})
	out, err := act(m, map[string]any{"action": "wait_for", "title": "Save", "gone": true, "ms": 200.0})
	if err != nil || out["done"] != false {
		t.Fatalf("Save As is still open: %v %v", out, err)
	}
	l.windows = l.windows[1:]
	out, err = act(m, map[string]any{"action": "wait_for", "title": "Save", "gone": true, "ms": 200.0})
	if err != nil || out["done"] != true {
		t.Fatalf("gone: %v %v", out, err)
	}
}

// Two requests can want the list at the same time. One that looks while a read
// is under way and goes on just after it has ended uses that list: it does not
// read it a second time, which takes seconds on Windows.
func TestAListReadMeanwhileIsNotReadAgain(t *testing.T) {
	m, l := launchFixture(t)
	for _, round := range []string{"the first list", "a list grown old"} {
		_, seen := m.apps.look()
		if !m.apps.claim(seen) {
			t.Fatalf("%s: nobody may read it", round)
		}
		if m.apps.claim(seen) {
			t.Fatalf("%s: two reads at the same time", round)
		}
		if err := m.loadApps(l); err != nil {
			t.Fatal(err)
		}
		if m.apps.claim(seen) {
			t.Fatalf("%s: read again although it was read meanwhile", round)
		}
		if apps, err := m.installedApps(t.Context(), l); err != nil || len(apps) != len(l.apps) {
			t.Fatalf("%s: got %v %v", round, apps, err)
		}
		now := m.now()
		m.now = func() time.Time { return now.Add(3 * time.Minute) }
	}
	if l.listed != 2 {
		t.Fatalf("the installed apps were listed %d times", l.listed)
	}
}
