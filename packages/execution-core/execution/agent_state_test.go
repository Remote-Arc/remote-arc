package execution

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// With the whole home folder trusted, the file tools still cannot open the
// Agent's own data folder, while Local Undo, which keeps its copies there,
// works as before.
func TestFileToolsStayOutOfTheAgentDataFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	c := New("managed")
	defer c.Close()
	p := protocol.Policy{WorkspaceRoots: []string{home}}
	notes := filepath.Join(home, "notes.txt")
	if r := payload(t, call(t, c, "write_file", map[string]any{"path": notes, "content": "draft"}, p)); r["undo_available"] != true {
		t.Fatalf("undo unavailable: %v", r)
	}
	copies := []string{}
	filepath.WalkDir(config.Dir(), func(path string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			copies = append(copies, path)
		}
		return nil
	})
	if len(copies) == 0 {
		t.Fatal("Undo kept nothing in the data folder")
	}
	vault := filepath.Join(config.Dir(), "vault.json")
	os.WriteFile(vault, []byte("saved"), 0o600)
	for _, path := range append(copies, vault) {
		for _, tool := range []string{"read_file", "read_binary_file", "get_file_info"} {
			if _, e := c.Call(context.Background(), tool, map[string]any{"path": path}, p); e == nil || !strings.Contains(e.Error(), "Sensitive Path Policy") {
				t.Fatalf("%s opened %s: %v", tool, path, e)
			}
		}
	}
	if _, e := c.Call(context.Background(), "list_directory", map[string]any{"path": config.Dir()}, p); e == nil {
		t.Fatal("the data folder was listed")
	}
	if _, e := c.Call(context.Background(), "write_file", map[string]any{"path": vault, "content": "x"}, p); e == nil || !strings.Contains(e.Error(), "Sensitive Path Policy") {
		t.Fatalf("the vault was writable: %v", e)
	}
	if b, _ := os.ReadFile(vault); string(b) != "saved" {
		t.Fatalf("vault changed: %q", b)
	}
	listing := call(t, c, "list_directory", map[string]any{"path": home}, p).Content[0].Text
	if !strings.Contains(listing, "notes.txt") || strings.Contains(listing, ".remotearc") {
		t.Fatalf("home listing: %s", listing)
	}

	actions := call(t, c, "list_undo_actions", nil, p).Content[0].Text
	if !strings.Contains(actions, "notes.txt") || !strings.Contains(actions, `"can_undo": true`) {
		t.Fatalf("undo list lacks the change: %s", actions)
	}
	call(t, c, "undo_last_change", nil, p)
	if _, e := os.Stat(notes); !os.IsNotExist(e) {
		t.Fatalf("undo did not remove the new file: %v", e)
	}
}
