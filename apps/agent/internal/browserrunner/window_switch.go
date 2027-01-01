package browserrunner

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// The task's side of sign-in windows (window_follow.go): moving to a window
// and back at the start of a call, and saying so in results.

// follow moves the task to a window or back (followWindow), and keeps a
// hidden task window out of sight.
func (s *session) follow(ctx context.Context) {
	s.followWindow(ctx)
	s.keepHidden(ctx)
}

// followWindow moves the task to the newest open window, or back to the page that
// opened the windows when they have closed. It runs at the start of a call,
// so a step never changes page halfway through.
func (s *session) followWindow(ctx context.Context) {
	p := s.pages.Load()
	if p == nil || s.conn != cdpClient(p) {
		return
	}
	p.hidden.Store(s.cp.Headless && s.hasWindow())
	p.mu.Lock()
	var next *taskWindow
	kept := p.windows[:0]
	for _, w := range p.windows {
		if !w.closed {
			kept = append(kept, w)
			if w.ready {
				next = w
			}
		}
	}
	p.windows = kept
	if next == p.current {
		p.mu.Unlock()
		return
	}
	from := p.current
	// The page the task leaves, to stop its pictures for the live view.
	leaving, leavingSession := p.root, ""
	if from != nil {
		leaving, leavingSession = p.watch, from.session
	}
	p.current = next
	p.mu.Unlock()
	s.ev.Lock()
	switch {
	case next == nil:
		s.openerHref = ""
	case from == nil:
		s.openerHref = s.href
	}
	if s.viewActive {
		// The live view moves with the task: serviceView starts the
		// pictures again on the page it moves to.
		leaving.FireIn(leavingSession, "Page.stopScreencast", nil)
		s.viewActive = false
		s.cancelViewCapture()
	}
	s.worldCtx, s.mainFrame, s.href = 0, "", ""
	s.epoch++
	s.loading = false
	s.frames = map[string]*frameInfo{}
	s.requests = map[string]time.Time{}
	s.networkRequests = map[string]bool{}
	s.networkChanged = time.Now()
	s.activity = pageActivity{}
	s.ev.Unlock()
	s.snapFrames = nil
	var tree struct {
		FrameTree struct {
			Frame struct {
				ID  string `json:"id"`
				URL string `json:"url"`
			} `json:"frame"`
		} `json:"frameTree"`
	}
	if s.conn.Call(ctx, "Page.getFrameTree", nil, &tree) == nil {
		s.ev.Lock()
		s.mainFrame, s.href = tree.FrameTree.Frame.ID, tree.FrameTree.Frame.URL
		s.ev.Unlock()
	}
	page := p.rootID
	if next != nil {
		page = next.target
	}
	s.adoptFrames(ctx, p, page)
	_, _ = s.evaluateMain(ctx, s.installScript())
	_, _ = s.helper(ctx, "watch_logins", nil, true)
	where := safeURL(s.currentHref())
	p.mu.Lock()
	if next != nil {
		p.note = "A window the page opened (" + where + ") is now the page this task works in; earlier refs are stale. When it closes, the task goes back to the page that opened it."
	} else if from != nil {
		p.note = "The window the page opened has closed; the task is back on " + where + ". Earlier refs are stale."
	}
	p.mu.Unlock()
}

// adoptFrames learns the frames of the page the task has moved to, which
// loaded while the task was elsewhere: its own frames from the frame tree,
// and its frames from other sites as they were recorded (noteFrame), already
// set up before they ran.
func (s *session) adoptFrames(ctx context.Context, p *taskPages, page string) {
	type node struct {
		Frame struct {
			ID       string `json:"id"`
			ParentID string `json:"parentId"`
			URL      string `json:"url"`
		} `json:"frame"`
		ChildFrames []json.RawMessage `json:"childFrames"`
	}
	var tree struct {
		FrameTree json.RawMessage `json:"frameTree"`
	}
	if s.conn.Call(ctx, "Page.getFrameTree", nil, &tree) == nil {
		var walk func(raw json.RawMessage, depth int)
		walk = func(raw json.RawMessage, depth int) {
			var n node
			if json.Unmarshal(raw, &n) != nil || depth > maxFrameDepth+1 {
				return
			}
			if n.Frame.ParentID != "" {
				s.ev.Lock()
				s.frameNavigated("", n.Frame.ID, n.Frame.ParentID, n.Frame.URL)
				s.ev.Unlock()
			}
			for _, c := range n.ChildFrames {
				walk(c, depth+1)
			}
		}
		walk(tree.FrameTree, 0)
	}
	p.mu.Lock()
	cross := make([]crossFrame, 0, len(p.crossSite[page]))
	for _, f := range p.crossSite[page] {
		cross = append(cross, f)
	}
	p.mu.Unlock()
	// Where each has gone since it was attached, before it loaded.
	for i, f := range cross {
		var own struct {
			FrameTree struct {
				Frame struct {
					URL string `json:"url"`
				} `json:"frame"`
			} `json:"frameTree"`
		}
		if s.conn.CallIn(ctx, f.session, "Page.getFrameTree", nil, &own) == nil {
			cross[i].url = own.FrameTree.Frame.URL
		}
	}
	s.ev.Lock()
	for _, f := range cross {
		s.frameAttached(f.session, f.target, "")
		if cur := s.frames[f.target]; cur != nil {
			cur.session, cur.url, cur.world = f.session, f.url, 0
		}
	}
	s.ev.Unlock()
}

// windowNotes says, once, that the task has moved to or from a window, or
// that a window has opened that the next call will work in.
func (s *session) windowNotes(out map[string]any) map[string]any {
	p := s.pages.Load()
	if p == nil {
		return out
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.note != "" {
		out["window"], p.note = p.note, ""
		return out
	}
	newer := p.current == nil
	for _, w := range p.windows {
		if newer && w.ready && !w.closed {
			out["window"] = "The page opened a window (for example to sign in). The next call works in it."
		}
		newer = newer || w == p.current
	}
	return out
}

// installScript sets up the page's own world. Sign-in windows open only
// where the task follows them.
func (s *session) installScript() string {
	return installScriptFor(s.followsWindows())
}

// followsWindows reports whether the task's connection follows the windows
// its page opens. It reads s.conn, so only the task's own steps call it.
func (s *session) followsWindows() bool {
	p := s.pages.Load()
	return p != nil && s.conn == cdpClient(p)
}

func installScriptFor(windows bool) string {
	return pageJS + fmt.Sprintf(`("install", {"windows": %t})`, windows)
}

// windowsSettled counts the windows the task's pages opened that have been set
// up or turned away; settle stops waiting when it changes.
func (s *session) windowsSettled() int64 {
	if p := s.pages.Load(); p != nil {
		return p.settled.Load()
	}
	return 0
}

// pageHref is the address of the task's own page: the one that opened the
// window while the task works in a window, which is where a restart begins.
func (s *session) pageHref() string {
	s.ev.Lock()
	defer s.ev.Unlock()
	if s.openerHref != "" {
		return s.openerHref
	}
	return s.href
}

// windowClosed reports whether the window the task is in has closed.
func (s *session) windowClosed() bool {
	p := s.pages.Load()
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.current != nil && p.current.closed
}
