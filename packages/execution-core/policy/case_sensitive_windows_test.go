package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// The name of a computer, a share, a WSL distribution or a drive never tells
// letter case apart, and Windows can hand it back as the caller spelled it. The
// disk is not asked about it: its answer may not be usable there.
func TestVolumesNeverTellLetterCaseApart(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		same bool
	}{
		{`\\WSL.localhost\Ubuntu\home\dev`, `\\wsl.localhost\ubuntu\home\dev`, true},
		{`C:\Work`, `c:\Work`, true},
		{`\\wsl.localhost\Ubuntu\home\Dev`, `\\wsl.localhost\Ubuntu\home\dev`, false},
		{`\\wsl.localhost\Ubuntu\home`, `\\wsl.localhost\Debian\home`, false},
		{`C:\Work`, `D:\Work`, false},
		{`\\wsl.localhost\Ubuntu\`, `\\wsl.localhost\Ubuntu`, true},
	} {
		if got := sameSpelling(tc.a, tc.b); got != tc.same {
			t.Errorf("%s and %s: %v", tc.a, tc.b, got)
		}
	}
}

// A path in a whole share or distribution, and one spelled as the trusted folder,
// is allowed without a question to the disk: no computer answers to this name.
func TestATrustedVolumeIsNotLookedUp(t *testing.T) {
	for _, root := range []string{`\\no.such.computer.invalid\Share`, `\\NO.such.computer.invalid\share\`, `\\no.such.computer.invalid\Share\Work`} {
		if !leadsThrough(`\\no.such.computer.invalid\Share\Work\Src\File.txt`, root) {
			t.Errorf("%s does not hold its own folder", root)
		}
	}
}

// The same over a real share: this computer's own drive.
func TestATrustedShareIsOneInAnyLetterCase(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	rest := dir[len(filepath.VolumeName(dir)):]
	drive := dir[:1]
	lower := `\\localhost\` + strings.ToLower(drive) + `$` + rest
	upper := `\\LOCALHOST\` + strings.ToUpper(drive) + `$` + rest
	if _, err := os.Stat(lower); err != nil {
		cannotRunHere(t, "this computer's drives are not shared: %v", err)
	}
	for _, trusted := range []string{lower, upper} {
		for _, target := range []string{lower, upper} {
			if _, err := Enforce(filepath.Join(target, "New", "File.txt"), protocol.Policy{WorkspaceRoots: []string{trusted}}, true); err != nil {
				t.Errorf("trusted %s refuses %s: %v", trusted, target, err)
			}
		}
	}
}
