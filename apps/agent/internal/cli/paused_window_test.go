package cli

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// selectedWindow is a console window: while held is locked it takes no text, as
// Windows does while text is selected in it.
type selectedWindow struct {
	held  sync.Mutex
	shown bytes.Buffer
}

func (w *selectedWindow) Write(b []byte) (int, error) {
	w.held.Lock()
	defer w.held.Unlock()
	return w.shown.Write(b)
}

// Someone clicks in the Agent's console window on Windows, which selects text
// and holds every write to that window. The Agent wrote a line before each call
// and before each answer, so nothing was answered until the selection ended,
// while its pings and reports went on and the computer looked online.
func TestCallsAreAnsweredWhileTheWindowIsPaused(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	hook := startClientIntegrations
	startClientIntegrations = func(context.Context, string, func(string, string)) context.CancelFunc { return func() {} }
	t.Cleanup(func() { startClientIntegrations = hook })
	file := filepath.Join(home, "fixture.txt")
	if err := os.WriteFile(file, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	const calls = 3
	answers := make(chan map[string]any, calls)
	probed := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/agent" {
			w.WriteHeader(204)
			return
		}
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		var frame map[string]any
		if conn.ReadJSON(&frame) != nil {
			return
		}
		for _, id := range []string{"one", "two", "three"} {
			conn.WriteJSON(map[string]any{"type": "call", "id": id, "tool": "read_file", "arguments": map[string]any{"path": file}})
		}
		conn.WriteJSON(map[string]any{"type": "probe", "id": "still-there"})
		for {
			var frame map[string]any
			if conn.ReadJSON(&frame) != nil {
				return
			}
			if frame["type"] == "result" {
				answers <- frame
			}
			if frame["type"] == "probe_ack" && frame["id"] == "still-there" {
				close(probed)
			}
		}
	}))
	defer server.Close()
	if err := config.Save(config.Config{DeviceID: "fixture", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}); err != nil {
		t.Fatal(err)
	}
	window := &selectedWindow{}
	window.held.Lock() // from its first line on
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Main(ctx, []string{"--foreground", "--safe"}, "test", os.Stdin, window, window) }()
	limit := time.After(20 * time.Second)
	select {
	case <-probed: // so the Relay sends its calls: to it, the computer is there
	case <-limit:
		window.held.Unlock()
		t.Fatal("the Relay's probe is not answered while the window is paused")
	}
	for range calls {
		select {
		case answer := <-answers:
			if answer["error"] != nil {
				t.Errorf("a call was answered %v", answer["error"])
			}
		case <-limit:
			window.held.Unlock()
			t.Fatal("a call is not answered while the window is paused")
		}
	}
	window.held.Unlock()
	cancel()
	select {
	case err := <-done:
		if err != nil && !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the Agent did not stop")
	}
	window.held.Lock()
	defer window.held.Unlock()
	if shown := window.shown.String(); strings.Count(shown, "tool.done read_file") != calls {
		t.Fatalf("the window does not show what it missed: %q", shown)
	}
}

// Starting a browser task prints through Go's log package, whose lock every
// other browser task then waits for.
func TestAPausedWindowHoldsNoBrowserTaskUp(t *testing.T) {
	window := &selectedWindow{}
	usual := log.Writer()
	log.SetOutput(window)
	defer log.SetOutput(usual)
	defer outliveOutput(&journal.Journal{Dir: t.TempDir()})()
	window.held.Lock()
	defer window.held.Unlock()
	printed := make(chan struct{})
	go func() { defer close(printed); log.Print("browser_runner_start") }()
	select {
	case <-printed:
	case <-time.After(20 * time.Second):
		t.Fatal("a browser task waits for the window")
	}
}
