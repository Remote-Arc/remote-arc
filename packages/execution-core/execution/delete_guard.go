package execution

// Safety Guard for deletion commands. Instead of pattern-matching command text, it finds the delete commands a shell line would run (including
// nested cmd, PowerShell and sh layers), resolves each target to an absolute
// path and refuses only roots, homes, protected folders and targets it cannot
// resolve unambiguously. Its cases live in testdata/delete_guard_cases.json.

import (
	"regexp"
	"strings"
)

type shellKind int

const (
	shellCmd shellKind = iota
	shellPS
	shellSh
)

type guardSegment struct {
	raw, sep string
	// op is the operator before it as written: &&, ;, | or a bracket.
	op       string
	heredocs []heredoc
}
type guardWord struct {
	text, raw                    string
	start, end                   int
	quoted, unresolved, pipeItem bool
	// split: the shell splits its text at spaces, as for $LIST without quotes.
	split bool
	// placed: $_ stands after a folder in it, and is written as a wildcard.
	placed bool
	// choice: unresolved only because it is one of several known values.
	choice bool
	// more: a comma follows, and the next word belongs to the same list.
	more bool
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
	// item: what $_ stands for around code in parentheses.
	item *segInfo
	// knownOnly: refuse only a delete known to reach a protected place, see lenient.
	knownOnly bool
	// What delete_guard_choices.go follows from one segment to the next.
	choices   *[][]string
	loops     map[string]bool
	ownMktemp bool
	// fill: an unknown value is written as unknownMark, see commandLine.
	fill bool
	// rules holds the protected places. work counts what has been judged so far.
	rules *guardRules
	work  *int
	guardDeletes
	guardSteps
}
type segInfo struct {
	words    []guardWord
	k        int
	shell    shellKind
	upstream *segInfo
}
type guardRefusal struct {
	msg       string
	ambiguous bool
}

const maxGuardDepth = 4
const maxScriptBytes = 256 * 1024

var (
	deleteMention = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_-])(?:rd|rmdir|del|erase|rm|ri|remove-item|unlink|shred|srm|rimraf|rmtree|rmsync|rmdirsync|robocopy|rsync)(?:[^a-z0-9_-]|$)|::delete`)
	// Past maxGuardDepth nothing is inspected, so a further shell or script layer could hide a delete.
	nestedMention = regexp.MustCompile(`(?i)(?:^|[^a-z0-9_-])(?:cmd|powershell|pwsh|bash|sh|zsh|dash|ksh)(?:\.exe)?(?:[^a-z0-9_-]|$)|\.(?:ps1|bat|cmd|sh)(?:[^a-z0-9_]|$)`)
	inlineDelete  = regexp.MustCompile(`(?:shutil\.rmtree|os\.removedirs|os\.rmdir|os\.remove|os\.unlink|rmtree|rmSync|rmdirSync|unlinkSync|rimraf\.sync|rimraf|fsp\.rm|promises\.rm|fs\.rm|FileUtils\.rm_rf|FileUtils\.rm_r|FileUtils\.remove_dir|remove_tree)\s*\(\s*(?:[rRbBuUfF]{0,2}(?:'([^']*)'|"([^"]*)"|` + "`([^`]*)`" + `))?`)
	dotnetDelete  = regexp.MustCompile(`(?i)\[(?:(?:system\.)?io\.(?:directory|file)\]::delete|microsoft\.visualbasic\.fileio\.filesystem\]::delete(?:directory|file))\s*\(\s*(?:'([^']*)'|"([^"]*)")?`)
	driveRe       = regexp.MustCompile(`^[A-Za-z]:`)
	driveRootRe   = regexp.MustCompile(`^[A-Za-z]:\\$`)
	driveAbsRe    = regexp.MustCompile(`^[A-Za-z]:\\`)
	identRe       = regexp.MustCompile(`^[A-Za-z_]\w*`)
	fullIdentRe   = regexp.MustCompile(`^[A-Za-z_]\w*$`)
	psNameRe      = regexp.MustCompile(`^[A-Za-z0-9_?:]+`)
	assignRe      = regexp.MustCompile(`^[A-Za-z_]\w*=`)
	// A redirection, alone with its target in the next word, or with it. *> is PowerShell's.
	redirectOnlyRe = regexp.MustCompile(`^(?:\d+|&|\*|\{[A-Za-z_]\w*\})?(?:>>?|<>?)[&|]?$`)
	redirectRe     = regexp.MustCompile(`^(?:\d+|&|\*|\{[A-Za-z_]\w*\})?(?:>>?|<)`)
	// What may stand before a < or > that belongs to the same redirection.
	redirectPartRe = regexp.MustCompile(`^(?:\d+|&|\{[A-Za-z_]\w*\})?(?:[<>]{1,3}[&|]?)?$`)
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
	why = strings.ReplaceAll(why, `\x01`, "$(…)")
	panic(guardRefusal{"the delete target could not be resolved unambiguously (" + why + ")", true})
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
	return &guardState{ctx: st.ctx, cwd: st.cwd, cwdKnown: st.cwdKnown, vars: vars, exported: exported, depth: st.depth + 1, sourced: st.sourced, knownOnly: st.knownOnly, choices: st.choices, loops: map[string]bool{}, ownMktemp: st.ownMktemp, rules: st.rules, work: st.work, guardDeletes: guardDeletes{found: st.found}, guardSteps: st.guardSteps.child(freshVars)}
}

