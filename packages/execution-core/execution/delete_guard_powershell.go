package execution

// How PowerShell reads its own command line and text: the switches it takes in
// any short form, and the characters beyond ASCII that it takes as a quote, a
// dash or a space. Text copied from a document or a chat is full of those.

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	psDoubleQuotes = "\"“”„"
	psSingleQuotes = "'‘’‚‛"
	psDashes       = "-–—―"
)

// psValueSwitches take a value: each full name with the shortest form that means it.
var psValueSwitches = map[string]string{
	"executionpolicy": "ex", "ep": "ep", "windowstyle": "w", "inputformat": "inp", "if": "if",
	"outputformat": "o", "of": "of", "configurationname": "config", "configurationfile": "configurationfile",
	"workingdirectory": "wo", "wd": "wd", "settingsfile": "settings", "custompipename": "cus", "version": "v",
	"psconsolefile": "psc", "encodedarguments": "encodeda", "ea": "ea",
}

// psPlainSwitches take nothing after them, in Windows PowerShell or PowerShell 7.
var psPlainSwitches = []string{
	"noprofile", "nologo", "noninteractive", "noexit", "interactive", "login", "sta", "mta", "help", "?",
	"noprofileloadtime", "importsystemmodules", "servermode", "sshservermode", "namedpipeservermode", "socketservermode",
	"removeworkingdirectorytrailingcharacter",
}

// psSwitch returns a switch of powershell.exe without what starts it: a dash of
// any kind, two of them, or a slash.
func psSwitch(text string) (name string, ok bool) {
	first, size := utf8.DecodeRuneInString(text)
	if first != '/' && !strings.ContainsRune(psDashes, first) {
		return "", false
	}
	name = text[size:]
	if second, size := utf8.DecodeRuneInString(name); strings.ContainsRune(psDashes, second) {
		name = name[size:]
	}
	name = strings.ToLower(name)
	return name, first != '/' || psKnownSwitch(name)
}

func psKnownSwitch(name string) bool {
	if name == "" {
		return false
	}
	for _, full := range psPlainSwitches {
		if strings.HasPrefix(full, name) {
			return true
		}
	}
	return psRunsText(name) || psRunsEncoded(name) || psRunsFile(name) || psTakesValue(name)
}

func psRunsText(name string) bool {
	return name != "" && (strings.HasPrefix("command", name) || inList(name, "commandwithargs", "cwa"))
}

func psRunsEncoded(name string) bool {
	return name != "" && (strings.HasPrefix("encodedcommand", name) || name == "ec")
}

func psRunsFile(name string) bool { return name != "" && strings.HasPrefix("file", name) }

func psTakesValue(name string) bool {
	for full, shortest := range psValueSwitches {
		if strings.HasPrefix(full, name) && strings.HasPrefix(name, shortest) {
			return true
		}
	}
	return false
}

// psPath writes a path as PowerShell resolves it: without the name of the file
// system's provider, with ~ as the home folder even in quotes, and off Windows
// with \ as a separator too. ok is false for a place that is not a folder or a
// file, such as Env: or the registry.
func psPath(path string, ctx DeleteGuardContext) (resolved string, ok bool) {
	path = providerRe.ReplaceAllString(path, "")
	if psDriveRe.MatchString(path) {
		return "", false
	}
	if ctx.Platform != "win32" {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		path = ctx.Home + path[1:]
	}
	return path, true
}

// nestedPowerShell returns what a powershell or pwsh command runs.
func nestedPowerShell(ws []guardWord, k int, seg guardSegment, outer shellKind) *nested {
	for j := k + 1; j < len(ws); j++ {
		name, isSwitch := psSwitch(ws[j].text)
		switch {
		case !isSwitch && outer == shellCmd:
			return &nested{script: programArguments(seg.raw[ws[j].start:]), shell: shellPS}
		case !isSwitch:
			return &nested{script: handedOver(ws[j:], shellPS), shell: shellPS}
		case psRunsText(name) && outer == shellCmd:
			return &nested{script: programArguments(seg.raw[ws[j].end:]), shell: shellPS}
		case psRunsText(name):
			return &nested{script: handedOver(ws[j+1:], shellPS), shell: shellPS}
		case psRunsEncoded(name):
			encoded := wordText(ws, j+1)
			decoded, ok := decodeUTF16Base64(encoded)
			if encoded == "" || !base64Re.MatchString(encoded) || !ok {
				ambiguousTarget("undecodable -EncodedCommand")
			}
			return &nested{script: decoded, shell: shellPS}
		case psRunsFile(name):
			return &nested{shell: shellPS, hasFile: j+1 < len(ws), file: wordText(ws, j+1)}
		case psTakesValue(name):
			j++
		case inList(name, "i", "in") && inList(strings.ToLower(wordText(ws, j+1)), "text", "xml"):
			// -InputFormat in Windows PowerShell, -Interactive in PowerShell 7.
			j++
		case !psKnownSwitch(name) && deleteMention.MatchString(seg.raw):
			ambiguousTarget("an unknown switch " + strconv.Quote(ws[j].raw))
		}
	}
	return nil
}

