package workspace

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// The task's folder is made as it is named, and a task an earlier release
// started, with its paths saved in lower case, goes on after the update.
func TestGoalWorkspaceGoesOnFromLowerCasePaths(t *testing.T) {
	dir := repository(t)
	p := protocol.Policy{WorkspaceRoots: []string{strings.ToLower(dir)}}
	m := &Manager{}
	call := func(action, op string, extra map[string]any) (map[string]any, error) {
		args := map[string]any{"workspace": dir, "task_id": "Task-ABC", "operation_id": op, "action": action}
		for name, value := range extra {
			args[name] = value
		}
		return m.Call(context.Background(), args, p)
	}
	created, err := call("create", "create", nil)
	if err != nil {
		t.Fatal(err)
	}
	folders, err := os.ReadDir(filepath.Join(dir, ".remotearc-goals"))
	if err != nil || len(folders) != 1 || folders[0].Name() != "Task-ABC" {
		t.Fatal("the task's folder lost its capital letters", folders, err)
	}

	file := filepath.Join(dir, ".remotearc-goals", "Task-ABC", "state.json")
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var saved state
	if err := json.Unmarshal(body, &saved); err != nil {
		t.Fatal(err)
	}
	saved.Path = strings.ToLower(saved.Path)
	body, _ = json.Marshal(saved)
	if err := os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := call("status", "status", nil); err != nil {
		t.Fatal("a task saved in lower case is lost:", err)
	}
	next, err := call("reject", "reject", map[string]any{"expected_frontier": created["frontier"]})
	if err != nil || !policy.Same(next["path"].(string), filepath.Join(filepath.Dir(saved.Path), "candidate-1")) {
		t.Fatal("a task saved in lower case does not go on:", next, err)
	}

	// Another folder is still not this task's, in any case.
	saved.Path = strings.ToUpper(dir)
	body, _ = json.Marshal(saved)
	if err := os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := call("status", "again", nil); err == nil {
		t.Fatal("a foreign candidate was accepted")
	}
}
