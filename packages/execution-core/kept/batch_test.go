package kept

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestADeletedProjectComesBackWithoutWhatCanBeBuiltAgain(t *testing.T) {
	h := newHome(t)
	source := []string{"Work/site/package.json", "Work/site/src/app.tsx", "Work/site/.env", "Work/site/.git/HEAD", "Work/site/.git/objects/ab/cdef", "Work/site/public/logo.svg", "Work/site/LICENSE"}
	h.put(source...)
	h.put("Work/site/node_modules/react/index.js", "Work/site/node_modules/react/LICENSE", "Work/site/dist/app.js", "Work/site/debug.log", "Work/other.md")
	was := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	for _, name := range []string{"Work/site/src/app.tsx", "Work/site/src"} {
		if err := os.Chtimes(h.path(name), was, was); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(h.path("Work/site/.env"), 0600); err != nil {
		t.Fatal(err)
	}
	item := h.remove("Work/site")
	equal(t, "kept", item.Files, len(source))
	equal(t, "rebuildable", item.Targets[0].NotKept[Rebuildable], 3)
	equal(t, "temporary", item.Targets[0].NotKept[Temporary], 1)
	equal(t, "until", item.Expires.Sub(item.Created), 7*24*time.Hour)
	equal(t, "left at home", h.files(), []string{"Work/other.md"})

	list := h.store.List()
	if len(list) != 1 || list[0].ID != item.ID || list[0].Targets[0].Path != h.path("Work/site") || list[0].Bytes != item.Bytes {
		t.Fatalf("list: %+v", list)
	}
	result := h.restore(item.ID)
	equal(t, "restored", result.Files, len(source))
	equal(t, "home again", h.files(), append([]string{"Work/other.md"}, source...))
	for _, name := range source {
		equal(t, "content", h.read(name), name)
	}
	for _, name := range []string{"Work/site/src/app.tsx", "Work/site/src"} {
		if info, _ := os.Stat(h.path(name)); !info.ModTime().Equal(was) {
			t.Fatalf("%s has the time %v", name, info.ModTime())
		}
	}
	if info, _ := os.Stat(h.path("Work/site/.env")); runtime.GOOS != "windows" && info.Mode().Perm() != 0600 {
		t.Fatalf(".env has the mode %v", info.Mode())
	}
	equal(t, "still kept", len(h.store.List()), 0)
	if _, err := h.store.Restore(item.ID); err != ErrNotFound {
		t.Fatalf("a second restore: %v", err)
	}
}

func TestWhatACommandLeavesInAFolderIsNotCounted(t *testing.T) {
	h := newHome(t)
	h.put("w/new.md", "w/run.log", "w/node_modules/a.js")
	b := h.keep(everything, "w") // as for git clean, which leaves the folder
	if err := os.Remove(h.path("w/new.md")); err != nil {
		t.Fatal(err)
	}
	item := b.Settle()
	if item.Files != 1 || len(item.Targets) != 1 || len(item.Targets[0].NotKept) != 0 {
		t.Fatalf("settled: %+v", item)
	}
}

func TestOnlyWhatIsGoneStaysKept(t *testing.T) {
	h := newHome(t)
	h.put("w/deleted.md", "w/stays.md", "w/moved.md", "w/replaced.md", "w/written over.md", "w/readonly.md")
	if err := os.Chmod(h.path("w/readonly.md"), 0444); err != nil {
		t.Fatal(err)
	}
	b := h.keep(everything, "w/deleted.md", "w/stays.md", "w/moved.md", "w/replaced.md", "w/written over.md", "w/readonly.md", "w/never-was.md")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Remove(h.path("w/deleted.md")))
	must(os.Rename(h.path("w/moved.md"), h.path("w/elsewhere.md")))
	must(os.Remove(h.path("w/replaced.md")))
	must(os.WriteFile(h.path("w/replaced.md"), []byte("new"), 0644))
	must(os.WriteFile(h.path("w/written over.md"), []byte("junk that is longer than before"), 0644))
	must(os.Remove(h.path("w/written over.md")))
	item := b.Settle()
	equal(t, "kept", item.Files, 3)
	equal(t, "written over first", item.Changed, 1)
	if info, err := os.Stat(h.path("w/readonly.md")); err != nil || info.Mode().Perm()&0222 != 0 {
		t.Fatalf("a read-only file that stays has lost its mark: %v %v", info, err)
	}
	result := h.restore(item.ID)
	equal(t, "restored", result.Files, 3)
	equal(t, "beside the new one", result.Beside, []string{h.path("w/replaced (restored).md")})
	equal(t, "the new one", h.read("w/replaced.md"), "new")
	equal(t, "the old one", h.read("w/replaced (restored).md"), "w/replaced.md")
	equal(t, "what the kept copy of the third holds", h.read("w/written over.md"), "junk that is longer than before")
}

