package agent

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// The Dashboard's way to the files a command deleted: the Agent says that it
// keeps them, a command deletes one, and the owner lists, restores and empties.
func TestTheOwnerSeesAndRestoresDeletedFiles(t *testing.T) {
	a := transferAgent(t, "https://example.test")
	hello := a.hello(context.Background())
	if !slices.Contains(hello["capabilities"].([]string), "deleted_files_v1") {
		t.Fatal("the Agent does not say that it keeps deleted files")
	}
	// The Relay sends a computer only what it names, and offers these to no AI.
	for _, tool := range []string{"list_deleted_files", "restore_deleted_files", "empty_deleted_files"} {
		if !slices.Contains(hello["tools"].([]string), tool) {
			t.Errorf("%s is not named, so the Relay would refuse it", tool)
		}
		if _, err := a.Core.Call(context.Background(), tool, nil, protocol.Policy{}); err == nil {
			t.Errorf("an AI on this computer reaches %s", tool)
		}
	}
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "plan.md")
	remove := "rm plan.md"
	if runtime.GOOS == "windows" {
		remove = "del plan.md"
	}
	ask := func(tool string, args map[string]any) map[string]any {
		t.Helper()
		answer, err := a.dispatch(context.Background(), protocol.Call{Tool: tool, Arguments: args, Policy: protocol.Policy{
			KeepDeleted: &protocol.KeepDeleted{Enabled: true, Documents: true},
		}}, nil)
		if err != nil {
			t.Fatalf("%s: %v", tool, err)
		}
		var value map[string]any
		if err := json.Unmarshal([]byte(answer.(protocol.Result).Content[0].Text), &value); err != nil {
			t.Fatal(err)
		}
		return value
	}
	deleted := func() string {
		t.Helper()
		if err := os.WriteFile(file, []byte("the plan"), 0600); err != nil {
			t.Fatal(err)
		}
		said := ask("start_process", map[string]any{"command": remove, "cwd": folder, "timeout_ms": 30000.0})["deleted_files"]
		return said.(map[string]any)["undo_id"].(string)
	}
	id := deleted()
	list := ask("list_deleted_files", nil)
	if items := list["items"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != id || list["nothing"] != 0.0 {
		t.Fatalf("list: %v", list)
	}
	if restored := ask("restore_deleted_files", map[string]any{"id": id}); restored["files"] != 1.0 {
		t.Fatalf("restored: %v", restored)
	}
	if content, _ := os.ReadFile(file); string(content) != "the plan" {
		t.Fatalf("content: %q", content)
	}
	deleted()
	if emptied := ask("empty_deleted_files", nil); emptied["files"] != 1.0 || emptied["bytes"] != 8.0 {
		t.Fatalf("emptied: %v", emptied)
	}
	if list := ask("list_deleted_files", nil); len(list["items"].([]any)) != 0 {
		t.Fatalf("still listed: %v", list)
	}
}
