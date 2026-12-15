package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// The Relay tells the Agent when a list the desktop app shows changes. The
// Agent only counts these in its local status, which the desktop app reads to
// know when to reload; they never prompt a terminal or reach the log.
func TestLiveChangedSignalsAreCountedInLocalStatus(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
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
		var hello map[string]any
		if conn.ReadJSON(&hello) != nil {
			return
		}
		conn.WriteJSON(map[string]any{"type": "live_changed", "topic": "approvals"})
		conn.WriteJSON(map[string]any{"type": "live_changed", "topic": "routines"})
		for {
			if _, _, err = conn.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer server.Close()
	cfg := config.Config{DeviceID: "live-fixture", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	logDir := filepath.Join(home, "logs")
	a := New(cfg, "test", false, &journal.Journal{Dir: logDir})
	a.Background = fakeBackground{}
	if got := a.Status()["liveSequence"]; got != uint64(0) {
		t.Fatalf("a new Agent reports liveSequence %v, want 0", got)
	}
	a.ApprovalPending = func() { t.Error("a live signal must not ask for an approval") }
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	for a.Status()["liveSequence"] != uint64(2) {
		if ctx.Err() != nil {
			t.Fatalf("liveSequence is %v after two signals, want 2", a.Status()["liveSequence"])
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("agent did not stop")
	}
	logged, _ := os.ReadFile(filepath.Join(logDir, "events.log"))
	if strings.Contains(string(logged), ApprovalPendingLog) {
		t.Fatalf("a live signal wrote the approval line to the operation log: %q", logged)
	}
}
