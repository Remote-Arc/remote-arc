package execution

// Lexing for the delete guard: the words of one segment, with quoting removed
// and the expansions the guard can resolve applied.

import "strings"

// allGuardWords splits a segment into words, redirections included.
func allGuardWords(seg guardSegment, shell shellKind, st *guardState) []guardWord {
	raw := seg.raw
	out := []guardWord{}
	i := 0
	for i < len(raw) {
		for i < len(raw) && isGuardSpace(raw[i], shell) {
			i++
		}
		if i >= len(raw) {
			break
		}
		start := i
		var text strings.Builder
		quoted, unresolved, pipeItem, placed, inQuote, split := false, false, false, false, false, false
		add := func(j int) {
			if j < len(raw) {
				text.WriteByte(raw[j])
			}
		}
		// unknown is a part the guard cannot expand.
		unknown := func() {
			unresolved = true
			if st.fill {
				text.WriteString(unknownMark)
			}
		}
		// value is what a variable or a command gives. The shell splits it at
		// spaces unless it is in double quotes.
		value := func(v string) {
			if !inQuote && st.splitsElsewhere(v) {
				unknown()
				return
			}
			text.WriteString(v)
			if !inQuote {
				for _, one := range st.expand(v) {
					split = split || strings.ContainsAny(one, " \t\n")
				}
			}
		}
		// $(pwd) and `pwd` are the working directory when it is known; any other
		// command substitution cannot be resolved here.
		substitute := func(inner string) {
			if strings.TrimSpace(inner) == "pwd" && st.cwdKnown && st.cwd != "" {
				value(st.cwd)
			} else if v, ok := st.knownOutput(inner); ok && shell == shellSh {
				value(v)
			} else {
				unknown()
			}
		}
		expandSh := func() {
			n := charAt(raw, i+1)
			if n == '(' {
				end := matchParen(raw, i+1, shell)
				if end < 0 {
					unknown()
					i = len(raw)
				} else {
					substitute(raw[i+2 : end])
					i = end + 1
				}
				return
			}
			if n == '{' {
				end := indexFrom(raw, "}", i+2)
				name := ""
				if end >= 0 {
					name = raw[i+2 : end]
					i = end + 1
				} else {
					i = len(raw)
				}
				if m := defaultRe.FindStringSubmatch(name); m != nil {
					if v, ok := st.orDefaultValue(m[1], m[2]); ok {
						value(v)
					} else {
						unknown()
					}
					return
				}
				if !fullIdentRe.MatchString(name) {
					unknown()
					return
				}
				if v, ok := st.shVar(name); ok {
					value(v)
				} else {
					unknown()
				}
				return
			}
			if m := identRe.FindString(raw[clampLen(raw, i+1):]); m != "" {
				i += 1 + len(m)
				if v, ok := st.shVar(m); ok {
					value(v)
				} else {
					unknown()
				}
				return
			}
			if n != 0 && strings.IndexByte("0123456789@*#?$!-", n) >= 0 {
				unknown()
				i += 2
				return
			}
			text.WriteByte('$')
			i++
		}
		expandPs := func() {
			n, atStart := charAt(raw, i+1), psValueStarts(raw[start:i])
			if n == '(' {
				end := matchParen(raw, i+1, shell)
				unresolved = true
				if end < 0 {
					i = len(raw)
				} else {
					i = end + 1
				}
				return
			}
			if n == '{' {
				end := indexFrom(raw, "}", i+2)
				unresolved = true
				if end < 0 {
					i = len(raw)
				} else {
					i = end + 1
				}
				return
			}
			name := psNameRe.FindString(raw[clampLen(raw, i+1):])
			if name == "" {
				text.WriteByte('$')
				i++
				return
			}
			name = strings.TrimSuffix(name, ":")
			i += 1 + len(name)
			lower := strings.ToLower(name)
			switch {
			case strings.HasPrefix(lower, "env:") && st.vars[lower] != nil && *st.vars[lower] != "":
				text.WriteString(*st.vars[lower])
			case strings.HasPrefix(lower, "env:"):
				_, changed := st.vars[lower]
				if changed {
					unresolved = true
				} else if v := lookupGuardEnv(st.ctx, name[4:]); v != "" {
					text.WriteString(v)
				} else {
					unresolved = true
				}
			case lower == "_" || lower == "psitem":
				pipeItem = true
				if text.Len() > 0 && !atStart {
					placed = true
					text.WriteByte('*')
				}
				if prop := psMemberRe.FindString(raw[clampLen(raw, i):]); prop != "" && !atStart {
					i += len(prop)
				}
			case lower == "home":
				text.WriteString(st.ctx.Home)
			case lower == "pwd":
				if st.cwdKnown {
					text.WriteString(st.cwd)
				} else {
					unresolved = true
				}
			default:
				if v, ok := st.vars[lower]; ok && v != nil && *v != "" {
					text.WriteString(*v)
				} else {
					unresolved = true
				}
			}
		}
		for i < len(raw) {
			c := raw[i]
			if !inQuote && shell != shellPS && i > start && startsRedirect(raw[i:], shell) && !redirectPartRe.MatchString(raw[start:i]) {
				// It ends the word it is written against.
				break
			}
			if shell == shellCmd {
				if !inQuote && isGuardSpace(c, shell) {
					break
				}
				if c == '^' && !inQuote {
					add(i + 1)
					i += 2
					continue
				}
				if c == '"' {
					inQuote = !inQuote
					quoted = true
					i++
					continue
				}
				if c == '%' {
					if charAt(raw, i+1) == '%' {
						unresolved = true
						i += 3
						continue
					}
					end := indexFrom(raw, "%", i+1)
					name := ""
					if end >= 0 {
						name = raw[i+1 : end]
					}
					if end < 0 || name == "" || strings.ContainsAny(name, " \t\n\r\f\v:~\"") {
						next := charAt(raw, i+1)
						if v := st.vars["%"+string(next)]; v != nil {
							text.WriteString(*v)
							i += 2
							continue
						}
						if next == '~' || (next >= 'A' && next <= 'Z') || (next >= 'a' && next <= 'z') {
							unresolved = true
							i += 2
							for i < len(raw) && (isAlnum(raw[i]) || raw[i] == '~' || raw[i] == '$' || raw[i] == ':') {
								i++
							}
							continue
						}
						text.WriteByte(c)
						i++
						continue
					}
					if v := lookupGuardEnv(st.ctx, name); v != "" {
						text.WriteString(v)
					} else {
						unresolved = true
					}
					i = end + 1
					continue
				}
				text.WriteByte(c)
				i++
				continue
			}
			if isGuardSpace(c, shell) {
				break
			}
			if shell == shellSh {
				switch {
				case c == '\\':
					if charAt(raw, i+1) != '\n' {
						add(i + 1)
					}
					i += 2
				case c == '\'':
					end := indexFrom(raw, "'", i+1)
					if end < 0 {
						end = len(raw)
					}
					text.WriteString(raw[i+1 : end])
					quoted = true
					i = end + 1
				case c == '"':
					quoted, inQuote = true, true
					i++
					for i < len(raw) && raw[i] != '"' {
						if raw[i] == '\\' && charAt(raw, i+1) != 0 && strings.IndexByte("$`\"\\\n", raw[i+1]) >= 0 {
							add(i + 1)
							i += 2
							continue
						}
						if raw[i] == '$' {
							expandSh()
							continue
						}
						if raw[i] == '`' {
							end := indexFrom(raw, "`", i+1)
							if end < 0 {
								unknown()
								i = len(raw)
							} else {
								substitute(raw[i+1 : end])
								i = end + 1
							}
							continue
						}
						text.WriteByte(raw[i])
						i++
					}
					inQuote = false
					i++
				case c == '$':
					expandSh()
				case c == '`':
					end := indexFrom(raw, "`", i+1)
					if end < 0 {
						unresolved = true
						i = len(raw)
					} else {
						substitute(raw[i+1 : end])
						i = end + 1
					}
				case c == '~' && text.Len() == 0 && !quoted && (i+1 >= len(raw) || raw[i+1] == '/' || isGuardSpace(raw[i+1], shell)):
					text.WriteString(st.ctx.Home)
					i++
				default:
					if c == '~' && text.Len() == 0 && !quoted {
						unresolved = true
					}
					text.WriteByte(c)
					i++
				}
				continue
			}
			// PowerShell
			switch {
			case c == '`':
				add(i + 1)
				i += 2
			case c == '\'':
				quoted = true
				i++
				for i < len(raw) {
					if raw[i] == '\'' {
						if charAt(raw, i+1) == '\'' {
							text.WriteByte('\'')
							i += 2
							continue
						}
						break
					}
					text.WriteByte(raw[i])
					i++
				}
				i++
			case c == '"':
				quoted = true
				i++
				for i < len(raw) {
					d := raw[i]
					if d == '`' {
						add(i + 1)
						i += 2
						continue
					}
					if d == '"' {
						if charAt(raw, i+1) == '"' {
							text.WriteByte('"')
							i += 2
							continue
						}
						break
					}
					if d == '$' {
						expandPs()
						continue
					}
					text.WriteByte(d)
					i++
				}
				i++
			case c == '$' && psValueStarts(raw[start:i]):
				expandPs()
				kind, size := readPsMember(raw[clampLen(raw, i):])
				i += size
				if kind == psItsName {
					// A name in the current folder, but the name of a root is the root.
					text.Reset()
					text.WriteByte('*')
					placed = pipeItem
				} else if kind == psUnknownMember {
					unresolved, pipeItem = true, false
				}
			case c == '$':
				expandPs()
			case c == '(' || (c == '@' && charAt(raw, i+1) == '('):
				open := i
				if c == '@' {
					open = i + 1
				}
				end := matchParen(raw, open, shell)
				if end > open && c == '(' && charAt(raw, end+1) != '.' && charAt(raw, end+1) != '[' {
					if v, ok := st.joinedPath(raw[open+1 : end]); ok {
						text.WriteString(v)
						i = end + 1
						continue
					}
					if rest, ok := st.joinedItem(raw[open+1 : end]); ok && psValueStarts(raw[start:i]) {
						pipeItem = true
						text.WriteString(rest)
						i = end + 1
						continue
					}
				}
				unresolved = true
				if end < 0 {
					i = len(raw)
				} else {
					i = end + 1
				}
			case c == '~' && text.Len() == 0 && !quoted && (i+1 >= len(raw) || raw[i+1] == '\\' || raw[i+1] == '/' || isGuardSpace(raw[i+1], shell)):
				text.WriteString(st.ctx.Home)
				i++
			default:
				text.WriteByte(c)
				i++
			}
		}
		i = clampLen(raw, i)
		if pipeItem && !placed && parentRe.MatchString(text.String()) {
			// A folder above the item, not the item.
			unresolved, pipeItem = true, false
		}
		unresolved = unresolved || (strings.Contains(text.String(), unknownMark) && !st.fill)
		choice := !unresolved && st.hasChoice(text.String())
		more := shell == shellPS && strings.HasPrefix(strings.TrimLeft(raw[i:], " \t\r"), ",")
		out = append(out, guardWord{text: text.String(), raw: raw[start:i], more: more, start: start, end: i, quoted: quoted, unresolved: unresolved || choice, pipeItem: pipeItem, placed: placed, choice: choice, split: split && !assignRe.MatchString(raw[start:i])})
	}
	return out
}

func startsRedirect(raw string, shell shellKind) bool {
	return raw[0] == '<' || raw[0] == '>' || (shell == shellSh && strings.HasPrefix(raw, "&>"))
}

func isAlnum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}
