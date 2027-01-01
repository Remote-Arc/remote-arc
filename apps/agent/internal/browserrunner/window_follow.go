package browserrunner

import (
	"context"
	"encoding/json"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
)

// Sign-in windows. A page may open a window of its own (window.open with
// window features), as many sign-ins do: the person signs in there and the
// window closes. In the Runner's own browser the task follows such a window:
// it works in it while it is open and goes back to the page that opened it
// when it closes. In the user's own Chrome it does not (page.js opens the
// address in the task's tab, as before), so a window never reaches their
// other tabs.
//
// A second connection, to the browser, holds every new page before it runs.
// One opened by the task's page, or by a window the task follows, gets the
// task's scope on every document request and the page scripts before its
// first request; it is closed if that cannot be done in windowSetupTime.
// Every other page is let go at once.

const (
	// windowSetupTime is how long a new window may take to be set up before
	// it is closed instead.
	windowSetupTime = 2 * time.Second
	// windowStall is how long the browser may leave the Runner unanswered
	// while it holds a new page. The Runner's own browser is then ended: a
	// page held for the Runner would otherwise stay stopped.
	windowStall = 5 * time.Second
	// windowFirstRequest is how long a window that is turned away may take to
	// ask for its page. A blank one never asks.
	windowFirstRequest = time.Second
	// maxWindows bounds the windows one task follows at a time.
	maxWindows = 4
)

// taskWindow is a window the task's page opened.
type taskWindow struct {
	target  string // target id; also its main frame's id
	session string // CDP session on the browser connection
	url     string
	ready   bool // set up and let go
	closed  bool
	refused bool // not set up: every request it makes fails
	// turned is closed once a refused window's first request has failed.
	turned     chan struct{}
	turnedOnce sync.Once
}

// taskPages is the task's page in the Runner's own browser and the windows it
// opens. It is the session's cdpClient: calls go to the page the task is on.
type taskPages struct {
	s      *session
	root   *cdpConn // the task's page
	rootID string
	watch  *cdpConn // the browser: new pages
	kill   func()
	hidden atomic.Bool // new windows are kept out of sight

	// settled counts windows that have been set up or turned away, so a
	// step that opened one stops waiting for its page to change (settle).
	settled atomic.Int64

	mu       sync.Mutex
	current  *taskWindow   // nil: the task's page
	windows  []*taskWindow // the windows followed, oldest first
	children map[string]*taskWindow
	note     string // what changed, for the next result
	// crossSite lists each page's frames from other sites (by the page's
	// target id), so the task can read them after it moves to that page.
	crossSite map[string]map[string]crossFrame
	// mainFrames lists, by each page's target id, the frame ids its own
	// Page.frameNavigated named as having no parent.
	mainFrames map[string]map[string]bool
}

// noteMainFrame records the frame of a page's own document, from its
// Page.frameNavigated.
func (p *taskPages) noteMainFrame(page string, raw json.RawMessage) {
	var d struct {
		Frame struct {
			ID       string `json:"id"`
			ParentID string `json:"parentId"`
		} `json:"frame"`
	}
	if json.Unmarshal(raw, &d) != nil || d.Frame.ParentID != "" || d.Frame.ID == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mainFrames == nil {
		p.mainFrames = map[string]map[string]bool{}
	}
	if p.mainFrames[page] == nil {
		p.mainFrames[page] = map[string]bool{}
	}
	p.mainFrames[page][d.Frame.ID] = true
}

