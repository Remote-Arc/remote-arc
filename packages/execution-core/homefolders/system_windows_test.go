package homefolders

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

func TestWindowsSaysWhereItsFoldersAre(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", "")
	for _, name := range Names {
		want, err := windows.KnownFolderPath(knownFolderIDs[name], windows.KF_FLAG_DONT_VERIFY)
		if err != nil || want == "" {
			t.Fatalf("%s: Windows does not say: %v", name, err)
		}
		if got := At(name); got != filepath.Clean(want) {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	// Another home folder is not the one Windows speaks of.
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	if got := At("Desktop"); got != "" {
		t.Errorf("a home folder of its own: %q", got)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", home)
	if At("Desktop") == "" {
		t.Error("the user's own home folder, named")
	}
}
