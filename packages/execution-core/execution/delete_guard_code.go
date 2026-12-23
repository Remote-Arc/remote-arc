package execution

// Values in one line of Python, JavaScript or PowerShell code that deletes.

import (
	"regexp"
	"strings"
)

var (
	// A string without escapes, or a raw one, where a backslash is itself.
	codeLiteral  = `(?:[bBuU]?'([^'\\\n]*)'|[bBuU]?"([^"\\\n]*)"|[rR]'([^'\n]*)'|[rR]"([^"\n]*)")`
	codeLiteralR = regexp.MustCompile(codeLiteral)
	codeHidesRe  = regexp.MustCompile(`\b(?:def|class|lambda|function|exec|eval|chdir|globals|locals|setattr|nonlocal|global)\b|=>`)
)

// codeValues returns the values a name has in a line of Python or JavaScript:
// one literal it is given once, or each item of a literal list it goes through.
func codeValues(code, name string) []string {
	n := regexp.QuoteMeta(name)
	if codeHidesRe.MatchString(code) {
		return nil
	}
	if regexp.MustCompile(`(?:^|[;\n:])\s*[(\[]?\s*(?:\*?[\w.]+\s*,\s*)*\*?` + n + `\s*[,)\]][^=;\n(]*=[^=]|(?:^|[;\n:])\s*` + n + `\s*:[^=;\n]*=|[{\[][^=;\n]*\b` + n + `\b[^=;\n]*[}\]]\s*=[^=]`).MatchString(code) {
		return nil
	}
	changes := regexp.MustCompile(`(?:^|[^\w.$])`+n+`\s*(?:[-+*/%|&^:]|\*\*|//|\?\?|\|\|)?=(?:[^=]|$)|\b(?:for|as|import|with)\b[^\n;:]*?[^\w.$]`+n+`\b[^\n;:]*?\b(?:in|of)\b|\bas\s+`+n+`\b`).FindAllStringIndex(code, -1)
	if len(changes) != 1 {
		return nil
	}
	if m := regexp.MustCompile(`(?:^|[;\n]|\b(?:const|let|var)\s)\s*` + n + `\s*=\s*` + codeLiteral + `\s*(?:[;\n]|$)`).FindStringSubmatch(code); m != nil {
		return []string{strings.Join(m[1:], "")}
	}
	loop := `\bfor\s*\(?\s*(?:const\s+|let\s+|var\s+)?` + n + `\s+(?:in|of)\s+`
	if m := regexp.MustCompile(loop + `[\[(]([^\])]*)[\])]`).FindStringSubmatch(code); m != nil {
		values := []string{}
		for _, item := range codeLiteralR.FindAllStringSubmatch(m[1], -1) {
			values = append(values, strings.Join(item[1:], ""))
		}
		if strings.Trim(codeLiteralR.ReplaceAllString(m[1], ""), " \t\n,") != "" {
			return nil
		}
		return values
	}
	if m := regexp.MustCompile(loop + `(?:glob\.)?i?glob\(\s*` + codeLiteral + `\s*\)`).FindStringSubmatch(code); m != nil {
		return []string{strings.Join(m[1:], "")}
	}
	return nil
}

var codeNameRe = regexp.MustCompile(`^\s*\$?([A-Za-z_]\w*)\s*[,)]`)

// namedTargets returns the known values of a deletion's argument when it is a
// plain name: a variable of the code, or one of PowerShell's.
func (st *guardState) namedTargets(code string, from int, re *regexp.Regexp) []guardWord {
	m := codeNameRe.FindStringSubmatch(code[from:])
	if m == nil {
		return nil
	}
	values := []string{}
	if re == dotnetDelete {
		if v := st.vars[strings.ToLower(m[1])]; v != nil && strings.HasPrefix(strings.TrimSpace(code[from:]), "$") {
			values = st.expand(*v)
		}
	} else {
		values = codeValues(code, m[1])
	}
	targets := []guardWord{}
	for _, v := range values {
		if v == "" || strings.Contains(v, "{") {
			return nil
		}
		targets = append(targets, guardWord{text: v, raw: v, quoted: true})
	}
	return targets
}
