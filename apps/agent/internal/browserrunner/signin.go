package browserrunner

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"
)

// A sign-in card: the person enters an account and password (or one code)
// on their phone or the Dashboard for the one site a waiting task is on, and
// this computer types it there and presses the site's own sign-in button.
// Nothing else is clicked or submitted, and the value never reaches the
// task's AI, its receipts or its checkpoint.

// SignInUse is the use a one-time secret is prepared for when only a sign-in
// card's form may take it (secrets.PrepareFor).
const SignInUse = "site_sign_in"

// What a sign-in ended with, as the Relay shows it on the card.
const (
	SignInDone        = "signed_in"
	SignInWrong       = "wrong_password"
	SignInNeedsCode   = "needs_code"
	SignInOtherWay    = "other_way"
	SignInPageChanged = "page_changed"
)

// signInCard is a prepared card: which task, which site, and what it fills.
type signInCard struct {
	session string
	origin  string
	part    string
	account bool // the page has an account box (false: the second step of a two-step sign-in)
}

var signInCards sync.Map // handle -> signInCard

func signInUnavailable(why string) error {
	return errors.New("SIGN_IN_UNAVAILABLE: " + why)
}

// signInPage reports whether href may get a sign-in card for origin: the
// same whole origin, over https (or this computer's own loopback address).
func signInPage(origin, href string) bool {
	u, e := url.Parse(href)
	if e != nil || !sameSignInSite(origin, href) {
		return false
	}
	return u.Scheme == "https" || u.Scheme == "http" && isLoopback(strings.ToLower(u.Hostname()))
}

// PrepareSignIn checks that a card for this task and site can be filled now,
// and keeps it under handle until its value comes. It refuses when the task
// is not waiting on that site, the site is outside the task's sites, or the
// page has no single account box, password or code box and sign-in button
// in its own document that sends to an https address the task may use.
// account says whether the card asks for the account too: a page that asks
// only for the password already has it.
func (m *Manager) PrepareSignIn(ctx context.Context, handle, sessionID, origin, part string) (account bool, err error) {
	if part != signInPassword && part != signInCode {
		return false, signInUnavailable("part must be password or code.")
	}
	s, e := m.get(sessionID)
	if e != nil {
		return false, signInUnavailable("this browser task is not on this computer.")
	}
	if !lockSession(ctx, s) {
		return false, ctx.Err()
	}
	defer s.mu.Unlock()
	if !s.live() || s.cp.State != StateNeedsUser {
		return false, signInUnavailable("this browser task is not waiting for a sign-in.")
	}
	href := s.currentHref()
	if !signInPage(origin, href) || !s.scope.Allows(href) {
		return false, signInUnavailable("the task's page is not " + origin + ", or that site is not one of the task's sites.")
	}
	form, e := s.signInForm(ctx, part)
	if e != nil {
		return false, e
	}
	account = form.Username != ""
	signInCards.Store(handle, signInCard{session: sessionID, origin: origin, part: part, account: account})
	return account, nil
}

// DropSignIn forgets a prepared card that will not be filled.
func DropSignIn(handle string) { signInCards.Delete(handle) }

// signInRead is a page read for a sign-in card: its snapshot's elements,
// which of the page's forms each is in, and what the page says around them.
type signInRead struct {
	elements []any
	groups   map[string]int
	text     signInText
}

func (r signInRead) find(part string) (signInForm, bool) {
	return findSignInForm(r.elements, r.groups, r.text, part)
}

// readSignInPage takes a snapshot and reads where its elements are.
func (s *session) readSignInPage(ctx context.Context) (signInRead, error) {
	page, e := s.snapshot(ctx, 150, 500)
	if e != nil {
		return signInRead{}, e
	}
	elements, _ := page["elements"].([]any)
	read := s.formGroups(ctx)
	read.elements = elements
	return read, nil
}

