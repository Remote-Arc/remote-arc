package codingagent

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

// Only the Relay decides that an AI keeps a list, and nothing else of its start changes.
func TestAListIsAskedForWhereTheRelaySaysSo(t *testing.T) {
	for _, asked := range []bool{false, true} {
		args := map[string]any{"session_ref": codexThread, "mode": "manual", taskListArg: asked}
		start, err := New().claudeStart(args, "as_1")
		if err != nil {
			t.Fatal(err)
		}
		var settings map[string]any
		at := slices.Index(start.cmd.Args, "--settings")
		if err := json.Unmarshal([]byte(start.cmd.Args[at+1]), &settings); err != nil {
			t.Fatal(err)
		}
		var env any
		config := any(map[string]any{})
		if asked {
			env = map[string]any{"CLAUDE_CODE_ENABLE_TODO_TOOLS": "1", "CLAUDE_CODE_ENABLE_TASKS": "0"}
			config = map[string]any{"tools.update_plan.enabled": true}
		}
		if !reflect.DeepEqual(settings["env"], env) {
			t.Fatalf("asked %v, Claude Code has %v", asked, settings["env"])
		}
		c := newCodexTalk(t, "0.180.0", map[string]any{taskListArg: asked})
		c.writes()
		c.hears(`{"id":1,"result":{"userAgent":"remote_arc/0.180.0 (Ubuntu)"}}`)
		params, _ := c.writes()[1]["params"].(map[string]any)
		if got := params["config"]; !reflect.DeepEqual(got, config) {
			t.Fatalf("asked %v, Codex has %v", asked, got)
		}
	}
}
