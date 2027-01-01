// Reading the task's page: scripts in the page's own world and its frames,
// navigation, the page state and snapshots, and re-entry after a sign-in.

package browserrunner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type evalResult struct {
	Result struct {
		Type     string          `json:"type"`
		Value    json.RawMessage `json:"value"`
		ObjectID string          `json:"objectId"`
	} `json:"result"`
	Exception *struct {
		Text      string `json:"text"`
		Exception struct {
			Description string `json:"description"`
		} `json:"exception"`
	} `json:"exceptionDetails"`
}

func (s *session) evaluateMain(ctx context.Context, expr string) (json.RawMessage, error) {
	var r evalResult
	if e := s.conn.Call(ctx, "Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true}, &r); e != nil {
		return nil, e
	}
	return r.Result.Value, nil
}

// world returns the isolated execution context for the main frame. Page
// scripts cannot read or replace the Runner's element map there.
func (s *session) world(ctx context.Context) (int, error) {
	s.ev.Lock()
	id, frame := s.worldCtx, s.mainFrame
	s.ev.Unlock()
	if id != 0 {
		return id, nil
	}
	var r struct {
		ID int `json:"executionContextId"`
	}
	if e := s.conn.Call(ctx, "Page.createIsolatedWorld", map[string]any{"frameId": frame, "worldName": worldName}, &r); e != nil {
		return 0, e
	}
	s.ev.Lock()
	if s.mainFrame == frame {
		s.worldCtx = r.ID
	}
	s.ev.Unlock()
	return r.ID, nil
}

var errStale = errors.New("STALE_REF: the page navigated or reloaded. Take a new browser_runner_snapshot.")

// helper runs one page.js operation in the main frame's isolated world.
func (s *session) helper(ctx context.Context, op string, args map[string]any, byValue bool) (*evalResult, error) {
	return s.helperIn(ctx, "", op, args, byValue)
}

// frameSession is the CDP session that owns a frame ("" for the page).
func (s *session) frameSession(frameID string) string {
	if frameID == "" {
		return ""
	}
	f, _ := s.frameByID(frameID)
	return f.session
}

// helperIn runs one page.js operation in a frame's isolated world; an empty
// frame id is the top-level page.
func (s *session) helperIn(ctx context.Context, frameID, op string, args map[string]any, byValue bool) (*evalResult, error) {
	var id int
	var e error
	cdpSession := ""
	if frameID == "" {
		id, e = s.world(ctx)
	} else {
		cdpSession, id, e = s.worldIn(ctx, frameID)
	}
	if e != nil {
		return nil, e
	}
	if args == nil {
		args = map[string]any{}
	}
	rawURL := s.currentHref()
	if frameID != "" {
		f, ok := s.frameByID(frameID)
		if !ok || !s.readableFrame(f) {
			return nil, errors.New("BROWSER_AUTH_REQUIRED: this frame is not approved. Complete this verification in the task browser yourself.")
		}
		rawURL = f.url
		args["captcha_frame"] = s.captchaFrame(f)
	}
	args["allow_codes"] = s.codesAllowed(rawURL)
	args["allow_captcha"] = s.captchaAllowed()
	args["mailbox"] = s.auth.Mailbox
	b, _ := json.Marshal(args)
	expr := helperScript(op) + "(" + quoteJS(op) + ", " + string(b) + ")"
	var r evalResult
	call := map[string]any{"expression": expr, "contextId": id, "returnByValue": byValue}
	if op == "jsclick" {
		// It stands for the mouse's click, so the page may do what a click lets
		// it do: open its sign-in window, for one.
		call["userGesture"] = true
	}
	e = s.conn.CallIn(ctx, cdpSession, "Runtime.evaluate", call, &r)
	if e != nil {
		if strings.Contains(e.Error(), "context") || errors.Is(e, errClosed) {
			s.ev.Lock()
			if frameID == "" {
				s.worldCtx = 0
			} else if f := s.frames[frameID]; f != nil {
				f.world = 0
			}
			s.ev.Unlock()
			return nil, errStale
		}
		return nil, e
	}
	if r.Exception != nil {
		msg := r.Exception.Exception.Description
		if msg == "" {
			msg = r.Exception.Text
		}
		msg = strings.TrimPrefix(strings.SplitN(msg, "\n", 2)[0], "Error: ")
		return nil, errors.New(msg)
	}
	return &r, nil
}

