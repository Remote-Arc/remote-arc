package agent

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// Agent Orchestration's Claude Code sessions follow terminal mode, as
// start_process does, and reach the session manager through dispatch.
func TestAgentSessionsFollowTerminalMode(t *testing.T) {
	a := secretAgent(t, "managed")
	hello := a.hello(context.Background())
	capabilities := []string{"agent_session_v1", "agent_session_account_v1", "agent_session_servers_v1", "agent_session_keep_v1", "agent_session_messages_v1", "agent_session_codex_v1", "agent_session_codex_commands_v1", "agent_session_acp_v1", "agent_session_drafts_v1"}
	if !slices.Contains(hello["tools"].([]string), "agent_session_start") {
		t.Fatal("a terminal-mode Agent advertises its sessions")
	}
	for _, capability := range capabilities {
		if !slices.Contains(hello["capabilities"].([]string), capability) {
			t.Fatalf("a terminal-mode Agent does not say that its sessions have %s", capability)
		}
	}
	_, err := a.dispatch(context.Background(), protocol.Call{Tool: "agent_session_read", Arguments: map[string]any{"session": "as_missing"}})
	if err == nil || !strings.Contains(err.Error(), "AGENT_SESSION_NOT_FOUND") {
		t.Fatalf("a read reaches the session manager: %v", err)
	}

	safe := secretAgent(t, "safe")
	hello = safe.hello(context.Background())
	if slices.Contains(hello["tools"].([]string), "agent_session_start") {
		t.Fatal("a mode without start_process does not advertise sessions")
	}
	for _, capability := range capabilities {
		if slices.Contains(hello["capabilities"].([]string), capability) {
			t.Fatalf("a mode without start_process says that its sessions have %s", capability)
		}
	}
	_, err = safe.dispatch(context.Background(), protocol.Call{Tool: "agent_session_start", Arguments: map[string]any{"agent": "claude"}})
	if err == nil || !strings.Contains(err.Error(), "terminal mode") {
		t.Fatalf("got %v", err)
	}
}
