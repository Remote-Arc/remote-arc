package browserrunner

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

//go:embed page.js
var pageSource string

// The formatted file is a function expression statement. Callers compose it
// into evaluations, so remove its statement terminator before adding arguments.
var pageJS = strings.TrimSuffix(strings.TrimSpace(pageSource), ";")

const worldName = "remotearc_browser_runner"

// session is one delegated browser task. All tool calls on a session are
// serialized by mu; CDP events arrive on another goroutine and only touch the
// fields guarded by ev.
type session struct {
	mu                sync.Mutex
	m                 *Manager
	cp                *Checkpoint
	auth              protocol.BrowserAuth
	scope             scope
	proc              *browserProcess
	conn              cdpClient
	pages             atomic.Pointer[taskPages] // the page and its windows, in the Runner's own browser
	openerHref        string                    // guarded by ev: the task's page's address while it is in a window
	lastUsed          time.Time
	pendingLaunch     *browserStartup // guarded by mu; result published by done
	starting          atomic.Bool     // admission/status can read without the session lock
	startReservations atomic.Int32    // starts admitted before acquiring mu

	ev           sync.Mutex
	mainFrame    string
	worldCtx     int
	epoch        int
	loads        int                  // main-frame loads started; moves before a navigation commits
	loading      bool                 // main frame is loading (including blocked attempts)
	routes       int                  // same-document navigations (pushState, hash) of the main frame
	requests     map[string]time.Time // page XHR/fetch requests in flight, by request id
	lastRequest  time.Time            // when the page last sent anything that can carry data
	flushedEpoch int
	href         string
	submitting   bool
	dialogs      []string
	blocked      []Blocked

	frames   map[string]*frameInfo // child frames, guarded by ev
	frameSeq int

	// identifiers remembers the username sent on each site's first sign-in
	// step, for a password page that asks for it alone. Guarded by ev.
	identifiers map[string]identifier
	// savedLogin names a sign-in saved to the vault since the last tool
	// result, to report it. Guarded by ev.
	savedLogin string
	// cardSentAt is when a sign-in card last sent the site's form: what it
	// sends is the card's, not the person's typing. Guarded by ev.
	cardSentAt time.Time

	// unsent remembers, per submit key, the page state at a click that sent
	// nothing, so a retry can prove nothing has been sent since.
	unsent map[string]navMark

	// shownForUser: the window was brought on screen for the user to act
	// in; it goes back out of sight when the AI continues.
	shownForUser      bool
	notShown          bool      // a window was asked for and is not confirmed on screen
	viewUntil         time.Time // guarded by ev
	viewActive        bool
	viewConn          cdpClient
	lastViewFrame     time.Time
	viewStarted       time.Time
	viewError         string             // diagnostic only; never contains a frame
	viewCaptureCancel context.CancelFunc // guarded by ev; at most one viewport capture
	viewCaptureID     uint64
	networkRequests   map[string]bool
	networkChanged    time.Time
	activity          pageActivity // guarded by ev; what the page has asked for and shown
	late              lateWatch    // the look-out kept after a step has returned

	snapshotID                 string
	snapshotEpoch, snapshotSeq int
	snapFrames                 map[string]string // ref prefix (f1, f2...) -> frame id for the latest snapshot
	snapWords                  map[string]asRead // ref -> what it said in the latest snapshot
}

func (s *session) live() bool { return s.conn != nil && s.conn.Alive() }

func (s *session) onEvent(cdpSession, method string, raw json.RawMessage) {
	s.noteTraffic(cdpSession, method, raw)
	if cdpSession != "" {
		s.onChildEvent(cdpSession, method, raw)
		return
	}
	switch method {
	case "Page.screencastFrame":
		s.onViewFrame(raw)
	case "Fetch.requestPaused", "Network.requestWillBeSent", "Network.webSocketFrameSent", "Network.loadingFinished", "Network.loadingFailed":
		s.onNetworkEvent(method, raw)
	case "Page.frameNavigated", "Page.frameAttached", "Page.frameDetached", "Target.attachedToTarget", "Target.detachedFromTarget", "Page.frameStartedLoading", "Page.frameStoppedLoading", "Page.navigatedWithinDocument":
		s.onFrameEvent(method, raw)
	case "Runtime.executionContextCreated":
		var p struct {
			Context struct {
				ID      int    `json:"id"`
				Name    string `json:"name"`
				AuxData struct {
					FrameID string `json:"frameId"`
				} `json:"auxData"`
			} `json:"context"`
		}
		if json.Unmarshal(raw, &p) == nil && p.Context.Name == worldName {
			s.ev.Lock()
			if p.Context.AuxData.FrameID == s.mainFrame {
				s.worldCtx = p.Context.ID
			} else if f := s.frames[p.Context.AuxData.FrameID]; f != nil && f.session == "" {
				f.world = p.Context.ID
			}
			s.ev.Unlock()
		}
	case "Runtime.executionContextsCleared":
		s.ev.Lock()
		s.worldCtx = 0
		s.clearWorlds("")
		s.ev.Unlock()
	case "Runtime.bindingCalled":
		var p struct {
			Name    string `json:"name"`
			Payload string `json:"payload"`
		}
		if json.Unmarshal(raw, &p) == nil && p.Name == loginBinding {
			go s.loginSent(p.Payload)
		}
	case "Page.javascriptDialogOpening":
		s.onDialog("", raw)
	}
}

func (s *session) onDialog(cdpSession string, raw json.RawMessage) {
	var p struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &p) != nil {
		return
	}
	s.ev.Lock()
	accept := p.Type == "alert" || p.Type == "beforeunload" || (p.Type == "confirm" && s.submitting)
	verb := "dismissed"
	if accept {
		verb = "accepted"
	}
	s.dialogs = append(s.dialogs, fmt.Sprintf("%s %s: %s", verb, p.Type, clip(p.Message, 160)))
	s.ev.Unlock()
	s.conn.FireIn(cdpSession, "Page.handleJavaScriptDialog", map[string]any{"accept": accept})
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > n {
		return string([]rune(s)[:n-1]) + "…"
	}
	return s
}
