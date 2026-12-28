package cli

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// The real upgrades (upgrade_real_test.go) count how often an Agent connects.
// It says hello again on the line it has whenever its background commands
// change, which is no second connection; a new line is one.
func TestTheCallingServiceCountsLinesAndNotHellos(t *testing.T) {
	remote := &callingService{answers: map[string]map[string]any{}}
	server := httptest.NewServer(remote)
	defer server.Close()
	connects := func() *websocket.Conn {
		t.Helper()
		line, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(server.URL, "http")+"/agent", nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = line.Close() })
		_ = line.SetReadDeadline(time.Now().Add(time.Minute))
		return line
	}
	// says ends once the service has counted the hello: its clock comes after.
	says := func(line *websocket.Conn, version string, connections int) {
		t.Helper()
		if err := line.WriteJSON(map[string]any{"type": "hello", "device": map[string]any{"agentVersion": version}}); err != nil {
			t.Fatal(err)
		}
		var clock map[string]any
		if err := line.ReadJSON(&clock); err != nil || clock["type"] != "clock" {
			t.Fatalf("no clock: %v %v", clock, err)
		}
		if got, times := remote.connected(); got != version || times != connections {
			t.Fatalf("v%s connected %d times and not v%s %d times", got, times, version, connections)
		}
	}

	first := connects()
	says(first, "1.0.0", 1)
	says(first, "1.0.0", 1)
	_ = first.Close()
	second := connects()
	says(second, "1.0.0", 2)
	says(second, "1.0.0", 2)
	says(connects(), "1.1.0", 3)
}
