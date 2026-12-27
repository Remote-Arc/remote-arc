package execution

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// An agent shows the person a picture from its own folder: the Relay sends
// read_binary_file with that folder as the task workspace. Neither a private
// file nor one outside the folder is read, whatever name or link leads there.
func TestAShownFileStaysInItsFolderAndIsNotPrivate(t *testing.T) {
	root := t.TempDir()
	folder, outside := filepath.Join(root, "agent"), filepath.Join(root, "agent-other")
	for _, dir := range []string{folder, outside} {
		if e := os.MkdirAll(dir, 0o700); e != nil {
			t.Fatal(e)
		}
	}
	write := func(path string) string {
		if e := os.WriteFile(path, []byte("\x89PNG\r\n\x1a\nbytes"), 0o600); e != nil {
			t.Fatal(e)
		}
		return path
	}
	shot := write(filepath.Join(folder, "shot.png"))
	env := write(filepath.Join(folder, ".env"))
	write(filepath.Join(folder, ".env.local"))
	other := write(filepath.Join(outside, "shot.png"))
	policy := protocol.Policy{TaskWorkspaceRoot: folder}
	read := func(path string) error {
		_, e := New("safe").Call(context.Background(), "read_binary_file", map[string]any{"path": path}, policy)
		return e
	}
	if e := read(shot); e != nil {
		t.Fatalf("its own picture: %v", e)
	}
	refused := map[string]string{
		env:                                 "Sensitive Path Policy",
		filepath.Join(folder, ".env.local"): "Sensitive Path Policy",
		other:                               "Task Workspace",
		filepath.Join(folder, "..", "agent-other", "shot.png"): "Task Workspace",
	}
	if runtime.GOOS != "windows" {
		link := func(name, target string) string {
			path := filepath.Join(folder, name)
			if e := os.Symlink(target, path); e != nil {
				t.Fatal(e)
			}
			return path
		}
		refused[link("secret.png", env)] = "Sensitive Path Policy"
		refused[link("other.png", other)] = "Task Workspace"
		refused[filepath.Join(link("pictures", outside), "shot.png")] = "Task Workspace"
	}
	for path, why := range refused {
		if e := read(path); e == nil || !strings.Contains(e.Error(), why) {
			t.Errorf("%s: %v, want %s", path, e, why)
		}
	}
}