func quoteJS(s string) string { b, _ := json.Marshal(s); return string(b) }

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

type navMark struct {
	epoch, loads, routes, content int
	at                            time.Time
	// windows is how many windows had been set up or turned away: a click
	// that opens one returns only once it is (windowsSettled).
	windows int64
}

func (s *session) mark() navMark {
	windows := s.windowsSettled()
	s.ev.Lock()
	defer s.ev.Unlock()
	return navMark{s.epoch, s.loads, s.routes, s.activity.content, time.Now(), windows}
}

func (s *session) navigate(ctx context.Context, target string) (map[string]any, error) {
	if !s.scope.Allows(target) {
		return nil, fmt.Errorf("OUT_OF_SCOPE: %s is not in allowed_origins %v. Ask the user to start a task that includes this site.", originOf(target), s.scope.Strings())
	}
	before := s.mark()
	var r struct {
		ErrorText string `json:"errorText"`
	}
	if e := s.conn.Call(ctx, "Page.navigate", map[string]any{"url": target}, &r); e != nil {
		return nil, e
	}
	if strings.Contains(r.ErrorText, "BLOCKED_BY_CLIENT") {
		return nil, errors.New("OUT_OF_SCOPE: the site redirected outside allowed_origins; the navigation was blocked.")
	}
	if r.ErrorText != "" {
		return nil, errors.New("Navigation failed: " + r.ErrorText)
	}
	s.waitSettled(ctx, before, navWindowLong)
	return s.pageState(ctx), nil
}

// restoreAfterBlock returns the tab to the last in-scope page after a blocked
// navigation left it on the browser's error page.
func (s *session) restoreAfterBlock(ctx context.Context) {
	if strings.HasPrefix(s.currentHref(), "http") {
		return
	}
	var h struct {
		CurrentIndex int `json:"currentIndex"`
		Entries      []struct {
			ID  int    `json:"id"`
			URL string `json:"url"`
		} `json:"entries"`
	}
	before := s.mark()
	if s.conn.Call(ctx, "Page.getNavigationHistory", nil, &h) == nil {
		for i := h.CurrentIndex - 1; i >= 0 && i < len(h.Entries); i-- {
			if s.scope.Allows(h.Entries[i].URL) {
				if s.conn.Call(ctx, "Page.navigateToHistoryEntry", map[string]any{"entryId": h.Entries[i].ID}, nil) == nil {
					s.waitSettled(ctx, before, navWindowLong)
					return
				}
				break
			}
		}
	}
	if s.cp.ResumeURL != "" && s.scope.Allows(s.cp.ResumeURL) {
		_, _ = s.navigate(ctx, s.cp.ResumeURL)
	}
}

func (s *session) pageState(ctx context.Context) map[string]any {
	out := s.windowNotes(map[string]any{"url": s.currentHref()})
	if r, e := s.helper(ctx, "probe", nil, true); e == nil {
		var p struct {
			URL   string `json:"url"`
			Title string `json:"title"`
		}
		_ = json.Unmarshal(r.Result.Value, &p)
		out["url"], out["title"] = p.URL, p.Title
		s.cp.Title = p.Title
	}
	return out
}

