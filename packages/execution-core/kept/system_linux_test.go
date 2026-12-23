package kept

import (
	"os"
	"path/filepath"
	"testing"
)

// /dev/shm is a file system of its own on Linux, so nothing there can get a
// second name in the store, as nothing on a second disk can.
func TestFilesOnAnotherDiskAreNamedAsMissed(t *testing.T) {
	h := newHome(t)
	other, err := os.MkdirTemp("/dev/shm", "kept")
	if err != nil {
		t.Skip("no second file system here: " + err.Error())
	}
	defer os.RemoveAll(other)
	there := filepath.Join(other, "plan.md")
	if err := os.WriteFile(there, []byte("plan"), 0644); err != nil {
		t.Fatal(err)
	}
	h.put("here.md")
	b, err := h.store.Keep([]string{there, h.path("here.md")}, nil, everything, noEnd)
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Missed) != 1 || b.Missed[0].Path != there || b.Missed[0].Reason != Refused {
		t.Fatalf("missed: %+v", b.Missed)
	}
	os.Remove(there)
	os.Remove(h.path("here.md"))
	item := b.Settle()
	equal(t, "kept", item.Files, 1)

	// Put back to where another disk is mounted now, a file is copied.
	held := h.store.file(item.ID, 1)
	if _, err := os.Lstat(held); err != nil {
		held = h.store.file(item.ID, 2)
	}
	if err := moveNew(held, there); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(there); string(b) != "here.md" {
		t.Fatalf("copied %q", b)
	}
	if _, err := os.Lstat(held); err == nil {
		t.Fatal("it is still in the store as well")
	}
}

func TestTheDiskSaysHowFullItIs(t *testing.T) {
	free, total, err := space(t.TempDir())
	if err != nil || total == 0 || free > total {
		t.Fatalf("free %d of %d: %v", free, total, err)
	}
	if _, _, err := space("/none"); err == nil {
		t.Fatal("a folder that is not there has space")
	}
}
