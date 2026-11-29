package execution

// Command shapes for the delete guard: the prefixes, nested shells and argument
// forms that say which words of a command are its delete targets.

import (
	"encoding/base64"
	"strings"
	"unicode/utf16"
)

// ------------------------------------------------------- command shapes

func commandName(text string) string {
	n := strings.ToLower(text)
	cut := strings.LastIndex(n, "/")
	if b := strings.LastIndex(n, `\`); b > cut {
		cut = b
	}
	if cut >= 0 {
		n = n[cut+1:]
	}
	return exeSuffixRe.ReplaceAllString(n, "")
}

func inList(s string, list ...string) bool {
	for _, x := range list {
		if s == x {
			return true
		}
	}
	return false
}

func skipPrefixes(ws []guardWord, shell shellKind) int {
	k := 0
	for k < len(ws) {
		w := ws[k]
		if w.quoted {
			return k
		}
		t := strings.ToLower(w.text)
		if shell == shellCmd {
			switch {
			case inList(t, "@", "call", "else", "do"):
				k++
			case strings.HasPrefix(t, "@"):
				ws[k].text = ws[k].text[1:]
			case t == "start":
				k++
				if k < len(ws) && ws[k].quoted {
					k++
				}
				for k < len(ws) && strings.HasPrefix(ws[k].text, "/") {
					k++
				}
			case t == "if":
				k++
				if k < len(ws) && strings.ToLower(ws[k].text) == "/i" {
					k++
				}
				if k < len(ws) && strings.ToLower(ws[k].text) == "not" {
					k++
				}
				kind := ""
				if k < len(ws) {
					kind = strings.ToLower(ws[k].text)
				}
				switch {
				case inList(kind, "exist", "defined", "errorlevel", "cmdextversion"):
					k += 2
				case k+1 < len(ws) && inList(strings.ToLower(ws[k+1].text), "==", "equ", "neq", "lss", "leq", "gtr", "geq"):
					k += 3
				case k < len(ws) && strings.Contains(ws[k].raw, "=="):
					k++
				default:
					k += 2
				}
			case t == "for":
				d := -1
				for j := k + 1; j < len(ws); j++ {
					if strings.ToLower(ws[j].text) == "do" {
						d = j
						break
					}
				}
				if d < 0 {
					return len(ws)
				}
				k = d + 1
			default:
				return k
			}
			continue
		}
		if shell == shellPS {
			if inList(t, "&", ".", "if", "elseif", "else", "foreach", "while", "do", "try", "finally", "until", "}", "{") {
				k++
				continue
			}
			return k
		}
		switch {
		case assignRe.MatchString(w.raw):
			k++
		case t == "sudo" || t == "doas":
			k++
			for k < len(ws) && strings.HasPrefix(ws[k].text, "-") {
				if inList(ws[k].text, "-u", "-g", "-h", "-p", "-c", "-r", "-t") {
					k += 2
				} else {
					k++
				}
			}
		case t == "env":
			k++
			for k < len(ws) && (strings.HasPrefix(ws[k].text, "-") || strings.Contains(ws[k].text, "=")) {
				k++
			}
		case t == "timeout":
			k += 2
		case inList(t, "command", "builtin", "exec", "nohup", "time", "nice", "ionice", "stdbuf", "caffeinate", "npx", "pnpx", "bunx", "then", "do", "else", "elif", "if", "while", "until", "!", "{", "}"):
			k++
			for k < len(ws) && !ws[k].quoted && strings.HasPrefix(ws[k].text, "-") && ws[k].text != "-" {
				k++
			}
		default:
			return k
		}
	}
	return k
}

func nestedShellOf(name string) (shellKind, bool) {
	switch name {
	case "cmd":
		return shellCmd, true
	case "powershell", "pwsh":
		return shellPS, true
	case "bash", "sh", "zsh", "dash", "ksh":
		return shellSh, true
	}
	return 0, false
}

func rejoin(ws []guardWord) string {
	parts := make([]string, len(ws))
	for i, w := range ws {
		if strings.ContainsAny(w.text, " \t\n\r\f\v") {
			parts[i] = `"` + w.text + `"`
		} else {
			parts[i] = w.text
		}
	}
	return strings.Join(parts, " ")
}

func stripOuterQuotes(s string) string {
	t := strings.TrimSpace(s)
	if strings.HasPrefix(t, `"`) {
		if last := strings.LastIndex(t, `"`); last > 0 {
			return t[1:last] + t[last+1:]
		}
	}
	return t
}

type nested struct {
	script  string
	shell   shellKind
	hasFile bool
	file    string
}

func wordText(ws []guardWord, j int) string {
	if j < len(ws) {
		return ws[j].text
	}
	return ""
}

