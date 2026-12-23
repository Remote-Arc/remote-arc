package execution

import (
	"errors"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/homefolders"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// An AI asked for a file on the Desktop names ~/Desktop, but the computer may
// keep the Desktop somewhere else (homefolders). A read there finds nothing and
// gets a hint (path_hints.go). A write would make a second Desktop that nobody
// looks at, so it is refused with the real place, unless that folder is there.
// The code is its own, FOLDER_MOVED: the Relay takes it as proof that nothing
// was written.
//
// The real place is named only when the policy lets the AI see it.

// homeFolder and homeFolderBudget are changed only by tests. The budget is how
// long a write waits to learn whether the AI may see the real place, which can
// be on a drive that does not answer.
var (
	homeFolder       = homefolders.At
	homeFolderBudget = 2 * time.Second
)

// movedFolder is a folder of the home that the computer keeps elsewhere.
type movedFolder struct {
	name string // such as Desktop
	old  string // its usual place, as the path spells it
	real string // where the computer keeps it
	path string // the path asked for, in the real place
}

// moved says which moved folder of the home target lies in.
func (h hinter) moved(target string) (movedFolder, bool) {
	// target is resolved, so a home folder that is a link is resolved too.
	rel, ok := relInside(h.home, target)
	if !ok {
		if home, e := policy.Canonical(h.home); e == nil {
			rel, ok = relInside(home, target)
		}
	}
	if !ok {
		return movedFolder{}, false
	}
	first, rest, _ := strings.Cut(rel, string(filepath.Separator))
	for _, name := range homefolders.Names {
		if !strings.EqualFold(first, name) {
			continue
		}
		real := h.homeFolder(name)
		if real == "" || policy.Same(real, filepath.Join(h.home, first)) {
			return movedFolder{}, false
		}
		old := strings.TrimSuffix(target, string(filepath.Separator)+rest)
		return movedFolder{name: name, old: old, real: real, path: filepath.Join(real, rest)}, true
	}
	return movedFolder{}, false
}

// mayName says whether the policy lets the AI see the real place. A real place
// that is only a link back to the usual one is not worth naming.
func (h hinter) mayName(m movedFolder) bool {
	at, e := h.enforce(m.real, h.policy, false)
	return e == nil && !policy.Same(at, m.old)
}

// place says where the computer keeps the folder.
func (h hinter) place(m movedFolder) string {
	keeper := "This computer"
	if h.goos == "windows" {
		keeper = "Windows"
	}
	return keeper + " keeps " + m.name + " at " + m.real
}

func (h hinter) suggestion(m movedFolder) string {
	return h.place(m) + ", so this may be " + m.path + "."
}

// beforeWrite is asked before target is written or its folder made. It refuses
// a file for a moved folder whose usual place is empty. When something is still
// there the write goes on, and note says where the folder is now.
func (h hinter) beforeWrite(target string) (note string, err error) {
	m, ok := h.moved(target)
	// Where letter case counts, ~/desktop is not the Desktop but a folder the
	// AI may well mean.
	if !ok || !policy.Same(filepath.Base(m.old), m.name) {
		return "", nil
	}
	if !inBudget(homeFolderBudget, func() bool { return h.mayName(m) }) {
		return "", nil
	}
	_, e := h.stat(m.old)
	if errors.Is(e, fs.ErrNotExist) {
		return "", pathHintError{codedFileError{"FOLDER_MOVED", e}, "Nothing was written. " + h.suggestion(m)}
	}
	return h.place(m) + "; this file is not in it.", nil
}

// writePath is the path a file may be written to. note, when there is one, goes
// into the result.
func writePath(args map[string]any, p protocol.Policy) (target, note string, err error) {
	raw, err := protocol.String(args, "path")
	if err != nil {
		return "", "", err
	}
	h := newHinter(p, runtime.GOOS)
	if target, err = h.enforce(raw, p, true); err == nil {
		note, err = h.beforeWrite(target)
		return target, note, err
	}
	// Outside the folders the AI may write to. Say first that the folder moved:
	// the owner would otherwise be asked to allow a write that cannot happen.
	if seen, e := h.enforce(raw, p, false); e == nil {
		if _, e = h.beforeWrite(seen); e != nil {
			return "", "", e
		}
	}
	return "", "", err
}

// inBudget runs work in the background and gives its answer, or the zero value
// when it takes longer than the budget or panics.
func inBudget[T any](budget time.Duration, work func() T) T {
	var none T
	done := make(chan T, 1)
	go func() {
		defer func() {
			if recover() != nil {
				done <- none
			}
		}()
		done <- work()
	}()
	timer := time.NewTimer(budget)
	defer timer.Stop()
	select {
	case answer := <-done:
		return answer
	case <-timer.C:
		return none
	}
}
