package execution

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// movedHome is a home folder whose Desktop the computer keeps at real.
func movedHome(t *testing.T, real string) (home, at string) {
	t.Helper()
	home = tempDir(t)
	t.Setenv("REMOTEARC_HOME", home)
	at = filepath.Join(home, filepath.FromSlash(real))
	touch(t, at+"/")
	before := homeFolder
	t.Cleanup(func() { homeFolder = before })
	homeFolder = func(name string) string {
		if name == "Desktop" {
			return at
		}
		return ""
	}
	return home, at
}

func writeAt(t *testing.T, path string, p protocol.Policy) (map[string]any, error) {
	t.Helper()
	result, err := New("managed").Call(context.Background(), "write_file", map[string]any{"path": path, "content": "hi\n"}, p)
	if err != nil {
		return nil, err
	}
	return payload(t, result), nil
}

func keeper() string {
	if runtime.GOOS == "windows" {
		return "Windows"
	}
	return "This computer"
}

// Without this, the AI would make a second Desktop that nobody looks at and
// say that the file is on the Desktop.
func TestAFileForAMovedDesktopIsNotWrittenBesideIt(t *testing.T) {
	home, real := movedHome(t, "OneDrive/Desktop")
	for _, path := range []string{"~/Desktop/plans/q3.md", filepath.Join(home, "Desktop", "plans", "q3.md")} {
		_, err := writeAt(t, path, protocol.Policy{})
		if err == nil || !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: written, or refused for another reason: %v", path, err)
		}
		first, hint, _ := strings.Cut(err.Error(), "\n\n")
		if !strings.HasPrefix(first, "FOLDER_MOVED: ") || strings.Count(first, "FOLDER_MOVED") != 1 || !strings.Contains(first, filepath.Join(home, "Desktop")) {
			t.Errorf("%s: the code and the folder that is not there come first: %q", path, first)
		}
		if want := "Nothing was written. " + keeper() + " keeps Desktop at " + real + ", so this may be " + filepath.Join(real, "plans", "q3.md") + "."; hint != want {
			t.Errorf("%s:\n%s\nwant:\n%s", path, hint, want)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "Desktop")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("a second Desktop was made: %v", err)
	}
	if left, _ := os.ReadDir(filepath.Join(home, ".remotearc", "undo")); len(left) != 0 {
		t.Fatalf("a refused write left an Undo record: %v", left)
	}
}

// The owner is not asked to allow a write that would be refused anyway.
func TestAMovedFolderIsNamedBeforeTheOwnerIsAsked(t *testing.T) {
	home, real := movedHome(t, "OneDrive/Desktop")
	p := protocol.Policy{WorkspaceRoots: []string{filepath.Join(home, "work")}}
	_, err := writeAt(t, "~/Desktop/q3.md", p)
	if err == nil || !strings.HasPrefix(err.Error(), "FOLDER_MOVED: ") || !strings.Contains(err.Error(), real) {
		t.Fatalf("%v", err)
	}
	blocked := "Blocked by Remote Arc Trusted Write Locations: "
	for _, path := range []string{"~/Documents/q3.md", filepath.Join(real, "q3.md")} {
		if _, err = writeAt(t, path, p); err == nil || !strings.HasPrefix(err.Error(), blocked) {
			t.Fatalf("%s: %v", path, err)
		}
	}
	// Where the folder is stays unsaid when the owner protects it.
	p.SensitivePaths = []string{filepath.Join(home, "OneDrive")}
	if _, err = writeAt(t, "~/Desktop/q3.md", p); err == nil || !strings.HasPrefix(err.Error(), blocked) {
		t.Fatalf("%v", err)
	}
	// With the old folder there, the owner is asked as for any other place.
	touch(t, filepath.Join(home, "Desktop")+"/")
	if _, err = writeAt(t, "~/Desktop/q3.md", protocol.Policy{WorkspaceRoots: p.WorkspaceRoots}); err == nil || !strings.HasPrefix(err.Error(), blocked) {
		t.Fatalf("%v", err)
	}
}

func TestAFileForAnOldDesktopThatIsStillThereIsWritten(t *testing.T) {
	home, real := movedHome(t, "OneDrive/Desktop")
	touch(t, filepath.Join(home, "Desktop")+"/")
	got, err := writeAt(t, "~/Desktop/q3.md", protocol.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(home, "Desktop", "q3.md")); err != nil || string(b) != "hi\n" {
		t.Fatalf("written: %q %v", b, err)
	}
	if want := keeper() + " keeps Desktop at " + real + "; this file is not in it."; got["note"] != want {
		t.Fatalf("note: %v\nwant: %s", got["note"], want)
	}
}

