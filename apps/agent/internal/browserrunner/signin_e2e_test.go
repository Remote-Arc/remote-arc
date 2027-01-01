package browserrunner

import (
	"context"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/vault"
)

// cardSite is a site whose sign-in the person completes from a sign-in card.
type cardSite struct {
	mu   sync.Mutex
	seen []string
}

func (c *cardSite) last() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.seen) == 0 {
		return ""
	}
	return c.seen[len(c.seen)-1]
}

func (c *cardSite) handler(outside string) http.Handler {
	page := func(w http.ResponseWriter, body string) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprint(w, "<!doctype html><html><head><title>Northwind</title></head><body>"+body+"</body></html>")
	}
	form := func(action, extra string) string {
		return `<h1>Sign in</h1>` + extra + `<form method="post" action="` + action + `"><label>Email <input name="email" type="email" autocomplete="username"></label>
<label>Password <input name="password" type="password" autocomplete="current-password"></label><button type="submit">Sign in</button></form>
<button type="button">Sign in with Google</button> <a href="/help">Help</a>`
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) { page(w, form("/session", "")) })
	mux.HandleFunc("/login-elsewhere", func(w http.ResponseWriter, r *http.Request) { page(w, form(outside+"/session", "")) })
	mux.HandleFunc("/two-passwords", func(w http.ResponseWriter, r *http.Request) {
		page(w, form("/session", `<input type="password" name="old">`))
	})
	mux.HandleFunc("/framed", func(w http.ResponseWriter, r *http.Request) {
		page(w, `<h1>Northwind</h1><iframe src="/login" width="600" height="400"></iframe>`)
	})
	mux.HandleFunc("/help", func(w http.ResponseWriter, r *http.Request) { page(w, `<h1>Help</h1>`) })
	// The site answers with its form still on screen and moves on a moment later.
	mux.HandleFunc("/login-slow", func(w http.ResponseWriter, r *http.Request) { page(w, form("/session-slow", "")) })
	mux.HandleFunc("/session-slow", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		c.mu.Lock()
		c.seen = append(c.seen, r.FormValue("email")+":"+r.FormValue("password"))
		c.mu.Unlock()
		page(w, form("/session-slow", `<script>setTimeout(() => location.replace("/help"), 600)</script>`))
	})
	// A sign-in button that never turns on.
	mux.HandleFunc("/login-stuck", func(w http.ResponseWriter, r *http.Request) {
		page(w, strings.Replace(form("/session", ""), `<button type="submit">`, `<button type="submit" disabled>`, 1))
	})
	mux.HandleFunc("/session", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		c.mu.Lock()
		c.seen = append(c.seen, r.FormValue("email")+":"+r.FormValue("password"))
		c.mu.Unlock()
		switch r.FormValue("password") {
		case "right-pass":
			page(w, `<h1>Inbox</h1>`)
		case "code-back":
			// The code is taken, and the site asks for the password again.
			page(w, `<form method="post" action="/code-back"><label>Code <input name="code" autocomplete="one-time-code"></label><button type="submit">Verify</button></form>`)
		case "code-pass":
			page(w, `<form method="post" action="/code"><label>Code <input name="code" autocomplete="one-time-code"></label><button type="submit">Verify</button></form>`)
		default:
			// Like most sites, the account typed stays in its box.
			page(w, strings.Replace(form("/session", `<p role="alert">Wrong email or password</p>`), `name="email"`, `name="email" value="`+html.EscapeString(r.FormValue("email"))+`"`, 1))
		}
	})
	// A refused password comes back with a line the card cannot read past.
	mux.HandleFunc("/login-noisy", func(w http.ResponseWriter, r *http.Request) { page(w, form("/session-noisy", "")) })
	mux.HandleFunc("/session-noisy", func(w http.ResponseWriter, r *http.Request) {
		page(w, strings.Replace(form("/session-noisy", ""), `<button type="submit">`, `<p>Five wrong tries will close your account.</p><button type="submit">`, 1))
	})
	mux.HandleFunc("/code-back", func(w http.ResponseWriter, r *http.Request) {
		page(w, form("/session", `<p role="alert">Please sign in again</p>`))
	})
	mux.HandleFunc("/code", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		c.mu.Lock()
		c.seen = append(c.seen, "code:"+r.FormValue("code"))
		c.mu.Unlock()
		page(w, `<h1>Inbox</h1>`)
	})
	return mux
}

