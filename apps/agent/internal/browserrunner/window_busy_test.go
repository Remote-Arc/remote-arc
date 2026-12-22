package browserrunner

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// busyBrowser stands in for the browser of a busy computer: it leaves the first
// `silent` questions about its window unanswered, and answers everything else.
type busyBrowser struct {
	silent atomic.Int32
	asked  atomic.Int32
	mu     sync.Mutex
	bounds windowBounds
}

func (b *busyBrowser) answer(message cdpMessage) (any, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch message.Method {
	case "Browser.getWindowForTarget":
		if b.asked.Add(1) <= b.silent.Load() {
			return nil, false
		}
		return map[string]any{"windowId": 1, "bounds": b.bounds}, true
	case "Browser.setWindowBounds":
		var params struct {
			Bounds json.RawMessage `json:"bounds"`
		}
		_ = json.Unmarshal(message.Params, &params)
		_ = json.Unmarshal(params.Bounds, &b.bounds)
		return map[string]any{}, true
	case "Page.createIsolatedWorld":
		return map[string]any{"executionContextId": 1}, true
	case "Runtime.evaluate":
		if strings.Contains(string(message.Params), "screen.availWidth") {
			return evaluated([]int{0, 0, 1360, 980}), true
		}
		return evaluated(map[string]any{"url": "https://example.test/form", "title": "Form"}), true
	}
	return map[string]any{}, true
}

// manager returns a Manager whose task browser is b, on a computer with a
// display and a person at it.
func (b *busyBrowser) manager(t *testing.T) *Manager {
	t.Helper()
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	t.Setenv("REMOTEARC_BROWSER_HEADLESS", "")
	t.Setenv("DISPLAY", ":synthetic")
	b.bounds = windowBounds{Left: offscreen, Width: 1280, Height: 900, WindowState: "normal"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/list" {
			_ = json.NewEncoder(w).Encode([]map[string]any{{"type": "page", "url": "about:blank", "webSocketDebuggerUrl": "ws://" + r.Host + "/page"}})
			return
		}
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			var message cdpMessage
			if ws.ReadJSON(&message) != nil {
				return
			}
			if result, ok := b.answer(message); ok && ws.WriteJSON(map[string]any{"id": message.ID, "result": result}) != nil {
				return
			}
		}
	}))
	t.Cleanup(server.Close)
	port := server.Listener.Addr().(*net.TCPAddr).Port
	profile := t.TempDir()
	m := New()
	m.userPresent = func() bool { return true }
	m.findBrowser = func() (string, error) { return "synthetic-browser", nil }
	m.launchBrowser = func(context.Context, string, string, bool) (*browserProcess, error) {
		return &browserProcess{port: port, browserWS: strings.Replace(server.URL, "http", "ws", 1) + "/browser", profileDir: profile}, nil
	}
	t.Cleanup(m.Close)
	return m
}

func (b *busyBrowser) start(t *testing.T, m *Manager, args map[string]any) map[string]any {
	t.Helper()
	call := map[string]any{"task_id": "busy", "allowed_origins": []string{"https://example.test"}}
	for name, value := range args {
		call[name] = value
	}
	out, err := m.Call(context.Background(), "browser_runner_start", call, protocol.Policy{})
	if err != nil {
		t.Fatalf("a busy computer failed the task: %v", err)
	}
	return out.(map[string]any)
}

// A window that answers late is still found, and one that never answers does not
// hold the task up for long.
func TestFindingTheWindowTriesAgainWithinALimit(t *testing.T) {
	for _, tc := range []struct {
		silent, asked int32
		found         bool
	}{{0, 1, true}, {2, 3, true}, {1000, 3, false}} {
		b := &busyBrowser{}
		b.silent.Store(tc.silent)
		m := b.manager(t)
		b.start(t, m, map[string]any{"headless": true})
		s, _ := m.get("busy")
		b.asked.Store(0)
		started := time.Now()
		_, _, err := s.findWindow(context.Background())
		if took := time.Since(started); (err == nil) != tc.found || b.asked.Load() != tc.asked || took > 3*time.Second {
			t.Errorf("silent %d times: found=%v asked=%d in %s", tc.silent, err == nil, b.asked.Load(), took)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b := &busyBrowser{}
	m := b.manager(t)
	b.start(t, m, map[string]any{"headless": true})
	s, _ := m.get("busy")
	if _, _, err := s.findWindow(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled call went on: %v", err)
	}
}

// The task goes on when its window cannot be shown, and nobody is told that it
// can be seen.
func TestStartGoesOnWithoutAWindowItCannotShow(t *testing.T) {
	b := &busyBrowser{}
	b.silent.Store(1000)
	m := b.manager(t)
	out := b.start(t, m, map[string]any{"headless": false})
	if window, _ := out["window"].(string); !strings.HasPrefix(window, "not on screen") || !strings.Contains(window, "headless=false") {
		t.Fatalf("the AI is told that the window is: %q", window)
	}
	if out["url"] != "https://example.test/form" {
		t.Fatalf("the task does not work on: %v", out)
	}
	if runtime.GOOS == "windows" {
		return // a window without a native one behind it is never on screen there
	}
	// Asked for again, on a computer that is no longer busy, it is shown.
	b.asked.Store(1000)
	if out = b.start(t, m, map[string]any{"headless": false}); out["window"] != "on screen" {
		t.Fatalf("shown at last, the window is: %q", out["window"])
	}
}

// A task that waits for the person never counts a window as delivered that was
// not, so the next look at the page raises it.
func TestAWindowTheUserNeedsIsNotCountedAsShown(t *testing.T) {
	b := &busyBrowser{}
	m := b.manager(t)
	b.start(t, m, map[string]any{"headless": true})
	s, _ := m.get("busy")
	s.cp.State, s.cp.AttentionID, s.cp.AttentionKind, s.cp.Headless = StateNeedsUser, "episode", "sign_in", false
	s.cp.NeedsUser = "The page needs the user (password)."
	s.conn.Close()
	b.asked.Store(0)
	b.silent.Store(1000)
	out := b.start(t, m, nil)
	if window, _ := out["window"].(string); !strings.HasPrefix(window, "not on screen") {
		t.Errorf("the AI is told that the window is: %q", window)
	}
	if s.cp.State != StateNeedsUser || s.cp.AttentionShown || s.cp.AttentionPresented || s.shownForUser {
		t.Errorf("counted as shown: state=%s shown=%v presented=%v for user=%v", s.cp.State, s.cp.AttentionShown, s.cp.AttentionPresented, s.shownForUser)
	}
	if n := strings.Count(s.cp.NeedsUser, "could not be raised"); n != 1 {
		t.Errorf("says %d times that the window could not be raised: %q", n, s.cp.NeedsUser)
	}
	if runtime.GOOS == "windows" {
		return
	}
	b.asked.Store(1000)
	s.showAttention(context.Background())
	if !s.cp.AttentionShown {
		t.Error("the window was not raised once the computer answered")
	}
}
