package agent

import (
	"path/filepath"
	"testing"
)

// A container whose root is an overlay lists no local disk, so its root
// filesystem is measured instead.
func TestLinuxDisksFallBackToTheRootFilesystem(t *testing.T) {
	got := linuxDisks("overlay / overlay rw 0 0\nproc /proc proc rw 0 0\n")
	if len(got) != 1 || got[0].Name != "/" || !got[0].System || got[0].TotalMB == 0 || got[0].AvailableMB > got[0].TotalMB {
		t.Fatalf("fallback disks = %+v", got)
	}
	if _, ok := statDisk(filepath.Join(t.TempDir(), "missing")); ok {
		t.Fatal("a mount point that is gone is not measured")
	}
}