func signInResults(m *Manager) map[string]string {
	out := map[string]string{}
	for _, e := range m.PendingAttention() {
		if e.Type == "runner_sign_in" {
			out[e.EventID] = e.Kind
		}
	}
	return out
}

func cardTask(t *testing.T, path string) (*harness, *cardSite, string) {
	h, _, _, outside := newHarness(t)
	vaultForTest(t)
	site := &cardSite{}
	srv := httptest.NewServer(site.handler(outside))
	t.Cleanup(srv.Close)
	h.call("browser_runner_start", map[string]any{"task_id": "card", "allowed_origins": []any{srv.URL}, "start_url": srv.URL + path})
	if out := h.call("browser_runner_snapshot", map[string]any{"session_id": "card"}); out["session_state"] != StateNeedsUser {
		t.Fatalf("the task did not stop for the sign-in: %v", out["session_state"])
	}
	return h, site, srv.URL
}

// moveTo stands in for the person opening another page in the task's window.
func moveTo(t *testing.T, h *harness, path string) {
	t.Helper()
	s := h.m.sessions["card"]
	if _, e := s.evaluateMain(h.ctx, "location.href = "+fmt.Sprintf("%q", path)); e != nil {
		t.Fatal(e)
	}
	for i := 0; i < 50 && !strings.HasSuffix(s.currentHref(), path); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if !strings.HasSuffix(s.currentHref(), path) {
		t.Fatalf("the page did not move to %s: %s", path, s.currentHref())
	}
}

// prep prepares a card and keeps only its error.
func prep(h *harness, handle, session, origin, part string) error {
	_, e := h.m.PrepareSignIn(h.ctx, handle, session, origin, part)
	return e
}

const handleA, handleB = "sec_aaaaaaaaaaaaaaaaaaaaaaaa", "sec_bbbbbbbbbbbbbbbbbbbbbbbb"

// The person's account and password reach only the site's own form, the
// site's own button is pressed once, and neither appears in what the task
// keeps or shows its AI.
func TestE2ESignInCardSignsInOnItsSite(t *testing.T) {
	h, site, origin := cardTask(t, "/login")
	if e := prep(h, handleA, "card", origin, signInPassword); e != nil {
		t.Fatal(e)
	}
	if e := h.m.SignIn(h.ctx, handleA, `{"username":"riley@example.test","password":"right-pass"}`); e != nil {
		t.Fatal(e)
	}
	if got := site.last(); got != "riley@example.test:right-pass" {
		t.Fatalf("site received %q", got)
	}
	if got := signInResults(h.m)[handleA]; got != SignInDone {
		t.Fatalf("result %q", got)
	}
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "card"})
	// The card's password is not saved as a sign-in the AI could fill later.
	if saved, _ := vault.List(); len(saved) != 0 || snap["saved_login"] != nil {
		t.Fatalf("saved to the vault: %v %v", saved, snap["saved_login"])
	}
	b, _ := os.ReadFile(checkpointPath("card"))
	for _, kept := range []string{fmt.Sprint(snap), string(b)} {
		if strings.Contains(kept, "right-pass") || strings.Contains(kept, "riley@example.test") {
			t.Fatalf("the sign-in was kept: %s", kept)
		}
	}
	if e := h.m.SignIn(h.ctx, handleA, `{"username":"riley@example.test","password":"right-pass"}`); e == nil {
		t.Fatal("a card was used twice")
	}
}

// A refused password leaves the form with its account box emptied, so no
// later snapshot shows the account, and the card says so.
func TestE2ESignInCardSaysWhenThePasswordIsWrong(t *testing.T) {
	h, site, origin := cardTask(t, "/login")
	if e := prep(h, handleA, "card", origin, signInPassword); e != nil {
		t.Fatal(e)
	}
	_ = h.m.SignIn(h.ctx, handleA, `{"username":"riley@example.test","password":"nope"}`)
	if got := signInResults(h.m)[handleA]; got != SignInWrong || site.last() != "riley@example.test:nope" {
		t.Fatalf("result %q, site %q", got, site.last())
	}
	if snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "card"}); strings.Contains(fmt.Sprint(snap), "riley@example.test") {
		t.Fatalf("the account is still on the page: %v", snap["elements"])
	}
}

