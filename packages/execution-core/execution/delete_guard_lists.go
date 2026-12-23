package execution

// Commands that print paths for the next command of a pipeline to delete.

import (
	"regexp"
	"strings"
)

func (info *segInfo) name() string {
	if info == nil || info.k >= len(info.words) {
		return ""
	}
	return info.words[info.k].text
}

// filteredSource steps back over commands that only leave some lines out or
// change their order, to the command whose paths they pass on.
func filteredSource(info *segInfo) *segInfo {
	for info != nil && info.k < len(info.words) && onlyFilters(info) {
		info = info.upstream
	}
	return info
}

func onlyFilters(info *segInfo) bool {
	name, args := commandName(info.name()), info.words[info.k+1:]
	if info.shell == shellPS {
		switch name {
		case "where-object", "where", "?", "sort-object", "sort":
			return true
		case "select-object", "select":
			for j := 0; j < len(args); j++ {
				switch strings.ToLower(args[j].text) {
				case "-first", "-last", "-skip", "-skiplast":
					j++
				case "-unique":
				default:
					return false
				}
			}
			return true
		}
		return false
	}
	// Allowed short options, those that take the next word, and words of its own.
	flags, valued, words := "", []string{}, 0
	switch name {
	case "tail", "head":
		flags, valued = "0123456789nqz", []string{"-n"}
	case "sort":
		flags, valued = "rnuzVhgfbdiMRk0123456789,.", []string{"-k", "-t"}
	case "uniq", "tac":
	case "shuf":
		flags, valued = "n0123456789z", []string{"-n"}
	case "grep", "egrep", "fgrep":
		flags, valued, words = "viEFPwxze", []string{"-e"}, 1
	default:
		return false
	}
	for j := 0; j < len(args); j++ {
		text := args[j].text
		switch {
		case args[j].quoted || !strings.HasPrefix(text, "-") || text == "-":
			if words--; words < 0 && !(name == "tail" && strings.HasPrefix(text, "+")) {
				return false
			}
		case inList(text, valued...):
			if text == "-e" {
				words = 0
			}
			j++
		case strings.HasPrefix(text, "--") || strings.Trim(text[1:], flags) != "":
			return false
		}
	}
	return true
}

// placeholders writes a name that a command puts after a folder, as in ~/{}, as
// a wildcard: it can be anything in there.
func placeholders(line, token string) string {
	return strings.ReplaceAll(line, "/"+token, "/*")
}

// xargsToken is the text xargs replaces with what it reads.
func xargsToken(options []guardWord) string {
	for j, w := range options {
		switch {
		case w.text == "-I" && j+1 < len(options) && options[j+1].text != "":
			return options[j+1].text
		case strings.HasPrefix(w.text, "-I") && len(w.text) > 2:
			return w.text[2:]
		case strings.HasPrefix(w.text, "--replace=") && len(w.text) > len("--replace="):
			return w.text[len("--replace="):]
		}
	}
	return "{}"
}

// filledIn is each target that holds the token beside other text, with what
// xargs can put there.
func filledIn(targets []guardWord, token string, listed []guardWord) []guardWord {
	out := []guardWord{}
	for _, w := range targets {
		one := w
		one.text = strings.ReplaceAll(w.text, token, "*")
		out = append(out, one)
		if rest, first := strings.CutPrefix(w.text, token); first && !strings.Contains(rest, token) {
			for _, l := range listed {
				for _, text := range []string{l.text + rest, l.text + "/*" + rest} {
					out = append(out, guardWord{text: text, raw: w.raw, quoted: true, unresolved: l.unresolved || w.unresolved, choice: (l.choice || w.choice) && (l.choice || !l.unresolved) && (w.choice || !w.unresolved)})
				}
			}
		}
	}
	return out
}

// xargsLineRe matches the xargs options that keep a line or an item whole.
var xargsLineRe = regexp.MustCompile(`^-[a-zA-Z]*0|^-[dIi]|^--(?:null|delimiter|replace)`)

