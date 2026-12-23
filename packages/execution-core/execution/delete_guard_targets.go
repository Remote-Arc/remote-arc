package execution

// Delete targets: resolving each one to an absolute path, judging it against
// the protection rules, and reading the scripts a command runs.

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// resolveTarget returns the absolute path a delete would reach; ok=false means
// the target is not a filesystem path (PowerShell registry or env drives).
func resolveTarget(w guardWord, st *guardState, shell shellKind) (string, bool) {
	abs, _, ok := resolvePattern(w, st, shell)
	return abs, ok
}

// resolvePattern is resolveTarget for a target that may hold a wildcard. Then the
// path is the folder it starts in, and pattern is the rest of what is written.
func resolvePattern(w guardWord, st *guardState, shell shellKind) (abs, pattern string, ok bool) {
	win := st.ctx.Platform == "win32"
	if w.unresolved {
		ambiguousTarget("unexpanded variable or command substitution in " + strconv.Quote(w.raw))
	}
	t := w.text
	if strings.TrimSpace(t) == "" {
		ambiguousTarget("empty path")
	}
	if strings.Contains(t, `"`) {
		ambiguousTarget("a quote character became part of the path " + strconv.Quote(w.raw))
	}
	if shell == shellPS {
		var isPath bool
		if t, isPath = psPath(t, st.ctx); !isPath {
			return "", "", false
		}
	}
	if win {
		t = strings.ReplaceAll(t, "/", `\`)
		switch {
		case uncLongRe.MatchString(t):
			t = `\\` + t[8:]
		case longDriveRe.MatchString(t):
			t = t[4:]
		case deviceRe.MatchString(t):
			ambiguousTarget("device namespace path " + strconv.Quote(w.raw))
		}
	}
	// Deleting a wildcard is judged by the folder whose contents it matches.
	wildChars := "*?"
	if shell == shellPS {
		wildChars = "*?["
	}
	if wild := strings.IndexAny(t, wildChars); wild >= 0 {
		if parentRe.MatchString(t[wild:]) {
			ambiguousTarget("a parent folder after a wildcard in " + strconv.Quote(w.raw))
		}
		before := t[:wild]
		sep := "/"
		if win {
			sep = `\`
		}
		if sepAt := strings.LastIndex(before, sep); sepAt >= 0 {
			t, pattern = t[:sepAt+1], t[sepAt+1:]
		} else if win && driveRe.MatchString(before) {
			t, pattern = before[:2], t[2:]
		} else {
			t, pattern = ".", t
		}
	}
	if win {
		switch {
		case strings.HasPrefix(t, `\\`), driveAbsRe.MatchString(t):
			abs = normWin(t)
		case driveRe.MatchString(t):
			if !st.cwdKnown || len(st.cwd) < 2 || !strings.EqualFold(st.cwd[:2], t[:2]) {
				ambiguousTarget("drive-relative path " + strconv.Quote(w.raw))
			}
			abs = joinGuardPath(true, st.cwd, t[2:])
		case strings.HasPrefix(t, `\`):
			if !st.cwdKnown || !driveRe.MatchString(st.cwd) {
				ambiguousTarget("root-relative path with an unknown current drive")
			}
			abs = normWin(st.cwd[:2] + t)
		default:
			if !st.cwdKnown {
				ambiguousTarget("relative path after the working directory changed to an unknown location")
			}
			abs = joinGuardPath(true, st.cwd, t)
		}
		if shortNameRe.MatchString(abs) {
			long, ok := expandShortNames(abs)
			if !ok {
				ambiguousTarget("unresolvable 8.3 short name " + strconv.Quote(w.raw))
			}
			abs = long
		}
		return abs, pattern, true
	}
	if strings.HasPrefix(t, "/") {
		return normPosix(t), pattern, true
	}
	if !st.cwdKnown {
		ambiguousTarget("relative path after the working directory changed to an unknown location")
	}
	return joinGuardPath(false, st.cwd, t), pattern, true
}

func resolveCwd(w guardWord, st *guardState, shell shellKind) (string, bool) {
	cwd, _, known := resolveKnown(w, st, shell)
	return cwd, known
}

// resolveKnown is resolvePattern where a path that cannot be known is no reason
// to refuse.
func resolveKnown(w guardWord, st *guardState, shell shellKind) (abs, pattern string, known bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, isRefusal := r.(guardRefusal); !isRefusal {
				panic(r)
			}
			abs, pattern, known = "", "", false
		}
	}()
	return resolvePattern(w, st, shell)
}

func checkTargets(targets []guardWord, st *guardState, shell shellKind) {
	for _, w := range targets {
		st.spend()
		if w.choice || (st.hasChoice(st.cwd) && !w.unresolved) {
			st.eachChoice(w, shell)
			continue
		}
		if shell == shellSh && !w.quoted && !w.unresolved && strings.Contains(w.text, "{") {
			words := braceWords(w.text)
			if words == nil {
				ambiguousTarget("a brace list too long to follow")
			}
			if len(words) > 1 {
				for _, text := range words {
					checkTargets([]guardWord{{text: text, raw: text, quoted: true}}, st, shell)
				}
				continue
			}
		}
		if st.sourced && narrowUnresolved(w, st.ctx) {
			continue
		}
		resolve := resolvePattern
		if st.knownOnly {
			resolve = resolveKnown
		}
		abs, pattern, ok := resolve(w, st, shell)
		if !ok {
			continue
		}
		if reason := st.rules.reason(abs); reason != "" {
			panic(guardRefusal{msg: reason})
		}
		st.noteDelete(abs, pattern)
	}
}

// parentRe matches a .. folder in a path.
var parentRe = regexp.MustCompile(`(?:^|[\\/])\.\.(?:[\\/]|$)`)

// fStringRe matches a Python f-string argument with a value in it.
var fStringRe = regexp.MustCompile(`\(\s*(?:[fF][rRbB]?|[rRbB][fF])(?:'[^']*\{|"[^"]*\{)`)

func checkInline(code string, st *guardState, re *regexp.Regexp) {
	for _, m := range re.FindAllStringSubmatchIndex(code, -1) {
		literal, found := "", false
		for g := 1; 2*g+1 < len(m); g++ {
			if m[2*g] >= 0 {
				literal, found = code[m[2*g]:m[2*g+1]], true
				break
			}
		}
		whole := code[m[0]:m[1]]
		if found && fStringRe.MatchString(whole) {
			ambiguousTarget("a computed path in " + strconv.Quote(whole))
		}
		if !found {
			named := st.namedTargets(code, m[1], re)
			if len(named) == 0 {
				ambiguousTarget("a computed path in " + strconv.Quote(whole))
			}
			checkTargets(named, st, shellSh)
			continue
		}
		after := strings.TrimLeft(code[m[1]:], " \t\n\r\f\v")
		if after != "" && strings.IndexByte("+.%", after[0]) >= 0 {
			ambiguousTarget("a concatenated path in " + strconv.Quote(whole))
		}
		checkTargets([]guardWord{{text: literal, raw: literal, quoted: true}}, st, shellSh)
	}
}

func readGuardScript(file string, st *guardState, shell shellKind) (script string, ok bool) {
	if file == "" {
		return "", false
	}
	defer func() {
		if r := recover(); r != nil {
			if _, isRefusal := r.(guardRefusal); !isRefusal {
				panic(r)
			}
			script, ok = "", false
		}
	}()
	if folders := st.expand(st.cwd); len(folders) > 1 {
		for _, folder := range folders {
			one := *st
			one.cwd = folder
			if script, ok = readGuardScript(file, &one, shell); ok {
				return script, true
			}
		}
		return "", false
	}
	abs, found := resolveTarget(guardWord{text: file, raw: file, quoted: true}, st, shell)
	if !found {
		return "", false
	}
	info, err := os.Stat(abs)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxScriptBytes {
		return "", false
	}
	b, err := os.ReadFile(abs)
	if err != nil {
		return "", false
	}
	return plainText(string(b)), true
}

func scriptShellFor(name string) (shellKind, bool) {
	switch {
	case strings.HasSuffix(name, ".ps1"):
		return shellPS, true
	case strings.HasSuffix(name, ".bat"), strings.HasSuffix(name, ".cmd"):
		return shellCmd, true
	case strings.HasSuffix(name, ".sh"):
		return shellSh, true
	}
	return 0, false
}

// expandShortNames replaces 8.3 names (ADMINI~1) with long names by resolving the
// nearest existing ancestor; the not-yet-existing remainder is kept as written.
func expandShortNames(abs string) (string, bool) {
	rest := []string{}
	for dir := abs; ; {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			long := normWin(real + `\` + strings.Join(rest, `\`))
			return long, !shortNameRe.MatchString(long)
		}
		parent := parentOf(true, dir)
		if parent == dir {
			return "", false
		}
		rest = append([]string{dir[strings.LastIndex(dir, `\`)+1:]}, rest...)
		dir = parent
	}
}
