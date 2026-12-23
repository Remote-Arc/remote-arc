package homefolders

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// newHome is an empty home folder on a computer that says nothing about it.
func newHome(t *testing.T) string {
	t.Helper()
	home := filepath.Join(t.TempDir(), "ann")
	if err := os.MkdirAll(filepath.Join(home, ".config"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", home)
	for _, name := range []string{"OneDrive", "OneDriveConsumer", "OneDriveCommercial", "XDG_CONFIG_HOME"} {
		t.Setenv(name, "")
	}
	return home
}

func userDirs(t *testing.T, dir, list string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "user-dirs.dirs"), []byte(list), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUserDirsSayWhereALinuxDesktopKeepsItsFolders(t *testing.T) {
	home := newHome(t)
	elsewhere := filepath.Join(t.TempDir(), "Musik")
	userDirs(t, filepath.Join(home, ".config"), `# This file is written by xdg-user-dirs-update
XDG_DESKTOP_DIR="$HOME/Schreibtisch"
XDG_DOWNLOAD_DIR="$HOME/Laden/Neu/"
XDG_DOCUMENTS_DIR="$HOME/"
#XDG_PICTURES_DIR="$HOME/Bilder"
XDG_MUSIC_DIR="`+elsewhere+`"
XDG_VIDEOS_DIR="`+home+`"
`)
	for name, want := range map[string]string{
		"Desktop":   filepath.Join(home, "Schreibtisch"),
		"Downloads": filepath.Join(home, "Laden", "Neu"),
		"Documents": "", // "$HOME/" says there is none
		"Pictures":  "", // a comment
		"Music":     elsewhere,
	} {
		if got := userDir(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if runtime.GOOS != "linux" {
		return
	}
	for name, want := range map[string]string{"Desktop": filepath.Join(home, "Schreibtisch"), "Documents": "", "Videos": "", "Public": ""} {
		if got := At(name); got != want {
			t.Errorf("this computer: %s is at %q, want %q", name, got, want)
		}
	}
	other := t.TempDir()
	userDirs(t, other, `XDG_DESKTOP_DIR="$HOME/Bureau"`)
	t.Setenv("XDG_CONFIG_HOME", other)
	if got := At("Desktop"); got != filepath.Join(home, "Bureau") {
		t.Errorf("settings kept elsewhere: %q", got)
	}
}

func TestPlacesAreAllThatTheFolderMayBe(t *testing.T) {
	home := newHome(t)
	usual := filepath.Join(home, "Desktop")
	before := system
	defer func() { system = before }()
	system = func(string) string { return "" }
	expect := func(what string, want ...string) {
		t.Helper()
		if got := Places("Desktop"); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	expect("the computer says nothing", usual)
	system = func(string) string { return usual }
	expect("not moved", usual)

	disk := filepath.Join(t.TempDir(), "Desktop")
	system = func(string) string { return disk }
	expect("moved to another disk", usual, disk)

	drive, work := filepath.Join(home, "OneDrive"), filepath.Join(home, "OneDrive - Contoso")
	t.Setenv("OneDrive", drive)
	t.Setenv("OneDriveConsumer", drive)
	t.Setenv("OneDriveCommercial", work)
	userDirs(t, filepath.Join(home, ".config"), `XDG_DESKTOP_DIR="$HOME/Schreibtisch"`)
	expect("everything at once", usual, filepath.Join(drive, "Desktop"), filepath.Join(work, "Desktop"), filepath.Join(home, "Schreibtisch"), disk)

	if got := Places("Public"); got != nil {
		t.Errorf("a folder the computer is not asked about: %q", got)
	}
}
