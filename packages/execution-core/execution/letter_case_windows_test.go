package execution

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// Windows opens a file whatever the case of its path. A caller that gets the
// case wrong changes the file there is, under the name it has.
func TestWrongCaseKeepsTheNameOnDisk(t *testing.T) {
	c, root, p := letterCaseWorkspace(t)
	file := filepath.Join(root, "KeepCase", "MyComponent.tsx")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	data := []byte("received")
	c.Transfers = staged(data)
	for _, asked := range []string{strings.ToLower(file), strings.ToUpper(file)} {
		done := payload(t, call(t, c, "write_file", map[string]any{"path": asked, "content": "new"}, p))
		wantOnDisk(t, root, "write_file", "KeepCase/MyComponent.tsx")
		if path, _ := done["path"].(string); !strings.HasSuffix(path, `\Work Space\KeepCase\MyComponent.tsx`) {
			t.Errorf("write_file reports %q", path)
		}
		call(t, c, "edit_block", map[string]any{"file_path": asked, "old_string": "new", "new_string": "edited"}, p)
		wantOnDisk(t, root, "edit_block", "KeepCase/MyComponent.tsx")
		args := receiveArgs(asked, data)
		args["overwrite"] = true
		call(t, c, "receive_file", args, p)
		c.WaitTransfers()
		wantOnDisk(t, root, "receive_file", "KeepCase/MyComponent.tsx")
		// A new file in a folder that exists: the folder as it is, the file as asked.
		beside := filepath.Join(filepath.Dir(asked), "NewFile.TS")
		call(t, c, "write_file", map[string]any{"path": beside, "content": "x"}, p)
		wantOnDisk(t, root, "a new file", "KeepCase/NewFile.TS")
		if err := os.Remove(beside); err != nil {
			t.Fatal(err)
		}
	}
}

// Earlier releases saved every path in lower case. What they saved still works
// after the update, and does not take the capital letters away.
func TestPathsSavedInLowerCaseStillWork(t *testing.T) {
	c, root, _ := letterCaseWorkspace(t)
	p := protocol.Policy{WorkspaceRoots: []string{strings.ToLower(root)}}
	file := filepath.Join(root, "KeepCase", "MyComponent.tsx")
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	// What they saved is the canonical path: long names, links resolved. The
	// test's own folder can be reached by a short one (C:\Users\RUNNER~1).
	saved, err := policy.Canonical(file)
	if err != nil {
		t.Fatal(err)
	}
	call(t, c, "write_file", map[string]any{"path": file, "content": "new"}, p)
	items, err := undoCandidates()
	if err != nil || len(items) != 1 {
		t.Fatal(items, err)
	}
	savedTarget(t, items[0].Dir, saved)
	call(t, c, "undo_last_change", map[string]any{}, p)
	wantOnDisk(t, root, "undo", "KeepCase/MyComponent.tsx")
	if got, _ := os.ReadFile(file); string(got) != "old" {
		t.Fatalf("undo restored %q", got)
	}

	// A transfer that was under way when the Agent was updated.
	data := []byte("received")
	relay := staged(data)
	c.Transfers = relay
	if err := saveTransfer(savedTransfer{Kind: "receive", ID: "transfer-1", Path: saved, Size: int64(len(data)), SHA256: hexSum(data), Overwrite: true, Policy: p}); err != nil {
		t.Fatal(err)
	}
	c.ResumeTransfers()
	c.WaitTransfers()
	if report := relay.last(t); report["status"] != "delivered" {
		t.Fatalf("receive_file: %v", report)
	}
	wantOnDisk(t, root, "receive_file", "KeepCase/MyComponent.tsx")

	outside := filepath.Join(filepath.Dir(root), "Outside", "File.txt")
	if _, err := c.Call(t.Context(), "write_file", map[string]any{"path": outside, "content": "x"}, p); err == nil {
		t.Fatal("wrote outside a trusted folder saved in lower case")
	}
}
