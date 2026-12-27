package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

func end(tag string, turn int) execution.Ended {
	return execution.Ended{Announce: execution.Announce{Tag: tag, Turn: turn}, ProcessID: tag}
}

func turns(messages []processEndedMessage) (out []int) {
	for _, message := range messages {
		out = append(out, message.Turn)
	}
	return out
}

func TestProcessEndsWaitForTheRelaysAnswer(t *testing.T) {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	p := processEnds{now: func() time.Time { return now }}
	check := func(what string, connection uint64, want ...int) {
		t.Helper()
		if got := turns(p.due(connection)); !slices.Equal(got, want) {
			t.Fatalf("%s: sends turns %v, want %v", what, got, want)
		}
	}
	p.add(end("ar_a", 1)) // before the first connection
	fresh := p.open(1)
	check("the first connection", 1, 1)
	p.add(end("ar_a", 2))
	select {
	case <-fresh:
	default:
		t.Fatal("the connection had no word of a new end")
	}
	check("an end while it is connected", 1, 2)
	check("the same connection again", 1)
	p.open(2)
	check("a new connection, with no answer yet", 2, 1, 2)
	check("the connection before it, which is still ending", 1)

	// An answer is for one turn of one run.
	p.add(end("ar_b", 1))
	p.answered("ar_a", 1)
	p.answered("ar_c", 2)
	p.open(3)
	check("after an answer", 3, 2, 1)

	// A Relay that never answers is not told for ever.
	now = now.Add(processEndAge)
	p.open(4)
	check("at the limit of its age", 4, 2, 1)
	now = now.Add(time.Nanosecond)
	p.open(5)
	check("past it", 5)
	for turn := 1; turn <= maxProcessEnds+2; turn++ {
		p.add(end("ar_a", turn))
	}
	if got := turns(p.due(5)); len(got) != maxProcessEnds || got[0] != 3 || got[len(got)-1] != maxProcessEnds+2 {
		t.Fatalf("kept %d ends, from turn %d", len(got), got[0])
	}
}

// processOf is the process_id in start_process's answer.
func processOf(t *testing.T, result any) string {
	t.Helper()
	raw, err := json.Marshal(result)
	var answer struct{ Content []struct{ Text string } }
	var process struct {
		ID string `json:"process_id"`
	}
	if err != nil || json.Unmarshal(raw, &answer) != nil || len(answer.Content) != 1 ||
		json.Unmarshal([]byte(answer.Content[0].Text), &process) != nil || process.ID == "" {
		t.Fatalf("start_process answered %s", raw)
	}
	return process.ID
}

// A coding agent that runs as its own process ends. The Agent says so at once,
// says it again after the line broke before the Relay answered, and no more
// once it has.
func TestTheRelayHearsAtOnceThatACommandEnded(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	command := "sleep 1; exit 7"
	if runtime.GOOS == "windows" {
		command = "ping -n 2 127.0.0.1 & exit 7"
	}
	type line struct {
		connection int
		frame      map[string]any
	}
	lines := make(chan line, 64)
	var connections atomic.Int32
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
		number := int(connections.Add(1))
		call := func(id, tool string, args map[string]any) {
			conn.WriteJSON(map[string]any{"type": "call", "id": id, "tool": tool, "arguments": args,
				"expires_at": time.Now().Add(45 * time.Second).UTC().Format(time.RFC3339Nano)})
		}
		for first := true; ; first = false {
			var frame map[string]any
			if conn.ReadJSON(&frame) != nil {
				return
			}
			if first && frame["type"] != "hello" {
				t.Errorf("connection %d began with %v", number, frame)
			}
			lines <- line{number, frame}
			switch {
			case first && number == 1:
				call("quiet", "start_process", map[string]any{"command": "exit 0", "background": true})
				call("turn", "start_process", map[string]any{"command": command, "background": true, "max_duration_seconds": 60,
					"announce": map[string]any{"tag": "ar_0123456789ab", "turn": 2}})
			case first && number == 3:
				call("after", "list_managed_processes", map[string]any{})
			case frame["type"] == "agent_process_ended" && number == 1:
				return // the line breaks before the answer
			case frame["type"] == "agent_process_ended":
				conn.WriteJSON(map[string]any{"type": "agent_process_ended_ack", "tag": frame["tag"], "turn": frame["turn"]})
				call("read", "list_managed_processes", map[string]any{}) // answered once the Agent has read the ack
			case frame["type"] == "result" && frame["id"] == "read":
				return
			}
		}
	}))
	defer server.Close()
	cfg := config.Config{DeviceID: "ends", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	a := New(cfg, "test", false, nil)
	a.Background = fakeBackground{}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()

	process, heard := "", []int{}
	for finished := false; !finished; {
		select {
		case got := <-lines:
			frame := got.frame
			switch frame["type"] {
			case "hello":
				capabilities, _ := frame["capabilities"].([]any)
				if !slices.Contains(capabilities, any("agent_process_end_v1")) {
					t.Fatalf("the hello does not say that commands can be announced: %v", capabilities)
				}
			case "result":
				if frame["error"] != nil {
					t.Fatalf("%v failed: %v", frame["id"], frame["error"])
				}
				if frame["id"] == "turn" {
					process = processOf(t, frame["result"])
				}
				finished = frame["id"] == "after"
			case "agent_process_ended":
				heard = append(heard, got.connection)
				if frame["tag"] != "ar_0123456789ab" || frame["turn"] != 2.0 || frame["process_id"] != process || frame["exit_code"] != 7.0 {
					t.Fatalf("heard %v of process %s", frame, process)
				}
			}
		case <-ctx.Done():
			t.Fatalf("heard of the end on connections %v", heard)
		}
	}
	if !slices.Equal(heard, []int{1, 2}) {
		t.Fatalf("heard of the end on connections %v, want once on each until it is answered", heard)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("agent did not stop")
	}
}