// Writes that have nothing to do with a moved folder answer as before.
func TestOtherWritesAreLeftAlone(t *testing.T) {
	for _, tc := range []struct {
		name, real, path string
		policy           func(home string) protocol.Policy
	}{
		{name: "the real place", real: "OneDrive/Desktop", path: "OneDrive/Desktop/q3.md"},
		{name: "a folder that did not move", real: "Desktop", path: "Desktop/q3.md"},
		{name: "a folder the computer says nothing about", real: "OneDrive/Desktop", path: "Documents/q3.md"},
		{name: "a folder of another name", real: "OneDrive/Desktop", path: "Desktop 2/q3.md"},
		{name: "a Desktop that is not the home folder's", real: "OneDrive/Desktop", path: "work/Desktop/q3.md"},
		// Nothing says where the folder is, not even that it moved.
		{name: "moved somewhere protected", real: "OneDrive/Desktop", path: "Desktop/q3.md", policy: func(home string) protocol.Policy {
			return protocol.Policy{SensitivePaths: []string{filepath.Join(home, "OneDrive")}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, _ := movedHome(t, tc.real)
			if tc.real == "Desktop" {
				if err := os.Remove(filepath.Join(home, "Desktop")); err != nil {
					t.Fatal(err)
				}
			}
			p := protocol.Policy{}
			if tc.policy != nil {
				p = tc.policy(home)
			}
			got, err := writeAt(t, filepath.Join(home, filepath.FromSlash(tc.path)), p)
			if err != nil {
				t.Fatal(err)
			}
			if got["note"] != nil {
				t.Fatalf("said something: %v", got)
			}
			if _, err = os.Stat(filepath.Join(home, filepath.FromSlash(tc.path))); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// Some people link the folder in their language to ~/Desktop.
func TestAFolderThatLeadsBackToTheUsualPlaceHasNotMoved(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	home, real := movedHome(t, "Schreibtisch")
	touch(t, filepath.Join(home, "Desktop")+"/")
	if err := os.Remove(real); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, "Desktop"), real); err != nil {
		t.Fatal(err)
	}
	got, err := writeAt(t, "~/Desktop/q3.md", protocol.Policy{})
	if err != nil || got["note"] != nil {
		t.Fatalf("%v %v", got, err)
	}
}

// Linux tells letter case apart: ~/desktop is a folder of its own there.
func TestAnotherLetterCaseIsAnotherFolderWhereItCounts(t *testing.T) {
	home, _ := movedHome(t, "OneDrive/Desktop")
	_, err := writeAt(t, "~/desktop/q3.md", protocol.Policy{})
	if runtime.GOOS == "windows" {
		if err == nil {
			t.Fatal("Windows does not tell desktop from Desktop")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(home, "desktop", "q3.md")); err != nil {
		t.Fatal(err)
	}
}

// A drive that does not answer must not hold up the write, and what the owner
// protects is not known then, so nothing is said.
func TestAPlaceThatDoesNotAnswerIsNotNamed(t *testing.T) {
	home, real := movedHome(t, "OneDrive/Desktop")
	h := newHinter(protocol.Policy{}, runtime.GOOS)
	enforce, release := h.enforce, make(chan struct{})
	h.enforce = func(path string, p protocol.Policy, workspace bool) (string, error) {
		if path == real {
			<-release
		}
		return enforce(path, p, workspace)
	}
	defer close(release)
	before := homeFolderBudget
	defer func() { homeFolderBudget = before }()
	homeFolderBudget = 1
	if note, err := h.beforeWrite(filepath.Join(home, "Desktop", "q3.md")); note != "" || err != nil {
		t.Fatalf("%q %v", note, err)
	}
}

func TestAReceivedFileFollowsTheSameRule(t *testing.T) {
	fastTransfers(t)
	home, real := movedHome(t, "OneDrive/Desktop")
	c := New("managed")
	c.Transfers = staged([]byte("mov"))
	defer c.Close()
	args := receiveArgs("~/Desktop/film.mov", []byte("mov"))
	_, err := c.Call(context.Background(), "receive_file", args, protocol.Policy{})
	if err == nil || !strings.HasPrefix(err.Error(), "FOLDER_MOVED: ") || !strings.HasSuffix(err.Error(), "so this may be "+filepath.Join(real, "film.mov")+".") {
		t.Fatalf("accepted, or refused for another reason: %v", err)
	}
	touch(t, filepath.Join(home, "Desktop")+"/")
	result, err := c.Call(context.Background(), "receive_file", args, protocol.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	got := payload(t, result)
	c.WaitTransfers()
	if got["accepted"] != true || got["note"] != keeper()+" keeps Desktop at "+real+"; this file is not in it." {
		t.Fatalf("%v", got)
	}
}
