package execution

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// The Git Bash, WSL and folder-variable spellings of the Desktop reach the same
// rule as C:\Users\…\Desktop: a write for a moved Desktop is refused with
// FOLDER_MOVED, and no second Desktop is made.
func TestAMovedDesktopSpelledOtherWaysIsNotWrittenBesideIt(t *testing.T) {
	home, _ := movedHome(t, "OneDrive/Desktop")
	unix := "/" + strings.ToLower(home[:1]) + filepath.ToSlash(home[2:]) + "/Desktop/plans/q3.md"
	for _, path := range []string{
		unix,
		"/mnt" + unix,
		`%USERPROFILE%\Desktop\plans\q3.md`,
		`$env:USERPROFILE\Desktop\plans\q3.md`,
		`"` + filepath.Join(home, "Desktop", "plans", "q3.md") + `"`,
	} {
		_, err := writeAt(t, path, protocol.Policy{})
		if err == nil || !errors.Is(err, fs.ErrNotExist) || !strings.HasPrefix(err.Error(), "FOLDER_MOVED: ") {
			t.Errorf("%s: written, or refused for another reason: %v", path, err)
		}
		if _, err := os.Stat(filepath.Join(home, "Desktop")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: a second Desktop was made: %v", path, err)
		}
	}
}