func nestedScript(ws []guardWord, k int, seg guardSegment, outer, inner shellKind) *nested {
	switch inner {
	case shellCmd:
		for j := k + 1; j < len(ws); j++ {
			t := strings.ToLower(ws[j].text)
			if strings.HasPrefix(t, "/c") || strings.HasPrefix(t, "/k") {
				if outer == shellCmd {
					return &nested{script: stripOuterQuotes(seg.raw[clampLen(seg.raw, ws[j].start+2):]), shell: shellCmd}
				}
				return &nested{script: strings.TrimSpace(ws[j].text[2:] + " " + rejoin(ws[j+1:])), shell: shellCmd}
			}
			if !strings.HasPrefix(t, "/") {
				return nil
			}
		}
		return nil
	case shellPS:
		valued := []string{"-executionpolicy", "-ep", "-ex", "-windowstyle", "-w", "-inputformat", "-outputformat", "-of", "-configurationname", "-workingdirectory", "-wd", "-settingsfile", "-custompipename", "-version", "-psconsolefile"}
		for j := k + 1; j < len(ws); j++ {
			t := strings.ToLower(ws[j].text)
			if len(t) >= 2 && strings.HasPrefix("-command", t) {
				if outer == shellCmd {
					return &nested{script: stripOuterQuotes(seg.raw[ws[j].end:]), shell: shellPS}
				}
				return &nested{script: rejoin(ws[j+1:]), shell: shellPS}
			}
			if (len(t) >= 2 && strings.HasPrefix("-encodedcommand", t)) || t == "-ec" {
				encoded := wordText(ws, j+1)
				decoded, ok := decodeUTF16Base64(encoded)
				if encoded == "" || !base64Re.MatchString(encoded) || !ok {
					ambiguousTarget("undecodable -EncodedCommand")
				}
				return &nested{script: decoded, shell: shellPS}
			}
			if len(t) >= 2 && strings.HasPrefix("-file", t) {
				return &nested{shell: shellPS, hasFile: j+1 < len(ws), file: wordText(ws, j+1)}
			}
			if strings.HasPrefix(t, "-") {
				if inList(t, valued...) {
					j++
				}
				continue
			}
			if outer == shellCmd {
				return &nested{script: stripOuterQuotes(seg.raw[ws[j].start:]), shell: shellPS}
			}
			return &nested{script: rejoin(ws[j:]), shell: shellPS}
		}
		return nil
	}
	for j := k + 1; j < len(ws); j++ {
		t := ws[j].text
		if shDashCRe.MatchString(t) && !strings.HasPrefix(t, "--") {
			return &nested{script: wordText(ws, j+1), shell: shellSh}
		}
		if strings.HasPrefix(t, "-") {
			continue
		}
		return &nested{shell: shellSh, hasFile: true, file: t}
	}
	return nil
}

func decodeUTF16Base64(encoded string) (string, bool) {
	// cmd.exe tokenization may drop trailing "=" padding; accept it either way.
	b, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(encoded, "="))
	if err != nil || len(b)%2 != 0 {
		return "", false
	}
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
	}
	s := string(utf16.Decode(units))
	return s, !strings.ContainsRune(s, '�')
}

func psTargets(ws []guardWord, from int) []guardWord {
	out := []guardWord{}
	for j := from; j < len(ws); j++ {
		w := ws[j]
		if w.pipeItem || w.quoted || !strings.HasPrefix(w.text, "-") || w.text == "-" {
			out = append(out, w)
			continue
		}
		name := strings.ToLower(w.text[1:])
		inline, hasInline := "", false
		if colon := strings.Index(name, ":"); colon >= 0 {
			inline, hasInline = w.text[colon+2:], true
			name = name[:colon]
		}
		pathParam := (len(name) >= 1 && strings.HasPrefix("path", name)) || (len(name) >= 2 && (strings.HasPrefix("literalpath", name) || strings.HasPrefix("pspath", name))) || name == "lp"
		valueParam := false
		if len(name) >= 2 {
			for _, x := range []string{"filter", "include", "exclude", "credential", "stream"} {
				if strings.HasPrefix(x, name) {
					valueParam = true
				}
			}
		}
		if pathParam {
			if hasInline {
				w.text = inline
				out = append(out, w)
			} else if j+1 < len(ws) {
				j++
				out = append(out, ws[j])
			}
			continue
		}
		if valueParam && !hasInline {
			j++
		}
	}
	return out
}

func posixTargets(ws []guardWord, from int) []guardWord {
	out := []guardWord{}
	options := true
	for j := from; j < len(ws); j++ {
		w := ws[j]
		if options && !w.quoted && w.text == "--" {
			options = false
			continue
		}
		if options && !w.quoted && strings.HasPrefix(w.text, "-") && len(w.text) > 1 {
			continue
		}
		out = append(out, w)
	}
	return out
}

func cmdTargets(ws []guardWord, from int) []guardWord {
	out := []guardWord{}
	for _, w := range ws[min(from, len(ws)):] {
		if w.quoted || !strings.HasPrefix(w.text, "/") {
			out = append(out, w)
		}
	}
	return out
}

func listingTargets(info *segInfo) []guardWord {
	if info == nil || info.k >= len(info.words) {
		return nil
	}
	ws, k := info.words, info.k
	name := commandName(ws[k].text)
	dot := []guardWord{{text: ".", raw: "."}}
	if inList(name, "get-childitem", "gci", "ls", "dir", "get-item", "gi") {
		found := []guardWord{}
		if info.shell == shellPS {
			for _, w := range psTargets(ws, k+1) {
				if !w.pipeItem {
					found = append(found, w)
				}
			}
		} else {
			for _, w := range ws[k+1:] {
				if w.quoted || (!strings.HasPrefix(w.text, "-") && !(info.shell == shellCmd && strings.HasPrefix(w.text, "/"))) {
					found = append(found, w)
				}
			}
		}
		if len(found) == 0 {
			return dot
		}
		return found
	}
	if name == "find" || name == "fd" {
		found := []guardWord{}
		for _, w := range ws[k+1:] {
			if !w.quoted && (strings.HasPrefix(w.text, "-") || w.text == "(" || w.text == "!") {
				break
			}
			found = append(found, w)
		}
		if len(found) == 0 {
			return dot
		}
		return found
	}
	return nil
}
