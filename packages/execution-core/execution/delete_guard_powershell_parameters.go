package execution

// The parameters of the PowerShell commands that say what is deleted, listed or
// opened: Remove-Item, Get-ChildItem, Get-Item and Set-Location.

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type psParameterKind int

const (
	psSwitchParameter psParameterKind = iota
	psPathParameter
	// psValueParameter takes a value that is not a path to delete.
	psValueParameter
)

// psParameters are the full names and the aliases, as Get-Command gives them.
var psParameters = map[psParameterKind][]string{
	psPathParameter: {"path", "literalpath", "pspath", "lp"},
	psValueParameter: {
		"filter", "include", "exclude", "credential", "stream", "depth", "attributes", "stackname",
		"erroraction", "ea", "warningaction", "wa", "informationaction", "infa", "progressaction", "proga",
		"errorvariable", "ev", "warningvariable", "wv", "informationvariable", "iv",
		"outvariable", "ov", "outbuffer", "ob", "pipelinevariable", "pv",
	},
	psSwitchParameter: {
		"recurse", "s", "r", "force", "confirm", "cf", "whatif", "wi", "verbose", "vb", "debug", "db", "passthru",
		"name", "followsymlink", "directory", "ad", "file", "af", "hidden", "ah", "h", "readonly", "ar", "system", "as",
		// For certificates.
		"deletekey",
	},
}

// psParameterOf returns what a parameter is from its name or the start of it.
// Where the start fits several, PowerShell refuses the command, so only one
// that can be nothing but a value may hide the word after it.
func psParameterOf(name string) (kind psParameterKind, known bool) {
	starts := map[psParameterKind]bool{}
	for kind, names := range psParameters {
		for _, full := range names {
			if full == name {
				return kind, true
			}
			starts[kind] = starts[kind] || (name != "" && strings.HasPrefix(full, name))
		}
	}
	if starts[psPathParameter] {
		return psPathParameter, true
	}
	if starts[psValueParameter] && !starts[psSwitchParameter] {
		return psValueParameter, true
	}
	return psSwitchParameter, starts[psSwitchParameter]
}

// psTargets returns the paths among the words after a command. deletes: it is a
// delete, and one with a parameter the guard does not know is refused.
func psTargets(ws []guardWord, from int, deletes bool) []guardWord {
	out := []guardWord{}
	for j := from; j < len(ws); j++ {
		w := ws[j]
		if psSplatRe.MatchString(w.raw) {
			continue
		}
		// A parameter starts with a bare dash; the value after its colon may be quoted.
		if w.pipeItem || !strings.HasPrefix(w.raw, "-") || !strings.HasPrefix(w.text, "-") || w.text == "-" {
			out = append(out, w)
			continue
		}
		// Cut first: a letter's lower case can be longer than the letter.
		name, inline, hasInline := strings.Cut(w.text[1:], ":")
		kind, known := psParameterOf(strings.ToLower(name))
		// No parameter has a letter beyond ASCII, whatever its lower case is.
		beyond := strings.IndexFunc(name, func(r rune) bool { return r >= utf8.RuneSelf }) >= 0
		if deletes && (beyond || !known) {
			ambiguousTarget("an unknown parameter " + strconv.Quote(w.raw))
		}
		if hasInline = hasInline && (inline != "" || w.quoted || w.unresolved); hasInline {
			w.text = inline
		} else if kind != psSwitchParameter && j+1 < len(ws) {
			j++
			w = ws[j]
		} else {
			continue
		}
		if kind == psPathParameter {
			out = append(out, w)
		}
		for kind == psValueParameter && ws[j].more && j+1 < len(ws) {
			j++
		}
	}
	return out
}

// psGivesNames reports whether Get-ChildItem has -Name: it gives names alone
// then, and the next command looks for them in the current folder.
func psGivesNames(ws []guardWord) bool {
	for _, w := range ws {
		if name, found := strings.CutPrefix(strings.ToLower(w.raw), "-"); found && name != "" && strings.HasPrefix("name", name) {
			return true
		}
	}
	return false
}

// psSplatted returns the variable a command takes parameters from (@name), a
// path among them perhaps. The guard does not follow it.
func psSplatted(ws []guardWord) *guardWord {
	for _, w := range ws {
		if psSplatRe.MatchString(w.raw) {
			w.unresolved = true
			return &w
		}
	}
	return nil
}

var psSplatRe = regexp.MustCompile(`^@[A-Za-z_]`)
