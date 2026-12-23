package execution

// PowerShell code around a delete: blocks and what $_ is in them, commands in
// parentheses, assignments, the members of a value, and .Delete().

import (
	"regexp"
	"strings"
)

// psBlock is an open { … }: the command it belongs to, and whether it is a
// loop's, with the variable that goes through its list.
type psBlock struct {
	owner *segInfo
	loop  bool
	name  string
	// item is the command whose output $_ stands for inside it.
	item *segInfo
}

type psBlocks struct {
	open []psBlock
	// repeating: the loop's body is about to be read a second time.
	repeating bool
}

var psLoopRe = regexp.MustCompile(`(?i)^\s*(?:foreach|for|while|do|foreach-object|%)(?:[\s(]|$)`)

// follow reads the brace a segment starts after. again is the segment to go
// back to when a loop's body changed what its next round starts with.
func (b *psBlocks) follow(segments []guardSegment, si int, last *segInfo, st *guardState) (owner *segInfo, again int) {
	n := len(b.open)
	switch {
	case segments[si].op == "{" && b.repeating:
		b.repeating = false
	case segments[si].op == "{":
		block, body := psBlock{owner: last, item: b.item(st)}, -1
		if last != nil && last.upstream != nil {
			block.item = last.upstream
		}
		if before := segments[max(si-1, 0)].raw; psLoopRe.MatchString(before) {
			block.loop, body = true, si
			if m := psForeachRe.FindStringSubmatch(before); m != nil {
				block.name = strings.ToLower(m[1])
			}
		}
		b.open = append(b.open, block)
		st.openBlock(body)
	case segments[si].op == "}" && n > 0:
		block := b.open[n-1]
		if !block.loop {
			st.closeBlock()
		} else if again = st.endLoop(); again > 0 {
			b.repeating = true
			return block.owner, again
		}
		b.open = b.open[:n-1]
		if block.name != "" {
			// A loop over nothing leaves its variable empty.
			st.vars[block.name] = nil
		}
		return block.owner, 0
	}
	return nil, 0
}

// item is the command whose output $_ stands for here.
func (b *psBlocks) item(st *guardState) *segInfo {
	if n := len(b.open); n > 0 {
		return b.open[n-1].item
	}
	return st.item
}

// checkPsCode judges what a segment runs besides its own command: commands in
// parentheses or $(…), also inside a string, and calls that delete.
func (st *guardState) checkPsCode(raw string, item *segInfo) {
	for _, code := range psInnerCode(raw) {
		st.runInner(code, item)
	}
	checkInline(raw, st, dotnetDelete)
	targets := []guardWord{}
	for _, m := range psDeleteCallRe.FindAllStringSubmatch(raw, -1) {
		switch name := strings.ToLower(m[1]); {
		case m[2] != "":
			words := guardWords(guardSegment{raw: m[2]}, shellPS, st)
			targets = append(targets, listingTargets(&segInfo{words: words, shell: shellPS})...)
		case m[3] != "":
			targets = append(targets, guardWord{text: m[3], raw: m[3], quoted: true})
		case name == "_" || name == "psitem":
			targets = append(targets, listingTargets(item)...)
		case st.vars[name] != nil:
			targets = append(targets, guardWord{text: *st.vars[name], raw: m[0], quoted: true, choice: st.hasChoice(*st.vars[name])})
		}
	}
	// Other things than files have a Delete too, so what it is called on must be known.
	st.lenient(func(inner *guardState) { checkTargets(targets, inner, shellPS) })
}

var psDeleteCallRe = regexp.MustCompile(`(?i)(?:\$(\w+)|\(\s*((?:get-item|gi|get-childitem|gci|ls|dir)\s[^()]*)\)|\[(?:system\.)?io\.(?:directory|file)info\](?:::new\(\s*)?['"]([^'"]+)['"]\s*\)+)\.delete\s*\(`)

var psMovesRe = regexp.MustCompile(`(?i)(?:^|[\s;({|&])(?:cd|chdir|sl|pushd|popd|(?:set|push|pop)-location)(?:[\s;)}]|$)`)

func (st *guardState) runInner(code string, item *segInfo) {
	defer func() {
		if psMovesRe.MatchString(code) {
			// Parentheses are no subshell here: the folder stays changed after them.
			st.cwd, st.cwdKnown = "", false
		}
	}()
	if deleteMention.MatchString(code) || nestedMention.MatchString(code) {
		inner := st.child(false)
		inner.item = item
		analyzeShell(code, shellPS, inner)
	}
}

// psInnerCode returns what stands in the outermost parentheses of a segment.
func psInnerCode(raw string) []string {
	out, inDouble := []string{}, false
	for i := 0; i < len(raw); i++ {
		switch c := raw[i]; {
		case c == '`':
			i++
		case c == '"':
			inDouble = !inDouble
		case c == '\'' && !inDouble:
			end := skipQuoted(raw, i, shellPS)
			if end < 0 {
				return out
			}
			i = end
		case c == '(' && (!inDouble || charAt(raw, i-1) == '$'):
			end := matchParen(raw, i, shellPS)
			if end < 0 {
				return append(out, raw[i+1:])
			}
			out = append(out, raw[i+1:end])
			i = end
		}
	}
	return out
}

