package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// TestHelperWritingAgent stands in for Claude Code: for each message it writes a
// word of its reply, and never comes to the end of the sentence.
func TestHelperWritingAgent(t *testing.T) {
	if os.Getenv("FAKE_WRITING_AGENT") != "1" {
		return
	}
	in := bufio.NewScanner(os.Stdin)
	for begun := false; in.Scan(); {
		if !strings.Contains(in.Text(), `"type":"user"`) {
			continue
		}
		if !begun {
			fmt.Println(`{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"text"}}}`)
		}
		begun = true
		fmt.Println(`{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"word "}}}`)
	}
	os.Exit(0)
}

// What a coding agent is writing goes to the Relay over the Agent's connection once
// the Relay has named its run.
func TestTheRelayGetsWhatAnAgentIsWritingWhenItAsksForIt(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	const run = "ar_0123456789ab"
	asks, got, connected := make(chan bool), make(chan map[string]any, 10), make(chan bool, 10)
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
		connected <- true
		go func() {
			for range asks {
				conn.WriteJSON(map[string]any{"type": "agent_drafts", "runs": []string{run}})
			}
		}()
		for {
			_, data, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var message map[string]any
			if json.Unmarshal(data, &message); strings.HasPrefix(fmt.Sprint(message["type"]), "agent_session") {
				got <- message
			}
		}
	}))
	defer server.Close()
	defer close(asks)
	root := t.TempDir()
	cfg := config.Config{DeviceID: "drafts-fixture", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	a := New(cfg, "test", false, &journal.Journal{Dir: t.TempDir()})
	a.Background = fakeBackground{}
	a.Sessions.Command = func(string, ...string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=TestHelperWritingAgent")
		cmd.Env = append(os.Environ(), "FAKE_WRITING_AGENT=1")
		return cmd
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	// As from the Relay: before it connects, the Agent ends what it finds running.
	select {
	case <-connected:
	case <-time.After(30 * time.Second):
		t.Fatal("the Agent did not connect")
	}

	policy := protocol.Policy{WorkspaceRoots: []string{root}}
	started, err := a.Sessions.Call("agent_session_start", map[string]any{"agent": "claude", "tag": run, "session_ref": "6f1c2d3e-4a5b-4c6d-8e7f-90a1b2c3d4e5", "mode": "acceptEdits", "cwd": root, "prompt": "go"}, policy)
	if err != nil {
		t.Fatal(err)
	}
	asks <- true
	// The Relay's word may come after the agent's first: the next one brings both.
	var text string
	for n := 0; text == ""; n++ {
		if _, err := a.Sessions.Call("agent_session_input", map[string]any{"session": started.(map[string]any)["session"], "message": "more"}, policy); err != nil || n > 200 {
			t.Fatalf("no draft came: %v", err)
		}
		select {
		case message := <-got:
			if message["type"] != "agent_session_draft" || message["tag"] != run || message["piece"] != 0.0 || message["lines"] != nil {
				t.Fatalf("got %v", message)
			}
			text = message["text"].(string)
		case <-time.After(100 * time.Millisecond):
		}
	}
	if !strings.HasPrefix(text, "word ") {
		t.Fatalf("got %q", text)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("the Agent did not stop")
	}
}