// After the password the site asks for a code: the card says so, and a code
// card fills the one code box.
func TestE2ESignInCardGoesOnToACode(t *testing.T) {
	h, site, origin := cardTask(t, "/login")
	_ = prep(h, handleA, "card", origin, signInPassword)
	_ = h.m.SignIn(h.ctx, handleA, `{"username":"riley@example.test","password":"code-pass"}`)
	if got := signInResults(h.m)[handleA]; got != SignInNeedsCode {
		t.Fatalf("result %q", got)
	}
	if e := prep(h, handleB, "card", origin, signInCode); e != nil {
		t.Fatal(e)
	}
	_ = h.m.SignIn(h.ctx, handleB, `{"code":"493021"}`)
	if got := signInResults(h.m)[handleB]; got != SignInDone || site.last() != "code:493021" {
		t.Fatalf("result %q, site %q", got, site.last())
	}
}

// No card opens for another site, for a page with more than one password
// box, for a form that sends outside the task's sites, or for a task that
// is not waiting for a sign-in.
func TestE2ESignInCardOpensOnlyWhereItCanFill(t *testing.T) {
	h, _, origin := cardTask(t, "/login")
	other := strings.Replace(origin, "127.0.0.1", "localhost", 1)
	for name, err := range map[string]error{
		"another host":    prep(h, handleA, "card", other, signInPassword),
		"another task":    prep(h, handleA, "nobody", origin, signInPassword),
		"a code card":     prep(h, handleA, "card", origin, signInCode),
		"an unknown part": prep(h, handleA, "card", origin, "username"),
	} {
		if err == nil || !strings.Contains(err.Error(), "SIGN_IN_UNAVAILABLE") {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, path := range []string{"/two-passwords", "/login-elsewhere", "/framed"} {
		moveTo(t, h, path)
		if e := prep(h, handleA, "card", origin, signInPassword); e == nil || !strings.Contains(e.Error(), "SIGN_IN_UNAVAILABLE") {
			t.Errorf("%s: %v", path, e)
		}
	}
	moveTo(t, h, "/help")
	h.call("browser_runner_snapshot", map[string]any{"session_id": "card"})
	if e := prep(h, handleA, "card", origin, signInPassword); e == nil {
		t.Error("a card opened for a task that is not waiting")
	}
}

// Once the page leaves the sign-in, a prepared card ends: a value entered
// later is never typed into whatever page is there now.
func TestE2ESignInCardEndsWhenThePageMoves(t *testing.T) {
	h, site, origin := cardTask(t, "/login")
	if e := prep(h, handleA, "card", origin, signInPassword); e != nil {
		t.Fatal(e)
	}
	// The person goes elsewhere in the task's window; the next look sees it.
	moveTo(t, h, "/help")
	h.call("browser_runner_snapshot", map[string]any{"session_id": "card"})
	if got := signInResults(h.m)[handleA]; got != SignInPageChanged {
		t.Fatalf("result %q", got)
	}
	if e := h.m.SignIn(h.ctx, handleA, `{"username":"riley@example.test","password":"right-pass"}`); e == nil || site.last() != "" {
		t.Fatalf("filled after the page moved: %v, site %q", e, site.last())
	}
}

// A task that is not waiting for the person gets no card, even on a sign-in
// page: here a sign-in saved on this computer lets the task go on by itself.
func TestE2ESignInCardOnlyForATaskThatWaits(t *testing.T) {
	h, _, _, outside := newHarness(t)
	vaultForTest(t)
	srv := httptest.NewServer((&cardSite{}).handler(outside))
	t.Cleanup(srv.Close)
	if e := vault.Put("riley-northwind", []string{srv.URL}, "riley@example.test", "saved-pass", "cli", time.Now()); e != nil {
		t.Fatal(e)
	}
	h.call("browser_runner_start", map[string]any{"task_id": "card", "allowed_origins": []any{srv.URL}, "start_url": srv.URL + "/login"})
	if out := h.call("browser_runner_snapshot", map[string]any{"session_id": "card"}); out["session_state"] == StateNeedsUser {
		t.Fatal("the saved sign-in did not let the task go on")
	}
	if e := prep(h, handleA, "card", srv.URL, signInPassword); e == nil || !strings.Contains(e.Error(), "SIGN_IN_UNAVAILABLE") {
		t.Fatalf("a card opened for a task that is not waiting: %v", e)
	}
}

// A form still on screen while the next page loads is not a refused password.
func TestE2ESignInCardWaitsForTheNextPage(t *testing.T) {
	h, site, origin := cardTask(t, "/login-slow")
	if e := prep(h, handleA, "card", origin, signInPassword); e != nil {
		t.Fatal(e)
	}
	_ = h.m.SignIn(h.ctx, handleA, `{"username":"riley@example.test","password":"right-pass"}`)
	if got := signInResults(h.m)[handleA]; got != SignInDone || site.last() != "riley@example.test:right-pass" {
		t.Fatalf("result %q, site %q", got, site.last())
	}
}

// A sign-in that stops part way (the button never turns on) says to sign
// in another way and leaves no account in the box for the AI to read.
func TestE2ESignInCardStoppedPartWayLeavesNoAccount(t *testing.T) {
	h, site, origin := cardTask(t, "/login-stuck")
	if e := prep(h, handleA, "card", origin, signInPassword); e != nil {
		t.Fatal(e)
	}
	_ = h.m.SignIn(h.ctx, handleA, `{"username":"riley@example.test","password":"right-pass"}`)
	if got := signInResults(h.m)[handleA]; got != SignInOtherWay || site.last() != "" {
		t.Fatalf("result %q, site %q", got, site.last())
	}
	if snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "card"}); strings.Contains(fmt.Sprint(snap), "riley@example.test") {
		t.Fatalf("the account is still on the page: %v", snap["elements"])
	}
}

