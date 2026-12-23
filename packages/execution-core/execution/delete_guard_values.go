package execution

// Values the guard follows from one command to the next: which commands change
// a variable, and the words a brace list stands for.

import (
	"regexp"
	"strconv"
	"strings"
)

// changesRe matches an assignment the guard does not compute: NAME+=x, NAME[0]=x.
var changesRe = regexp.MustCompile(`^([A-Za-z_]\w*)(?:\[[^\]]*\]\+?|\+)=`)

const maxChoices = 64

// forgetChanged marks as unknown each variable a command changes in a way the
// guard cannot follow, so that an earlier value is never used for it.
func forgetChanged(ws []guardWord, k int, st *guardState) {
	for _, w := range ws {
		if m := changesRe.FindStringSubmatch(w.raw); m != nil {
			st.assign(m[1], nil)
		}
	}
	if k >= len(ws) {
		return
	}
	var names []guardWord
	switch commandName(ws[k].text) {
	case "read":
		names = ws[skipOptions(ws, k+1, []string{"-a", "-d", "-i", "-n", "-N", "-p", "-t", "-u"}):]
		if j := scriptOption(ws, k+1, []string{"-a"}); j >= 0 {
			names = append(names[:len(names):len(names)], ws[j+1])
		}
	case "mapfile", "readarray":
		names = ws[skipOptions(ws, k+1, []string{"-d", "-n", "-O", "-s", "-u", "-C", "-c"}):]
	case "getopts", "let":
		names = ws[k+1:]
	case "printf":
		if j := scriptOption(ws, k+1, []string{"-v"}); j >= 0 {
			names = ws[j+1 : j+2]
		}
	}
	for _, w := range names {
		if name := identRe.FindString(w.text); name != "" {
			st.assign(name, nil)
		}
	}
}

// braceWords returns the words an unquoted brace list expands to: {a,b} and
// {1..3}. A word without one is returned alone, and nil means too many.
func braceWords(text string) []string {
	open := strings.IndexByte(text, '{')
	for open >= 0 {
		end := matchBrace(text, open)
		if end < 0 {
			return []string{text}
		}
		parts := braceParts(text[open+1 : end])
		if parts == nil {
			next := strings.IndexByte(text[open+1:], '{')
			if next < 0 {
				return []string{text}
			}
			open += 1 + next
			continue
		}
		out := []string{}
		for _, part := range parts {
			rest := braceWords(text[:open] + part + text[end+1:])
			if rest == nil || len(out)+len(rest) > maxChoices {
				return nil
			}
			out = append(out, rest...)
		}
		return out
	}
	return []string{text}
}

// braceParts splits the inside of one brace list, or returns nil when it is not one.
func braceParts(inside string) []string {
	parts, depth, start := []string{}, 0, 0
	for i := 0; i < len(inside); i++ {
		switch inside[i] {
		case '{':
			depth++
		case '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, inside[start:i])
				start = i + 1
			}
		}
	}
	if len(parts) > 0 {
		return append(parts, inside[start:])
	}
	// A range names its ends and nothing outside them.
	ends := strings.Split(inside, "..")
	if len(ends) == 2 || len(ends) == 3 {
		_, first := strconv.Atoi(ends[0])
		_, last := strconv.Atoi(ends[1])
		if first == nil && last == nil {
			return ends[:2]
		}
	}
	return nil
}

// unescapeDouble is a double-quoted word as the next shell reads it.
func unescapeDouble(s string) string {
	return strings.NewReplacer(`\"`, `"`, `\\`, `\`, `\$`, `$`, "\\`", "`").Replace(s)
}

// defaultRe matches the inside of ${NAME:-text} whose text is plain.
var defaultRe = regexp.MustCompile(`^([A-Za-z_]\w*):-([\w./@%+-]*)$`)

// orDefaultValue is ${NAME:-text}: the variable's value, or the text when it is
// empty or not set. An unknown value stays unknown.
func (st *guardState) orDefaultValue(name, text string) (string, bool) {
	if v, tracked := st.vars[name]; tracked {
		if v == nil {
			return "", false
		}
		values := st.expand(*v)
		if values == nil {
			return "", false
		}
		for i := range values {
			values[i] = orDefault(values[i], text)
		}
		return st.choose(values)
	}
	if v, ok := st.shVar(name); ok {
		return v, true
	}
	return text, true
}

var plainNameRe = regexp.MustCompile(`^[\w./~@+-]*$`)

// splitsElsewhere reports whether a value without quotes may be split at other
// characters than spaces, because the line has changed IFS.
func (st *guardState) splitsElsewhere(value string) bool {
	separators, changed := st.vars["IFS"]
	if !changed {
		return false
	}
	for _, one := range st.expand(value) {
		if !plainNameRe.MatchString(one) || (separators != nil && *separators != "" && strings.ContainsAny(one, *separators)) {
			return true
		}
	}
	return false
}
