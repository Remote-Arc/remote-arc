package execution

// Commands and expressions whose value the guard knows without running them.

import (
	"regexp"
	"strings"
)

var (
	quietRe        = regexp.MustCompile(`\s+2>\s*/dev/null\s*$`)
	mktempFlagRe   = regexp.MustCompile(`^-[dqu]+$`)
	mktempNameRe   = regexp.MustCompile(`^[\w./$"{}:-]*X{3,}[\w."-]*$`)
	ownMktempRe    = regexp.MustCompile(`mktemp\s*\(\s*\)|alias\s+mktemp|function\s+mktemp`)
	whichRe        = regexp.MustCompile(`^(?:which|command\s+-v|type\s+-P)\s+([\w.+-]+)$`)
	psFreshTempRe  = regexp.MustCompile(`(?i)^\s*(?:New-TemporaryFile|\[(?:System\.)?IO\.Path\]::GetTempFileName\(\s*\))\s*$`)
	repositoryText = "git rev-parse --show-toplevel"
)

// knownOutput returns the text a command substitution leaves, for the few
// commands whose output the guard knows. Each can fail and leave nothing.
func (st *guardState) knownOutput(inner string) (string, bool) {
	inner = strings.TrimSpace(quietRe.ReplaceAllString(inner, ""))
	if strings.Join(strings.Fields(inner), " ") == repositoryText {
		folders := st.repositoryFolders()
		if folders == nil {
			return "", false
		}
		return st.choose(append([]string{""}, folders...))
	}
	if m := whichRe.FindStringSubmatch(inner); m != nil {
		// A program's own path: run, it is that program; deleted, it is a system file.
		return "/usr/bin/" + m[1], true
	}
	fields := strings.Fields(inner)
	if len(fields) == 0 || fields[0] != "mktemp" || st.ownMktemp {
		return "", false
	}
	for j := 1; j < len(fields); j++ {
		switch {
		case mktempFlagRe.MatchString(fields[j]), mktempNameRe.MatchString(fields[j]):
		case inList(fields[j], "-t", "-p") && j+1 < len(fields) && regexp.MustCompile(`^[\w./$"{}:-]+$`).MatchString(fields[j+1]):
			j++
		default:
			return "", false
		}
	}
	return st.choose([]string{"", "/tmp/mktemp.new"})
}

// psKnownValue is the right side of `$name =` when the guard knows what it gives.
func (st *guardState) psKnownValue(value string) (string, bool) {
	if psFreshTempRe.MatchString(value) {
		return st.choose([]string{"", `C:\Temp\guard.new`})
	}
	return st.joinedPath(strings.TrimSpace(value))
}

// joinedItem reads `Join-Path $_ NAME`: a place inside the item. rest is what
// follows the item in the path.
func (st *guardState) joinedItem(inner string) (rest string, ok bool) {
	words := guardWords(guardSegment{raw: inner}, shellPS, st)
	if len(words) != 3 || !strings.EqualFold(words[0].text, "join-path") || strings.ContainsAny(inner, "|;{}") {
		return "", false
	}
	item, name := words[1], words[2]
	if !item.pipeItem || item.text != "" || name.unresolved || name.pipeItem || name.text == "" || parentRe.MatchString(name.text) {
		return "", false
	}
	return "/" + name.text, true
}

// joinedPath evaluates PowerShell's `Join-Path A B`, parenthesised or not.
func (st *guardState) joinedPath(inner string) (string, bool) {
	words := guardWords(guardSegment{raw: inner}, shellPS, st)
	if len(words) < 3 || !strings.EqualFold(words[0].text, "join-path") || strings.ContainsAny(inner, "|;{}") {
		return "", false
	}
	parts := []string{}
	for _, w := range words[1:] {
		if !w.quoted && inList(strings.ToLower(w.text), "-path", "-childpath") {
			continue
		}
		if (w.unresolved && !w.choice) || w.pipeItem || w.text == "" || (!w.quoted && strings.HasPrefix(w.text, "-")) {
			return "", false
		}
		parts = append(parts, w.text)
	}
	sep := "/"
	if st.ctx.Platform == "win32" {
		sep = `\`
	}
	return strings.Join(parts, sep), len(parts) >= 2
}