// subframe reports whether a request's frame is known to be a frame inside
// page rather than page's own document. An empty or unknown-but-main id
// counts as the page's own: scope then applies.
func (p *taskPages) subframe(page, frame string) bool {
	if frame == "" || frame == page {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.mainFrames[page][frame]
}

// followWindows connects to the browser to follow the windows the page opens.
// Without that connection the task works as before, in its one page.
func (s *session) followWindows(ctx context.Context, proc *browserProcess, root *cdpConn) cdpClient {
	var self struct {
		TargetInfo struct {
			TargetID string `json:"targetId"`
		} `json:"targetInfo"`
	}
	if root.Call(ctx, "Target.getTargetInfo", nil, &self) != nil || self.TargetInfo.TargetID == "" {
		return root
	}
	p := &taskPages{s: s, root: root, rootID: self.TargetInfo.TargetID, kill: proc.stop, children: map[string]*taskWindow{}}
	p.hidden.Store(s.cp.Headless && !proc.headless)
	watch, e := dialCDP(ctx, proc.browserWS, p.browserEvent)
	if e != nil {
		return root
	}
	p.watch = watch
	s.pages.Store(p)
	if e := watch.Call(ctx, "Target.setAutoAttach", map[string]any{"autoAttach": true, "waitForDebuggerOnStart": true, "flatten": true}, nil); e != nil {
		s.pages.Store(nil)
		watch.Close()
		return root
	}
	return p
}

// pageEvent receives the events of the task's page connection.
func (s *session) pageEvent(sid, method string, raw json.RawMessage) {
	if p := s.pages.Load(); p != nil {
		p.rootEvent(sid, method, raw)
		return
	}
	s.onEvent(sid, method, raw)
}

func (p *taskPages) Alive() bool { return p.root.Alive() }

func (p *taskPages) Close() {
	p.s.pages.CompareAndSwap(p, nil)
	p.watch.Close()
	p.root.Close()
}

func (p *taskPages) Call(ctx context.Context, method string, params any, out any) error {
	return p.CallIn(ctx, "", method, params, out)
}

// route says where a call for sid goes: the task's page or a window.
func (p *taskPages) route(sid string) (*cdpConn, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	// A window that has closed (often during the click that closed it)
	// leaves the task on the page that opened it; follow makes that the
	// page at the start of the next call.
	if p.current == nil || p.current.closed {
		return p.root, sid
	}
	if sid == "" {
		sid = p.current.session
	}
	return p.watch, sid
}

func (p *taskPages) CallIn(ctx context.Context, sid, method string, params any, out any) error {
	conn, sid := p.route(sid)
	return conn.CallIn(ctx, sid, method, params, out)
}

func (p *taskPages) Fire(method string, params any) { p.FireIn("", method, params) }

func (p *taskPages) FireIn(sid, method string, params any) {
	conn, sid := p.route(sid)
	conn.FireIn(sid, method, params)
}

// rootEvent is an event of the task's page or one of its frames.
func (p *taskPages) rootEvent(sid, method string, raw json.RawMessage) {
	p.mu.Lock()
	onIt := p.current == nil
	p.mu.Unlock()
	if sid == "" && method == "Fetch.requestPaused" {
		// Whether a request is the page's own document is known from its
		// target, whichever page the task is on now.
		p.scoped(p.root, sid, p.rootID, raw)
		return
	}
	if sid == "" && method == "Page.frameNavigated" {
		p.noteMainFrame(p.rootID, raw)
		if !onIt {
			p.pageNavigated(raw)
		}
	}
	if method == "Target.attachedToTarget" || method == "Target.detachedFromTarget" {
		p.noteFrame(p.rootID, method, raw)
	}
	if onIt {
		p.s.onEvent(sid, method, raw)
		return
	}
	p.background(p.root, sid, p.rootID, method, raw)
}

// browserEvent is an event of the browser connection: a new page, or an event
// of a window (or of one of its frames).
func (p *taskPages) browserEvent(sid, method string, raw json.RawMessage) {
	if sid == "" {
		switch method {
		case "Target.attachedToTarget":
			p.attached(raw)
		case "Target.detachedFromTarget":
			var d struct {
				SessionID string `json:"sessionId"`
			}
			if json.Unmarshal(raw, &d) == nil {
				p.detached(d.SessionID)
			}
		}
		return
	}
	p.mu.Lock()
	w, frame := p.children[sid]
	if !frame {
		for _, x := range p.windows {
			if x.session == sid {
				w = x
			}
		}
	}
	if w != nil && !frame && method == "Target.attachedToTarget" {
		var d struct {
			SessionID string `json:"sessionId"`
		}
		if json.Unmarshal(raw, &d) == nil {
			p.children[d.SessionID] = w
		}
	}
	onIt := w != nil && w == p.current
	refused := w != nil && w.refused
	p.mu.Unlock()
	if w != nil && (method == "Target.attachedToTarget" || method == "Target.detachedFromTarget") {
		p.noteFrame(w.target, method, raw)
	}
	if w != nil && !frame && method == "Page.frameNavigated" {
		p.noteMainFrame(w.target, raw)
	}
	switch {
	case w == nil:
	case !frame && !refused && method == "Fetch.requestPaused":
		p.scoped(p.watch, sid, w.target, raw)
	case refused && method == "Fetch.requestPaused":
		var r struct {
			RequestID string `json:"requestId"`
		}
		if json.Unmarshal(raw, &r) == nil {
			go p.turnAway(w, r.RequestID)
		}
	case onIt && frame:
		p.s.onEvent(sid, method, raw)
	case onIt:
		p.s.onEvent("", method, raw)
	default:
		p.background(p.watch, sid, w.target, method, raw)
	}
}

// background keeps a page the task is not on now working as it should: its
// document requests still keep to the task's scope, frames it opens run, and
// a dialog cannot stop it.
func (p *taskPages) background(conn *cdpConn, sid, mainFrame, method string, raw json.RawMessage) {
	switch method {
	case "Fetch.requestPaused":
		p.scoped(conn, sid, mainFrame, raw)
	case "Target.attachedToTarget":
		// A frame from another site gets the page scripts before it runs,
		// as on the page the task is on (setupChild); anything else runs.
		var d struct {
			SessionID  string `json:"sessionId"`
			TargetInfo struct {
				Type string `json:"type"`
			} `json:"targetInfo"`
		}
		if json.Unmarshal(raw, &d) != nil || d.SessionID == "" {
			return
		}
		if d.TargetInfo.Type == "iframe" {
			go p.s.setupChild(conn, d.SessionID)
		} else {
			conn.FireIn(d.SessionID, "Runtime.runIfWaitingForDebugger", nil)
		}
	case "Page.javascriptDialogOpening":
		conn.FireIn(sid, "Page.handleJavaScriptDialog", map[string]any{"accept": false})
	}
}

// pageNavigated keeps the address of the task's page while the task is in a
// window, so a restart opens that page and not the window (pageHref).
func (p *taskPages) pageNavigated(raw json.RawMessage) {
	var d struct {
		Frame struct {
			ParentID string `json:"parentId"`
			URL      string `json:"url"`
		} `json:"frame"`
	}
	if json.Unmarshal(raw, &d) != nil || d.Frame.ParentID != "" {
		return
	}
	p.s.ev.Lock()
	if p.s.openerHref != "" {
		p.s.openerHref = d.Frame.URL
	}
	p.s.ev.Unlock()
}

// ours reports whether a page opened by opener belongs to the task.
func (p *taskPages) ours(opener string) bool {
	if opener == "" {
		return false
	}
	if opener == p.rootID {
		return true
	}
	for _, w := range p.windows {
		if w.target == opener && !w.closed {
			return true
		}
	}
	return false
}

// attached is a new page (or worker) in the browser, held until it is let go.
func (p *taskPages) attached(raw json.RawMessage) {
	var d struct {
		SessionID  string `json:"sessionId"`
		TargetInfo struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
			OpenerID string `json:"openerId"`
			URL      string `json:"url"`
		} `json:"targetInfo"`
	}
	if json.Unmarshal(raw, &d) != nil {
		return
	}
	t := d.TargetInfo
	p.mu.Lock()
	open := 0
	for _, w := range p.windows {
		if !w.closed {
			open++
		}
	}
	mine := t.Type == "page" && p.ours(t.OpenerID)
	var w *taskWindow
	if mine && open < maxWindows {
		w = &taskWindow{target: t.TargetID, session: d.SessionID, url: t.URL, turned: make(chan struct{})}
		p.windows = append(p.windows, w)
	}
	p.mu.Unlock()
	switch {
	case w != nil:
		go p.setUp(w)
	case mine:
		// Too many windows at once: this one is not followed.
		p.watch.Fire("Target.closeTarget", map[string]any{"targetId": t.TargetID})
	default:
		p.watch.FireIn(d.SessionID, "Runtime.runIfWaitingForDebugger", nil)
		p.watch.Fire("Target.detachFromTarget", map[string]any{"sessionId": d.SessionID})
	}
}