// A file with two names: while the one the command was after is still there,
// the file is not deleted, even when its other name went.
func TestAFileWithTwoNames(t *testing.T) {
	h := newHome(t)
	h.put("w/a.md")
	if err := os.Link(h.path("w/a.md"), h.path("w/same.md")); err != nil {
		t.Fatal(err)
	}
	b := h.keep(everything, "w/a.md")
	if err := os.Remove(h.path("w/same.md")); err != nil {
		t.Fatal(err)
	}
	equal(t, "kept", b.Settle().Files, 0)
}

func TestLinksAreKeptAsLinks(t *testing.T) {
	h := newHome(t)
	h.put("w/real/precious.md", "w/there.md")
	if err := os.Symlink(h.path("w/real"), h.path("w/shortcut")); err != nil {
		t.Skip("this user cannot make links: " + err.Error())
	}
	item := h.remove("w/shortcut")
	equal(t, "one link", item.Files, 1)
	equal(t, "what it led to", h.read("w/real/precious.md"), "w/real/precious.md")
	h.restore(item.ID)
	to, err := os.Readlink(h.path("w/shortcut"))
	if err != nil || to != h.path("w/real") {
		t.Fatalf("the link leads to %q: %v", to, err)
	}
	// Reached through the link, a file is judged and put back where it really is.
	item = h.remove("w/shortcut/precious.md")
	equal(t, "where it was", item.Targets[0].Path, h.path("w/real/precious.md"))
	h.restore(item.ID)
	equal(t, "back", h.read("w/real/precious.md"), "w/real/precious.md")
	b := h.keep(everything, "w/shortcut")
	equal(t, "a link that stays is not kept", b.Settle().Files, 0)
}

func TestFilesComeBackWhateverStandsInTheWay(t *testing.T) {
	h := newHome(t)
	h.put("w/plan.md", "w/.env", "w/sub/deep/a.md")
	item := h.remove("w")
	h.put("w/plan.md", "w/plan (restored).md", "w/.env")
	result := h.restore(item.ID)
	equal(t, "restored", result.Files, 3)
	equal(t, "beside", result.Beside, []string{h.path("w/plan (restored 2).md"), h.path("w/.env (restored)")})
	equal(t, "back in its folder", h.read("w/sub/deep/a.md"), "w/sub/deep/a.md")

	// A file stands where the folder was: nothing is lost, and it says so.
	h.put("x/a.md")
	item = h.remove("x")
	h.put("x")
	if result, err := h.store.Restore(item.ID); err == nil || result.Left != 1 {
		t.Fatalf("restored into a file: %+v %v", result, err)
	}
	if err := os.Remove(h.path("x")); err != nil {
		t.Fatal(err)
	}
	equal(t, "later", h.restore(item.ID).Files, 1)
}

func TestAnotherDiskIsCopiedTo(t *testing.T) {
	h := newHome(t)
	h.put("a.md")
	was := time.Date(2025, 3, 4, 5, 6, 7, 0, time.UTC)
	if err := os.Chtimes(h.path("a.md"), was, was); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(h.path("a.md"))
	if err != nil {
		t.Fatal(err)
	}
	if err := copyNew(h.path("a.md"), h.path("b.md"), info); err != nil {
		t.Fatal(err)
	}
	equal(t, "content", h.read("b.md"), "a.md")
	if copied, _ := os.Stat(h.path("b.md")); !copied.ModTime().Equal(was) || copied.Mode() != info.Mode() {
		t.Fatalf("time or mode is lost: %v", copied)
	}
	if err := copyNew(h.path("a.md"), h.path("b.md"), info); !os.IsExist(err) {
		t.Fatalf("written over: %v", err)
	}
	if copyNew(h.path("none"), h.path("c.md"), info) == nil || moveNew(h.path("none"), h.path("c.md")) == nil {
		t.Fatal("copied nothing")
	}
}

