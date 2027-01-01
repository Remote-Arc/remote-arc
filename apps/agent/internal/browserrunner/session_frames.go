// Frame and target events of the task's page: navigation of the page and its
// frames, frames in other processes, and loading.

package browserrunner

import (
	"encoding/json"
)

func (s *session) onFrameEvent(method string, raw json.RawMessage) {
	switch method {
	case "Page.frameNavigated":
		var p struct {
			Frame struct {
				ID       string `json:"id"`
				ParentID string `json:"parentId"`
				URL      string `json:"url"`
			} `json:"frame"`
		}
		if json.Unmarshal(raw, &p) == nil && p.Frame.ParentID == "" {
			s.ev.Lock()
			s.mainFrame = p.Frame.ID
			s.href = p.Frame.URL
			s.epoch++
			s.worldCtx = 0
			s.activity.opened()
			s.ev.Unlock()
		} else if p.Frame.ParentID != "" {
			s.ev.Lock()
			s.frameNavigated("", p.Frame.ID, p.Frame.ParentID, p.Frame.URL)
			s.ev.Unlock()
		}
	case "Page.frameAttached":
		var p struct {
			FrameID       string `json:"frameId"`
			ParentFrameID string `json:"parentFrameId"`
		}
		if json.Unmarshal(raw, &p) == nil {
			s.ev.Lock()
			s.frameAttached("", p.FrameID, p.ParentFrameID)
			s.ev.Unlock()
		}
	case "Page.frameDetached":
		var p struct {
			FrameID string `json:"frameId"`
			Reason  string `json:"reason"`
		}
		if json.Unmarshal(raw, &p) == nil {
			s.ev.Lock()
			s.frameDetached(p.FrameID, p.Reason)
			s.ev.Unlock()
		}
	case "Target.attachedToTarget":
		s.childAttached("", raw)
	case "Target.detachedFromTarget":
		s.childDetached(raw)
	case "Page.frameStartedLoading", "Page.frameStoppedLoading":
		var p struct {
			FrameID string `json:"frameId"`
		}
		if json.Unmarshal(raw, &p) == nil {
			s.ev.Lock()
			if p.FrameID == s.mainFrame {
				if method == "Page.frameStartedLoading" {
					s.loads++
					s.loading = true
				} else {
					s.loading = false
				}
			}
			s.ev.Unlock()
		}
	case "Page.navigatedWithinDocument":
		var p struct {
			FrameID string `json:"frameId"`
			URL     string `json:"url"`
		}
		if json.Unmarshal(raw, &p) == nil {
			s.ev.Lock()
			if p.FrameID == s.mainFrame {
				s.href = p.URL
				s.routes++
			}
			s.ev.Unlock()
		}
	}
}
