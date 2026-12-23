package kept

import (
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// Some programs let nobody else read what they have open.
func TestAListSomebodyHasForThemselves(t *testing.T) {
	h := newHome(t)
	h.put("a.md")
	item := h.remove("a.md")
	name, err := windows.UTF16PtrFromString(filepath.Join(h.store.dir(item.ID), "item.json"))
	if err != nil {
		t.Fatal(err)
	}
	other, err := windows.CreateFile(name, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	equal(t, "listed", len(h.store.List()), 0)
	windows.CloseHandle(other)
	equal(t, "listed later", len(h.store.List()), 1)
	equal(t, "back", h.restore(item.ID).Files, 1)
}

// Two disks have no folder in common.
func TestTheFoldersToDeleteOneAtATimeOnTwoDisks(t *testing.T) {
	for _, order := range [][]file{{{Path: `C:\a\x.md`}, {Path: `D:\b\y.md`}}, {{Path: `D:\b\y.md`}, {Path: `C:\a\x.md`}}} {
		if got := largest(order); got != nil {
			t.Errorf("%v: %v", order, got)
		}
	}
}
