package browserrunner

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// signInServed counts the sign-in pages the test site has served.
var signInServed atomic.Int32

// A sign-in that opens its own window, as many do: the person allows it there,
// the window tells the page and closes.
func windowSite(t *testing.T, outside, cross string) *httptest.Server {
	open := func(to string) string {
		return `<button onclick="window.open('` + to + `','auth','width=420,height=560')">Sign in with Example</button>`
	}
	pages := map[string]string{
		"/":             `<h1>Shop</h1>` + open("/signin") + `<p id=o>Signed out</p><script>addEventListener('message',e=>{if(e.origin===location.origin)document.getElementById('o').textContent='Signed in as '+e.data})</script>`,
		"/signin":       `<h1>Example sign-in</h1><button onclick="opener.postMessage('sam','*');window.close()">Allow</button><button onclick="location.href='` + outside + `/away'">Leave</button>`,
		"/pressed":      `<h1>Shop</h1>` + open("/closing"),
		"/closing":      `<h1>Example sign-in</h1><button onmousedown="window.close()" onclick="window.close()" onkeydown="window.close()">Allow</button>`,
		"/quick":        `<h1>Shop</h1><button onclick="window.open('/signin','auth','width=420,height=560').close();document.getElementById('o').textContent='Closed again'">Sign in with Example</button><p id=o></p>`,
		"/framed":       `<h1>Shop</h1>` + open("/framedsignin"),
		"/framedsignin": `<h1>Example sign-in</h1><iframe src="` + cross + `/card"></iframe>`,
		"/away":         `<h1>Shop</h1>` + open(outside+"/signin"),
		"/paying":       `<h1>Shop</h1>` + open("/pay"),
		"/pay":          `<h1>Pay</h1><form method=post action=/paid><button>Pay now</button></form>`,
		"/plain":        `<h1>Shop</h1><button onclick="window.open('/signin')">Sign in with Example</button>`,
		"/elsewhere":    `<h1>Somewhere else</h1>`,
		// A sign-in window with its own form, which closes itself once signed in.
		"/popup-home": `<h1>Shop</h1>` + open("/plogin") + `<p id=o>Signed out</p><script>addEventListener('message',e=>{if(e.origin===location.origin)document.getElementById('o').textContent='Signed in as '+e.data})</script>`,
		"/plogin":     `<h1>Example sign-in</h1><form method=post action=/psession><label>Email <input name=email type=email></label><label>Password <input name=password type=password></label><button type=submit>Sign in</button></form>`,
		"/psession":   `<p>Signing in</p><script>setTimeout(()=>{opener.postMessage('sam','*');window.close()},200)</script>`,
		"/detached":   `<h1>Shop</h1><button onclick="window.open('/signin','auth','width=420, NoOpener ,height=560')">Sign in with Example</button>`,
		"/unreferred": `<h1>Shop</h1><button onclick="window.open('/signin','auth','noreferrer=yes,width=420')">Sign in with Example</button>`,
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/signin" {
			signInServed.Add(1)
		}
		page, ok := pages[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprintf(w, `<title>%s</title><body data-outside="%s">%s`, strings.Trim(r.URL.Path, "/"), outside+"/away", page)
	}))
	t.Cleanup(srv.Close)
	return srv
}

// windowHarness starts a task on the test site, which also names the site of
// the frame a window embeds.
func windowHarness(t *testing.T) (*harness, string) {
	t.Helper()
	if _, e := FindBrowser(); e != nil {
		t.Skip("no Chromium-family browser on this machine: " + e.Error())
	}
	home := t.TempDir()
	t.Cleanup(func() { letGo(home) })
	t.Setenv("REMOTEARC_HOME", home)
	outside := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("a site the task did not name was reached: %s", r.URL.Path)
	}))
	t.Cleanup(outside.Close)
	cross := crossSite(t)
	site := windowSite(t, outside.URL, cross)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	t.Cleanup(cancel)
	m := New()
	m.userPresent = func() bool { return true }
	t.Cleanup(m.Close)
	h := &harness{t: t, m: m, ctx: ctx, policy: protocol.Policy{}}
	h.call("browser_runner_start", map[string]any{"task_id": "win", "allowed_origins": []any{site.URL, cross}})
	return h, site.URL
}

func (h *harness) openPage(url string) {
	h.t.Helper()
	h.call("browser_runner_act", map[string]any{"session_id": "win", "action": "navigate", "url": url})
}

