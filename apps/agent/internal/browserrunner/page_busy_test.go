package browserrunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// startingBrowser stands in for a browser that has just started on a busy
// computer: it leaves the first questions of each kind without an answer.
type startingBrowser struct {
	silentLists, silentCreates int32 // questions left unanswered
	refusedPages               int32 // connections to the page turned away
	createsUnseen              bool  // an unanswered createTarget still opens the page

	lists, creates, dials, closes atomic.Int32
	mu                            sync.Mutex
	pages                         []string
	server                        *httptest.Server
	hang                          chan struct{}
}

func (b *startingBrowser) open(name string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.pages = append(b.pages, name)
}

func (b *startingBrowser) opened() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.pages)
}

func (b *startingBrowser) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.URL.Path == "/json/list":
		if b.lists.Add(1) <= b.silentLists {
			select {
			case <-b.hang:
			case <-r.Context().Done():
			}
			return
		}
		b.mu.Lock()
		defer b.mu.Unlock()
		targets := []map[string]any{}
		for _, name := range b.pages {
			targets = append(targets, map[string]any{"type": "page", "url": "about:blank", "webSocketDebuggerUrl": "ws://" + r.Host + "/page/" + name})
		}
		_ = json.NewEncoder(w).Encode(targets)
		return
	case strings.HasPrefix(r.URL.Path, "/page/") && b.dials.Add(1) <= b.refusedPages:
		http.Error(w, "busy", http.StatusServiceUnavailable)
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
		var result any = map[string]any{}
		switch message.Method {
		case "Target.createTarget":
			n := b.creates.Add(1)
			name := fmt.Sprint("made-", n)
			if n <= b.silentCreates {
				if b.createsUnseen {
					b.open(name)
				}
				continue
			}
			b.open(name)
			result = map[string]any{"targetId": name}
		case "Browser.close":
			b.closes.Add(1)
		case "Runtime.evaluate":
			result = evaluated(map[string]any{"url": "https://example.test/form", "title": "Form"})
		case "Page.createIsolatedWorld":
			result = map[string]any{"executionContextId": 1}
		}
		if ws.WriteJSON(map[string]any{"id": message.ID, "result": result}) != nil {
			return
		}
	}
}

// process serves b as a browser that was launched. Questions are given up after
// a moment here, not after seconds.
func (b *startingBrowser) process(t *testing.T) *browserProcess {
	t.Helper()
	b.hang = make(chan struct{})
	b.server = httptest.NewServer(b)
	usual := loopback
	loopback = &http.Client{Timeout: 100 * time.Millisecond, Transport: &http.Transport{Proxy: nil}}
	t.Cleanup(func() {
		loopback = usual
		close(b.hang)
		b.server.CloseClientConnections()
		b.server.Close()
	})
	return &browserProcess{
		port:       b.server.Listener.Addr().(*net.TCPAddr).Port,
		browserWS:  "ws" + strings.TrimPrefix(b.server.URL, "http") + "/browser",
		profileDir: t.TempDir(), headless: true, exited: make(chan struct{}),
	}
}

// startTask starts a task in that browser the way an AI does.
func startTask(t *testing.T, proc *browserProcess) (*Manager, func() (map[string]any, error), *atomic.Int32) {
	t.Helper()
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	m := New()
	m.findBrowser = func() (string, error) { return "synthetic-browser", nil }
	var launches atomic.Int32
	m.launchBrowser = func(context.Context, string, string, bool) (*browserProcess, error) {
		launches.Add(1)
		return proc, nil
	}
	t.Cleanup(m.Close)
	return m, func() (map[string]any, error) {
		out, err := m.Call(context.Background(), "browser_runner_start", map[string]any{"task_id": "busy-start", "allowed_origins": []string{"https://example.test"}}, protocol.Policy{})
		result, _ := out.(map[string]any)
		return result, err
	}, &launches
}

