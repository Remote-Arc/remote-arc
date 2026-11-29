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
	if win {
		t = strings.ReplaceAll(t, "/", `\`)
		if shell == shellPS {
			t = providerRe.ReplaceAllString(t, "")
			if psDriveRe.MatchString(t) {
				return "", false
			}
		}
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
		before := t[:wild]
		sep := "/"
		if win {
			sep = `\`
		}
		if sepAt := strings.LastIndex(before, sep); sepAt >= 0 {
			t = t[:sepAt+1]
		} else if win && driveRe.MatchString(before) {
			t = before[:2]
		} else {
			t = "."
		}
	}
	var abs string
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
		return abs, true
	}
	if strings.HasPrefix(t, "/") {
		return normPosix(t), true
	}
	if !st.cwdKnown {
		ambiguousTarget("relative path after the working directory changed to an unknown location")
	}
	return joinGuardPath(false, st.cwd, t), true
}

func checkTargets(targets []guardWord, st *guardState, shell shellKind) {
	for _, w := range targets {
		if st.sourced && narrowUnresolved(w, st.ctx) {
			continue
		}
		abs, ok := resolveTarget(w, st, shell)
		if !ok {
			continue
		}
		if reason := ProtectedDeleteReason(st.ctx, abs); reason != "" {
			panic(guardRefusal{reason})
		}
	}
}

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
		if !found {
			ambiguousTarget("a computed path in " + strconv.Quote(whole))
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
	return string(b), true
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