// clickNamed clicks the control with this name in a new snapshot.
func (h *harness) clickNamed(name string, extra map[string]any) (map[string]any, error) {
	h.t.Helper()
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "win"})
	for _, raw := range snap["elements"].([]any) {
		if el := raw.(map[string]any); el["name"] == name {
			args := merge(map[string]any{"session_id": "win", "snapshot_id": snap["snapshot_id"], "ref": el["ref"], "action": "click"}, extra)
			out, e := h.m.Call(h.ctx, "browser_runner_act", args, h.policy)
			res, _ := out.(map[string]any)
			return res, e
		}
	}
	h.t.Fatalf("no %q in %v", name, snap["elements"])
	return nil, nil
}

// snapshotSoon takes snapshots until want holds or a few seconds have passed.
func (h *harness) snapshotSoon(want func(map[string]any) bool) map[string]any {
	h.t.Helper()
	var snap map[string]any
	for until := time.Now().Add(5 * time.Second); ; {
		snap = h.call("browser_runner_snapshot", map[string]any{"session_id": "win"})
		if want(snap) || time.Now().After(until) {
			return snap
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func titled(title string) func(map[string]any) bool {
	return func(snap map[string]any) bool { return snap["title"] == title }
}

// A sign-in window the page opens becomes the page the task works in, and
// the task goes back to the page that opened it when it closes.
func TestSignInWindowIsFollowedAndLeft(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/")
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	in := h.snapshotSoon(titled("signin"))
	if in["title"] != "signin" || !strings.Contains(fmt.Sprint(in["window"]), "window the page opened") {
		t.Fatalf("the task did not move to the sign-in window: title=%v window=%v", in["title"], in["window"])
	}
	if _, e := h.clickNamed("Allow", nil); e != nil {
		t.Fatal(e)
	}
	back := h.snapshotSoon(titled(""))
	if back["title"] != "" || !strings.Contains(fmt.Sprint(back["text"]), "Signed in as sam") || !strings.Contains(fmt.Sprint(back["window"]), "back on") {
		t.Fatalf("the task did not go back to its page after the window closed: title=%v window=%v text=%v", back["title"], back["window"], back["text"])
	}
}

// A window that closes while it is being clicked, or on a key, has had it: the
// step ends at once and well, and the task is back on its page. A minimized
// window has the click alone, without the mouse going down first.
func TestSignInWindowThatClosesDuringTheStep(t *testing.T) {
	h, site := windowHarness(t)
	for _, how := range []string{"click", "press"} {
		h.openPage(site + "/pressed")
		if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
			t.Fatal(e)
		}
		if in := h.snapshotSoon(titled("closing")); in["title"] != "closing" {
			t.Fatalf("the task did not move to the window: %v", in["title"])
		}
		extra := map[string]any{}
		if how == "press" {
			extra = map[string]any{"action": "press", "key": "Tab"}
		}
		start := time.Now()
		if _, e := h.clickNamed("Allow", extra); e != nil {
			t.Fatalf("%s: %v", how, e)
		}
		if took := time.Since(start); took > 10*time.Second {
			t.Errorf("%s: the step took %s", how, took)
		}
		if back := h.snapshotSoon(titled("pressed")); back["title"] != "pressed" {
			t.Fatalf("%s: the task did not go back to its page: %v", how, back["title"])
		}
	}
}

// A page may close its window before it was set up. The task's browser stays.
func TestWindowClosedByItsPageAtOnce(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/quick")
	proc := h.m.sessions["win"].proc
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	time.Sleep(time.Second)
	if snap := h.snapshotSoon(titled("quick")); !strings.Contains(fmt.Sprint(snap["text"]), "Closed again") {
		t.Fatalf("the task left its page: %v %v", snap["title"], snap["text"])
	}
	if h.m.sessions["win"].proc != proc {
		t.Fatal("the task's browser was ended")
	}
}

// A window may only go to sites the task named: its first page is checked
// like any other, and the window does not let the task anywhere new.
func TestSignInWindowKeepsToTheTasksSites(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/away")
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	time.Sleep(time.Second)
	h.call("browser_runner_snapshot", map[string]any{"session_id": "win"})
	blocked := fmt.Sprint(h.m.sessions["win"].cp.Blocked)
	if !strings.Contains(blocked, "outside allowed_origins") {
		t.Fatalf("the window's page outside the task's sites was not stopped: %v", blocked)
	}
}

// A payment inside a window still needs effect=submit, as on the page.
func TestSignInWindowKeepsSubmitRules(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/paying")
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	if in := h.snapshotSoon(titled("pay")); in["title"] != "pay" {
		t.Fatalf("the task did not move to the window: %v", in["title"])
	}
	if _, e := h.clickNamed("Pay now", nil); e == nil || !strings.Contains(e.Error(), "SUBMIT_EFFECT_REQUIRED") {
		t.Fatalf("a payment in the window was clicked without effect=submit: %v", e)
	}
}

// Only windows the task's page opened are followed: a tab opened in the same
// browser by anything else is left alone, and so is a plain window.open
// (no window features), which opens in the task's own page as before.
func TestOnlyTheTasksOwnWindowsAreFollowed(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/")
	s := h.m.sessions["win"]
	conn, e := dialCDP(h.ctx, s.proc.browserWS, nil)
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	if e := conn.Call(h.ctx, "Target.createTarget", map[string]any{"url": site + "/elsewhere"}, nil); e != nil {
		t.Fatal(e)
	}
	time.Sleep(time.Second)
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "win"})
	if snap["title"] != "" || snap["window"] != nil {
		t.Fatalf("the task moved to a tab it did not open: title=%v window=%v", snap["title"], snap["window"])
	}
	h.openPage(site + "/plain")
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	plain := h.snapshotSoon(titled("signin"))
	if plain["title"] != "signin" || plain["window"] != nil {
		t.Fatalf("window.open without features: title=%v window=%v", plain["title"], plain["window"])
	}
}

