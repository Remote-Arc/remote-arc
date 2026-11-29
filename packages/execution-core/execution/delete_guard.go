package execution

// Safety Guard for deletion commands. Instead of pattern-matching command text, it finds the delete commands a shell line would run (including
// nested cmd, PowerShell and sh layers), resolves each target to an absolute
// path and refuses only roots, homes, protected folders and targets it cannot
// resolve unambiguously. Its cases live in testdata/delete_guard_cases.json.

import (
	"os"
	"regexp"
	"runtime"
	"strings"
)

// DeleteGuardContext uses Node platform names (win32, darwin, linux) so the
// shared fixtures are identical for both ports.
type DeleteGuardContext struct {
	Platform string            `json:"platform"`
	Cwd      string            `json:"cwd"`
	Home     string            `json:"home"`
	Env      map[string]string `json:"env"`
}

type shellKind int

const (
	shellCmd shellKind = iota
	shellPS
	shellSh
)

type guardSegment struct {
	raw, sep string
	heredocs []heredoc
}
type guardWord struct {
	text, raw                    string
	start, end                   int
	quoted, unresolved, pipeItem bool
}
type guardState struct {
	ctx      DeleteGuardContext
	cwd      string
	cwdKnown bool
	vars     map[string]*string
	exported map[string]bool
	depth    int
	// sourced: inside a file read by source or `.`, see narrowUnresolved.
	sourced bool
}
type segInfo struct {
	words    []guardWord
	k        int
	shell    shellKind
	upstream *segInfo
}
type guardRefusal struct{ msg string }

const maxGuardDepth = 4
const maxScriptBytes = 256 * 1024

var (
	deleteMention = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_-])(?:rd|rmdir|del|erase|rm|ri|remove-item|unlink|shred|srm|rimraf|rmtree|rmsync|rmdirsync|robocopy|rsync)(?:[^a-z0-9_-]|$)|::delete`)
	// Past maxGuardDepth nothing is inspected, so a further shell or script layer could hide a delete.
	nestedMention  = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_-])(?:cmd|powershell|pwsh|bash|sh|zsh|dash|ksh)(?:\.exe)?(?:[^a-z0-9_-]|$)|\.(?:ps1|bat|cmd|sh)(?:[^a-z0-9_]|$)`)
	inlineDelete   = regexp.MustCompile(`(?:shutil\.rmtree|os\.removedirs|os\.rmdir|os\.remove|os\.unlink|rmtree|rmSync|rmdirSync|unlinkSync|rimraf\.sync|rimraf|fsp\.rm|promises\.rm|fs\.rm|FileUtils\.rm_rf|FileUtils\.rm_r|FileUtils\.remove_dir|remove_tree)\s*\(\s*(?:[rRbBuUfF]{0,2}(?:'([^']*)'|"([^"]*)"|` + "`([^`]*)`" + `))?`)
	dotnetDelete   = regexp.MustCompile(`(?i)\[(?:system\.)?io\.(?:directory|file)\]::delete\s*\(\s*(?:'([^']*)'|"([^"]*)")?`)
	driveRe        = regexp.MustCompile(`^[A-Za-z]:`)
	driveRootRe    = regexp.MustCompile(`^[A-Za-z]:\\$`)
	driveAbsRe     = regexp.MustCompile(`^[A-Za-z]:\\`)
	identRe        = regexp.MustCompile(`^[A-Za-z_]\w*`)
	fullIdentRe    = regexp.MustCompile(`^[A-Za-z_]\w*$`)
	psNameRe       = regexp.MustCompile(`^[A-Za-z0-9_?:]+`)
	psPropRe       = regexp.MustCompile(`^\.[A-Za-z_]\w*`)
	assignRe       = regexp.MustCompile(`^[A-Za-z_]\w*=`)
	psAssignRe     = regexp.MustCompile(`(?s)^\s*\$([A-Za-z_]\w*)\s*=\s*(.*)$`)
	redirectOnlyRe = regexp.MustCompile(`^(?:\d|&)?(?:>>?|<)(?:&\d)?$`)
	redirectRe     = regexp.MustCompile(`^(?:\d|&)?(?:>>?|<)`)
	exeSuffixRe    = regexp.MustCompile(`\.(?:exe|com|cmd|bat)$`)
	gluedCmdRe     = regexp.MustCompile(`(?i)^(rd|rmdir|del|erase)(/.*)$`)
	xargsValueRe   = regexp.MustCompile(`^-[IinPLdEs]$`)
	shDashCRe      = regexp.MustCompile(`(?i)^-[a-z]*c[a-z]*$`)
	base64Re       = regexp.MustCompile(`^[A-Za-z0-9+/=]+$`)
	providerRe     = regexp.MustCompile(`(?i)^(?:microsoft\.powershell\.core\\)?filesystem::`)
	psDriveRe      = regexp.MustCompile(`(?i)^[a-z][a-z0-9]+:`)
	uncLongRe      = regexp.MustCompile(`(?i)^\\\\\?\\unc\\`)
	longDriveRe    = regexp.MustCompile(`(?i)^\\\\[?.]\\[a-z]:`)
	deviceRe       = regexp.MustCompile(`^\\\\[?.]\\`)
	shortNameRe    = regexp.MustCompile(`~\d`)
	mirRe          = regexp.MustCompile(`(?i)^/(?:mir|purge)$`)
	remoteRe       = regexp.MustCompile(`^[^/\\]{2,}:`)
	wordStartRe    = regexp.MustCompile(`[\s;|&(){}]`)
)