// xargsTargets adds the parts of a listed path that xargs takes for paths of
// their own, because it splits what it reads at spaces.
func xargsTargets(listed, options []guardWord) []guardWord {
	for _, w := range options {
		if xargsLineRe.MatchString(w.text) {
			return listed
		}
	}
	out := listed[:len(listed):len(listed)]
	for i, w := range listed {
		if w.choice {
			out[i].split = true
		} else if fields := strings.Fields(w.text); len(fields) > 1 && !w.unresolved {
			for _, text := range fields {
				out = append(out, guardWord{text: text, raw: w.raw, quoted: true})
			}
		}
	}
	return out
}

// namesFilesRe matches a pattern such as x/*.log, which stands for files that ls
// prints as they are written.
var namesFilesRe = regexp.MustCompile(`[*?\]][^/]*\.[^/]*$`)

// printsNames reports whether a command prints only the names of what is in a
// folder. The next command looks for them in the current folder instead.
func printsNames(info *segInfo) bool {
	info = filteredSource(info)
	if info == nil || info.shell != shellSh || !inList(commandName(info.name()), "ls", "dir") {
		return false
	}
	names := false
	for _, w := range info.words[info.k+1:] {
		switch {
		case w.quoted || !strings.HasPrefix(w.text, "-"):
			names = names || !namesFilesRe.MatchString(w.text)
		case w.text == "--directory", !strings.HasPrefix(w.text, "--") && strings.Contains(w.text, "d"):
			return false
		}
	}
	return names
}

// xargsListed is what xargs hands on. alone: each name is a target by itself, and
// not a part of one, as in x/{}.
func xargsListed(upstream *segInfo, options []guardWord, alone bool) []guardWord {
	listed := xargsTargets(listingTargets(upstream), options)
	if alone && printsNames(upstream) {
		listed = append(listed[:len(listed):len(listed)], guardWord{text: "*", raw: "*"})
	}
	return listed
}

// listedPaths returns what `git ls-files` or `grep -rl` prints paths from.
func listedPaths(name string, args []guardWord) []guardWord {
	dot := []guardWord{{text: ".", raw: "."}}
	if name == "git" {
		if wordText(args, 0) != "ls-files" {
			return nil
		}
		found, options := []guardWord{}, true
		for j := 1; j < len(args); j++ {
			w := args[j]
			switch {
			case options && w.text == "--":
				options = false
			case options && inList(w.text, "-s", "--stage", "-t", "-v", "-f", "--eol", "--debug", "--full-name"), options && strings.HasPrefix(w.text, "--format"):
				return nil
			case options && inList(w.text, "-x", "--exclude", "-X", "--exclude-from", "--exclude-per-directory", "--with-tree"):
				j++
			case options && !w.quoted && strings.HasPrefix(w.text, "-"):
			case strings.HasPrefix(w.text, ":"):
				// A pathspec such as :/ names files from the top of the repository.
				return nil
			default:
				found = append(found, w)
			}
		}
		return orHere(found)
	}
	lists, recursive, pattern, paths := false, false, false, []guardWord{}
	for j := 0; j < len(args); j++ {
		w := args[j]
		if w.quoted || !strings.HasPrefix(w.text, "-") {
			if !pattern {
				pattern = true
				continue
			}
			paths = append(paths, w)
			continue
		}
		if strings.HasPrefix(w.text, "--") {
			if !strings.HasPrefix(w.text, "--include") && !strings.HasPrefix(w.text, "--exclude") {
				return nil
			}
			continue
		}
		if strings.Trim(w.text[1:], "rRlLiIEFPwxszZe") != "" {
			return nil
		}
		lists = lists || strings.ContainsAny(w.text, "lL")
		recursive = recursive || strings.ContainsAny(w.text, "rR")
		if strings.HasSuffix(w.text, "e") {
			pattern = true
			j++
		}
	}
	if !lists || (len(paths) == 0 && !recursive) {
		return nil
	}
	if len(paths) == 0 {
		return dot
	}
	return paths
}
