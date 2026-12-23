package kept

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Restored is what came of putting files back.
type Restored struct {
	Files int `json:"files"`
	// Beside are files put next to a newer one of the same name, which stays
	// as it is.
	Beside []string `json:"beside,omitempty"`
	// Left could not be put back and are still kept.
	Left int `json:"left,omitempty"`
}

// ErrBusy: the command that deletes these files still runs, or they are being
// put back already.
var ErrBusy = errors.New("The command that deleted these files is still running. Try again when it has ended.")

// Restore puts the files of one command back where they were, with their
// content, mode and time. It never writes over a file.
func (s *Store) Restore(id string) (Restored, error) {
	item, release, err := s.open(id, s.lockSoon)
	if err != nil {
		return Restored{}, err
	}
	defer release()
	c, err := s.contents(id)
	if err != nil {
		return Restored{}, err
	}
	result, left := Restored{}, []file{}
	var firstError error
	made := newFolders{known: map[string]folder{}}
	for _, f := range c.Folders {
		made.known[f.Path] = f
	}
	for _, f := range c.Files {
		at, err := s.putBack(id, f, &made)
		if err != nil {
			left = append(left, f)
			if firstError == nil {
				firstError = err
			}
			continue
		}
		result.Files++
		if at != f.Path {
			result.Beside = append(result.Beside, at)
		}
	}
	made.finish()
	result.Left = len(left)
	if len(left) == 0 {
		s.remove(id)
		return result, nil
	}
	item.Files, item.Bytes, item.Changed = len(left), 0, 0
	for _, f := range left {
		item.Bytes += f.Bytes
	}
	_ = s.save(item, contents{Files: left, Folders: c.Folders})
	if result.Files == 0 {
		return result, firstError
	}
	return result, nil
}

// putBack returns where the file is now.
func (s *Store) putBack(id string, f file, made *newFolders) (string, error) {
	if err := made.make(filepath.Dir(f.Path)); err != nil {
		return "", err
	}
	held := s.file(id, f.N)
	for n := 0; n < 100; n++ {
		at := beside(f.Path, n)
		var err error
		if f.Link != "" {
			err = os.Symlink(f.Link, at)
		} else {
			err = moveNew(held, at)
		}
		if err == nil {
			return at, nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	return "", fs.ErrExist
}

// beside is the n-th name to try: "plan.md", "plan (restored).md",
// "plan (restored 2).md".
func beside(path string, n int) string {
	if n == 0 {
		return path
	}
	mark := " (restored)"
	if n > 1 {
		mark = fmt.Sprintf(" (restored %d)", n)
	}
	dir, name := filepath.Split(path)
	ext := filepath.Ext(name)
	if ext == name {
		ext = "" // .env has no other name
	}
	return filepath.Join(dir, strings.TrimSuffix(name, ext)+mark+ext)
}

// moveNew moves a file to a name that is free, and fails if it is not. A rename
// would write over a file that appeared a moment ago.
func moveNew(from, to string) error {
	info, err := os.Lstat(from)
	if err != nil {
		return err
	}
	if os.Link(from, to) != nil {
		// The name is taken, which copyNew finds out as well, or the folder is
		// on another disk now.
		if err := copyNew(from, to, info); err != nil {
			return err
		}
	}
	_ = os.Remove(from)
	if info.Mode().Perm()&0200 == 0 {
		keepReadOnly(to)
	}
	return nil
}

func copyNew(from, to string, info fs.FileInfo) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	if closed := out.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Chtimes(to, info.ModTime(), info.ModTime())
	}
	if err == nil {
		err = os.Chmod(to, info.Mode().Perm())
	}
	if err != nil {
		_ = os.Remove(to)
	}
	return err
}

// newFolders makes the folders that are gone, and gives them back their mode
// and time once everything is in them.
type newFolders struct {
	known map[string]folder
	made  []string
}

func (n *newFolders) make(dir string) error {
	missing := []string{}
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Stat(at); err == nil || at == filepath.Dir(at) {
			break
		}
		missing = append(missing, at)
	}
	if len(missing) == 0 {
		return nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	n.made = append(n.made, missing...)
	return nil
}

func (n *newFolders) finish() {
	// The deepest first: a folder may get a mode that keeps this user out.
	sort.Slice(n.made, func(i, j int) bool { return len(n.made[i]) > len(n.made[j]) })
	for _, dir := range n.made {
		was, ok := n.known[dir]
		if !ok {
			_ = os.Chmod(dir, 0755)
			continue
		}
		_ = os.Chmod(dir, was.Mode)
		_ = os.Chtimes(dir, was.Modified, was.Modified)
	}
}
