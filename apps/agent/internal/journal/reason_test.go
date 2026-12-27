package journal

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAReasonNamesNoFile(t *testing.T) {
	file := filepath.Join("home", "alex", "plan.txt")
	denied := &fs.PathError{Op: "open", Path: file, Err: errors.New("permission denied")}
	full := &os.LinkError{Op: "rename", Old: file, New: file + ".new", Err: errors.New("no space left")}
	program := &exec.Error{Name: file, Err: &fs.PathError{Op: "stat", Path: file, Err: errors.New("not found")}}
	for _, c := range []struct {
		want string
		err  error
	}{
		{"permission denied", denied},
		{"no space left", full},
		{"not found", program},
		{"Could not load the job: permission denied", fmt.Errorf("Could not load the job: %w", denied)},
		{"permission denied; no space left", errors.Join(denied, nil, full)},
		{"while undoing: no space left; refused", errors.Join(fmt.Errorf("while undoing: %w", full), errors.New("refused"))},
		// Ten files that cannot be removed for one reason are one reason.
		{"permission denied", errors.Join(denied, &fs.PathError{Op: "open", Path: file + "2", Err: errors.New("permission denied")})},
		{"systemctl: Unit is masked.", errors.New("systemctl: Unit is masked.")},
	} {
		if got := Reason(c.err); got != c.want {
			t.Errorf("%q\n got %q\nwant %q", c.err, got, c.want)
		}
	}
}

// What another program says can have a path in it too, and so can a line that
// somebody adds later.
func TestTheLogDoesNotSayWhoseComputerItIs(t *testing.T) {
	home := filepath.Join(t.TempDir(), "alex")
	t.Setenv("REMOTEARC_HOME", home)
	var window strings.Builder
	j := &Journal{Dir: filepath.Join(home, ".remotearc", "logs"), Output: &window}
	unit := filepath.Join(home, ".config", "systemd")
	j.Log("warn", "Could not enable recovery: systemctl: File "+unit+" already exists, see "+home)
	j.Log("info", "Another folder: "+home+"andra")
	j.Settle()
	_, log := j.Read(nil)
	for place, said := range map[string]string{"log": log, "window": window.String()} {
		if !strings.Contains(said, "File ~"+strings.TrimPrefix(unit, home)+" already exists, see ~\n") {
			t.Errorf("%s: %s", place, said)
		}
		if !strings.Contains(said, "Another folder: "+home+"andra\n") {
			t.Errorf("%s changed the name of another folder: %s", place, said)
		}
	}
}

// A program in a container may have no home folder, or the whole disk as one.
func TestNoHomeFolderIsNothingToHide(t *testing.T) {
	for _, home := range []string{"", ".", string(filepath.Separator), filepath.VolumeName(os.TempDir()) + string(filepath.Separator)} {
		if got := hideHome("a/b "+home+" c", home); got != "a/b "+home+" c" {
			t.Errorf("home %q: %q", home, got)
		}
	}
}
