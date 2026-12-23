package policy

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// cannotRunHere skips a test this computer has no means for. In CI on Windows it
// fails instead: "go test" does not say what it skipped, and nothing else there
// tests these rules on a real disk.
func cannotRunHere(t *testing.T, why string, args ...any) {
	t.Helper()
	if runtime.GOOS == "windows" && os.Getenv("CI") != "" {
		t.Fatalf("not tested: "+why, args...)
	}
	t.Skipf(why, args...)
}

// caseSensitiveFolder returns an empty folder in which "Work" and "WORK" are two
// names. Windows folders can be set to that, as WSL does for its own.
func caseSensitiveFolder(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("fsutil.exe", "file", "setCaseSensitiveInfo", dir, "enable").CombinedOutput(); err != nil {
			cannotRunHere(t, "this Windows cannot tell letter case apart in a folder: %v: %s", err, out)
		}
	}
	for _, name := range []string{"probe", "PROBE"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			cannotRunHere(t, "this disk ignores letter case: %v", err)
		}
	}
	return dir
}

// Under the rules of Windows a trusted folder is one folder in any letter case.
// Where the disk tells case apart, the folder beside it is another one, there or
// not, and trust in the first is no trust in the second.
func TestTrustEndsAtTheFolderWhereLetterCaseCounts(t *testing.T) {
	dir := caseSensitiveFolder(t)
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	trusted, beside := filepath.Join(dir, "Work"), filepath.Join(dir, "WORK")
	for _, name := range []string{trusted, beside, filepath.Join(trusted, "Src")} {
		if err := os.Mkdir(name, 0700); err != nil {
			t.Fatal(err)
		}
	}
	reach := func(target string, p protocol.Policy) error {
		_, err := enforce(target, p, true, "windows", func(string) string { return "" })
		return err
	}
	for name, p := range map[string]protocol.Policy{
		"trusted folder": {WorkspaceRoots: []string{trusted}},
		"task workspace": {TaskWorkspaceRoot: trusted},
	} {
		for _, inside := range []string{trusted, filepath.Join(trusted, "New.txt"), filepath.Join(trusted, "Src", "Deep", "New.txt")} {
			if err := reach(inside, p); err != nil {
				t.Errorf("%s refuses its own %s: %v", name, inside, err)
			}
		}
		for _, outside := range []string{beside, filepath.Join(beside, "New.txt"), filepath.Join(dir, "wOrK", "New.txt"), dir} {
			if reach(outside, p) == nil {
				t.Errorf("%s reaches %s", name, outside)
			}
		}
	}

	// An exception to the protected paths names one path in the same way.
	vault := protocol.Policy{SensitivePaths: []string{filepath.Join(dir, "Vault")}, SensitiveAllowPaths: []string{filepath.Join(dir, "Vault", "Public")}}
	for _, name := range []string{"Vault", "VAULT", "Vault/Public", "VAULT/Public"} {
		if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(name)), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := reach(filepath.Join(dir, "Vault", "Public", "a.txt"), vault); err != nil {
		t.Errorf("exception refused: %v", err)
	}
	if reach(filepath.Join(dir, "VAULT", "Public", "a.txt"), vault) == nil {
		t.Error("an exception opens the folder beside the protected one")
	}
}

// Earlier releases saved trusted folders in lower case. Where letter case counts,
// that name may not be on disk. It still means the one folder there is that
// differs only in case, at every level, and none when there are two.
func TestASavedSpellingMeansTheOnlyFolderItCan(t *testing.T) {
	for _, tc := range []struct {
		name    string
		folders []string
		saved   string
		target  string
		allowed bool
	}{
		{"one folder", []string{"Work"}, "work", "Work/New.txt", true},
		{"one folder, a level down", []string{"Work/Src"}, "work/src", "Work/Src/Deep/New.txt", true},
		{"one folder, the target spelled wrong", []string{"Work"}, "work", "WORK/New.txt", false},
		{"two folders", []string{"Work", "WORK"}, "work", "Work/New.txt", false},
		{"two folders in the middle", []string{"Work/Src", "WORK/Src"}, "work/src", "Work/Src/New.txt", false},
		{"two folders at the end", []string{"Work/Src", "Work/SRC"}, "work/src", "Work/Src/New.txt", false},
		{"the saved name is there itself", []string{"work", "Work"}, "work", "Work/New.txt", false},
		{"nothing there yet", nil, "later", "Later/New.txt", true},
		{"nothing there yet, below one that is", []string{"Work"}, "work/later", "Work/Later/New.txt", true},
		{"chosen again, spelled as on disk", []string{"Work", "WORK"}, "Work", "Work/New.txt", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := caseSensitiveFolder(t)
			t.Setenv("REMOTEARC_HOME", t.TempDir())
			for _, name := range tc.folders {
				if err := os.MkdirAll(filepath.Join(dir, filepath.FromSlash(name)), 0700); err != nil {
					t.Fatal(err)
				}
			}
			p := protocol.Policy{WorkspaceRoots: []string{filepath.Join(dir, filepath.FromSlash(tc.saved))}}
			_, err := enforce(filepath.Join(dir, filepath.FromSlash(tc.target)), p, true, "windows", os.Getenv)
			if (err == nil) != tc.allowed {
				t.Fatalf("trusted %s, writing %s: %v", tc.saved, tc.target, err)
			}
			// Refused for its letter case alone, it says what helps.
			if err != nil && (!strings.Contains(err.Error(), "outside the allowed write roots") || !strings.Contains(err.Error(), "letter case")) {
				t.Errorf("does not say why: %v", err)
			}
		})
	}
	if runtime.GOOS != "windows" { // links need a right there that people seldom have
		dir := caseSensitiveFolder(t)
		if err := os.Symlink(filepath.Join(dir, "gone"), filepath.Join(dir, "Work")); err != nil {
			t.Fatal(err)
		}
		p := protocol.Policy{WorkspaceRoots: []string{filepath.Join(dir, "work")}}
		if _, err := enforce(filepath.Join(dir, "WORK", "New.txt"), p, true, "windows", os.Getenv); err == nil {
			t.Error("a link to nothing stands for the trusted folder")
		}
	}
	other := protocol.Policy{WorkspaceRoots: []string{t.TempDir()}}
	if _, err := enforce(filepath.Join(t.TempDir(), "x"), other, true, "windows", os.Getenv); err == nil || strings.Contains(err.Error(), "letter case") {
		t.Errorf("another folder is explained by its letter case: %v", err)
	}
}
