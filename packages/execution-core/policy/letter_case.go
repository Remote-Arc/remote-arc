package policy

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Windows ignores letter case, except in a folder that was set to tell it
// apart, mostly for WSL: there "WORK" beside a trusted "Work" is another folder.
// The functions here decide whether a path whose trusted folder is spelled
// another way still leads through that folder. A path spelled as the root is,
// which is nearly every one, never asks the disk.

// leadsThrough reports whether path runs through the folder root names, or is
// it. Both are resolved, and path is inside root but for letter case.
//
// Where the disk gives a folder no usable identity, as some network drives may,
// a root spelled another way is refused. Choosing the folder again saves it as
// it is spelled on disk, and that is not asked about.
func leadsThrough(path, root string) bool {
	at := ancestorAt(path, root)
	if sameSpelling(at, root) {
		return true
	}
	there, e := os.Stat(root)
	if e == nil {
		here, e := os.Stat(at)
		return e == nil && os.SameFile(here, there)
	}
	if !errors.Is(e, os.ErrNotExist) {
		return false
	}
	// Nothing on disk has the root's spelling, so it cannot mean another folder:
	// earlier releases saved every path in lower case. It means the one folder
	// that differs only in case, and none when there are two.
	parent, rest := existingPart(root)
	entries, e := os.ReadDir(parent)
	if e != nil {
		return false
	}
	found := []string{}
	for _, entry := range entries {
		if strings.ToLower(entry.Name()) == strings.ToLower(rest[0]) {
			found = append(found, entry.Name())
		}
	}
	switch {
	case len(found) == 0: // not there yet in any spelling
		return leadsThrough(path, parent)
	case len(found) > 1, found[0] == rest[0]: // two, or a link to nothing
		return false
	}
	next, e := resolve(filepath.Join(append([]string{parent, found[0]}, rest[1:]...)...))
	return e == nil && leadsThrough(path, next)
}

// sameSpelling reports whether two paths are the same text, but for the name of
// a drive, a computer and a share, which never tell letter case apart.
func sameSpelling(a, b string) bool {
	va, vb := filepath.VolumeName(a), filepath.VolumeName(b)
	end := string(filepath.Separator) // a whole share comes with one or without
	return strings.ToLower(va) == strings.ToLower(vb) && strings.TrimSuffix(a[len(va):], end) == strings.TrimSuffix(b[len(vb):], end)
}

// ancestorAt returns the folder above path, or path itself, as deep as root is.
func ancestorAt(path, root string) string {
	for up := depth(path) - depth(root); up > 0; up-- {
		path = filepath.Dir(path)
	}
	return path
}

func depth(path string) (n int) {
	for ; filepath.Dir(path) != path; path = filepath.Dir(path) {
		n++
	}
	return n
}

// existingPart splits a path that does not exist into the deepest folder above
// it that does, and the names below that.
func existingPart(path string) (parent string, rest []string) {
	for parent = path; filepath.Dir(parent) != parent; {
		rest = append([]string{filepath.Base(parent)}, rest...)
		parent = filepath.Dir(parent)
		if _, e := os.Stat(parent); e == nil {
			break
		}
	}
	return parent, rest
}