func (s *session) snapshot(ctx context.Context, maxElements, maxText int) (map[string]any, error) {
	s.snapshotSeq++
	id := fmt.Sprintf("s%d-%s", s.snapshotSeq, randomHex(3))
	s.ev.Lock()
	epoch := s.epoch
	s.ev.Unlock()
	r, e := s.helper(ctx, "snapshot", map[string]any{"snapshot_id": id, "max_elements": maxElements, "max_text": maxText, "allow_codes": s.codesAllowed(s.currentHref()), "allow_captcha": s.captchaAllowed()}, true)
	if e != nil {
		return nil, e
	}
	var page map[string]any
	if e := json.Unmarshal(r.Result.Value, &page); e != nil {
		return nil, e
	}
	page["authentication"] = map[string]any{"otp": s.codesAllowed(s.currentHref()), "captcha": s.captchaAllowed(), "mailbox": s.auth.Mailbox, "approval_location": "user takeover"}
	s.snapshotID, s.snapshotEpoch = id, epoch
	elements, _ := page["elements"].([]any)
	s.snapshotFrames(ctx, page, id, maxElements-len(elements), maxText)
	if t, ok := page["title"].(string); ok {
		s.cp.Title = t
	}
	s.applySavedLogins(page)
	blockers, _ := page["blockers"].([]any)
	s.updateAttention(ctx, blockers)
	attention, _ := page["attention"].([]any)
	// A hidden browser cannot show the user a challenge later without
	// reopening the page, which clears the form. Say it before any typing.
	if s.cp.Headless && !s.hasWindow() && len(blockers) == 0 {
		if parts, _ := page["captcha"].([]any); len(parts) > 0 {
			attention = append(attention, map[string]any{"kind": "captcha_headless", "detail": "This page carries a CAPTCHA and the task browser is hidden. If the user may have to solve it, call browser_runner_start with headless=false now, before entering anything: switching later reopens the page and clears what was entered."})
		}
	}
	if len(attention) > 0 {
		page["attention"] = attention
	} else {
		delete(page, "attention")
	}
	if r := s.reentryStatus(page); r != nil {
		page["reentry_needed"] = r
	}
	page["snapshot_id"] = id
	page["session_state"] = s.cp.State
	if s.cp.NeedsUser != "" {
		page["needs_user"] = s.cp.NeedsUser
	}
	if u := s.cp.unresolved(); u != nil {
		page["unresolved_submit"] = u
	}
	if d := s.takeDialogs(); len(d) > 0 {
		page["dialogs"] = d
	}
	page["guidance"] = "Refs are valid only for this snapshot_id. After any navigation, take a new snapshot. Use effect=submit with an idempotency_key for any action that sends the form."
	return s.windowNotes(page), nil
}

// reentryStatus compares input lost to a restart with what the page shows now.
// It clears itself once the task has left the page or every field it can
// find holds a value again, so it never outlives the problem.
func (s *session) reentryStatus(page map[string]any) map[string]any {
	r := s.cp.Reentry
	if r == nil {
		return nil
	}
	if safeURL(s.currentHref()) != r.URL {
		s.cp.Reentry = nil
		return nil
	}
	els, _ := page["elements"].([]any)
	var empty, unverified []string
	for _, f := range r.Fields {
		label := f.Label
		if f.File != "" {
			label += " (" + f.File + ")"
		}
		matched, filled := false, false
		for _, raw := range els {
			m, ok := raw.(map[string]any)
			if !ok || !sameField(m, f) {
				continue
			}
			matched = true
			if !emptyNow(m, f.Action) {
				filled = true
				break
			}
		}
		switch {
		case !matched:
			unverified = append(unverified, label)
		case !filled:
			empty = append(empty, label)
		}
	}
	if len(empty) == 0 && len(unverified) == 0 {
		s.cp.Reentry = nil
		return nil
	}
	out := map[string]any{
		"detail": "The task browser was restarted and reopened this page, so input from before the restart is gone. Fill or upload these again, then check the values in a new snapshot. Earlier receipts are history, not the current page.",
	}
	if len(empty) > 0 {
		out["fields"] = empty
	}
	// A field the page now labels differently cannot be checked here; it
	// stays listed until the task leaves the page rather than being assumed
	// filled.
	if len(unverified) > 0 {
		out["unverified"] = unverified
	}
	return out
}

// sameField matches a snapshot element to input recorded before a restart.
// Some forms relabel a file field after an upload (for example adding the
// file name), so an upload also matches a file input whose current label
// begins its recorded one.
func sameField(el map[string]any, f ReentryField) bool {
	name, _ := el["name"].(string)
	if name == f.Label {
		return true
	}
	return f.Action == "upload" && el["role"] == "file" && name != "" && strings.HasPrefix(f.Label, name)
}

// emptyNow reports whether a snapshot element lost what the action had set.
func emptyNow(el map[string]any, action string) bool {
	switch action {
	case "upload":
		n, _ := el["files"].(float64)
		return n == 0
	case "check":
		c, ok := el["checked"].(bool)
		return ok && !c
	case "uncheck":
		c, ok := el["checked"].(bool)
		return ok && c
	default:
		v, ok := el["value"].(string)
		return ok && v == ""
	}
}

func (s *session) checkSnapshot(id string) error {
	s.ev.Lock()
	epoch := s.epoch
	s.ev.Unlock()
	if id == "" || id != s.snapshotID || epoch != s.snapshotEpoch {
		return errors.New("STALE_REF: snapshot " + id + " is not the latest snapshot of the current page. Take a new browser_runner_snapshot.")
	}
	return nil
}
