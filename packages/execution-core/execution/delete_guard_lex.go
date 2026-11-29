package execution

// Lexing for the delete guard: splitting a shell line into the segments that
// run as separate commands.

import "strings"

// ---------------------------------------------------------------- lexing

func matchParen(src string, open int, shell shellKind) int {
	depth := 0
	pending := []heredoc{}
	for i := open; i < len(src); i++ {
		if shell == shellSh {
			if next := skipHeredocs(src, i, &pending); next != i {
				i = next - 1
				continue
			}
		}
		switch c := src[i]; c {
		case '\\':
			if shell == shellSh {
				i++
			}
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return i
			}
		case '\'', '"':
			end := skipQuoted(src, i, shell)
			if end < 0 {
				return -1
			}
			i = end
		}
	}
	return -1
}

func skipQuoted(src string, i int, shell shellKind) int {
	q := src[i]
	for j := i + 1; j < len(src); j++ {
		c := src[j]
		if shell == shellSh && q == '"' && c == '\\' {
			j++
			continue
		}
		if shell == shellPS && q == '"' && c == '`' {
			j++
			continue
		}
		if c == q {
			if shell == shellPS && charAt(src, j+1) == q {
				j++
				continue
			}
			return j
		}
	}
	return -1
}

func splitSegments(src string, shell shellKind) ([]guardSegment, bool) {
	segments := []guardSegment{}
	start, sep, unbalanced := 0, "", false
	clean := []byte(src)
	// Heredocs whose operator was read on the current line; their bodies start
	// after its newline. docs maps a segment index to the bodies it reads.
	pending := []heredoc{}
	docs := map[int][]heredoc{}
	arithmetic := false
	cut := func(end int, next string, width int) {
		segments = append(segments, guardSegment{raw: string(clean[start:end]), sep: sep})
		sep = next
		start = end + width
	}
	// Comments are blanked rather than cut, so `Remove-Item <# x #> C:\` stays one command.
	blank := func(from, to int) {
		for j := from; j < to; j++ {
			clean[j] = ' '
		}
	}
loop:
	for i := 0; i < len(src); i++ {
		c, n := src[i], charAt(src, i+1)
		prev := charAt(src, i-1)
		wordStart := i == start || prev == 0 || wordStartRe.MatchString(string(prev))
		if shell == shellCmd {
			if c == '^' {
				i++
				continue
			}
			if c == '"' {
				end := indexFrom(src, `"`, i+1)
				if end < 0 {
					unbalanced = true
					break loop
				}
				i = end
				continue
			}
		} else {
			if c == '\'' || c == '"' {
				end := skipQuoted(src, i, shell)
				if end < 0 {
					unbalanced = true
					break loop
				}
				i = end
				continue
			}
			if shell == shellSh && c == '\\' {
				i++
				continue
			}
			if shell == shellPS && c == '`' {
				i++
				continue
			}
			if shell == shellSh && c == '`' {
				end := indexFrom(src, "`", i+1)
				if end < 0 {
					unbalanced = true
					break loop
				}
				i = end
				continue
			}
			if c == '#' && wordStart {
				end := indexFrom(src, "\n", i)
				if end < 0 {
					end = len(src)
				}
				blank(i, end)
				i = end - 1
				continue
			}
			if shell == shellPS && c == '<' && n == '#' {
				end := len(src)
				if close := indexFrom(src, "#>", i+2); close >= 0 {
					end = close + 2
				}
				blank(i, end)
				i = end - 1
				continue
			}
			if shell == shellPS && c == '$' && n == '{' {
				end := indexFrom(src, "}", i+2)
				if end < 0 {
					unbalanced = true
					break loop
				}
				i = end
				continue
			}
			if shell == shellSh && c == '$' && (n == '{' || n == '[') {
				end := matchBrace(src, i+1)
				if end < 0 {
					unbalanced = true
					break loop
				}
				i = end
				continue
			}
			if shell == shellSh && c == '(' && n == '(' && wordStart {
				arithmetic = true
			}
			if shell == shellSh && arithmetic && c == ')' && n == ')' {
				arithmetic = false
			}
			if shell == shellSh && c == '<' && n == '<' && !arithmetic {
				if charAt(src, i+2) == '<' {
					i += 2
					continue
				}
				doc, end := parseHeredocOperator(src, i)
				if end > i {
					doc.owner = len(segments)
					pending = append(pending, doc)
					blank(i, end)
					i = end - 1
					continue
				}
			}
			if c == '$' && n == '(' {
				end := matchParen(src, i+1, shell)
				if end < 0 {
					unbalanced = true
					break loop
				}
				i = end
				continue
			}
			if shell == shellPS && (c == '(' || (c == '@' && n == '(')) {
				open := i
				if c == '@' {
					open = i + 1
				}
				end := matchParen(src, open, shell)
				if end < 0 {
					unbalanced = true
					break loop
				}
				i = end
				continue
			}
		}
		switch {
		case c == '\n' && len(pending) > 0:
			cut(i, ";", 1)
			next, complete := readHeredocBodies(src, i+1, pending)
			if complete {
				for _, d := range pending {
					docs[d.owner] = append(docs[d.owner], d)
				}
				blank(i+1, next)
				i = next - 1
			}
			pending = pending[:0]
		case c == '\n':
			cut(i, ";", 1)
		case (c == '&' && n == '&') || (c == '|' && n == '|'):
			cut(i, ";", 2)
			i++
		case c == '|':
			cut(i, "|", 1)
		case c == ';' && shell != shellCmd:
			cut(i, ";", 1)
		case c == '&' && shell != shellPS:
			cut(i, ";", 1)
		case (c == '(' || c == ')') && shell != shellPS:
			cut(i, ";", 1)
		case shell == shellPS && (c == '{' || c == '}'):
			if c == '{' {
				cut(i, "{", 1)
			} else {
				cut(i, ";", 1)
			}
		}
	}
	if start > len(src) {
		start = len(src)
	}
	segments = append(segments, guardSegment{raw: string(clean[start:]), sep: sep})
	for owner, list := range docs {
		if owner < len(segments) {
			segments[owner].heredocs = list
		}
	}
	return segments, unbalanced
}

func (st *guardState) shVar(name string) (string, bool) {
	if v, ok := st.vars[name]; ok {
		if v == nil || *v == "" {
			return "", false
		}
		return *v, true
	}
	// The shell's $PWD is the directory the command runs in, not this process's.
	if name == "PWD" {
		return st.cwd, st.cwdKnown && st.cwd != ""
	}
	v := lookupGuardEnv(st.ctx, name)
	if name == "HOME" && v == "" {
		v = st.ctx.Home
	}
	return v, v != ""
}

func isGuardSpace(c byte, shell shellKind) bool {
	return c == ' ' || c == '\t' || c == '\r' || (shell == shellCmd && (c == ',' || c == ';' || c == '=')) || (shell == shellPS && c == ',')
}

func guardWords(seg guardSegment, shell shellKind, st *guardState) []guardWord {
	out := allGuardWords(seg, shell, st)
	kept := []guardWord{}
	for j := 0; j < len(out); j++ {
		w := out[j]
		if !w.quoted && (redirectOnlyRe.MatchString(w.raw) || w.raw == "<<<") {
			j++
			continue
		}
		if strings.HasPrefix(w.raw, "<<<") || (!w.quoted && redirectRe.MatchString(w.raw)) {
			continue
		}
		kept = append(kept, w)
	}
	return kept
}
