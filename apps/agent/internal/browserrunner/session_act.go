// Acting on the page: clicks, typing, keys and the other browser_runner_act actions.

package browserrunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

var keys = map[string]struct {
	code string
	vk   int
	text string
}{
	"Enter":     {"Enter", 13, "\r"},
	"Tab":       {"Tab", 9, ""},
	"Escape":    {"Escape", 27, ""},
	"ArrowDown": {"ArrowDown", 40, ""},
	"ArrowUp":   {"ArrowUp", 38, ""},
	"Space":     {"Space", 32, " "},
}

type actRequest struct {
	SnapshotID string
	Ref        string
	Action     string
	Value      string
	HasValue   bool
	Effect     string
	Key        string
	SecretPart string // vault username or password (fill_secret), or a sign-in card's password or code
}

// act performs one input action. dispatched reports whether any input may
// have reached the page, which decides between not_dispatched and unknown.
func (s *session) act(ctx context.Context, a actRequest) (result map[string]any, dispatched bool, err error) {
	ref := map[string]any{"snapshot_id": a.SnapshotID, "ref": a.Ref, "action": a.Action, "allow_codes": s.codesAllowed(s.currentHref()), "allow_captcha": s.captchaAllowed(), "secret_part": a.SecretPart}
	result = map[string]any{"action": a.Action}
	frameID, e := s.refFrame(a.Ref)
	if e != nil {
		return nil, false, e
	}
	if e := s.checkAuthRef(a.Ref); e != nil {
		return nil, false, e
	}
	if frameID != "" {
		if f, ok := s.frameByID(frameID); ok {
			ref["allow_codes"] = s.codesAllowed(f.url)
		}
	}
	if frameID != "" {
		result["frame"] = a.Ref[:strings.IndexByte(a.Ref, 'e')]
	}
	switch a.Action {
	case "click":
		s.ev.Lock()
		startLoads, startEpoch := s.loads, s.epoch
		s.ev.Unlock()
		r, e := s.helperIn(ctx, frameID, "locate", ref, true)
		tracePhase(ctx, "locate")
		if e != nil {
			return nil, false, e
		}
		var loc struct {
			X, Y      float64
			Reachable bool
			Label     string
		}
		_ = json.Unmarshal(r.Result.Value, &loc)
		result["label"] = loc.Label
		minimized := false
		if s.hasWindow() {
			if _, b, e := s.window(ctx); e != nil {
				return nil, false, e
			} else if b.WindowState == "minimized" {
				// A minimized window can discard mouse input. Choose one exact
				// element click before dispatch, rather than trying a mouse click
				// and risking a second final submit as a fallback.
				minimized, loc.Reachable = true, false
			}
			tracePhase(ctx, "window")
		}
		if frameID != "" {
			// Aim at the element through the frame's position in the page;
			// if that cannot be measured, click the element directly.
			if ox, oy, ok := s.frameOffset(ctx, frameID); ok {
				loc.X, loc.Y = loc.X+ox, loc.Y+oy
			} else {
				loc.Reachable = false
			}
		}
		if loc.Reachable {
			_, _ = s.helperIn(ctx, frameID, "arm_click", ref, true)
			tracePhase(ctx, "arm_click")
			for i, t := range []string{"mouseMoved", "mousePressed", "mouseReleased"} {
				p := map[string]any{"type": t, "x": loc.X, "y": loc.Y, "button": "left", "clickCount": 1}
				if t == "mouseMoved" {
					p = map[string]any{"type": t, "x": loc.X, "y": loc.Y}
				}
				if i == 1 {
					dispatched = true
				}
				e := s.conn.Call(ctx, "Input.dispatchMouseEvent", p, nil)
				tracePhase(ctx, t)
				if i == 1 && errors.Is(e, errClosed) {
					return nil, false, errStale
				}
				if i > 0 && s.closedOn(e) {
					break
				}
				if e != nil {
					return nil, dispatched, e
				}
			}
			// If the page navigated, the click clearly landed. Otherwise make
			// sure the trusted click reached the element; a throttled or
			// covered window can swallow synthetic mouse input.
			s.ev.Lock()
			moved := s.loads != startLoads || s.epoch != startEpoch
			s.ev.Unlock()
			if !moved && !s.windowClosed() {
				r, e := s.helperIn(ctx, frameID, "click_seen", ref, true)
				tracePhase(ctx, "click_seen")
				if e == nil && string(r.Result.Value) == "false" {
					if a.Effect == "submit" {
						// Never risk a second submit: report and let the
						// caller inspect the page first.
						result["note"] = "the click may not have reached the element; take a snapshot before deciding anything"
					} else {
						if _, e := s.helperIn(ctx, frameID, "jsclick", ref, true); e != nil {
							return nil, true, e
						}
						result["note"] = "the mouse click did not reach the element; a direct element click was used"
					}
				}
			}
		} else {
			// Covered by an overlay (cookie banner, sticky header): fall back
			// to a DOM click on the exact element the model chose.
			dispatched = true
			if e := s.tracedJSClick(ctx, frameID, ref, minimized); e != nil {
				return nil, true, e
			}
			if minimized {
				result["note"] = "the task window is minimized; a direct element click was used"
			} else {
				result["note"] = "element was covered; a direct element click was used"
			}
		}
	case "fill":
		if !a.HasValue {
			return nil, false, errors.New("fill requires value.")
		}
		r, e := s.helperIn(ctx, frameID, "locate", ref, true)
		if e != nil {
			return nil, false, e
		}
		var loc struct{ Label string }
		_ = json.Unmarshal(r.Result.Value, &loc)
		result["label"] = loc.Label
		if _, e := s.helperIn(ctx, frameID, "prepare_fill", ref, true); e != nil {
			return nil, false, e
		}
		dispatched = true
		if a.Value == "" {
			if e := s.conn.Call(ctx, "Input.dispatchKeyEvent", map[string]any{"type": "rawKeyDown", "key": "Delete", "code": "Delete", "windowsVirtualKeyCode": 46}, nil); e != nil {
				return nil, true, e
			}
		} else if e := s.conn.Call(ctx, "Input.insertText", map[string]any{"text": a.Value}, nil); e != nil {
			return nil, true, e
		}
		fin := map[string]any{"snapshot_id": a.SnapshotID, "ref": a.Ref, "value": a.Value}
		r, e = s.helperIn(ctx, frameID, "finish_fill", fin, true)
		if e != nil {
			return nil, true, e
		}
		var f struct {
			Matched   bool `json:"matched"`
			Length    int  `json:"length"`
			MaxLength *int `json:"maxlength"`
		}
		_ = json.Unmarshal(r.Result.Value, &f)
		result["value_length"] = f.Length
		if !f.Matched {
			msg := "FILL_MISMATCH: the field did not keep the requested value"
			if f.MaxLength != nil {
				msg += fmt.Sprintf(" (maxlength %d)", *f.MaxLength)
			}
			return nil, true, errors.New(msg + ". Take a new snapshot to see what the page accepted.")
		}
	case "select":
		if !a.HasValue {
			return nil, false, errors.New("select requires value (option value or visible label).")
		}
		dispatched = true
		r, e := s.helperIn(ctx, frameID, "select", map[string]any{"snapshot_id": a.SnapshotID, "ref": a.Ref, "value": a.Value}, true)
		if e != nil {
			return nil, !strings.HasPrefix(e.Error(), "STALE_REF") && !strings.HasPrefix(e.Error(), "NO_OPTION") && !strings.HasPrefix(e.Error(), "WRONG_ACTION"), e
		}
		var sel map[string]any
		_ = json.Unmarshal(r.Result.Value, &sel)
		result["selected"] = sel["selected"]
		if l, ok := sel["label"].(string); ok {
			result["label"] = l
		}
	case "check", "uncheck":
		dispatched = true
		r, e := s.helperIn(ctx, frameID, "check", map[string]any{"snapshot_id": a.SnapshotID, "ref": a.Ref, "checked": a.Action == "check"}, true)
		if e != nil {
			return nil, !strings.HasPrefix(e.Error(), "STALE_REF") && !strings.HasPrefix(e.Error(), "WRONG_ACTION"), e
		}
		var c map[string]any
		_ = json.Unmarshal(r.Result.Value, &c)
		result["checked"] = c["checked"]
		if l, ok := c["label"].(string); ok {
			result["label"] = l
		}
	case "press":
		k, ok := keys[a.Key]
		if !ok {
			return nil, false, errors.New("press key must be one of Enter, Tab, Escape, ArrowDown, ArrowUp, Space.")
		}
		if a.Ref == "" {
			if _, e := s.helper(ctx, "guard_key_focus", nil, true); e != nil {
				return nil, false, e
			}
		}
		if a.Ref != "" {
			if _, e := s.helperIn(ctx, frameID, "focus", ref, true); e != nil {
				return nil, false, e
			}
		}
		dispatched = true
		down := map[string]any{"type": "rawKeyDown", "key": a.Key, "code": k.code, "windowsVirtualKeyCode": k.vk}
		if k.text != "" {
			down = map[string]any{"type": "keyDown", "key": strings.Replace(a.Key, "Space", " ", 1), "code": k.code, "windowsVirtualKeyCode": k.vk, "text": k.text}
		}
		e := s.conn.Call(ctx, "Input.dispatchKeyEvent", down, nil)
		if errors.Is(e, errClosed) {
			return nil, false, errStale
		}
		if e == nil {
			e = s.conn.Call(ctx, "Input.dispatchKeyEvent", map[string]any{"type": "keyUp", "key": a.Key, "code": k.code, "windowsVirtualKeyCode": k.vk}, nil)
		}
		if e != nil && !s.closedOn(e) {
			return nil, true, e
		}
		result["key"] = a.Key
	default:
		return nil, false, errors.New("action must be click, fill, select, check, uncheck, press, navigate, upload, wait or fill_form.")
	}
	return result, dispatched, nil
}
