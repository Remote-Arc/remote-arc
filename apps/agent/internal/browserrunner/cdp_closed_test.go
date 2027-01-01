package browserrunner

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// A browser that lets a page go never answers what was still with it, and
// refuses what comes after. Neither may wait, and each says which it was;
// another page's commands go on.
func TestCommandsToAPageThatCloses(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		gone := false
		for {
			var m cdpMessage
			if ws.ReadJSON(&m) != nil {
				return
			}
			switch {
			case m.SessionID == "window" && gone:
				_ = ws.WriteJSON(map[string]any{"id": m.ID, "error": map[string]any{"code": sessionNotFound, "message": "Session with given id not found."}})
			case m.SessionID == "window":
				gone = true
				_ = ws.WriteJSON(map[string]any{"method": "Target.detachedFromTarget", "params": map[string]any{"sessionId": "window"}})
			case m.Method == "Test.slow":
				time.Sleep(200 * time.Millisecond)
				_ = ws.WriteJSON(map[string]any{"id": m.ID, "result": map[string]any{}})
			default:
				_ = ws.WriteJSON(map[string]any{"id": m.ID, "result": map[string]any{}})
			}
		}
	}))
	t.Cleanup(server.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	told := make(chan string, 4)
	conn, err := dialCDP(ctx, "ws"+strings.TrimPrefix(server.URL, "http"), func(_, method string, _ json.RawMessage) { told <- method })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Close)
	other := make(chan error, 1)
	if e := conn.CallIn(ctx, "window", "Input.dispatchMouseEvent", nil, nil); !errors.Is(e, errClosing) {
		t.Fatalf("a command the page closed on: %v", e)
	}
	if len(told) != 1 {
		t.Fatal("the command ended before the page was known to be gone")
	}
	go func() { other <- conn.CallIn(ctx, "page", "Test.slow", nil, nil) }()
	if e := conn.CallIn(ctx, "window", "Input.dispatchMouseEvent", nil, nil); !errors.Is(e, errClosed) {
		t.Fatalf("a command to a page that had closed: %v", e)
	}
	if e := <-other; e != nil {
		t.Fatalf("another page's command: %v", e)
	}
}
