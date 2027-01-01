// Network events of the task's page: the task's scope on every document
// request, and the requests that say whether the page is still busy.

package browserrunner

import (
	"encoding/json"
	"time"
)

func (s *session) onNetworkEvent(method string, raw json.RawMessage) {
	switch method {
	case "Fetch.requestPaused":
		var p struct {
			RequestID string `json:"requestId"`
			FrameID   string `json:"frameId"`
			Request   struct {
				URL string `json:"url"`
			} `json:"request"`
		}
		if json.Unmarshal(raw, &p) != nil {
			return
		}
		s.ev.Lock()
		// Scope governs where the task goes (the top-level page). Embedded
		// frames from other sites may load, but are never read or acted on.
		subframe := s.mainFrame != "" && p.FrameID != "" && p.FrameID != s.mainFrame
		allowed := subframe || s.scope.Allows(p.Request.URL)
		if !allowed {
			s.blocked = append(s.blocked, Blocked{At: stamp(s.m.now()), Origin: originOf(p.Request.URL), Reason: "outside allowed_origins"})
		}
		s.ev.Unlock()
		if allowed {
			s.conn.Fire("Fetch.continueRequest", map[string]any{"requestId": p.RequestID})
		} else {
			s.conn.Fire("Fetch.failRequest", map[string]any{"requestId": p.RequestID, "errorReason": "BlockedByClient"})
		}
	case "Network.requestWillBeSent":
		// Only the page's own data requests say whether an action is still
		// being processed; images, media and scripts do not.
		var p struct {
			RequestID string `json:"requestId"`
			Type      string `json:"type"`
		}
		if json.Unmarshal(raw, &p) != nil {
			break
		}
		data := p.Type == "XHR" || p.Type == "Fetch"
		// Anything that can carry data off the page counts as sent; passive
		// loads (images, scripts, styles, fonts, media) do not.
		if !data && p.Type != "Ping" && p.Type != "EventSource" && p.Type != "Document" {
			break
		}
		now := time.Now()
		s.ev.Lock()
		if data {
			if s.requests == nil {
				s.requests = map[string]time.Time{}
			}
			if _, redirect := s.requests[p.RequestID]; !redirect {
				s.requests[p.RequestID] = now
			}
		}
		s.lastRequest = now
		s.ev.Unlock()
	case "Network.webSocketFrameSent":
		s.ev.Lock()
		s.lastRequest = time.Now()
		s.ev.Unlock()
	case "Network.loadingFinished", "Network.loadingFailed":
		var p struct {
			RequestID string `json:"requestId"`
		}
		if json.Unmarshal(raw, &p) == nil {
			s.ev.Lock()
			delete(s.requests, p.RequestID)
			s.ev.Unlock()
		}
	}
}