func TestABrowserThatAnswersLateStillStartsTheTask(t *testing.T) {
	for _, tc := range []struct {
		name           string
		browser        *startingBrowser
		pages, creates int
	}{
		{"which pages it has", &startingBrowser{silentLists: 3, pages: []string{"first"}}, 1, 0},
		{"a new page", &startingBrowser{silentCreates: 2}, 1, 3},
		{"a new page it opened without saying so", &startingBrowser{silentCreates: 1, createsUnseen: true}, 1, 1},
		{"the connection to the page", &startingBrowser{refusedPages: 2, pages: []string{"first"}}, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, start, launches := startTask(t, tc.browser.process(t))
			out, err := start()
			if err != nil || out["session_id"] != "busy-start" || out["state"] == "starting" {
				t.Fatalf("a busy computer failed the task: %v %v", out, err)
			}
			if n := launches.Load(); n != 1 {
				t.Errorf("the browser was started %d times", n)
			}
			if tc.browser.opened() != tc.pages || int(tc.browser.creates.Load()) != tc.creates {
				t.Errorf("%d pages after asking %d times for one, want %d after %d", tc.browser.opened(), tc.browser.creates.Load(), tc.pages, tc.creates)
			}
		})
	}
}

// The AI is not kept waiting, and asking again joins the same browser.
func TestATaskIsStartingWhileItsBrowserIsAsked(t *testing.T) {
	b := &startingBrowser{silentLists: 4, pages: []string{"first"}}
	m, start, launches := startTask(t, b.process(t))
	m.launchWait = 20 * time.Millisecond
	out, err := start()
	if err != nil || out["state"] != "starting" {
		t.Fatalf("while the browser does not answer: %v %v", out, err)
	}
	for until := time.Now().Add(5 * time.Second); out["state"] == "starting" && time.Now().Before(until); {
		if out, err = start(); err != nil {
			t.Fatal(err)
		}
	}
	if out["session_id"] != "busy-start" || out["state"] == "starting" || launches.Load() != 1 {
		t.Fatalf("once it answers: %v, started %d times", out, launches.Load())
	}
}

const never = 1 << 30

func TestABrowserThatNeverAnswersIsGivenUpInTime(t *testing.T) {
	for name, b := range map[string]*startingBrowser{
		"which pages it has":         {silentLists: never},
		"a new page":                 {silentCreates: never},
		"the connection to the page": {refusedPages: never, pages: []string{"first"}},
	} {
		t.Run(name, func(t *testing.T) {
			proc := b.process(t)
			s := &session{cp: &Checkpoint{SessionID: "deaf"}}
			started := time.Now()
			_, err := s.connectPage(context.Background(), proc, 400*time.Millisecond)
			if took := time.Since(started); took < 400*time.Millisecond || took > 3*time.Second {
				t.Errorf("gave up after %s", took)
			}
			if !errors.Is(err, context.DeadlineExceeded) || !strings.HasPrefix(err.Error(), "browser_runner startup phase pageTarget: the browser started but did not open a page within 400ms") {
				t.Errorf("says: %v", err)
			}
		})
	}
}

// Nobody waits for a browser that is gone, and the task can start another one.
func TestABrowserThatExitsWhileItIsAskedFailsAtOnce(t *testing.T) {
	b := &startingBrowser{silentLists: never, pages: []string{"first"}}
	proc := b.process(t)
	loopback.Timeout = time.Minute // the question itself is not given up here
	_, start, launches := startTask(t, proc)
	exited := proc.exited
	time.AfterFunc(200*time.Millisecond, func() { close(exited) })
	started := time.Now()
	_, err := start()
	if !errors.Is(err, errBrowserExited) || time.Since(started) > 5*time.Second {
		t.Fatalf("after %s: %v", time.Since(started), err)
	}
	if _, err = start(); !errors.Is(err, errBrowserExited) || launches.Load() != 2 {
		t.Errorf("a second try: %v, started %d times", err, launches.Load())
	}
}

func TestClosingATaskStopsAskingItsBrowser(t *testing.T) {
	b := &startingBrowser{silentLists: never}
	m, start, _ := startTask(t, b.process(t))
	m.launchWait = 20 * time.Millisecond
	if out, err := start(); err != nil || out["state"] != "starting" {
		t.Fatal(out, err)
	}
	s, _ := m.get("busy-start")
	done := s.pendingLaunch.done
	if _, err := m.Call(context.Background(), "browser_runner_close", map[string]any{"session_id": "busy-start"}, protocol.Policy{}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still asking after the task was closed")
	}
	if b.closes.Load() == 0 {
		t.Error("the browser was left running")
	}
}
