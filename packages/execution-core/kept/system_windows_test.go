package kept

import (
	"encoding/binary"
	"io"
	"os"
	"os/exec"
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

// openMarked opens a file itself, whichever program looks after it.
func openMarked(t *testing.T, path string, access uint32) *os.File {
	t.Helper()
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(name, access, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		t.Fatal(err)
	}
	return os.NewFile(uintptr(h), path)
}

// mark does to a file what OneDrive does to those in its folder: a program of its own
// looks after it. This one has a mark that no program here knows.
func mark(t *testing.T, path string) {
	t.Helper()
	data := make([]byte, 8+16+4) // the mark, the length of what follows the GUID, the GUID, 4 bytes
	binary.LittleEndian.PutUint32(data, 0x1234)
	binary.LittleEndian.PutUint16(data[4:], 4)
	copy(data[8:], "a program's GUID")
	f := openMarked(t, path, windows.GENERIC_WRITE)
	defer f.Close()
	var n uint32
	if err := windows.DeviceIoControl(windows.Handle(f.Fd()), windows.FSCTL_SET_REPARSE_POINT, &data[0], uint32(len(data)), nil, 0, &n, nil); err != nil {
		t.Fatalf("mark: %v", err)
	}
	if info, err := os.Lstat(path); err != nil || info.Mode().IsRegular() {
		t.Fatalf("Go takes a marked file for a usual one: %v %v", info, err)
	}
}

// Files in OneDrive are not regular ones to Go. They were passed over, and the AI did
// not hear that they were gone for good.
func TestAFileThatAProgramLooksAfter(t *testing.T) {
	h := newHome(t)
	h.put("drive/plan.md", "drive/other.md")
	mark(t, h.path("drive/plan.md"))
	for _, name := range []string{"drive/plan.md", "drive"} {
		item := h.remove(name)
		if name == "drive" {
			equal(t, name, item.Files, 2)
		} else {
			equal(t, name, item.Files, 1)
		}
		equal(t, name+" is back", h.restore(item.ID).Files, item.Files)
		f := openMarked(t, h.path("drive/plan.md"), windows.GENERIC_READ)
		text, err := io.ReadAll(f)
		f.Close()
		if err != nil || string(text) != "drive/plan.md" {
			t.Fatalf("%s: %q %v", name, text, err)
		}
	}
}

// A junction is not a file: the folder it leads to stays, so nothing is lost.
func TestAJunctionIsNoFileThatCannotBeKept(t *testing.T) {
	h := newHome(t)
	h.put("elsewhere/plan.md", "Desktop/a.iso")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", h.path("Desktop/link"), h.path("elsewhere")).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	b := h.keep(everything, "Desktop")
	defer b.Cancel()
	equal(t, "kept", len(b.contents.Files), 1)
	equal(t, "not kept", len(b.Missed), 0)
}