// A window that cannot get the task's scope and scripts is closed before it
// loads anything, and the task stays on its page.
func TestWindowThatCannotBeSetUpIsClosed(t *testing.T) {
	windowSetupFails = func() error { return errors.New("set-up failed") }
	t.Cleanup(func() { windowSetupFails, windowTurnsAway = nil, nil })
	h, site := windowHarness(t)
	h.openPage(site + "/")
	served := signInServed.Load()
	// The browser lets go of a request it still holds when its window closes:
	// however long the refusal takes, the window is there until it is done.
	port, held := h.m.sessions["win"].proc.port, make(chan int, 8)
	windowTurnsAway = func() {
		time.Sleep(300 * time.Millisecond)
		held <- openPages(h.ctx, port)
	}
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	select {
	case n := <-held:
		if n != 2 {
			t.Errorf("%d pages open while the window's request was being refused, not the task's page and the window", n)
		}
	case <-time.After(5 * time.Second):
		t.Error("the window that was not set up never asked for its page")
	}
	time.Sleep(time.Second)
	if n := signInServed.Load() - served; n != 0 {
		t.Errorf("the window that was not set up loaded its page %d times", n)
	}
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "win"})
	if snap["title"] != "" || snap["window"] != nil {
		t.Fatalf("the task moved to a window that was not set up: title=%v window=%v", snap["title"], snap["window"])
	}
	var pages []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	if e := devtoolsJSON(h.ctx, h.m.sessions["win"].proc.port, "/json/list", &pages); e != nil {
		t.Fatal(e)
	}
	for _, pg := range pages {
		if pg.Type == "page" && strings.Contains(pg.URL, "/signin") {
			t.Fatalf("the window that was not set up is still open: %v", pages)
		}
	}
}

// openPages counts the browser's pages.
func openPages(ctx context.Context, port int) (n int) {
	var pages []struct {
		Type string `json:"type"`
	}
	if devtoolsJSON(ctx, port, "/json/list", &pages) != nil {
		return -1
	}
	for _, pg := range pages {
		if pg.Type == "page" {
			n++
		}
	}
	return n
}

// Closing the task closes its windows with its browser.
func TestClosingTheTaskClosesItsWindows(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/")
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	h.snapshotSoon(titled("signin"))
	port := h.m.sessions["win"].proc.port
	h.call("browser_runner_close", map[string]any{"session_id": "win"})
	var pages []struct {
		Type string `json:"type"`
	}
	ctx, cancel := context.WithTimeout(h.ctx, 2*time.Second)
	defer cancel()
	if devtoolsJSON(ctx, port, "/json/list", &pages) == nil && len(pages) > 0 {
		t.Fatalf("pages are still open after the task closed: %v", pages)
	}
}

// In the user's own Chrome the page's windows open in the task's tab, as
// before: they never reach the user's other tabs.
func TestYourChromeOpensNoWindows(t *testing.T) {
	s := &session{cp: &Checkpoint{Browser: browserYourChrome}}
	if !strings.Contains(s.installScript(), `"windows": false`) {
		t.Fatalf("install script in the user's Chrome: %s", s.installScript()[len(s.installScript())-40:])
	}
}