// formGroups maps each ref of the latest snapshot that sits in a form to
// that form's place among the page's forms, and reads each form's titles,
// labels and words and the page's headings. Unread, no ref is in a form, and
// the whole page is judged instead.
func (s *session) formGroups(ctx context.Context) signInRead {
	read := signInRead{groups: map[string]int{}, text: signInText{forms: map[int]string{}}}
	id, e := s.world(ctx)
	if e != nil {
		return read
	}
	expr := `(() => { const r = window.__remotearcRunner, out = {}, forms = [];
	  const words = (root, pick) => Array.from(root.querySelectorAll(pick)).map(e => e.innerText || e.textContent || "").join(" \n ").slice(0, 2000);
	  for (const [ref, el] of Object.entries((r && r.els) || {})) {
	    const f = el.form || (el.closest && el.closest("form"));
	    if (!f) continue;
	    if (!forms.includes(f)) forms.push(f);
	    out[ref] = forms.indexOf(f);
	  }
	  return { groups: out,
	    forms: forms.map(f => words(f, "h1,h2,h3,h4,h5,h6,legend,label,p,[role=heading],button,input[type=submit]") + " " + Array.from(f.querySelectorAll("input[type=submit]")).map(i => i.value).join(" ")),
	    headings: words(document, "h1,h2,h3") }; })()`
	var r evalResult
	if s.conn.Call(ctx, "Runtime.evaluate", map[string]any{"expression": expr, "contextId": id, "returnByValue": true}, &r) != nil {
		return read
	}
	var got struct {
		Groups   map[string]int `json:"groups"`
		Forms    []string       `json:"forms"`
		Headings string         `json:"headings"`
	}
	if json.Unmarshal(r.Result.Value, &got) != nil {
		return read
	}
	if got.Groups != nil {
		read.groups = got.Groups
	}
	for i, words := range got.Forms {
		read.text.forms[i] = words
	}
	read.text.headings = got.Headings
	return read
}

// signInForm finds the card's form on the page as it is now.
func (s *session) signInForm(ctx context.Context, part string) (signInForm, error) {
	read, e := s.readSignInPage(ctx)
	if e != nil {
		return signInForm{}, e
	}
	form, ok := read.find(part)
	if !ok {
		return form, signInUnavailable("the page has no single account box, password box and sign-in button to fill. Sign in on the computer instead.")
	}
	for _, ref := range []string{form.Username, form.Secret, form.Submit} {
		if id, e := s.refFrame(ref); ref != "" && (e != nil || id != "") {
			return form, signInUnavailable("the sign-in form is inside a frame. Sign in on the computer instead.")
		}
	}
	if !s.formSendsWithin(ctx, form.Secret) {
		return form, signInUnavailable("the sign-in form sends to an address that is not https or not one of the task's sites.")
	}
	return form, nil
}

// formSendsWithin reports whether the form holding ref sends to an https
// address the task may visit. A box outside a form sends nowhere by itself.
func (s *session) formSendsWithin(ctx context.Context, ref string) bool {
	id, e := s.world(ctx)
	if e != nil {
		return false
	}
	quoted, _ := json.Marshal(ref)
	expr := "(() => { const r = window.__remotearcRunner; const el = r && r.els[" + string(quoted) + "]; return el ? (el.form ? el.form.action : location.href) : ''; })()"
	var r evalResult
	if s.conn.Call(ctx, "Runtime.evaluate", map[string]any{"expression": expr, "contextId": id, "returnByValue": true}, &r) != nil {
		return false
	}
	var action string
	if json.Unmarshal(r.Result.Value, &action) != nil {
		return false
	}
	u, e := url.Parse(action)
	if e != nil {
		return false
	}
	return (u.Scheme == "https" || u.Scheme == "http" && isLoopback(strings.ToLower(u.Hostname()))) && s.scope.Allows(action)
}

// signInValue is what the person entered: an account and password, or a code.
type signInValue struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Code     string `json:"code"`
}

// SignIn types the value entered for a prepared card into its form and
// presses the site's sign-in button, once, then tells the Relay what the
// site did (runner_sign_in). It returns an error only when there was no
// such card.
func (m *Manager) SignIn(ctx context.Context, handle, raw string) error {
	got, ok := signInCards.LoadAndDelete(handle)
	if !ok {
		return errors.New("SECRET_NOT_FOUND: this sign-in card expired or was already used on this device.")
	}
	card := got.(signInCard)
	m.reportSignIn(card, handle, m.signIn(ctx, card, raw))
	return nil
}

