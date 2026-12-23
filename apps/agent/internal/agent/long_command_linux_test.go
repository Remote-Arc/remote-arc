package agent

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// A long command that runs into its own limit leaves the Relay 5 seconds, and
// stopping it takes 3.3 of them when something it started keeps its output
// open (setsid takes that out of the group that is stopped). What it printed
// must still reach the AI, not the answer of a call that has not ended.
func TestACommandStoppedAtItsLimitStillShowsItsOutput(t *testing.T) {
	a := New(config.Config{Mode: "managed"}, "test", false, nil)
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	relay := &callingRelay{}
	relay.serve(t, a)
	const limit, relayAllows = time.Second, 5 * time.Second
	relay.send(t, map[string]any{"type": "call", "id": "long", "tool": "start_process",
		"arguments":  map[string]any{"command": "echo progress; setsid sleep 20 & sleep 20", "timeout_ms": limit.Milliseconds()},
		"expires_at": time.Now().Add(limit + relayAllows).UTC().Format(time.RFC3339Nano)})
	if got := relay.answer(t, "long", 20*time.Second); got != "" {
		t.Fatalf("answered %q", got)
	}
	relay.mu.Lock()
	answer, err := json.Marshal(relay.answers["long"]["result"])
	relay.mu.Unlock()
	var result struct{ Content []struct{ Text string } }
	var command struct {
		Stdout   string
		TimedOut bool `json:"timed_out"`
	}
	if err != nil || json.Unmarshal(answer, &result) != nil || len(result.Content) != 1 ||
		json.Unmarshal([]byte(result.Content[0].Text), &command) != nil ||
		!command.TimedOut || command.Stdout != "progress\n" {
		t.Fatalf("the command's own result is lost: %s", answer)
	}
}