func analyzeShell(src string, shell shellKind, st *guardState) {
	if st.depth > maxGuardDepth {
		if deleteMention.MatchString(src) || nestedMention.MatchString(src) {
			ambiguousTarget("too many nested shell layers")
		}
		return
	}
	src = plainShellText(src, shell)
	st.spendOn(src)
	if st.hasChoice(src) {
		lines := st.expand(src)
		if lines == nil && deleteMention.MatchString(src) {
			ambiguousTarget("a list too long to follow")
		}
		for _, line := range lines {
			one := st.child(false)
			one.depth = st.depth
			analyzeShell(line, shell, one)
		}
		return
	}
	segments, unbalanced := splitSegments(src, shell)
	if unbalanced && deleteMention.MatchString(src) {
		ambiguousTarget("unbalanced quotes")
	}
	var last *segInfo
	blocks := &psBlocks{}
	pipeline := ""
	for si := 0; si < len(segments); si++ {
		seg := segments[si]
		st.spend()
		st.startSegment(segments, si, shell)
		switch {
		case shell == shellPS:
			bindPsLoop(seg.raw, st)
			st.forgetPsVariables(seg.raw)
			owner, again := blocks.follow(segments, si, last, st)
			if again > 0 {
				si, last, pipeline = again-1, owner, ""
				continue
			}
			if owner != nil && strings.TrimSpace(seg.raw) == "" {
				// `command { … } | next` pipes what the command gives.
				last = owner
				continue
			}
		case shell == shellCmd:
			bindCmdLoop(segments, si, st)
		}
		ws, first := guardWords(seg, shell, st), 0
		if shell == shellSh {
			var again int
			if first, again = st.followKeywords(ws, si); again > 0 {
				// The body once more, from where its first pass left things.
				si, last, pipeline = again-1, nil, ""
				continue
			}
			if first > 0 {
				// An else changes what the words after it stand for.
				ws = guardWords(seg, shell, st)
			}
		}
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
		} else if shell == shellPS {
			upstream = blocks.item(st)
		}
		if shell == shellSh {
			checkHeredocs(segments, si, ws, skipPrefixes(ws, shellSh), st)
		}
		assigned := false
		if shell == shellPS {
			st.checkPsCode(seg.raw, blocks.item(st))
			assigned = st.followPsAssignment(seg.raw, blocks.item(st), si+1 < len(segments) && inList(segments[si+1].op, "&&", "||"))
		}
		if assigned {
			// `$x = list | next` pipes the list on, and the variable gets the result.
			last = &segInfo{words: st.psAssigned(seg.raw), shell: shell, upstream: upstream}
			continue
		}
		if st.followAssignments(ws[first:], shell) {
			last = &segInfo{words: ws, k: len(ws), shell: shell, upstream: upstream}
			continue
		}
		k := skipPrefixes(ws, shell)
		if shell == shellSh {
			forgetChanged(ws, k, st)
		}
		info := &segInfo{words: ws, k: k, shell: shell, upstream: upstream}
		last = info
		if k >= len(ws) {
			continue
		}
		if shell == shellPS && k == 0 && psIsValue(ws[0]) {
			// A value runs nothing, and is what a pipe after it passes on.
			if list := st.psList(seg.raw); list != nil {
				info.words = list
			}
			continue
		}
		if ws[k].choice {
			// The command itself is one of several.
			for _, command := range st.expand(ws[k].text) {
				// Counted as a layer, so that no value can make this go on forever.
				analyzeShell(commandValue(command, ws[k], shell)+" "+seg.raw[ws[k].end:], shell, st.child(false))
			}
			continue
		}
		name := commandName(ws[k].text)
		if shell == shellSh && !ws[k].quoted {
			if bindShLoop(ws, k, upstream, st) {
				continue
			}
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
		var xargsOptions []guardWord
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
			if k = skipShPrefixes(ws, k); k >= len(ws) {
				continue
			}
			name = commandName(ws[k].text)
			piped, viaXargs = true, true
			xargsOptions = ws[info.k:k]
			info.k = k
		}
		if innerShell, ok := nestedShellOf(name); ok {
			var inner *nested
			if innerShell == shellSh {
				var noexec bool
				if inner, noexec = shScriptArgs(ws, k, st, shell); noexec {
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
			if viaXargs && deleteMention.MatchString(script) {
				st.lenient(func(inner *guardState) {
					checkTargets(xargsListed(upstream, xargsOptions, !strings.Contains(script, "/"+xargsToken(xargsOptions))), inner, shell)
				})
			}
			if inner.hasFile {
				var found bool
				if script, found = readGuardScript(inner.file, st, shell); !found {
					continue
				}
			}
			if shell != shellSh && strings.Contains(seg.raw[ws[k].start:], `\"`) && deleteMention.MatchString(script) {
				ambiguousTarget(`\" escaped quotes inside a nested ` + name + ` command; cmd.exe and PowerShell do not treat \" as an escape`)
			}
			if viaXargs {
				script = placeholders(script, xargsToken(xargsOptions))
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
		if st.followFolder(name, ws, k, shell) {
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
		case shell == shellPS && isDeleteCommand(name, shellPS) && (st.rules.win || !inList(name, posixDeletes...)):
			targets, hasTargets = psTargets(ws, k+1, true), true
			if splat := psSplatted(ws[k+1:]); len(targets) == 0 && !piped && splat != nil {
				targets = []guardWord{*splat}
			}
		case shell == shellCmd && inList(name, "rd", "rmdir", "del", "erase"):
			targets, hasTargets = cmdTargets(ws, k+1), true
		case inList(name, posixDeletes...):
			targets, hasTargets = posixTargets(ws, k+1), true
		case name == "find" && shell != shellCmd:
			if findDeletes(ws[k+1:]) {
				targets = listingTargets(info)
				hasTargets = targets != nil
				for _, command := range findCommands(ws[k+1:]) {
					line := seg.raw[command[0].start:command[len(command)-1].end]
					st.lenient(func(inner *guardState) { analyzeShell(placeholders(line, "{}"), shell, inner) })
				}
			}
		case inList(name, "robocopy", "rsync"):
			targets, hasTargets = mirrorTargets(name, ws, k)
		case name == "git" || name == "forfiles":
			found, deletes := gitCleanTargets(ws, k)
			if name == "forfiles" {
				found, deletes = forfilesTargets(ws, k)
			}
			if deletes {
				st.lenient(func(inner *guardState) { checkTargets(found, inner, shell) })
				continue
			}
		}
		if !hasTargets {
			analyzeWrapped(name, ws, k, seg, shell, st)
			continue
		}
		hasPipeItem, alone := false, false
		explicit, partly := []guardWord{}, []guardWord{}
		token := xargsToken(xargsOptions)
		for _, w := range targets {
			switch {
			case w.pipeItem:
				hasPipeItem = true
				if w.placed {
					w.pipeItem = false
					explicit = append(explicit, w)
				}
			case viaXargs && w.text != token && strings.Contains(w.text, token):
				partly = append(partly, w)
			case w.text != token || !piped:
				explicit = append(explicit, w)
			default:
				alone = true
			}
		}
		if piped {
			if viaXargs || len(explicit) == 0 || hasPipeItem {
				fromUpstream := listingTargets(upstream)
				if fromUpstream == nil {
					ambiguousTarget("pipeline input from a command whose paths are unknown")
				}
				if viaXargs {
					explicit = append(explicit, filledIn(partly, token, fromUpstream)...)
					fromUpstream = xargsListed(upstream, xargsOptions, alone || len(partly) == 0)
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
		st.checkDelete(name, seg.raw, targets, shell, piped || hasPipeItem)
	}
}
