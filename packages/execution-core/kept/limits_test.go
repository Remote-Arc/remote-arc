package kept

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestTheStoreHasLimits(t *testing.T) {
	h := newHome(t)
	h.store.limit.Files = 3
	h.put("1/a.md", "1/b.md", "2/a.md", "3/a.md", "4/a.md")
	first := h.remove("1")
	h.remove("2")
	equal(t, "three files fit", len(h.store.items(h.store.lock)), 2)
	h.remove("3")
	equal(t, "the oldest goes at once", len(h.store.items(h.store.lock)), 2)
	if _, err := h.store.Restore(first.ID); err != ErrNotFound {
		t.Fatalf("the oldest is still there: %v", err)
	}
	h.clock = h.clock.Add(7*24*time.Hour + time.Minute)
	h.remove("4")
	equal(t, "a week later", len(h.store.List()), 1)
	files, bytes := h.store.Empty()
	equal(t, "emptied files", files, 1)
	equal(t, "emptied bytes", bytes, int64(len("4/a.md")))
	equal(t, "empty", len(h.store.List()), 0)
}

// Only what does not fit goes, not everything that is older.
func TestALargerDeleteGoesBeforeAnOlderOneThatFits(t *testing.T) {
	for what, limit := range map[string]func(*Limits){
		"files": func(l *Limits) { l.Files = 3 },
		"bytes": func(l *Limits) { l.Bytes = 3 * int64(len("1/a.md")) },
	} {
		h := newHome(t)
		limit(&h.store.limit)
		h.put("1/a.md", "2/a.md", "2/b.md", "3/a.md", "3/b.md")
		oldest := h.remove("1")
		h.remove("2")
		newest := h.remove("3")
		list := h.store.items(h.store.lock)
		if len(list) != 2 || list[0].ID != newest.ID || list[1].ID != oldest.ID {
			t.Fatalf("%s: %+v", what, list)
		}
	}
}

func TestAFullDiskIsNotMadeFuller(t *testing.T) {
	h := newHome(t)
	h.put("small/a.md", "old/film.mov", "new/film.mov")
	for _, name := range []string{"old/film.mov", "new/film.mov"} {
		if err := os.Truncate(h.path(name), worthFreeing); err != nil {
			t.Fatal(err)
		}
	}
	small, old, fresh := h.remove("small"), h.remove("old"), h.remove("new")
	free := uint64(9 << 30)
	h.store.space = func(string) (uint64, uint64, error) {
		if _, err := os.Stat(h.store.dir(old.ID)); err != nil {
			free = 11 << 30
		}
		return free, 1000 << 30, nil
	}
	list := h.store.List()
	if len(list) != 2 || list[0].ID != fresh.ID || list[1].ID != small.ID {
		t.Fatalf("on a full disk: %+v", list)
	}
}

func TestDeletesWithNothingToKeepAreOnlyCounted(t *testing.T) {
	h := newHome(t)
	h.put("w/run.log", "w/more.log")
	b := h.keep(everything, "w/run.log")
	equal(t, "a file that stays is no delete", b.Settle().Files, 0)
	equal(t, "count", h.store.Nothing(), 0)
	h.remove("w/run.log")
	h.remove("w/more.log")
	equal(t, "count", h.store.Nothing(), 2)
	equal(t, "no items", len(h.store.List()), 0)
	h.clock = h.clock.Add(8 * 24 * time.Hour)
	equal(t, "a week later", h.store.Nothing(), 0)
	lines := strings.Repeat("1\n", 2*maxNothing+1)
	if err := os.WriteFile(h.store.nothingFile(), []byte(lines), 0600); err != nil {
		t.Fatal(err)
	}
	h.store.Nothing()
	if info, _ := os.Stat(h.store.nothingFile()); info.Size() > 1 {
		t.Fatalf("the count grows without end: %d bytes", info.Size())
	}
	if b, err := h.store.Keep(h.paths("w/none"), nil, everything, noEnd); b != nil || err != nil {
		t.Fatalf("nothing there: %v %v", b, err)
	}
}

func TestTheAgentsOwnFolderIsNotKept(t *testing.T) {
	h := newHome(t)
	h.put(".remotearc/config.json", "a.md")
	for _, name := range []string{".remotearc", ".remotearc/config.json", "."} {
		if b, err := h.store.Keep(h.paths(name), nil, everything, noEnd); b != nil || err != nil {
			t.Fatalf("%s: %v %v", name, b, err)
		}
	}
	h.put(".remotearc/del-1/item.json", ".remotearc/del-1/files.json")
	elsewhere := "del-x/../../del-1"
	os.WriteFile(h.path(".remotearc/del-1/item.json"), []byte(`{"id":"`+elsewhere+`","files":1}`), 0600)
	os.WriteFile(h.path(".remotearc/del-1/files.json"), []byte(`{"files":[]}`), 0600)
	if err := os.MkdirAll(h.path(".remotearc/deleted/del-x"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"", "..", elsewhere, "del-none", "config.json"} {
		if _, err := h.store.Restore(id); err != ErrNotFound {
			t.Fatalf("%q: %v", id, err)
		}
	}
}

func TestAStoreThatCannotBeWritten(t *testing.T) {
	h := newHome(t)
	h.put("a.md", ".remotearc")
	if b, err := h.store.Keep(h.paths("a.md"), nil, everything, noEnd); b != nil || err == nil {
		t.Fatalf("kept in a file: %v %v", b, err)
	}
	h.store.noteNothing()
	equal(t, "count", h.store.Nothing(), 0)
	equal(t, "the file", h.read("a.md"), "a.md")
}