// programArguments is the rest of a cmd.exe line as powershell.exe joins it into
// the code it runs: Windows takes the quotes off, and two in a row or one after
// a backslash are a quote.
func programArguments(raw string) string {
	var out strings.Builder
	inQuotes := false
	for i := 0; i < len(raw); i++ {
		switch {
		case raw[i] == '\\' && charAt(raw, i+1) == '"', inQuotes && raw[i] == '"' && charAt(raw, i+1) == '"':
			out.WriteByte('"')
			i++
		case raw[i] == '"':
			inQuotes = !inQuotes
		default:
			out.WriteByte(raw[i])
		}
	}
	return strings.TrimSpace(out.String())
}

// plainShellText writes a line of cmd.exe or PowerShell in the plain characters
// the rest of the guard reads: ASCII quotes, dashes and spaces wherever the
// shell takes another character as one, and in PowerShell a continued line as one
// line and a here-string as an ordinary string. Everything else stays as it is.
func plainShellText(src string, shell shellKind) string {
	p := &shellText{src: src}
	switch shell {
	case shellPS:
		p.code(false)
	case shellCmd:
		p.cmdLine()
	default:
		return src
	}
	return p.out.String()
}

type shellText struct {
	src string
	i   int
	out strings.Builder
	// The blank lines read last end here, and whether a pipe follows them.
	blankEnd int
	piped    bool
}

// goesOn reports whether the next line that is not blank starts with a pipe.
func (p *shellText) goesOn() bool {
	if p.i >= p.blankEnd {
		p.blankEnd = p.i + len(psBlankRe.FindString(p.src[p.i:]))
		p.piped = charAt(p.src, p.blankEnd) == '|' && charAt(p.src, p.blankEnd+1) != '|'
	}
	return p.piped
}

func (p *shellText) peek() rune {
	r, _ := utf8.DecodeRuneInString(p.src[p.i:])
	return r
}

// take reads one character, a broken one as its byte.
func (p *shellText) take() string {
	_, size := utf8.DecodeRuneInString(p.src[p.i:])
	p.i += size
	return p.src[p.i-size : p.i]
}

func (p *shellText) copyThrough(end string) {
	to := indexFrom(p.src, end, p.i)
	if to < 0 {
		to = len(p.src)
	} else {
		to += len(end)
	}
	p.out.WriteString(p.src[p.i:to])
	p.i = to
}

func (p *shellText) cmdLine() {
	for p.i < len(p.src) {
		switch r := p.peek(); {
		case r == '"':
			p.out.WriteString(p.take())
			p.copyThrough(`"`)
		case unicode.IsSpace(r) && r != '\n' && r != '\r':
			p.take()
			p.out.WriteByte(' ')
		default:
			p.out.WriteString(p.take())
		}
	}
}

// code reads PowerShell to the end, or in a string, where it starts with a
// parenthesis, up to the one that closes it.
func (p *shellText) code(inString bool) {
	wordStart := true
	// For each open parenthesis, whether its end is the end of a word.
	open, word := []bool{}, 0
	for p.i < len(p.src) {
		if wordStart {
			word = p.out.Len()
		}
		r, rest := p.peek(), p.src[p.i:]
		next := false
		switch {
		case wordStart && psContinuedRe.MatchString(rest):
			p.i += len(psContinuedRe.FindString(rest))
			p.out.WriteByte(' ')
			next = true
		case wordStart && psEscapedSpaceRe.MatchString(rest):
			// Between words it is a space all the same.
			p.i += len(psEscapedSpaceRe.FindString(rest))
			p.out.WriteByte(' ')
			next = true
		case r == '`':
			p.out.WriteString(p.take())
			p.out.WriteString(p.take())
		case strings.ContainsRune(psDoubleQuotes+psSingleQuotes, r), wordStart && psHereStringRe.MatchString(rest):
			switch {
			case r == '@':
				p.hereString(psHereStringRe.FindStringSubmatch(rest))
			case strings.ContainsRune(psDoubleQuotes, r):
				p.double()
			default:
				p.single()
			}
			// A word that starts with a quote ends with it, and another may follow at once.
			if next = wordStart; next && p.i < len(p.src) && strings.ContainsRune(psDashes+psDoubleQuotes+psSingleQuotes+"<>@", p.peek()) {
				p.out.WriteByte(' ')
			}
		case r == '#' && wordStart:
			p.copyThrough("\n")
			next = true
		case wordStart && strings.HasPrefix(rest, "<#"):
			p.copyThrough("#>")
			next = true
		case strings.HasPrefix(rest, "${"):
			p.copyThrough("}")
		case strings.ContainsRune(psDashes, r) && wordStart:
			// One or two; what follows them belongs to the same word.
			for size := 0; size < 2 && p.i < len(p.src) && strings.ContainsRune(psDashes, p.peek()); size++ {
				p.take()
				p.out.WriteByte('-')
			}
		case unicode.IsSpace(r):
			if r == '\n' && p.goesOn() {
				// PowerShell 7 goes on with a line that starts with a pipe.
				p.take()
				p.out.WriteByte(' ')
			} else if text := p.take(); text == "\n" || text == "\r" || text == "\t" {
				p.out.WriteString(text)
			} else {
				p.out.WriteByte(' ')
			}
			next = true
		case strings.HasPrefix(rest, "$("):
			p.out.WriteString(p.take())
			p.out.WriteString(p.take())
			open, next = append(open, wordStart), true
		case r == '(':
			p.out.WriteString(p.take())
			open, next = append(open, true), true
		case r == ')':
			p.out.WriteString(p.take())
			if n := len(open); n > 0 {
				next, open = open[n-1], open[:n-1]
			}
			if inString && len(open) == 0 {
				return
			}
		default:
			p.out.WriteString(p.take())
			if r == ',' {
				// A list goes on after a comma at the end of a line.
				for p.i < len(p.src) {
					if continued := psContinuedRe.FindString(p.src[p.i:]); continued != "" {
						p.i += len(continued)
					} else if escaped := psEscapedSpaceRe.FindString(p.src[p.i:]); escaped != "" {
						p.i += len(escaped)
					} else if unicode.IsSpace(p.peek()) {
						p.take()
					} else {
						break
					}
					p.out.WriteByte(' ')
				}
			}
			next = strings.ContainsRune("{}[];,|&=", r) || (r == ':' && psInlineRe.MatchString(p.out.String()[word:]))
		}
		wordStart = next
	}
}