func TestAStoppedAgentLosesNothing(t *testing.T) {
	h := newHome(t)
	h.put("w/a.md", "w/b.md", "w/c.md")
	b := h.keep(everything, "w/a.md", "w/b.md")
	if err := os.Remove(h.path("w/a.md")); err != nil {
		t.Fatal(err)
	}
	// While its Agent runs, nobody else touches it.
	equal(t, "listed too early", len(h.store.List()), 0)
	h.store.patience = 10 * time.Millisecond
	if _, err := h.store.Restore(b.item.ID); err != ErrBusy {
		t.Fatalf("restored during the command: %v", err)
	}
	b.release() // the Agent is gone, and the system lets go of its lock
	list := h.store.List()
	if len(list) != 1 || list[0].Files != 1 {
		t.Fatalf("after the start: %+v", list)
	}
	equal(t, "back", h.restore(list[0].ID).Files, 1)

	// Restoring before anything else has settled it works too.
	b = h.keep(everything, "w/a.md", "w/b.md")
	os.Remove(h.path("w/b.md"))
	b.release()
	equal(t, "settled by the restore", h.restore(b.item.ID).Files, 1)
	b = h.keep(everything, "w/c.md")
	b.release()
	if _, err := h.store.Restore(b.item.ID); err != ErrNotFound {
		t.Fatalf("nothing was deleted: %v", err)
	}

	// Stopped at each earlier step: no list yet, half a list, a removal half done.
	root := h.store.root
	for _, name := range []string{"del-1-a", "gone-del-1-b"} {
		if err := os.MkdirAll(filepath.Join(root, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	os.WriteFile(filepath.Join(root, "del-1-a", "files.json"), []byte("{"), 0600)
	os.WriteFile(filepath.Join(root, "del-1-c.lock"), nil, 0600)
	broken := h.keep(everything, "w/c.md")
	os.WriteFile(filepath.Join(h.store.dir(broken.item.ID), "files.json"), []byte("{"), 0600)
	broken.release()
	h.store.Tidy()
	left, _ := os.ReadDir(root)
	if len(left) != 0 {
		t.Fatalf("left behind: %v", left)
	}
	equal(t, "at home", h.files(), []string{"w/a.md", "w/b.md", "w/c.md"})
}

// `git clean` and the like name a folder and delete some of what is in it.
// Which files are kept, not how long that takes: the clock stands still.
func TestAFolderInWhichSomethingIsDeleted(t *testing.T) {
	stillClock(t)
	h := newHome(t)
	h.put("w/a.md", "w/b.md", "w/c.md", "a longer name.md")
	h.store.limit.Files = 3
	b, err := h.store.Keep(h.paths("a longer name.md"), h.paths("w"), everything, noEnd)
	if err != nil {
		t.Fatal(err)
	}
	// What surely goes comes first, also when it is larger.
	if len(b.Missed) != 1 || !b.Missed[0].Maybe || b.Unseen {
		t.Fatalf("missed: %+v %v", b.Missed, b.Unseen)
	}
	os.Remove(b.Missed[0].Path)
	os.Remove(h.path("a longer name.md"))
	item := b.Settle()
	equal(t, "kept", item.Files, 1)
	equal(t, "targets", len(item.Targets), 2)
	equal(t, "gone without being kept", item.Targets[1].NotKept[NoRoom], 1)
	equal(t, "the owner sees it too", h.store.List()[0].Targets[1].NotKept[NoRoom], 1)

	// Only what is not kept is deleted: that is not a delete of nothing.
	h.store.limit.Files = 1
	h.put("w/a.md", "w/b.md", "w/c.md")
	b, _ = h.store.Keep(nil, h.paths("w"), everything, noEnd)
	os.Remove(b.Missed[0].Path)
	item = b.Settle()
	equal(t, "kept", item.Files, 0)
	equal(t, "gone without being kept", item.Targets[0].NotKept[NoRoom], 1)
	equal(t, "deletes of nothing", h.store.Nothing(), 0)
}

func TestALargeFolderDoesNotHoldUpACommand(t *testing.T) {
	was := maxWandering
	defer func() { maxWandering = was }()
	h := newHome(t)
	h.put("w/a.md", "x.md")
	maxWandering = -time.Second
	b, err := h.store.Keep(h.paths("x.md"), h.paths("w"), everything, noEnd)
	if err != nil || b.Unseen || len(b.Missed) != 0 {
		t.Fatalf("%+v %v", b, err)
	}
	os.Remove(h.path("x.md"))
	equal(t, "what surely goes is kept all the same", b.Settle().Files, 1)

	// There may be time to see a file and none left to keep it.
	b, _ = h.store.Keep(nil, h.paths("w/a.md"), everything, noEnd)
	if len(b.Missed) != 1 || b.Missed[0] != (Missed{h.path("w/a.md"), 6, NoRoom, true}) {
		t.Fatalf("missed: %+v", b.Missed)
	}
	b.Cancel()
}
