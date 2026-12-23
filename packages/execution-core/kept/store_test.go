package kept

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A virus scanner or a backup reads the store at any time. Windows then keeps
// the file it has open where it is.
// noEnd: Keep may take as long as it takes.
var noEnd time.Time

func TestAnotherProgramHasAFileOfTheStoreOpen(t *testing.T) {
	h := newHome(t)
	h.put("a.md", "b.md", "c.md")
	open := func(item Item) *os.File {
		f, err := os.Open(filepath.Join(h.store.dir(item.ID), "item.json"))
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	restored := h.remove("a.md")
	first := open(restored)
	equal(t, "restored", h.restore(restored.ID).Files, 1)
	equal(t, "listed after the restore", len(h.store.List()), 0)
	if _, err := h.store.Restore(restored.ID); err != ErrNotFound {
		t.Fatalf("restored twice: %v", err)
	}
	second := open(h.remove("b.md"))
	files, _ := h.store.Empty()
	equal(t, "emptied", files, 1)
	h.remove("c.md")
	files, _ = h.store.Empty()
	equal(t, "emptied after that", files, 1)

	first.Close()
	second.Close()
	h.store.Tidy()
	h.nothingLeft()
	equal(t, "at home", h.files(), []string{"a.md"})
}

// swap puts something else where a file of a batch is, until back is called.
func (h *home) swap(path string, put func() error) (back func()) {
	h.t.Helper()
	if err := errors.Join(os.Rename(path, path+".aside"), put()); err != nil {
		h.t.Fatal(err)
	}
	return func() {
		h.t.Helper()
		if err := errors.Join(os.Remove(path), os.Rename(path+".aside", path)); err != nil {
			h.t.Fatal(err)
		}
	}
}

// A list that is there and cannot be read says nothing about the files.
func TestAListThatCannotBeReadNowIsReadLater(t *testing.T) {
	h := newHome(t)
	h.put("w/a.md", "w/b.md")
	settled := h.remove("w/a.md")
	stopped := h.keep(everything, "w/b.md")
	os.Remove(h.path("w/b.md"))
	stopped.release()
	for _, path := range []string{
		filepath.Join(h.store.dir(settled.ID), "item.json"),
		filepath.Join(h.store.dir(stopped.item.ID), "files.json"),
	} {
		back := h.swap(path, func() error { return os.Mkdir(path, 0700) })
		if _, err := h.store.Restore(filepath.Base(filepath.Dir(path))); err == nil || err == ErrNotFound {
			t.Fatalf("said to be gone: %v", err)
		}
		h.store.Tidy()
		back()
	}
	equal(t, "listed", len(h.store.List()), 2)
	equal(t, "back", h.restore(settled.ID).Files+h.restore(stopped.item.ID).Files, 2)
	equal(t, "at home", h.files(), []string{"w/a.md", "w/b.md"})

	// It does not stay for ever.
	h.remove("w/a.md")
	path := filepath.Join(h.store.dir(h.store.List()[0].ID), "item.json")
	h.swap(path, func() error { return os.Mkdir(path, 0700) })
	h.clock = h.clock.Add(h.store.limit.Age + time.Minute)
	h.store.Tidy()
	h.nothingLeft()
}

func TestADamagedListDoesNotTakeTheLastNameOfAFile(t *testing.T) {
	h := newHome(t)
	h.put("a.md", "b.md")
	b := h.keep(everything, "a.md", "b.md")
	os.Remove(h.path("a.md"))
	b.Settle()
	os.WriteFile(filepath.Join(h.store.dir(b.item.ID), "item.json"), []byte("{"), 0600)
	equal(t, "listed", len(h.store.List()), 0)
	if held, err := os.ReadFile(h.store.file(b.item.ID, 1)); err != nil || string(held) != "a.md" {
		t.Fatalf("the last name is gone: %q %v", held, err)
	}
	h.clock = h.clock.Add(h.store.limit.Age + time.Minute)
	h.store.Tidy()
	h.nothingLeft()
}

func TestADiskTooFullForTheList(t *testing.T) {
	h := newHome(t)
	h.put("a.md", "b.md")
	b := h.keep(everything, "a.md", "b.md")
	os.Remove(h.path("a.md"))
	h.store.write = func(string, any) error { return errors.New("no space left") }
	equal(t, "settled", b.Settle().Files, 1)
	list := h.store.List()
	if len(list) != 1 || list[0].Files != 1 {
		t.Fatalf("listed: %+v", list)
	}
	if result := h.restore(list[0].ID); result.Files != 1 || result.Left != 0 {
		t.Fatalf("restored: %+v", result)
	}
	equal(t, "at home", h.files(), []string{"a.md", "b.md"})

	if b, err := h.store.Keep(h.paths("a.md"), nil, everything, noEnd); err == nil {
		t.Fatalf("kept without a list: %+v", b)
	}
	h.nothingLeft()
}

func TestNothingIsKeptYet(t *testing.T) {
	h := newHome(t)
	if _, err := h.store.Restore(h.store.newID()); err != ErrNotFound {
		t.Fatalf("restored: %v", err)
	}
	// An Agent stopped before it had written the list.
	if err := os.MkdirAll(h.store.dir(h.store.newID()), 0700); err != nil {
		t.Fatal(err)
	}
	h.store.Tidy()
	h.nothingLeft()
}

func TestWhatTwoPeopleEmptyIsCountedOnce(t *testing.T) {
	h := newHome(t)
	h.put("a.md")
	for range 50 {
		h.remove("a.md")
		var emptied atomic.Int32
		var done sync.WaitGroup
		for range 4 {
			done.Go(func() {
				files, _ := h.store.Empty()
				emptied.Add(int32(files))
			})
		}
		done.Wait()
		equal(t, "emptied", emptied.Load(), int32(1))
		h.put("a.md")
	}
}

// Only batches are cleared, whatever else is in the folder.
func TestOtherFilesInTheStoreAreLeftAlone(t *testing.T) {
	h := newHome(t)
	h.put("a.md")
	h.remove("a.md")
	for _, name := range []string{"gone-", ".lock", "gone-other", "other.lock"} {
		if err := os.WriteFile(filepath.Join(h.store.root, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	equal(t, "listed", len(h.store.List()), 1)
	h.store.Empty()
	left, _ := os.ReadDir(h.store.root)
	equal(t, "left", len(left), 4)
}

// A command that runs has its lock for as long as it takes. Nobody waits.
func TestNobodyWaitsForACommand(t *testing.T) {
	h := newHome(t)
	h.store.patience = time.Minute
	h.put("a.md")
	b := h.keep(everything, "a.md")
	began := time.Now()
	equal(t, "listed", len(h.store.List()), 0)
	if _, err := h.store.Restore(b.item.ID); err != ErrBusy {
		t.Fatalf("restored: %v", err)
	}
	if took := time.Since(began); took > 30*time.Second {
		t.Fatalf("waited %v", took)
	}
	b.Cancel()
	h.nothingLeft()
}
