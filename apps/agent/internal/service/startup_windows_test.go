package service

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

// The note as Windows keeps it, in a key of the test's own: the person's is never written.
func TestWindowsNoteIsReadFromTheRegistry(t *testing.T) {
	const path = `Software\RemoteArc Test\StartupApproved`
	key, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	defer registry.DeleteKey(registry.CURRENT_USER, path)
	defer key.Close()
	read := func() *bool { return startupTurnedOff(path) }
	if off := read(); off == nil || *off {
		t.Errorf("no note: %v", off)
	}
	if off := startupTurnedOff(path + `\missing`); off == nil || *off {
		t.Errorf("no key: %v", off)
	}
	for first, want := range map[byte]bool{2: false, 3: true} {
		if err := key.SetBinaryValue(startupName, append([]byte{first}, make([]byte, 11)...)); err != nil {
			t.Fatal(err)
		}
		if off := read(); off == nil || *off != want {
			t.Errorf("first byte %d: %v", first, off)
		}
	}
	if err := key.SetStringValue(startupName, "on"); err != nil {
		t.Fatal(err)
	}
	if off := read(); off != nil {
		t.Errorf("a note of another kind: %v", *off)
	}
}