var (
	psType     = `(?:\[[\w.]+(?:\[\])?\]\s*)*`
	psVariable = `\$(?:(?:global|script|local|private):)?((?:env:)?[a-z_]\w*)`
	// $name =, with a type or a scope before the name.
	psAssignRe = regexp.MustCompile(`(?is)^\s*` + psType + psVariable + `\s*=\s*`)
	// Every other form: +=, a member, an element, several names at once.
	psChangeRe   = regexp.MustCompile(`(?is)^\s*((?:` + psType + `\$[\w:]+(?:\.\w+|\[[^\]]*\])*\s*,?\s*)+)(?:[-+*/%]|\?\?)?=\s*(.*)$`)
	psVariableRe = regexp.MustCompile(`(?i)` + psVariable)
	// Commands and parameters that set a variable by its name, and the parameters of a function.
	psSetsRe = regexp.MustCompile(`(?i)\b(?:set|new|clear|remove)-variable\b|^\s*(?:sv|nv|clv|rv)\s|\s-(?:ov|ev|iv|wv|pv|(?:out|err|error|warning|information|info|pipeline)v\w*)[\s:]|\[ref\]|^\s*(?:function|filter)\b|\bparam\s*\(`)
)

// psIsValue reports whether a statement is a value and not a command: a string,
// a variable or a list of them.
func psIsValue(w guardWord) bool {
	return w.raw != "" && strings.IndexByte(`'"$@`, w.raw[0]) >= 0 && !psSplatRe.MatchString(w.raw)
}

// psListed returns the values of a list written out: 'a','b' or @('a','b'). It
// is nil when one of them is not known.
func psListed(words []guardWord) []guardWord {
	out := []guardWord{}
	for i, w := range words {
		if !psIsValue(w) || (w.unresolved && !w.choice) || w.pipeItem || (w.more != (i+1 < len(words))) {
			return nil
		}
		out = append(out, w)
	}
	return out
}

// psList reads the words of a value, with what @(…) holds.
func (st *guardState) psList(raw string) []guardWord {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "@(") && matchParen(raw, 1, shellPS) == len(raw)-1 {
		raw = raw[2 : len(raw)-1]
	}
	return psListed(guardWords(guardSegment{raw: raw}, shellPS, st))
}

// psAssignment splits `$a = $b = value` into its names and its value.
func psAssignment(raw string) (names []string, value string) {
	for {
		m := psAssignRe.FindStringSubmatchIndex(raw)
		if m == nil {
			return names, raw
		}
		names = append(names, raw[m[2]:m[3]])
		raw = raw[m[1]:]
	}
}

// followPsAssignment reads a segment that sets variables. chained: && or ||
// follows, and the name gets its value only once the whole chain has run.
func (st *guardState) followPsAssignment(raw string, item *segInfo, chained bool) bool {
	names, value := psAssignment(raw)
	if len(names) == 0 {
		m := psChangeRe.FindStringSubmatch(raw)
		if m == nil {
			return false
		}
		for _, name := range psVariableRe.FindAllStringSubmatch(m[1], -1) {
			st.assignPs(name[1], nil)
		}
		st.runInner(m[2], item)
		return true
	}
	text, known := st.psKnownValue(value)
	// A bareword on the right of `$x =` is a command call, not a string.
	if list := st.psList(value); !known && len(list) > 0 {
		// A list is one of its values wherever it is used.
		values := []string{}
		for _, w := range list {
			values = append(values, st.expand(w.text)...)
		}
		text, known = st.choose(values)
	}
	known = known && !chained
	for _, name := range names {
		if known {
			st.assignPs(name, &text)
		} else {
			st.assignPs(name, nil)
		}
	}
	if !known {
		st.runInner(value, item)
	}
	return true
}

// psAssigned returns the words of the value in `$name = value`.
func (st *guardState) psAssigned(raw string) []guardWord {
	names, value := psAssignment(raw)
	if len(names) == 0 {
		return nil
	}
	if list := st.psList(value); len(list) > 0 {
		return list
	}
	return guardWords(guardSegment{raw: value}, shellPS, st)
}

// assignPs is assign for a variable of PowerShell, which is empty until it is
// set, unless it is one of the environment.
func (st *guardState) assignPs(name string, value *string) {
	name = strings.ToLower(name)
	if _, tracked := st.vars[name]; !tracked {
		before := ""
		if inherited, ok := strings.CutPrefix(name, "env:"); ok {
			before = lookupGuardEnv(st.ctx, inherited)
		}
		st.vars[name] = &before
	}
	st.assign(name, value)
}

// forgetPsVariables drops what is known of the variables that a segment sets by
// their name alone.
func (st *guardState) forgetPsVariables(raw string) {
	if !psSetsRe.MatchString(raw) {
		return
	}
	lower := strings.ToLower(raw)
	for name := range st.vars {
		if strings.Contains(lower, name) {
			st.vars[name] = nil
		}
	}
}

type psMember int

const (
	psNoMember psMember = iota
	// psItself is a member that gives the path of the item: $f.FullName.
	psItself
	// psItsName is its name, which a command looks for in the current folder.
	psItsName
	psUnknownMember
)

var psMemberRe = regexp.MustCompile(`^\.[A-Za-z_]\w*`)

var psInlineRe = regexp.MustCompile(`^-\w+:$`)

// psValueStarts reports whether a value begins after what a word has so far: at
// its start, or after the colon of a parameter.
func psValueStarts(before string) bool { return before == "" || psInlineRe.MatchString(before) }

// readPsMember reads .Name or [0] after a variable that starts a word.
func readPsMember(raw string) (kind psMember, size int) {
	if strings.HasPrefix(raw, "[") {
		end := strings.IndexByte(raw, ']')
		if end < 0 {
			end = len(raw) - 1
		}
		return psUnknownMember, end + 1
	}
	member := psMemberRe.FindString(raw)
	switch strings.ToLower(member) {
	case "":
		return psNoMember, 0
	case ".fullname", ".pspath", ".providerpath", ".path":
		return psItself, len(member)
	case ".name", ".pschildname", ".basename":
		return psItsName, len(member)
	}
	return psUnknownMember, len(member)
}
