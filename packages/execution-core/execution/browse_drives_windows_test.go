package execution

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// The pages that choose a folder go from one drive to another by its top folder, "D:\"
// (packages/app-client/src/drives.ts): each can be listed, and nothing stands above it.
func TestEachDrivesTopFolderIsListedOnWindows(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	c := New("safe")
	defer c.Close()
	listed := 0
	for letter := 'C'; letter <= 'Z'; letter++ {
		root := string(letter) + `:\`
		if _, err := os.ReadDir(root); err != nil {
			continue
		}
		resp, err := c.Call(context.Background(), "browse_directories", map[string]any{"path": root}, protocol.Policy{})
		if err != nil {
			t.Fatalf("%s: %v", root, err)
		}
		var got struct {
			Path   string
			Parent *string
		}
		if err := json.Unmarshal([]byte(resp.Content[0].Text), &got); err != nil {
			t.Fatalf("%s: %v in %s", root, err, resp.Content[0].Text)
		}
		if got.Path != root || got.Parent != nil {
			t.Errorf("%s is listed as %q, with a folder above it: %v", root, got.Path, got.Parent)
		}
		listed++
	}
	if listed == 0 {
		t.Fatal("this computer has no drive that can be read")
	}
}