func (m *Manager) signIn(ctx context.Context, card signInCard, raw string) string {
	var v signInValue
	if json.Unmarshal([]byte(raw), &v) != nil {
		return SignInOtherWay
	}
	raw = ""
	defer func() { v = signInValue{} }()
	secret := v.Password
	if card.part == signInCode {
		secret = v.Code
	}
	if secret == "" || card.account && v.Username == "" {
		return SignInOtherWay
	}
	s, e := m.get(card.session)
	if e != nil {
		return SignInPageChanged
	}
	if !lockSession(ctx, s) {
		return SignInOtherWay
	}
	defer s.mu.Unlock()
	if !s.live() || s.cp.State != StateNeedsUser || !signInPage(card.origin, s.currentHref()) || !s.scope.Allows(s.currentHref()) {
		return SignInPageChanged
	}
	form, e := s.signInForm(ctx, card.part)
	// The page must still ask for what the card asked for.
	if e != nil || card.part == signInPassword && (form.Username != "") != card.account {
		return SignInOtherWay
	}
	snap := s.snapshotID
	// Stopping part way leaves neither the account nor the password in its box.
	filled := false
	clear := func() {
		if filled {
			s.emptySignInForm(snap, form, card.part)
		}
	}
	if form.Username != "" {
		filled = true
		if _, _, e := s.act(ctx, actRequest{SnapshotID: snap, Ref: form.Username, Action: "fill", Value: v.Username, HasValue: true, Effect: "none"}); e != nil {
			clear()
			return SignInOtherWay
		}
	}
	filled = true
	s.ev.Lock()
	s.cardSentAt = time.Now()
	s.ev.Unlock()
	if _, _, e := s.act(ctx, actRequest{SnapshotID: snap, Ref: form.Secret, Action: "fill", Value: secret, HasValue: true, Effect: "none", SecretPart: card.part}); e != nil {
		clear()
		return SignInOtherWay
	}
	secret = ""
	mark := s.mark()
	domBefore := s.domMark(ctx, "")
	if e := s.pressSignIn(ctx, snap, form.Submit); e != nil {
		clear()
		return SignInOtherWay
	}
	s.settle(ctx, mark, "", domBefore, settleSubmit)
	s.cp.receipt(s.m.now(), Receipt{Tool: "sign_in_card", Action: "sign_in", Label: "sign-in card", URL: safeURL(s.currentHref()), Outcome: "ok"})
	result := s.signInOutcome(ctx, card)
	if result == SignInOtherWay && !s.windowClosed() {
		clear()
	}
	s.scanAfterAction(ctx, afterStep{mark: mark, sends: true})
	_ = s.flush()
	return result
}

// signInClearWait is how long emptying a form may take. It has its own
// time: the sign-in's may be what ran out.
var signInClearWait = 3 * time.Second

// emptySignInForm empties a sign-in form's boxes. The password box may have
// become a plain box since (a "Show password" button), so it is emptied as
// either.
func (s *session) emptySignInForm(snap string, form signInForm, part string) {
	ctx, cancel := context.WithTimeout(context.Background(), signInClearWait)
	defer cancel()
	if form.Username != "" {
		_, _, _ = s.act(ctx, actRequest{SnapshotID: snap, Ref: form.Username, Action: "fill", Value: "", HasValue: true, Effect: "none"})
	}
	if form.Secret != "" {
		if _, _, e := s.act(ctx, actRequest{SnapshotID: snap, Ref: form.Secret, Action: "fill", Value: "", HasValue: true, Effect: "none", SecretPart: part}); e != nil {
			_, _, _ = s.act(ctx, actRequest{SnapshotID: snap, Ref: form.Secret, Action: "fill", Value: "", HasValue: true, Effect: "none"})
		}
	}
}

// reportSignIn queues what a card ended with for the Relay, beside the
// task's attention notices, until the Relay acknowledges it.
func (m *Manager) reportSignIn(card signInCard, handle, result string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.attentionEvents == nil {
		m.attentionEvents = map[string]Attention{}
	}
	m.attentionEvents[handle+":"+result] = Attention{Type: "runner_sign_in", EventID: handle, SessionID: card.session, TaskID: card.session, Kind: result, Origin: card.origin}
}

// voidSignIns ends the session's prepared cards once its page is no longer
// on their site, or the task no longer waits for a sign-in (all), so a value
// entered later is never typed into another page.
func (s *session) voidSignIns(all bool) {
	href := s.currentHref()
	signInCards.Range(func(key, value any) bool {
		card := value.(signInCard)
		if card.session == s.cp.SessionID && (all || !signInPage(card.origin, href)) {
			if _, ok := signInCards.LoadAndDelete(key); ok {
				s.m.reportSignIn(card, key.(string), SignInPageChanged)
			}
		}
		return true
	})
}

