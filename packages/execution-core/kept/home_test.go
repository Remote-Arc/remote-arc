package kept

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var everything = Rules{Documents: true, Media: true, Code: true, Folders: []string{"~/Desktop", "~/Documents", "~/Pictures"}}

// home is a computer of its own: an empty home folder and an empty store.
type home struct {
	t     *testing.T
	dir   string
	store *Store
	clock time.Time
}

func newHome(t *testing.T) *home {
	t.Helper()
	dir := actual(filepath.Join(t.TempDir(), "ann"))
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", dir)
	for _, name := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial", "XDG_CONFIG_HOME"} {
		t.Setenv(name, "")
	}
	h := &home{t: t, dir: dir, store: Open(), clock: time.Now()}
	h.store.now = func() time.Time { return h.clock }
	h.store.space = func(string) (uint64, uint64, error) { return 100 << 30, 200 << 30, nil }
	return h
}

func (h *home) path(name string) string { return filepath.Join(h.dir, filepath.FromSlash(name)) }

// put writes files; the content of each is its own name.
func (h *home) put(names ...string) {
	h.t.Helper()
	for _, name := range names {
		if err := os.MkdirAll(filepath.Dir(h.path(name)), 0755); err != nil {
			h.t.Fatal(err)
		}
		if err := os.WriteFile(h.path(name), []byte(name), 0644); err != nil {
			h.t.Fatal(err)
		}
	}
}

func (h *home) paths(names ...string) (paths []string) {
	for _, name := range names {
		paths = append(paths, h.path(name))
	}
	return paths
}

func (h *home) keep(rules Rules, names ...string) *Batch {
	h.t.Helper()
	b, err := h.store.Keep(h.paths(names...), nil, rules, noEnd)
	if err != nil {
		h.t.Fatal(err)
	}
	if b == nil {
		h.t.Fatalf("nothing found at %v", names)
	}
	return b
}

// remove deletes the way a command does, with the store around it.
func (h *home) remove(names ...string) Item {
	h.t.Helper()
	b := h.keep(everything, names...)
	for _, name := range names {
		if err := os.RemoveAll(h.path(name)); err != nil {
			h.t.Fatal(err)
		}
	}
	h.clock = h.clock.Add(time.Second)
	defer h.store.Tidy()
	return b.Settle()
}

func (h *home) restore(id string) Restored {
	h.t.Helper()
	result, err := h.store.Restore(id)
	if err != nil {
		h.t.Fatal(err)
	}
	return result
}

// files lists the home folder, without the store.
func (h *home) files() []string {
	h.t.Helper()
	names := []string{}
	err := filepath.WalkDir(h.dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".remotearc" {
				return filepath.SkipDir
			}
			return nil
		}
		rest, _ := filepath.Rel(h.dir, path)
		names = append(names, filepath.ToSlash(rest))
		return nil
	})
	if err != nil {
		h.t.Fatal(err)
	}
	return names
}

// nothingLeft: no batch, no lock and no mark.
func (h *home) nothingLeft() {
	h.t.Helper()
	if left, _ := os.ReadDir(h.store.root); len(left) != 0 {
		h.t.Fatalf("left behind: %v", left)
	}
}

func (h *home) read(name string) string {
	h.t.Helper()
	b, err := os.ReadFile(h.path(name))
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

func equal(t *testing.T, what string, got, want any) {
	t.Helper()
	if g, ok := got.([]string); ok {
		w := want.([]string)
		slices.Sort(g)
		slices.Sort(w)
		if slices.Equal(g, w) {
			return
		}
	} else if got == want {
		return
	}
	t.Fatalf("%s:\n got %v\nwant %v", what, got, want)
}
