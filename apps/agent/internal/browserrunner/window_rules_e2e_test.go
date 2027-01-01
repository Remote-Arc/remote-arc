package browserrunner

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The rules a sign-in window keeps (window_follow.go, window_switch.go): one
// test for each.

// inWindow opens the sign-in window from the page at path and moves the task
// into it.
func (h *harness) inWindow(site, path, title string) {
	h.t.Helper()
	h.openPage(site + path)
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		h.t.Fatal(e)
	}
	if in := h.snapshotSoon(titled(title)); in["title"] != title {
		h.t.Fatalf("the task did not move to the window: %v", in["title"])
	}
}

func (h *harness) blocked() string {
	s := h.m.sessions["win"]
	s.ev.Lock()
	defer s.ev.Unlock()
	return fmt.Sprint(s.blocked, s.cp.Blocked)
}

// Whether a request is a page's own document is known from the page itself,
// not from what the task last saw: with the task's record of its main frame
// wrong, the window still cannot go to a site the task did not name, and
// the page that opened it cannot either.
func TestWindowRequestsAreJudgedByTheirOwnPage(t *testing.T) {
	h, site := windowHarness(t)
	h.inWindow(site, "/", "signin")
	s := h.m.sessions["win"]
	s.ev.Lock()
	s.mainFrame = "not-this-page"
	s.ev.Unlock()
	if _, e := h.clickNamed("Leave", nil); e != nil && !strings.Contains(e.Error(), "outside") {
		t.Fatal(e)
	}
	time.Sleep(500 * time.Millisecond)
	if !strings.Contains(h.blocked(), "outside allowed_origins") {
		t.Fatalf("the window's page outside the task's sites was not stopped: %s", h.blocked())
	}
	// The page that opened the window, behind it.
	p := s.pages.Load()
	before := h.blocked()
	_ = p.root.Call(h.ctx, "Runtime.evaluate", map[string]any{"expression": `location.href = document.body.dataset.outside`}, nil)
	time.Sleep(time.Second)
	if h.blocked() == before {
		t.Fatalf("the page behind the window left the task's sites: %s", h.blocked())
	}
}

// A window's frames from another site get the page scripts before they run,
// as the task's page's do, even when the window loads while the task is still
// on its page; and the task reads them once it is in the window.
func TestWindowFramesFromOtherSitesAreSetUp(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/framed")
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	// The window and its frame load behind the task's page.
	time.Sleep(1500 * time.Millisecond)
	snap := h.snapshotSoon(func(snap map[string]any) bool {
		return strings.Contains(fmt.Sprint(snap["elements"]), "Card number")
	})
	if snap["title"] != "framedsignin" || !strings.Contains(fmt.Sprint(snap["elements"]), "Card number") {
		t.Fatalf("the window's frame from another site was not read: title=%v elements=%v", snap["title"], snap["elements"])
	}
	s := h.m.sessions["win"]
	s.ev.Lock()
	frame := ""
	for _, f := range s.frames {
		if f.session != "" && strings.Contains(f.url, "localhost") {
			frame = f.session
		}
	}
	s.ev.Unlock()
	if frame == "" {
		t.Fatalf("the frame did not run in its own process: %v", s.frames)
	}
	var r evalResult
	if e := s.conn.CallIn(h.ctx, frame, "Runtime.evaluate", map[string]any{"expression": "!!window.__remotearcGuard", "returnByValue": true}, &r); e != nil {
		t.Fatal(e)
	}
	if string(r.Result.Value) != "true" {
		t.Fatalf("the frame ran without the page scripts: %s", r.Result.Value)
	}
}

// A click that opens a window returns once the window is ready, without
// waiting for the page behind it to change.
func TestOpeningAWindowEndsTheWait(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/")
	began := time.Now()
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	if took := time.Since(began); took >= navWindowLong {
		t.Fatalf("the click that opened a window took %s", took)
	}
	if in := h.snapshotSoon(titled("signin")); in["title"] != "signin" {
		t.Fatalf("the task did not move to the window: %v", in["title"])
	}
}

// A task the Agent restarts while it is in a window begins again on the page
// that opened the window, in the same kind of browser, still following the
// windows its page opens.
func TestRestartReturnsToThePageThatOpenedTheWindow(t *testing.T) {
	h, site := windowHarness(t)
	h.inWindow(site, "/", "signin")
	s := h.m.sessions["win"]
	s.mu.Lock()
	if e := s.flush(); e != nil {
		t.Fatal(e)
	}
	kind := s.cp.Browser
	s.mu.Unlock()
	h.m.Close()

	h.m = New()
	h.m.userPresent = func() bool { return true }
	t.Cleanup(h.m.Close)
	start := h.call("browser_runner_start", map[string]any{"task_id": "win", "allowed_origins": []any{site}})
	if url := fmt.Sprint(start["url"]); strings.Contains(url, "/signin") || !strings.HasPrefix(url, site) {
		t.Fatalf("the restarted task did not begin on the page that opened the window: %v", start)
	}
	again := h.m.sessions["win"]
	if again.cp.Browser != kind || start["browser"] != browserRunner {
		t.Fatalf("the restarted task changed browser: %q then %q (%v)", kind, again.cp.Browser, start["browser"])
	}
	h.inWindow(site, "/", "signin")
}

