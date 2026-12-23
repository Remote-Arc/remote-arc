package execution

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// deletion is something a command deletes, as far as its text says before it runs.
type deletion struct {
	path, pattern string
	// some: what is deleted is somewhere in there, as for `git clean`.
	some bool
}

// guardDeletes is the part of the guard's state that lists them in found, unless
// it is nil. The rest describes the delete command at hand.
type guardDeletes struct {
	found             *[]deletion
	some, deep, shred bool
}

var (
	// shredRe matches commands that destroy the content of a file. A second name
	// would show the same destroyed content.
	shredRe = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_-])(?:shred|srm)(?:[^a-z0-9_-]|$)`)
	// psFilterRe matches the parameters that leave some of the targets out.
	psFilterRe = regexp.MustCompile(`(?i)\s-(?:in|ex|fi)[a-z]*`)
	// cmdDeepRe matches the switch that makes del look for a name in every folder.
	cmdDeepRe = regexp.MustCompile(`(?i)/s(?:[\s/]|$)`)
)

// checkDelete checks the targets of one delete command. listed: they come from
// the command before it in a pipe.
func (st *guardState) checkDelete(name, raw string, targets []guardWord, shell shellKind, listed bool) {
	st.shred = shredRe.MatchString(raw)
	st.deep = shell == shellCmd && inList(name, "del", "erase") && cmdDeepRe.MatchString(raw)
	st.some = listed || inList(name, "find", "robocopy", "rsync") || shell == shellPS && psFilterRe.MatchString(raw)
	checkTargets(targets, st, shell)
	st.guardDeletes = guardDeletes{found: st.found}
}

// noteDelete takes a target that the guard has settled.
func (st *guardState) noteDelete(path, pattern string) {
	if st.found == nil || st.shred {
		return
	}
	one := deletion{path: path, pattern: pattern, some: st.some || st.knownOnly}
	if st.deep && pattern != "" {
		one.pattern, one.some = "", true
	}
	if !slices.Contains(*st.found, one) {
		*st.found = append(*st.found, one)
	}
}

// deletesOf lists what a command deletes. After a target the guard cannot follow,
// the rest of the command is not in it.
func deletesOf(command string, ctx DeleteGuardContext) (found []deletion) {
	followDeletes(command, ctx, &found)
	return found
}

// maxMatches is how many paths a wildcard may stand for before its folder is
// taken instead.
var maxMatches = 2000

// expand turns the wildcards into the paths that they match now. A path that
// surely goes is in sure, and a folder in which something may go in maybe.
func expand(found []deletion) (sure, maybe []string) {
	for _, one := range found {
		paths, exact := []string{one.path}, true
		if one.pattern != "" {
			paths, exact = matches(one.path, one.pattern)
		} else if at := strings.Index(one.path, "["); at >= 0 {
			// A name with a bracket in it, or in some shells a pattern.
			at = strings.LastIndexByte(one.path[:at], os.PathSeparator) + 1
			paths, exact = matches(one.path[:at], one.path[at:])
			paths = append(paths, one.path)
		}
		if exact && !one.some {
			sure = append(sure, paths...)
		} else {
			maybe = append(maybe, paths...)
		}
	}
	return sure, maybe
}

// matches lists what a pattern matches in a folder. It takes a little more than
// some shells do: hidden files, and names in another case. What is not deleted
// in the end is not kept. exact is false when it is the folder instead.
func matches(folder, pattern string) (paths []string, exact bool) {
	if runtime.GOOS == "windows" {
		pattern = strings.ReplaceAll(pattern, `\`, "/")
	}
	at := []string{folder}
	for _, part := range strings.Split(strings.Trim(pattern, "/"), "/") {
		if part == "" || part == "." {
			continue
		}
		if strings.Contains(part, "**") {
			return []string{folder}, false
		}
		next := []string{}
		for _, dir := range at {
			if !strings.ContainsAny(part, "*?[") {
				next = append(next, filepath.Join(dir, part))
				continue
			}
			entries, _ := os.ReadDir(dir)
			for _, entry := range entries {
				if fits(part, entry.Name()) {
					next = append(next, filepath.Join(dir, entry.Name()))
				}
			}
			if len(next) > maxMatches {
				return []string{folder}, false
			}
		}
		at = next
	}
	return at, true
}

func fits(pattern, name string) bool {
	if pattern == "*.*" {
		return true // On Windows, also a name without a dot.
	}
	ok, err := filepath.Match(strings.ToLower(pattern), strings.ToLower(name))
	return ok || err != nil
}