// The site takes the code and asks for the password again: not signed in.
func TestE2ESignInCardCodeThenThePasswordAgain(t *testing.T) {
	h, _, origin := cardTask(t, "/login")
	_ = prep(h, handleA, "card", origin, signInPassword)
	_ = h.m.SignIn(h.ctx, handleA, `{"username":"riley@example.test","password":"code-back"}`)
	if got := signInResults(h.m)[handleA]; got != SignInNeedsCode {
		t.Fatalf("result %q", got)
	}
	if e := prep(h, handleB, "card", origin, signInCode); e != nil {
		t.Fatal(e)
	}
	_ = h.m.SignIn(h.ctx, handleB, `{"code":"493021"}`)
	if got := signInResults(h.m)[handleB]; got == SignInDone || got == "" {
		t.Fatalf("result %q", got)
	}
}

// A sign-in whose own time runs out part way still empties both boxes.
func TestE2ESignInCardOutOfTimeLeavesBothBoxesEmpty(t *testing.T) {
	h, _, origin := cardTask(t, "/login-stuck")
	if e := prep(h, handleA, "card", origin, signInPassword); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithTimeout(h.ctx, signInButtonWait/2)
	defer cancel()
	_ = h.m.SignIn(ctx, handleA, `{"username":"riley@example.test","password":"right-pass"}`)
	if got := signInResults(h.m)[handleA]; got != SignInOtherWay {
		t.Fatalf("result %q", got)
	}
	s := h.m.sessions["card"]
	got, e := s.evaluateMain(h.ctx, `document.querySelector("[name=email]").value + "|" + document.querySelector("[name=password]").value`)
	if e != nil || string(got) != `"|"` {
		t.Fatalf("boxes after the sign-in stopped: %v %v", got, e)
	}
}

// The password box is still there after the button, in a form the card
// cannot read: not called signed in.
func TestE2ESignInCardPasswordBoxStillThere(t *testing.T) {
	h, _, origin := cardTask(t, "/login-noisy")
	if e := prep(h, handleA, "card", origin, signInPassword); e != nil {
		t.Fatal(e)
	}
	_ = h.m.SignIn(h.ctx, handleA, `{"username":"riley@example.test","password":"nope"}`)
	if got := signInResults(h.m)[handleA]; got != SignInOtherWay {
		t.Fatalf("result %q", got)
	}
}