// The live view moves to the window as soon as it opens, without waiting for
// the task's next step, and back when it closes.
func TestLiveViewFollowsTheWindow(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/")
	s := h.m.sessions["win"]
	h.m.ViewHeartbeat("win", true)
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	p := s.pages.Load()
	moved := func(want bool) bool {
		for until := time.Now().Add(5 * time.Second); time.Now().Before(until); time.Sleep(100 * time.Millisecond) {
			h.m.serviceViews()
			p.mu.Lock()
			in := p.current != nil
			p.mu.Unlock()
			s.ev.Lock()
			active := s.viewActive
			s.ev.Unlock()
			if in == want && active {
				return true
			}
		}
		return false
	}
	if !moved(true) {
		t.Fatal("the live view did not move to the window")
	}
	if got := s.currentHref(); !strings.HasSuffix(got, "/signin") {
		t.Fatalf("the view is on %q", got)
	}
	_ = p.watch.CallIn(h.ctx, p.current.session, "Runtime.evaluate", map[string]any{"expression": `window.close()`}, nil)
	if !moved(false) {
		t.Fatal("the live view did not go back to the page when the window closed")
	}
}

// A window opens in the task's own browser, as the task's kind of browser
// says, and closes with the task.
func TestWindowStaysInTheTasksBrowser(t *testing.T) {
	h, site := windowHarness(t)
	h.inWindow(site, "/", "signin")
	s := h.m.sessions["win"]
	var pages []struct {
		Type string `json:"type"`
		URL  string `json:"url"`
	}
	if e := devtoolsJSON(h.ctx, s.proc.port, "/json/list", &pages); e != nil {
		t.Fatal(e)
	}
	if !strings.Contains(fmt.Sprint(pages), "/signin") || s.cp.Browser == browserYourChrome {
		t.Fatalf("the window is not in the task's own browser (%q): %v", s.cp.Browser, pages)
	}
	port := s.proc.port
	h.call("browser_runner_close", map[string]any{"session_id": "win"})
	pages = nil
	if devtoolsJSON(h.ctx, port, "/json/list", &pages) == nil && len(pages) > 0 {
		t.Fatalf("the window is still open after the task closed: %v", pages)
	}
}

// crossSite serves the frame a window embeds, on another site.
func crossSite(t *testing.T) string {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, `<title>card</title><label>Card number <input name=card></label>`)
	}))
	t.Cleanup(srv.Close)
	return strings.Replace(srv.URL, "127.0.0.1", "localhost", 1)
}

// A request with no frame named, or from a frame the page's own navigation
// named as its document, is the page's own: it keeps to the task's sites.
// Only a frame the page is known to contain may load from elsewhere.
func TestPageRequestsLeanToTheTasksSites(t *testing.T) {
	h, site := windowHarness(t)
	h.openPage(site + "/")
	s := h.m.sessions["win"]
	p := s.pages.Load()
	// The page's own navigation names a frame id that is not its target id.
	p.noteMainFrame(p.rootID, []byte(`{"frame":{"id":"own-document","url":"`+site+`/"}}`))
	paused := func(frame string) bool {
		before := h.blocked()
		p.scoped(p.root, "", p.rootID, []byte(`{"requestId":"r-`+frame+`","frameId":"`+frame+`","request":{"url":"https://elsewhere.example/x"}}`))
		return h.blocked() != before
	}
	if !paused("") {
		t.Fatal("a request naming no frame went outside the task's sites")
	}
	if !paused("own-document") {
		t.Fatal("the page's own document, under a frame id other than its target's, went outside the task's sites")
	}
	if paused("a-frame-inside") {
		t.Fatal("a frame inside the page was held to the task's sites")
	}
}

// A window opened without an opener (noopener, noreferrer, written any way)
// could not be followed, so it opens in the task's page as before.
func TestWindowWithoutOpenerOpensInThePage(t *testing.T) {
	for _, path := range []string{"/detached", "/unreferred"} {
		t.Run(path, func(t *testing.T) {
			h, site := windowHarness(t)
			h.openPage(site + path)
			if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
				t.Fatal(e)
			}
			snap := h.snapshotSoon(titled("signin"))
			s := h.m.sessions["win"]
			p := s.pages.Load()
			p.mu.Lock()
			windows, inWindow := len(p.windows), p.current != nil
			p.mu.Unlock()
			if snap["title"] != "signin" || windows != 0 || inWindow {
				t.Fatalf("title=%v windows=%d in a window=%v", snap["title"], windows, inWindow)
			}
		})
	}
}

// A window is set up on its own goroutine while the task's steps may replace
// the task's connection (ensureLive): setting it up must not read it. Run
// with -race.
func TestWindowSetUpDoesNotReadTheTasksConnection(t *testing.T) {
	h, site := windowHarness(t)
	h.inWindow(site, "/", "signin")
	s := h.m.sessions["win"]
	p := s.pages.Load()
	p.mu.Lock()
	w := p.current
	p.mu.Unlock()
	done := make(chan error, 1)
	go func() { done <- p.prepare(h.ctx, w) }()
	for i := 0; i < 20; i++ {
		s.mu.Lock()
		s.conn = cdpClient(p)
		s.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	if e := <-done; e != nil {
		t.Fatal(e)
	}
}
