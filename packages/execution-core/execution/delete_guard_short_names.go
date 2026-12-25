package execution

import (
	"path/filepath"
	"regexp"
	"strings"
)

// Windows also gives folders a short name (ADMINI~1). A path written with one
// must be judged like the same path written out.

// shortNameRe finds what may be a short name. A folder may really be called
// backup~2, so only the disk can tell.
var shortNameRe = regexp.MustCompile(`~\d`)

// realPath is the path as the disk names it: without short names and links.
// longPath only writes short names out (short_names_windows.go). Tests replace
// both.
var (
	realPath = filepath.EvalSymlinks
	longPath = systemLongPath
)

// expandShortNames replaces 8.3 names (ADMINI~1) with long names by resolving the
// nearest existing ancestor; the not-yet-existing remainder is kept as written.
// It fails when that remainder may be a short name of something: what the disk
// itself calls a folder is its real name.
func expandShortNames(abs string) (string, bool) {
	rest := []string{}
	for dir := abs; ; {
		if real, err := realPath(dir); err == nil {
			missing := strings.Join(rest, `\`)
			return normWin(real + `\` + missing), !shortNameRe.MatchString(missing)
		}
		parent := parentOf(true, dir)
		if parent == dir {
			return "", false
		}
		rest = append([]string{dir[strings.LastIndex(dir, `\`)+1:]}, rest...)
		dir = parent
	}
}

// longForms are the other names of a protected folder that is given with a short
// one, as an environment variable may do: written out, and where its links lead.
func longForms(folder string) []string {
	if !shortNameRe.MatchString(folder) {
		return nil
	}
	forms := []string{}
	if long, ok := longPath(folder); ok {
		forms = append(forms, normWin(long))
	}
	if real, ok := expandShortNames(folder); ok && (len(forms) == 0 || forms[0] != real) {
		forms = append(forms, real)
	}
	return forms
}