// How long a sign-in waits for its page: a sign-in button that turns on
// once the boxes are filled, a page that cannot be read yet, and a form
// still on screen while the next page loads.
var (
	signInButtonWait = 2 * time.Second
	signInReadWait   = 5 * time.Second
	signInConfirm    = time.Second
)

// pressSignIn clicks the sign-in button, waiting a little for one that the
// site enables only once the boxes are filled.
func (s *session) pressSignIn(ctx context.Context, snap, ref string) error {
	deadline := time.Now().Add(signInButtonWait)
	for {
		_, _, e := s.act(ctx, actRequest{SnapshotID: snap, Ref: ref, Action: "click", Effect: "submit"})
		if e == nil || !strings.HasPrefix(e.Error(), "DISABLED:") || time.Now().After(deadline) {
			return e
		}
		if !sleepCtx(ctx, 200*time.Millisecond) {
			return ctx.Err()
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// signInSeen is what the page shows after the sign-in button: the forms a
// card could fill, and whether any password or code box is there at all.
type signInSeen struct {
	password, code signInForm
	boxes          bool
}

// lookAfterSignIn reads the page, trying again for up to signInReadWait;
// ok is false when it could not be read at all. A sign-in window that
// closed is left for the page that opened it, which is then read.
func (s *session) lookAfterSignIn(ctx context.Context) (seen signInSeen, has [2]bool, ok bool) {
	deadline := time.Now().Add(signInReadWait)
	for {
		if s.windowClosed() {
			s.followWindow(ctx)
		}
		read, e := s.readSignInPage(ctx)
		if e == nil {
			seen.password, has[0] = read.find(signInPassword)
			seen.code, has[1] = read.find(signInCode)
			password, code := secretBoxes(read.elements)
			seen.boxes = password || code
			return seen, has, true
		}
		if time.Now().After(deadline) || !sleepCtx(ctx, 500*time.Millisecond) {
			return seen, has, false
		}
	}
}

// signInOutcome reads the page after the sign-in button: the same form
// again, still there a moment later, means the site refused the password
// (both boxes are emptied, so no later snapshot shows them); a code box
// means the site wants a code; the password form back after a code, or a
// password or code box in any other form, means the sign-in did not go
// through. A sign-in window that closed itself is
// judged by the page that opened it: no sign-in form there, signed in. A
// page that cannot be read is not called signed in: the person is asked to
// look at the computer.
func (s *session) signInOutcome(ctx context.Context, card signInCard) string {
	closed := s.windowClosed()
	if !closed && !signInPage(card.origin, s.currentHref()) {
		return SignInDone
	}
	refused := func(has [2]bool) bool {
		return card.part == signInPassword && has[0] || card.part == signInCode && has[1]
	}
	seen, has, ok := s.lookAfterSignIn(ctx)
	if ok && !closed && refused(has) && sleepCtx(ctx, signInConfirm) {
		// The old form may only be waiting for the next page to replace it.
		if s.windowClosed() {
			closed = true
		} else if !signInPage(card.origin, s.currentHref()) {
			return SignInDone
		}
		seen, has, ok = s.lookAfterSignIn(ctx)
	}
	switch {
	case !ok:
		return SignInOtherWay
	case closed:
		// Back on the page that opened the window: still asking to sign in
		// there is a sign-in to look at on the computer.
		if has[0] || has[1] || seen.boxes {
			return SignInOtherWay
		}
		return SignInDone
	case refused(has):
		if has[0] {
			s.emptySignInForm(s.snapshotID, signInForm{Username: seen.password.Username, Secret: seen.password.Secret}, signInPassword)
		} else {
			s.emptySignInForm(s.snapshotID, signInForm{Secret: seen.code.Secret}, signInCode)
		}
		return SignInWrong
	case card.part == signInPassword && has[1]:
		return SignInNeedsCode
	case card.part == signInCode && has[0]:
		s.emptySignInForm(s.snapshotID, signInForm{Username: seen.password.Username, Secret: seen.password.Secret}, signInPassword)
		return SignInOtherWay
	case seen.boxes:
		// A password or code box still on the site, in no form a card can
		// fill: not shown to be signed in.
		return SignInOtherWay
	}
	return SignInDone
}
