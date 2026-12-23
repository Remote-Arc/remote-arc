//go:build linux || windows

package agent

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// leavesAHelper prints and goes on until it is stopped, and leaves behind a
// program that a stop does not reach and that keeps its output open: setsid
// takes it out of the group that is stopped, and on Windows the program that
// started it is gone. Stopping such a command takes 3 seconds.
func leavesAHelper() string {
	if runtime.GOOS == "windows" {
		return "echo progress& cmd /d /c start /b ping -n 20 127.0.0.1& ping -n 20 127.0.0.1 >nul"
	}
	return "echo progress; setsid sleep 20 & sleep 20"
}

type commandAnswer struct {
	Stdout    string
	TimedOut  bool   `json:"timed_out"`
	ProcessID string `json:"process_id"`
	Status    string
}

// command is the answer to a call of a process tool.
func (r *callingRelay) command(t *testing.T, id string) (command commandAnswer) {
	t.Helper()
	if got := r.answer(t, id, 20*time.Second); got != "" {
		t.Fatalf("%s answered %q", id, got)
	}
	r.mu.Lock()
	answer, err := json.Marshal(r.answers[id]["result"])
	r.mu.Unlock()
	var result struct{ Content []struct{ Text string } }
	if err != nil || json.Unmarshal(answer, &result) != nil || len(result.Content) != 1 ||
		json.Unmarshal([]byte(result.Content[0].Text), &command) != nil {
		t.Fatalf("%s: %s", id, answer)
	}
	return command
}

// runToItsLimit is the answer to a command that runs into its time limit when
// the Relay waits relayAllows longer.
func runToItsLimit(t *testing.T, relay *callingRelay, relayAllows time.Duration) commandAnswer {
	t.Helper()
	// The Relay's time runs from before the start, so this is also about how long a
	// slow computer may take to start it and still have time to report on its stop.
	const limit = 5 * time.Second
	began := time.Now()
	relay.send(t, map[string]any{"type": "call", "id": "long", "tool": "start_process",
		"arguments":  map[string]any{"command": leavesAHelper(), "timeout_ms": limit.Milliseconds()},
		"expires_at": began.Add(limit + relayAllows).UTC().Format(time.RFC3339Nano)})
	command := relay.command(t, "long")
	t.Logf("answered %s after its limit: %+v", time.Since(began)-limit, command)
	if !command.TimedOut || !strings.HasPrefix(command.Stdout, "progress") {
		t.Fatalf("the command's own result is lost: %+v", command)
	}
	return command
}

// A long command that runs into its own limit leaves the Relay 5 seconds. What
// it printed must still reach the AI, not the answer of a call that has not
// ended.
func TestACommandStoppedAtItsLimitStillShowsItsOutput(t *testing.T) {
	a := New(config.Config{Mode: "managed"}, "test", false, nil)
	relay := &callingRelay{}
	relay.serve(t, a)
	runToItsLimit(t, relay, 5*time.Second)
}

// One that has not ended when its answer is due is reported on as it stands,
// and can be asked about: before the Agent gives the call up, which would lose
// what it printed.
func TestACommandStillBeingStoppedShowsItsOutput(t *testing.T) {
	if execution.StopReplyMargin < callReplyMargin+500*time.Millisecond {
		t.Fatalf("a command is reported on %s before the deadline, the Agent gives up %s before it", execution.StopReplyMargin, callReplyMargin)
	}
	usual := callReplyMargin
	t.Cleanup(func() { callReplyMargin = usual })
	callReplyMargin = 100 * time.Millisecond // a machine that stands still for half a second changes nothing
	a := New(config.Config{Mode: "managed"}, "test", false, nil)
	relay := &callingRelay{}
	relay.serve(t, a)
	command := runToItsLimit(t, relay, 3500*time.Millisecond)
	if command.Status != "running" || command.ProcessID == "" {
		t.Fatalf("a command that is still being stopped: %+v", command)
	}
	relay.send(t, map[string]any{"type": "call", "id": "after", "tool": "process_status",
		"arguments":  map[string]any{"process_id": command.ProcessID, "wait_ms": 15000},
		"expires_at": time.Now().Add(45 * time.Second).UTC().Format(time.RFC3339Nano)})
	if after := relay.command(t, "after"); after.Status != "exited" {
		t.Fatalf("after it was stopped: %+v", after)
	}
}