var (
	psBlankRe        = regexp.MustCompile("^(?:`?[\\s\\v\\x{85}\\p{Z}]|`\r\n)+")
	psContinuedRe    = regexp.MustCompile("^`\r?\n")
	psHereStringRe   = regexp.MustCompile(`^@(["“”„]|['‘’‚‛])[ \t]*\r?\n`)
	psEscapedSpaceRe = regexp.MustCompile("^`[\\t\\v\\f\\r \\x{85}\\p{Z}]")
	psHereEndRe      = map[bool]*regexp.Regexp{true: regexp.MustCompile(`^\r?\n["“”„]@`), false: regexp.MustCompile(`^\r?\n['‘’‚‛]@`)}
)

// hereString writes @"…"@ as "…", with the quotes inside it doubled.
func (p *shellText) hereString(open []string) {
	quote, same := `"`, psDoubleQuotes
	if !strings.Contains(psDoubleQuotes, open[1]) {
		quote, same = "'", psSingleQuotes
	}
	// An empty one closes on the line after it opens.
	from, expands := p.i+len(open[0])-1, quote == `"`
	stop, end := from, ""
	for ; stop < len(p.src); stop++ {
		if end = psHereEndRe[expands].FindString(p.src[stop:]); end != "" {
			break
		}
		if expands && p.src[stop] == '`' {
			// What it escapes ends nothing.
			stop++
		}
	}
	if end == "" {
		p.out.WriteString(p.src[p.i:])
		p.i = len(p.src)
		return
	}
	p.out.WriteString(quote)
	for p.i = min(from+1, stop); p.i < stop; {
		r := p.peek()
		switch {
		case expands && r == '`':
			p.out.WriteString(p.take())
			p.out.WriteString(p.take())
		case expands && strings.HasPrefix(p.src[p.i:stop], "$("):
			p.out.WriteString(p.take())
			inner := &shellText{src: p.src[p.i:stop]}
			inner.code(true)
			p.out.WriteString(inner.out.String())
			p.i += inner.i
		case strings.ContainsRune(same, r):
			p.take()
			p.out.WriteString(quote + quote)
		default:
			p.out.WriteString(p.take())
		}
	}
	p.out.WriteString(quote)
	p.i = stop + len(end)
}

func (p *shellText) double() {
	p.take()
	p.out.WriteByte('"')
	for p.i < len(p.src) {
		switch r := p.peek(); {
		case r == '`':
			p.out.WriteString(p.take())
			p.out.WriteString(p.take())
		case strings.ContainsRune(psDoubleQuotes, r):
			p.take()
			p.out.WriteByte('"')
			if p.i >= len(p.src) || !strings.ContainsRune(psDoubleQuotes, p.peek()) {
				return
			}
			// Two in a row are one quote inside the string.
			p.take()
			p.out.WriteByte('"')
		case strings.HasPrefix(p.src[p.i:], "$("):
			p.out.WriteString(p.take())
			p.code(true)
		default:
			p.out.WriteString(p.take())
		}
	}
}

func (p *shellText) single() {
	p.take()
	p.out.WriteByte('\'')
	for p.i < len(p.src) {
		if !strings.ContainsRune(psSingleQuotes, p.peek()) {
			p.out.WriteString(p.take())
			continue
		}
		p.take()
		p.out.WriteByte('\'')
		if p.i >= len(p.src) || !strings.ContainsRune(psSingleQuotes, p.peek()) {
			return
		}
		p.take()
		p.out.WriteByte('\'')
	}
}