func ambiguousTarget(why string) {
	panic(guardRefusal{"the delete target could not be resolved unambiguously (" + why + ")"})
}

func charAt(s string, i int) byte {
	if i < 0 || i >= len(s) {
		return 0
	}
	return s[i]
}

func indexFrom(s, sub string, from int) int {
	if from > len(s) {
		return -1
	}
	i := strings.Index(s[from:], sub)
	if i < 0 {
		return -1
	}
	return i + from
}

func clampLen(s string, i int) int {
	if i > len(s) {
		return len(s)
	}
	return i
}

// ---------------------------------------------------------------- analysis

func (st *guardState) child(freshVars bool) *guardState {
	vars := map[string]*string{}
	if !freshVars {
		for k, v := range st.vars {
			vars[k] = v
		}
	}
	exported := map[string]bool{}
	if !freshVars {
		for k, v := range st.exported {
			exported[k] = v
		}
	}
	return &guardState{ctx: st.ctx, cwd: st.cwd, cwdKnown: st.cwdKnown, vars: vars, exported: exported, depth: st.depth + 1, sourced: st.sourced}
}

func analyzeShell(src string, shell shellKind, st *guardState) {
	if st.depth > maxGuardDepth {
		if deleteMention.MatchString(src) || nestedMention.MatchString(src) {
			ambiguousTarget("too many nested shell layers")
		}
		return
	}
	segments, unbalanced := splitSegments(src, shell)
	if unbalanced && deleteMention.MatchString(src) {
		ambiguousTarget("unbalanced quotes")
	}
	var last *segInfo
	pipeline := ""
	for si, seg := range segments {
		ws := guardWords(seg, shell, st)
		if seg.sep != "|" {
			pipeline = ""
		}
		pipeline += seg.raw + "\n"
		// $(...) and `...` run before the command they appear in.
		if shell == shellSh {
			for _, sub := range commandSubstitutions(seg.raw, false) {
				analyzeShell(sub, shellSh, st.child(false))
			}
		}
		var upstream *segInfo
		if seg.sep == "|" {
			upstream = last
		} else if seg.sep == "{" && last != nil {
			upstream = last.upstream
		}
		if shell == shellSh {
			checkHeredocs(segments, si, ws, skipPrefixes(ws, shellSh), st)
		}
		if shell == shellPS {
			checkInline(seg.raw, st, dotnetDelete)
		}
		// Variable assignments used by later segments: NAME=value (sh), $name = value (ps).
		if shell == shellSh && len(ws) > 0 {
			all := true
			for _, w := range ws {
				if !assignRe.MatchString(w.raw) {
					all = false
					break
				}
			}
			if all {
				for _, w := range ws {
					if name, value, ok := assignment(w, true, st); ok {
						st.vars[name] = value
					}
				}
				last = &segInfo{words: ws, k: len(ws), shell: shell, upstream: upstream}
				continue
			}
		}
		if shell == shellPS {
			if m := psAssignRe.FindStringSubmatch(seg.raw); m != nil {
				value := guardWords(guardSegment{raw: m[2]}, shell, st)
				// A bareword on the right of `$x =` is a command call, not a string.
				if len(value) == 1 && !value[0].unresolved && !value[0].pipeItem && (value[0].quoted || strings.HasPrefix(value[0].raw, "$")) {
					v := value[0].text
					st.vars[strings.ToLower(m[1])] = &v
				} else {
					st.vars[strings.ToLower(m[1])] = nil
				}
				last = &segInfo{words: ws, k: len(ws), shell: shell, upstream: upstream}
				continue
			}
		}
		k := skipPrefixes(ws, shell)
		info := &segInfo{words: ws, k: k, shell: shell, upstream: upstream}
		last = info
		if k >= len(ws) {
			continue
		}
		name := commandName(ws[k].text)
		if shell == shellSh && !ws[k].quoted {
			if trackShVariables(name, ws[k+1:], st) {
				continue
			}
			if name == "eval" {
				// eval joins its arguments with spaces and runs the result.
				parts, known := []string{}, true
				for _, w := range ws[k+1:] {
					parts = append(parts, w.text)
					known = known && !w.unresolved
				}
				code := strings.Join(parts, " ")
				if !known && deleteMention.MatchString(seg.raw) {
					ambiguousTarget("deletion inside eval of a computed string")
				}
				analyzeShell(code, shellSh, st.child(false))
				continue
			}
			if inList(name, "source", ".") {
				if script, found := readGuardScript(wordText(ws, k+1), st, shell); found {
					sourced := st.child(false)
					sourced.sourced = true
					analyzeShell(script, shellSh, sourced)
				}
				continue
			}
		}
		piped := upstream != nil
		viaXargs := false
		// cmd.exe accepts switches glued to the builtin name: rd/s/q, del/q.
		if shell == shellCmd && !ws[k].quoted {
			if g := gluedCmdRe.FindStringSubmatch(ws[k].text); g != nil {
				name = strings.ToLower(g[1])
				extra := ws[k]
				extra.text, extra.raw = g[2], g[2]
				ws = append(ws[:k+1], append([]guardWord{extra}, ws[k+1:]...)...)
				info.words = ws
			}
		}
		if name == "xargs" {
			k++
			for k < len(ws) && strings.HasPrefix(ws[k].text, "-") {
				if xargsValueRe.MatchString(ws[k].text) {
					k += 2
				} else {
					k++
				}
			}
			if k >= len(ws) {
				continue
			}
			name = commandName(ws[k].text)
			piped, viaXargs = true, true
			info.k = k
		}
		if innerShell, ok := nestedShellOf(name); ok {
			var inner *nested
			if innerShell == shellSh {
				var noexec bool
				if inner, noexec = shScriptArgs(ws, k); noexec {
					// -n reads the script without running it.
					continue
				}
			} else {
				inner = nestedScript(ws, k, seg, shell, innerShell)
			}
			if inner == nil && shell == shellSh {
				if w, hereString, ok := stdinSource(seg, st); ok && hereString {
					if w.unresolved && deleteMention.MatchString(w.raw) {
						ambiguousTarget("deletion inside a computed here-string")
					}
					inner = &nested{shell: innerShell, script: w.text}
				} else if ok {
					inner = &nested{shell: innerShell, hasFile: true, file: w.text}
				}
			}
			if inner == nil && shell == shellSh {
				inner = catIntoShell(upstream, innerShell, st)
			}
			if inner == nil {
				// The shell runs its stdin; a delete written upstream cannot be followed.
				if seg.sep == "|" && deleteMention.MatchString(pipeline) {
					ambiguousTarget("commands piped into " + name)
				}
				continue
			}
			script := inner.script
			if inner.hasFile {
				var found bool
				if script, found = readGuardScript(inner.file, st, shell); !found {
					continue
				}
			}
			if shell != shellSh && strings.Contains(seg.raw[ws[k].start:], `\"`) && deleteMention.MatchString(script) {
				ambiguousTarget(`\" escaped quotes inside a nested ` + name + ` command; cmd.exe and PowerShell do not treat \" as an escape`)
			}
			analyzeNestedShell(script, inner.shell, st, ws[:k])
			continue
		}
		if fileShell, ok := scriptShellFor(strings.ToLower(ws[k].text)); ok {
			if script, found := readGuardScript(ws[k].text, st, shell); found {
				// A POSIX script sees what it inherits; others start from the device's environment.
				child := st.child(true)
				if shell == shellSh && fileShell == shellSh {
					child = st.process(ws[:k])
				}
				analyzeShell(script, fileShell, child)
			}
			continue
		}
		if inList(name, "cd", "chdir", "pushd", "set-location", "sl", "push-location") {
			var args []guardWord
			if shell == shellPS {
				args = psTargets(ws, k+1)
			} else {
				for _, w := range ws[k+1:] {
					if w.quoted || (!(strings.HasPrefix(w.text, "/") && shell == shellCmd && len(w.text) == 2) && !(shell == shellSh && strings.HasPrefix(w.text, "-") && w.text != "-")) {
						args = append(args, w)
					}
				}
			}
			if len(args) == 0 {
				if shell == shellSh {
					st.cwd, st.cwdKnown = st.ctx.Home, true
				}
				continue
			}
			if args[0].text == "-" && shell != shellCmd {
				st.cwd, st.cwdKnown = "", false
				continue
			}
			st.cwd, st.cwdKnown = resolveCwd(args[0], st, shell)
			continue
		}
		if inList(name, "popd", "pop-location") {
			st.cwd, st.cwdKnown = "", false
			continue
		}
		if shell == shellPS && inList(name, "start-process", "saps", "invoke-expression", "iex", "invoke-command", "icm") {
			if deleteMention.MatchString(seg.raw) {
				ambiguousTarget("deletion inside " + name)
			}
			continue
		}
		if inList(name, "python", "python3", "py", "node", "perl", "ruby", "deno", "bun") {
			for j := k + 1; j < len(ws); j++ {
				if inList(ws[j].text, "-c", "-e", "--eval", "-p", "--print", "eval") {
					checkInline(wordText(ws, j+1), st, inlineDelete)
					break
				}
			}
			continue
		}
		var targets []guardWord
		hasTargets := false
		switch {
		case shell == shellPS && inList(name, "remove-item", "ri", "rm", "rmdir", "del", "erase", "rd"):
			targets, hasTargets = psTargets(ws, k+1), true
		case shell == shellCmd && inList(name, "rd", "rmdir", "del", "erase"):
			targets, hasTargets = cmdTargets(ws, k+1), true
		case inList(name, "rm", "rmdir", "unlink", "shred", "srm", "rimraf"):
			targets, hasTargets = posixTargets(ws, k+1), true
		case name == "find" && shell != shellCmd:
			deletes := false
			rest := ws[k+1:]
			for j, w := range rest {
				next := ""
				if j+1 < len(rest) {
					next = rest[j+1].text
				}
				if w.text == "-delete" || (inList(w.text, "-exec", "-execdir", "-ok", "-okdir") && inList(commandName(next), "rm", "rmdir", "unlink", "shred")) {
					deletes = true
				}
			}
			if deletes {
				targets = listingTargets(info)
				hasTargets = targets != nil
			}
		case name == "robocopy":
			for _, w := range ws[k+1:] {
				if mirRe.MatchString(w.text) {
					if pos := cmdTargets(ws, k+1); len(pos) > 1 {
						targets, hasTargets = []guardWord{pos[1]}, true
					}
					break
				}
			}
		case name == "rsync":
			for _, w := range ws[k+1:] {
				if strings.HasPrefix(w.text, "--delete") {
					pos := []guardWord{}
					for _, p := range posixTargets(ws, k+1) {
						if !remoteRe.MatchString(p.text) {
							pos = append(pos, p)
						}
					}
					if len(pos) > 0 {
						targets, hasTargets = []guardWord{pos[len(pos)-1]}, true
					}
					break
				}
			}
		}
		if !hasTargets {
			continue
		}
		hasPipeItem := false
		explicit := []guardWord{}
		for _, w := range targets {
			if w.pipeItem {
				hasPipeItem = true
			} else if w.text != "{}" || !piped {
				explicit = append(explicit, w)
			}
		}
		if piped {
			if viaXargs || len(explicit) == 0 || hasPipeItem {
				fromUpstream := listingTargets(upstream)
				if fromUpstream == nil {
					ambiguousTarget("pipeline input from a command whose paths are unknown")
				}
				targets = append(explicit, fromUpstream...)
			}
		} else if hasPipeItem {
			fromUpstream := listingTargets(upstream)
			if fromUpstream == nil {
				ambiguousTarget("$_ without a known pipeline source")
			}
			targets = append(explicit, fromUpstream...)
		}
		checkTargets(targets, st, shell)
	}
}

