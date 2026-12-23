package execution

// Values that are one of several known ones: a loop's variable, a new temporary
// folder, the repository a command runs in. Inside the guard such a value is a
// mark that stands for the list, so that a delete using it is judged once for
// every value it can have, the empty one included when a command can fail. The
// delete is refused if any of them would be.

import (
	"regexp"
	"strconv"
	"strings"
)

const choiceMark = "\x00"

var choiceRe = regexp.MustCompile("\x00(\\d+)\x00")

// plainText is text from outside the guard without the two characters it marks
// its own values with. A shell ignores the first in a script, as this does.
func plainText(text string) string {
	if !strings.ContainsAny(text, choiceMark+unknownMark) {
		return text
	}
	return strings.NewReplacer(choiceMark, "", unknownMark, "\x02").Replace(text)
}

// findChoice returns the first mark in a text and the values it stands for.
// Anything else that looks like one is plain text.
func (st *guardState) findChoice(text string) (mark string, values []string) {
	for _, m := range choiceRe.FindAllStringSubmatch(text, -1) {
		if id, err := strconv.Atoi(m[1]); err == nil && id < len(*st.choices) {
			return m[0], (*st.choices)[id]
		}
	}
	return "", nil
}

func (st *guardState) hasChoice(text string) bool {
	mark, _ := st.findChoice(text)
	return mark != ""
}

// choose returns the text that stands for one of values; ok is false when the
// list is empty or too long to judge.
func (st *guardState) choose(values []string) (text string, ok bool) {
	kept := []string{}
	for _, v := range values {
		if !inList(v, kept...) {
			kept = append(kept, v)
		}
	}
	if len(kept) == 0 || len(kept) > maxChoices {
		return "", false
	}
	if len(kept) == 1 {
		return kept[0], true
	}
	*st.choices = append(*st.choices, kept)
	return choiceMark + strconv.Itoa(len(*st.choices)-1) + choiceMark, true
}

// expand returns every text a marked one can be, or nil when there are too many.
func (st *guardState) expand(text string) []string {
	mark, values := st.findChoice(text)
	if mark == "" {
		return []string{text}
	}
	out := []string{}
	for _, value := range values {
		// The same loop variable has one value at a time.
		rest := st.expand(strings.ReplaceAll(text, mark, value))
		if rest == nil || len(out)+len(rest) > maxChoices {
			return nil
		}
		out = append(out, rest...)
	}
	return out
}

var plainWordRe = regexp.MustCompile(`^[A-Za-z0-9_./:@%+,*?\[\]\\-]+$`)

// commandValue writes a value that stands where a command does, to be read with
// the words after it. The shell does not read such a value as code again: a # or
// a $ in it is only itself. cmd.exe is the exception.
func commandValue(value string, w guardWord, shell shellKind) string {
	if shell == shellCmd {
		return value
	}
	words := []string{value}
	if w.split {
		words = strings.Fields(value)
	}
	for i, word := range words {
		if plainWordRe.MatchString(word) {
			continue
		}
		quote := `'\''`
		if shell == shellPS {
			quote = "''"
		}
		words[i] = "'" + strings.ReplaceAll(word, "'", quote) + "'"
	}
	if shell == shellPS {
		// Without & a quoted name is only a string.
		return "& " + strings.Join(words, " ")
	}
	return strings.Join(words, " ")
}

// eachChoice judges one target once for each value it and the folder can have.
func (st *guardState) eachChoice(w guardWord, shell shellKind) {
	texts, folders := st.expand(w.text), st.expand(st.cwd)
	if texts == nil || folders == nil {
		ambiguousTarget("a list too long to follow in " + strconv.Quote(w.raw))
	}
	if w.split {
		texts = strings.Fields(strings.Join(texts, " "))
	}
	for i, folder := range folders {
		for _, text := range texts {
			if text == "" {
				// rm "" removes nothing.
				continue
			}
			one := *st
			one.cwd = folder
			one.judge(guardWord{text: text, raw: w.raw, quoted: w.quoted}, shell, i > 0)
		}
	}
}

// judge checks one target. elsewhere: the line is in this folder only when a
// command before it fails, which the message then says.
func (st *guardState) judge(w guardWord, shell shellKind, elsewhere bool) {
	defer func() {
		if r := recover(); r != nil {
			if refusal, ok := r.(guardRefusal); ok && elsewhere {
				refusal.msg += " if the cd before it fails; join them with &&"
				panic(refusal)
			}
			panic(r)
		}
	}()
	checkTargets([]guardWord{w}, st, shell)
}

var (
	psForeachRe = regexp.MustCompile(`(?is)^\s*foreach\s*\(\s*\$([A-Za-z_]\w*)\s+in\s+(.*)\)\s*$`)
	cmdForRe    = regexp.MustCompile(`(?is)^\s*@?for\s+(.*?)%([A-Za-z])\s+in\s*$`)
	cmdForDirRe = regexp.MustCompile(`(?i)^/r\s*("[^"]*"|[^\s/%]*)\s*$`)
)

