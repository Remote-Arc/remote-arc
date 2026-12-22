package execution

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// onDisk lists every file and folder below root, spelled as the disk has it.
func onDisk(t *testing.T, root string) map[string]bool {
	t.Helper()
	names := map[string]bool{}
	if err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		names[filepath.ToSlash(rel)] = true
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return names
}

func wantOnDisk(t *testing.T, root, what string, names ...string) {
	t.Helper()
	have := onDisk(t, root)
	for _, name := range names {
		if !have[name] {
			t.Errorf("%s: no %q on disk, there is %v", what, name, have)
		}
	}
}

func letterCaseWorkspace(t *testing.T) (*Core, string, protocol.Policy) {
	t.Helper()
	fastTransfers(t)
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	root := filepath.Join(home, "Work Space")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	c := New("full")
	t.Cleanup(c.Close)
	return c, root, protocol.Policy{WorkspaceRoots: []string{root}}
}

// Every tool that writes a file keeps the capital letters of its name and of
// the folders it makes. On Windows they all came out in lower case.
func TestFileToolsKeepLetterCase(t *testing.T) {
	c, root, p := letterCaseWorkspace(t)
	at := func(name string) string { return filepath.Join(root, filepath.FromSlash(name)) }

	written := payload(t, call(t, c, "write_file", map[string]any{"path": at("CaseTest/AppMain.tsx"), "content": "one"}, p))
	call(t, c, "write_file", map[string]any{"path": at("来自 AI.txt"), "content": "你好"}, p)
	call(t, c, "write_file", map[string]any{"path": at("Notes/ReadMe.MD"), "content": "a", "mode": "append"}, p)
	wantOnDisk(t, root, "write_file made a file", "CaseTest", "CaseTest/AppMain.tsx", "来自 AI.txt", "Notes/ReadMe.MD")
	if path, _ := written["path"].(string); filepath.Base(path) != "AppMain.tsx" {
		t.Errorf("write_file reports %q", path)
	}

	if err := os.MkdirAll(at("KeepCase"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at("KeepCase/MyComponent.tsx"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	component := at("KeepCase/MyComponent.tsx")
	call(t, c, "write_file", map[string]any{"path": component, "content": "new text"}, p)
	wantOnDisk(t, root, "write_file changed a file", "KeepCase/MyComponent.tsx")
	call(t, c, "edit_block", map[string]any{"file_path": component, "old_string": "new", "new_string": "edited"}, p)
	wantOnDisk(t, root, "edit_block", "KeepCase/MyComponent.tsx")
	for _, want := range []string{"new text", "old"} {
		call(t, c, "undo_last_change", map[string]any{}, p)
		wantOnDisk(t, root, "undo", "KeepCase/MyComponent.tsx")
		if got, _ := os.ReadFile(component); string(got) != want {
			t.Fatalf("undo restored %q, want %q", got, want)
		}
	}

	data := []byte("film")
	for _, name := range []string{"Films/MyFilm.MP4", "KeepCase/MyComponent.tsx"} {
		relay := staged(data)
		c.Transfers = relay
		args := receiveArgs(at(name), data)
		args["overwrite"] = true
		call(t, c, "receive_file", args, p)
		c.WaitTransfers()
		if report := relay.last(t); report["status"] != "delivered" {
			t.Fatalf("receive_file: %v", report)
		}
		wantOnDisk(t, root, "receive_file", name)
	}
}

// savedTarget gives a snapshot the path an earlier release would have saved.
func savedTarget(t *testing.T, dir, target string) {
	t.Helper()
	file := filepath.Join(dir, "manifest.json")
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatal(err)
	}
	m.Target = target
	body, _ = json.Marshal(m)
	if err := os.WriteFile(file, body, 0600); err != nil {
		t.Fatal(err)
	}
}