func resolveCwd(w guardWord, st *guardState, shell shellKind) (cwd string, known bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, isRefusal := r.(guardRefusal); !isRefusal {
				panic(r)
			}
			cwd, known = "", false
		}
	}()
	return resolveTarget(w, st, shell)
}

// FindDangerousDelete returns why the command must not run, or "". Only deletion
// is judged here; the other catastrophic-command rules live in guards.json.
func FindDangerousDelete(command string, ctx DeleteGuardContext) (reason string) {
	win := ctx.Platform == "win32"
	st := &guardState{ctx: ctx, vars: map[string]*string{}, exported: map[string]bool{}}
	if ctx.Cwd != "" {
		st.cwdKnown = true
		if win {
			st.cwd = normWin(ctx.Cwd)
		} else {
			st.cwd = normPosix(ctx.Cwd)
		}
	}
	shell := shellSh
	if win {
		shell = shellCmd
	}
	defer func() {
		if r := recover(); r != nil {
			refusal, ok := r.(guardRefusal)
			if !ok {
				panic(r)
			}
			reason = refusal.msg
		}
	}()
	analyzeShell(command, shell, st)
	return ""
}

// LocalDeleteGuardContext describes this device: platform, home, environment
// and the working directory a command will start in ("" = this process's).
func LocalDeleteGuardContext(cwd string) DeleteGuardContext {
	platform := runtime.GOOS
	if platform == "windows" {
		platform = "win32"
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	home, _ := os.UserHomeDir()
	env := map[string]string{}
	for _, kv := range os.Environ() {
		if eq := strings.Index(kv, "="); eq > 0 {
			env[kv[:eq]] = kv[eq+1:]
		}
	}
	return DeleteGuardContext{Platform: platform, Cwd: cwd, Home: home, Env: env}
}
