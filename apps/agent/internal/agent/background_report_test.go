package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

func TestBackgroundReportIsDueOnlyForAChangeAfterTheGap(t *testing.T) {
	sent := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	r := backgroundReport{}
	r.mark(1, sent)
	for _, c := range []struct {
		name    string
		running int
		after   time.Duration
		due     bool
	}{
		{"same count", 1, time.Hour, false},
		{"changed, gap not over", 0, backgroundReportGap - time.Millisecond, false},
		{"changed, exactly the gap", 0, backgroundReportGap, true},
		{"changed, later", 2, backgroundReportGap + time.Second, true},
	} {
		if got := r.due(c.running, sent.Add(c.after)); got != c.due {
			t.Errorf("%s: due=%v, want %v", c.name, got, c.due)
		}
	}
	r.mark(0, sent.Add(time.Minute))
	if r.due(0, sent.Add(time.Hour)) {
		t.Error("a count once sent is not reported again")
	}
}

// A background command that ends on its own is reported within seconds, not
// at the next 30-second hello, so the Relay frees its place in the plan.
func TestBackgroundCommandChangesAreReportedPromptly(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	gap := backgroundReportGap
	backgroundReportGap = 100 * time.Millisecond
	defer func() { backgroundReportGap = gap }()
	command := "sleep 2"
	if runtime.GOOS == "windows" {
		command = "ping -n 3 127.0.0.1"
	}
	counts := make(chan float64, 16)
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
		conn.WriteJSON(map[string]any{"type": "call", "id": "dev", "tool": "start_process",
			"expires_at": time.Now().Add(45 * time.Second).UTC().Format(time.RFC3339Nano),
			"arguments":  map[string]any{"command": command, "background": true, "max_duration_seconds": 60}})
		for {
			var frame map[string]any
			if conn.ReadJSON(&frame) != nil {
				return
			}
			if frame["type"] == "result" && frame["error"] != nil {
				t.Errorf("start_process failed: %v", frame["error"])
			}
			device, _ := frame["device"].(map[string]any)
			capacity, _ := device["capacity"].(map[string]any)
			if n, ok := capacity["backgroundProcesses"].(float64); frame["type"] == "hello" && ok {
				counts <- n
			}
		}
	}))
	defer server.Close()
	cfg := config.Config{DeviceID: "prompt", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	a := New(cfg, "test", false, nil)
	a.Background = fakeBackground{}
	a.capacity = &capacityProbe{last: time.Now().Add(time.Hour), value: map[string]any{
		"observedAt": time.Now().UTC().Format(time.RFC3339), "memoryTotalMB": uint64(4096), "memoryAvailableMB": uint64(2048)}}
	// Well under the 30-second presence hello, which therefore cannot be the one seen.
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	last := 0.0
	for _, want := range []float64{1, 0} {
		for last != want {
			select {
			case got := <-counts:
				// The same count again is a hello for another reason (pastHellos).
				if got != last && got != want {
					t.Fatalf("hello reported %v background commands, want %v", got, want)
				}
				last = got
			case <-ctx.Done():
				t.Fatalf("no prompt hello reporting %v background commands", want)
			}
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("agent did not stop")
	}
}