// setUp gives a new window the task's scope and scripts, then lets it run.
// A window that cannot be set up in time is closed; a browser that stops
// answering meanwhile is ended (windowStall).
func (p *taskPages) setUp(w *taskWindow) {
	ctx, cancel := context.WithTimeout(context.Background(), windowSetupTime)
	defer cancel()
	defer p.settled.Add(1)
	err := p.prepare(ctx, w)
	if err == nil {
		err = p.watch.CallIn(ctx, w.session, "Runtime.runIfWaitingForDebugger", nil, nil)
	}
	if err == nil {
		p.mu.Lock()
		w.ready = true
		p.mu.Unlock()
		return
	}
	// A held window is closed only after it runs: closed while held, it
	// leaves the click that opened it without an answer. It runs with every
	// request failing, so it loads nothing first.
	p.mu.Lock()
	w.closed, w.refused = true, true
	p.mu.Unlock()
	stop, done := context.WithTimeout(context.Background(), windowStall)
	defer done()
	err = p.watch.CallIn(stop, w.session, "Fetch.enable", map[string]any{"patterns": []map[string]any{{"urlPattern": "*", "requestStage": "Request"}}}, nil)
	if err == nil {
		err = p.watch.CallIn(stop, w.session, "Runtime.runIfWaitingForDebugger", nil, nil)
	}
	if err == nil {
		// Closing a window lets go of a request still held for the Runner, and
		// it can reach the site: the window closes once that request has failed.
		select {
		case <-w.turned:
		case <-time.After(windowFirstRequest):
		}
		err = p.watch.Call(stop, "Target.closeTarget", map[string]any{"targetId": w.target}, nil)
	}
	if err != nil && p.watch.Alive() {
		p.kill()
	}
}