// bindLoop gives a loop's variable the values written in its list. A list from
// a command's output, an argument or an unknown variable leaves it unknown.
func (st *guardState) bindLoop(name string, list []guardWord, sh bool) {
	st.vars[name] = nil
	st.loops[name] = true
	values := []string{}
	for _, w := range list {
		if w.unresolved && !w.choice {
			return
		}
		texts := st.expand(w.text)
		for _, text := range texts {
			if !sh {
				values = append(values, text)
				continue
			}
			items := []string{text}
			if w.split {
				items = strings.Fields(text)
			}
			for _, item := range items {
				words := []string{item}
				if !w.quoted {
					words = braceWords(item)
				}
				if words == nil {
					return
				}
				values = append(values, words...)
			}
		}
		if texts == nil {
			return
		}
	}
	if text, ok := st.choose(values); ok {
		st.vars[name] = &text
	}
}

func (st *guardState) endLoops() {
	for name := range st.loops {
		// It may keep a value from before a loop that never ran.
		st.vars[name] = nil
		delete(st.loops, name)
	}
}

// bindShLoop reads `for NAME in WORDS` and, after a command that lists files,
// `while read NAME`. It reports whether the segment was one.
func bindShLoop(ws []guardWord, k int, upstream *segInfo, st *guardState) bool {
	switch commandName(ws[k].text) {
	case "for", "select":
		if k+1 < len(ws) && fullIdentRe.MatchString(ws[k+1].text) {
			if wordText(ws, k+2) == "in" {
				st.bindLoop(ws[k+1].text, ws[k+3:], true)
			} else {
				st.bindLoop(ws[k+1].text, []guardWord{{unresolved: true}}, true)
			}
		}
		return true
	case "done":
		st.endLoops()
		return true
	case "read":
		// Outside a loop, read runs in a process of its own and changes nothing here.
		loops := false
		for _, w := range ws[:k] {
			loops = loops || inList(w.text, "while", "until")
		}
		if upstream == nil || !loops {
			return false
		}
		listed := []guardWord{}
		for _, w := range listingTargets(upstream) {
			listed = append(listed, w, guardWord{text: w.text + "/*", unresolved: w.unresolved, choice: w.choice})
		}
		if len(listed) == 0 {
			return false
		}
		if commandName(filteredSource(upstream).name()) == "ls" {
			listed = append(listed, guardWord{text: "*"})
		}
		for _, w := range ws[skipOptions(ws, k+1, []string{"-d", "-n", "-N", "-p", "-t", "-u"}):] {
			if fullIdentRe.MatchString(w.text) {
				st.vars[w.text], st.loops[w.text] = nil, true
				values, known := []string{}, true
				for _, l := range listed {
					texts := st.expand(l.text)
					known = known && texts != nil && (!l.unresolved || l.choice)
					values = append(values, texts...)
				}
				if text, ok := st.choose(values); ok && known {
					st.vars[w.text] = &text
				}
			}
		}
	}
	return false
}

// bindPsLoop reads `foreach ($name in LIST)`.
func bindPsLoop(raw string, st *guardState) {
	m := psForeachRe.FindStringSubmatch(raw)
	if m == nil {
		return
	}
	name, list := strings.ToLower(m[1]), strings.TrimSpace(m[2])
	if strings.HasPrefix(list, "@(") && strings.HasSuffix(list, ")") {
		list = list[2 : len(list)-1]
	}
	words := guardWords(guardSegment{raw: list}, shellPS, st)
	if len(words) == 0 {
		return
	}
	if first := commandName(words[0].text); !words[0].quoted && inList(first, "get-childitem", "gci", "ls", "dir") && !strings.ContainsAny(list, "|;(){}") {
		found := []guardWord{}
		for _, w := range listingTargets(&segInfo{words: words, shell: shellPS}) {
			found = append(found, w, guardWord{text: w.text + `\*`, unresolved: w.unresolved, choice: w.choice}, guardWord{text: "*"})
		}
		st.bindLoop(name, found, false)
		return
	}
	for _, w := range words {
		// A bare word is a command, and its output is not known.
		if !w.quoted && !strings.HasPrefix(w.raw, "$") {
			if _, err := strconv.Atoi(w.text); err != nil {
				st.bindLoop(name, []guardWord{{unresolved: true}}, false)
				return
			}
		}
	}
	st.bindLoop(name, words, false)
}

// bindCmdLoop reads `for [/d] [/r folder] %x in (LIST) do` of cmd.exe, whose
// list is the next segment. /f reads a file or a command, and stays unknown.
func bindCmdLoop(segments []guardSegment, si int, st *guardState) {
	m := cmdForRe.FindStringSubmatch(segments[si].raw)
	if m == nil {
		return
	}
	name := "%" + m[2]
	st.vars[name] = nil
	options := strings.TrimSpace(m[1])
	if len(options) >= 2 && strings.EqualFold(options[:2], "/d") {
		options = strings.TrimSpace(options[2:])
	}
	folder := ""
	if options != "" {
		r := cmdForDirRe.FindStringSubmatch(options)
		if r == nil {
			return
		}
		if folder = strings.Trim(r[1], `"`); folder == "" {
			folder = "."
		}
	}
	if si+2 >= len(segments) || !strings.EqualFold(commandName(wordText(guardWords(segments[si+2], shellCmd, st), 0)), "do") {
		return
	}
	list := guardWords(segments[si+1], shellCmd, st)
	if folder != "" {
		if strings.Contains(folder, "%") {
			return
		}
		for j := range list {
			list[j].text = folder + `\*\` + list[j].text
		}
	}
	st.bindLoop(name, list, false)
}
