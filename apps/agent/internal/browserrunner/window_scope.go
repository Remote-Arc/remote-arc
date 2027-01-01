package browserrunner

import "encoding/json"

// What a page the task follows is made of, so that its requests keep to the
// task's sites: each page's own document frames, and its frames from other
// sites.

// crossFrame is a frame from another site, in its own CDP session.
type crossFrame struct {
	target, session, url string
}

// noteFrame records the frames from other sites of page as they come and go.
func (p *taskPages) noteFrame(page, method string, raw json.RawMessage) {
	var d struct {
		SessionID  string `json:"sessionId"`
		TargetInfo struct {
			TargetID string `json:"targetId"`
			Type     string `json:"type"`
			URL      string `json:"url"`
		} `json:"targetInfo"`
	}
	if json.Unmarshal(raw, &d) != nil || d.SessionID == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case method == "Target.attachedToTarget" && d.TargetInfo.Type == "iframe":
		if p.crossSite == nil {
			p.crossSite = map[string]map[string]crossFrame{}
		}
		if p.crossSite[page] == nil {
			p.crossSite[page] = map[string]crossFrame{}
		}
		p.crossSite[page][d.SessionID] = crossFrame{d.TargetInfo.TargetID, d.SessionID, d.TargetInfo.URL}
	case method == "Target.detachedFromTarget":
		delete(p.crossSite[page], d.SessionID)
	}
}

// scoped lets a paused request go on or fails it. A request of a page's main
// frame, named by the page's own target, keeps to the task's sites; frames
// from other sites may load, but are never read or acted on.
func (p *taskPages) scoped(conn *cdpConn, sid, page string, raw json.RawMessage) {
	var r struct {
		RequestID string `json:"requestId"`
		FrameID   string `json:"frameId"`
		Request   struct {
			URL string `json:"url"`
		} `json:"request"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return
	}
	s := p.s
	sub := p.subframe(page, r.FrameID)
	s.ev.Lock()
	allowed := sub || s.scope.Allows(r.Request.URL)
	if !allowed {
		s.blocked = append(s.blocked, Blocked{At: stamp(s.m.now()), Origin: originOf(r.Request.URL), Reason: "outside allowed_origins"})
	}
	s.ev.Unlock()
	if allowed {
		conn.FireIn(sid, "Fetch.continueRequest", map[string]any{"requestId": r.RequestID})
	} else {
		conn.FireIn(sid, "Fetch.failRequest", map[string]any{"requestId": r.RequestID, "errorReason": "BlockedByClient"})
	}
}