// turnAway fails a request of a window that was not set up.
func (p *taskPages) turnAway(w *taskWindow, request string) {
	ctx, cancel := context.WithTimeout(context.Background(), windowStall)
	defer cancel()
	if windowTurnsAway != nil {
		windowTurnsAway()
	}
	_ = p.watch.CallIn(ctx, w.session, "Fetch.failRequest", map[string]any{"requestId": request, "errorReason": "BlockedByClient"}, nil)
	w.turnedOnce.Do(func() { close(w.turned) })
}

// windowSetupFails makes a window's setup fail, for tests.
var windowSetupFails func() error

// windowTurnsAway runs before a refused window's request fails, for tests.
var windowTurnsAway func()

// prepare runs the task's page setup on a window that has not run yet.
func (p *taskPages) prepare(ctx context.Context, w *taskWindow) error {
	if windowSetupFails != nil {
		if e := windowSetupFails(); e != nil {
			return e
		}
	}
	call := func(method string, params any) error {
		return p.watch.CallIn(ctx, w.session, method, params, nil)
	}
	_ = call("Runtime.addBinding", map[string]any{"name": loginBinding, "executionContextName": worldName})
	// A window is always in the browser the task follows (windows: true),
	// so this goroutine need not read s.conn, which a restart replaces.
	for _, c := range p.s.setupCallsFor(true) {
		// setUp only needs to know that it failed: the window is closed.
		if e := call(c.method, c.params); e != nil {
			return e
		}
	}
	_ = call("Page.setDownloadBehavior", map[string]any{"behavior": "deny"})
	_ = call("Emulation.setFocusEmulationEnabled", map[string]any{"enabled": true})
	if p.hidden.Load() {
		var win struct {
			WindowID int `json:"windowId"`
		}
		if p.watch.Call(ctx, "Browser.getWindowForTarget", map[string]any{"targetId": w.target}, &win) == nil {
			bounds := map[string]any{"left": offscreen, "top": 0}
			if runtime.GOOS == "darwin" {
				bounds = map[string]any{"windowState": "minimized"}
			}
			_ = p.watch.Call(ctx, "Browser.setWindowBounds", map[string]any{"windowId": win.WindowID, "bounds": bounds}, nil)
		}
	}
	return nil
}

// detached is a page let go of or closed: a window the task followed has
// closed.
func (p *taskPages) detached(sid string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, w := range p.windows {
		if w.session == sid {
			w.closed = true
			delete(p.crossSite, w.target)
		}
	}
	for child, w := range p.children {
		if w.closed {
			delete(p.children, child)
		}
	}
}
