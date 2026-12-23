package execution

// Commands that run another command: which of their own words come before it,
// which take it as one string, and what is done with one the guard does not
// know. The rule for all of them: a delete the guard reaches through a wrapper
// is judged like any other, and one it cannot read clearly is refused only when
// it names a protected place, so that a wrapper never costs an ordinary command.

import "strings"

// wrapper describes a POSIX command that runs the words after its own.
type wrapper struct {
	valued   []string // options whose value is the next word
	operands int      // its own words before the command, such as timeout's duration
	script   []string // options whose value is a whole command line
	joined   bool     // runs the rest as one shell line, as watch does
}

var wrappers = map[string]wrapper{
	"sudo":       {valued: []string{"-u", "-g", "-h", "-p", "-c", "-r", "-t", "-d", "-C", "-D", "-R", "-T", "-U"}},
	"doas":       {valued: []string{"-u", "-C", "-c"}},
	"timeout":    {valued: []string{"-k", "-s"}, operands: 1},
	"nice":       {valued: []string{"-n"}},
	"ionice":     {valued: []string{"-c", "-n", "-p", "-P", "-u"}},
	"chrt":       {valued: []string{"-T", "-P", "-D"}, operands: 1},
	"taskset":    {operands: 1},
	"stdbuf":     {valued: []string{"-i", "-o", "-e"}},
	"caffeinate": {valued: []string{"-t", "-w"}},
	"time":       {valued: []string{"-f", "-o"}},
	"exec":       {valued: []string{"-a"}},
	"npx":        {valued: []string{"-p"}},
	"pnpx":       {valued: []string{"-p"}},
	"bunx":       {valued: []string{"-p"}},
	"strace":     {valued: []string{"-o", "-e", "-s", "-p", "-P"}},
	"gosu":       {operands: 1},
	"su-exec":    {operands: 1},
	"flock":      {valued: []string{"-w", "-E"}, operands: 1, script: []string{"-c", "--command"}},
	"runuser":    {valued: []string{"-u", "-g", "-G", "-s"}, script: []string{"-c", "--command"}},
	"su":         {script: []string{"-c", "--command"}},
	"script":     {script: []string{"-c", "--command"}},
	"watch":      {valued: []string{"-n", "-q"}, joined: true},
	"command":    {}, "builtin": {}, "nohup": {}, "setsid": {}, "busybox": {}, "toybox": {}, "unbuffer": {},
}

// Shell words that stand before a command.
var shKeywords = []string{"then", "do", "else", "elif", "if", "while", "until", "!", "{", "}"}

// Commands whose words are text, names, or a command for another machine or
// container: a delete among them does not touch this computer's folders.
var takesText = []string{
	"echo", "printf", "write-host", "write-output", "logger", "say", "notify-send", "tee",
	"grep", "egrep", "fgrep", "zgrep", "rg", "ag", "ack", "sed", "awk", "gawk", "jq", "select-string", "findstr",
	"man", "info", "help", "get-help", "get-command", "whatis", "apropos", "which", "where", "whereis", "type", "hash", "alias", "history", "test", "[", "[[",
	"git", "hg", "svn", "gh", "glab", "docker", "podman", "nerdctl", "kubectl", "oc", "helm", "lxc", "incus", "chroot",
	"ssh", "mosh", "scp", "sftp", "adb", "wsl", "vagrant", "multipass", "fly", "flyctl", "heroku", "railway", "gcloud", "aws", "az",
	"npm", "yarn", "pnpm", "bun", "brew", "apt", "apt-get", "dpkg", "dnf", "yum", "rpm", "pacman", "apk", "snap", "flatpak", "pip", "pip3", "uv", "cargo", "go", "make", "systemctl", "service",
	"curl", "wget", "cat", "ls", "dir", "head", "tail", "less", "more", "vi", "vim", "nano", "code", "for", "case", "set", "crontab",
}

// Terminal multiplexers and schedulers that are handed a command line as text.
var takesCommandLines = []string{"tmux", "screen", "at", "batch"}

// skipShPrefixes steps over assignments, keywords and wrappers at ws[k:].
func skipShPrefixes(ws []guardWord, k int) int {
	for k < len(ws) && !ws[k].quoted {
		name := commandName(ws[k].text)
		switch {
		case assignRe.MatchString(ws[k].raw), inList(strings.ToLower(ws[k].text), shKeywords...):
			k++
		case name == "env":
			k++
			for k < len(ws) && (strings.HasPrefix(ws[k].text, "-") || strings.Contains(ws[k].text, "=")) {
				if inList(ws[k].text, "-u", "-C") {
					k++
				}
				k++
			}
		default:
			w, known := wrappers[name]
			if !known || w.joined {
				return k
			}
			at := k
			k = skipOptions(ws, k+1, w.valued)
			// A lock file or a duration is followed by the command, or by -c.
			k = min(len(ws), k+w.operands)
			if w.operands > 0 {
				k = skipOptions(ws, k, w.valued)
			}
			if len(w.script) > 0 && scriptOption(ws, at+1, w.script) >= 0 {
				return at
			}
		}
	}
	return k
}

func skipOptions(ws []guardWord, k int, valued []string) int {
	for k < len(ws) && !ws[k].quoted && strings.HasPrefix(ws[k].text, "-") && ws[k].text != "-" {
		if ws[k].text == "--" {
			return k + 1
		}
		if inList(ws[k].text, valued...) {
			k++
		}
		k++
	}
	return min(k, len(ws))
}

func scriptOption(ws []guardWord, from int, names []string) int {
	for j := from; j+1 < len(ws); j++ {
		if !ws[j].quoted && inList(ws[j].text, names...) {
			return j
		}
	}
	return -1
}

// lenient runs an analysis that refuses only deletes known to reach a protected
// place. A target it cannot resolve is left as it was before the guard looked.
func (st *guardState) lenient(run func(inner *guardState)) {
	inner := st.child(false)
	inner.knownOnly = true
	defer func() {
		if r := recover(); r != nil {
			if refusal, ok := r.(guardRefusal); !ok || !refusal.ambiguous {
				panic(r)
			}
		}
	}()
	run(inner)
}

// unknownMark stands for a value the guard does not know, in a line that this
// shell hands to another one.
const unknownMark = "\x01"

// commandLine is a word's text as the shell line it holds. What this shell puts
// in it and the guard cannot expand stays unknown there, even where the line
// has a variable of the same name.
func commandLine(w guardWord, st *guardState, shell shellKind) string {
	if !w.unresolved || w.choice {
		return w.text
	}
	if shell == shellSh {
		one := *st
		one.fill = true
		if words := allGuardWords(guardSegment{raw: w.raw}, shell, &one); len(words) == 1 {
			return words[0].text
		}
	}
	if n := len(w.raw); n >= 2 && w.raw[n-1] == w.raw[0] {
		switch w.raw[0] {
		case '"':
			return unescapeDouble(w.raw[1 : n-1])
		case '\'':
			return w.raw[1 : n-1]
		}
	}
	return w.raw
}

// analyzeWrapped judges the commands that a wrapper is handed as text or that an
// unknown command may run. It reports whether the command was fully handled.
func analyzeWrapped(name string, ws []guardWord, k int, seg guardSegment, shell shellKind, st *guardState) bool {
	if shell == shellSh {
		if name == "trap" {
			j := skipOptions(ws, k+1, nil)
			if j < len(ws) {
				st.lenient(func(inner *guardState) { analyzeShell(commandLine(ws[j], st, shell), shellSh, inner) })
			}
			return true
		}
		if w, known := wrappers[name]; known {
			if j := scriptOption(ws, k+1, w.script); j >= 0 {
				st.lenient(func(inner *guardState) { analyzeShell(commandLine(ws[j+1], st, shell), shellSh, inner) })
				return true
			}
			if w.joined {
				parts := []string{}
				for _, word := range ws[skipOptions(ws, k+1, w.valued):] {
					parts = append(parts, commandLine(word, st, shell))
				}
				st.lenient(func(inner *guardState) { analyzeShell(strings.Join(parts, " "), shellSh, inner) })
				return true
			}
		}
		if inList(name, takesCommandLines...) {
			lines := ws[k+1:]
			if w, hereString, ok := stdinSource(seg, st); ok && hereString {
				lines = append(append([]guardWord{}, lines...), w)
			}
			for _, w := range lines {
				if w.quoted || strings.HasPrefix(seg.raw[w.start:], "<<<") {
					if deleteMention.MatchString(w.raw) {
						st.lenient(func(inner *guardState) { analyzeShell(commandLine(w, st, shell), shellSh, inner) })
					}
				}
			}
		}
	}
	if inList(name, takesText...) {
		return false
	}
	for j := k + 1; j < len(ws); j++ {
		inner := commandName(ws[j].text)
		if _, isShell := nestedShellOf(inner); !isShell && !isDeleteCommand(inner, shell) {
			continue
		}
		st.lenient(func(inner *guardState) { analyzeShell(placeholders(seg.raw[ws[j].start:], "{}"), shell, inner) })
		break
	}
	return false
}

func isDeleteCommand(name string, shell shellKind) bool {
	switch shell {
	case shellPS:
		return inList(name, "remove-item", "ri", "rm", "rmdir", "del", "erase", "rd")
	case shellCmd:
		return inList(name, "rd", "rmdir", "del", "erase") || inList(name, posixDeletes...)
	}
	return inList(name, posixDeletes...)
}

var posixDeletes = []string{"rm", "rmdir", "unlink", "shred", "srm", "rimraf"}

// findDeletes reports whether find's words after its name delete what it finds,
// itself or through a command it runs for each file.
func findDeletes(rest []guardWord) bool {
	for _, w := range rest {
		if w.text == "-delete" {
			return true
		}
	}
	for _, command := range findCommands(rest) {
		k := skipShPrefixes(command, 0)
		if k >= len(command) {
			continue
		}
		name := commandName(command[k].text)
		if inList(name, posixDeletes...) || (shellRuns(name) && mentionsDelete(command[k+1:])) {
			return true
		}
	}
	return false
}

// findCommands are the commands find runs for what it finds.
func findCommands(rest []guardWord) [][]guardWord {
	commands := [][]guardWord{}
	for j, w := range rest {
		if !inList(w.text, "-exec", "-execdir", "-ok", "-okdir") {
			continue
		}
		command := rest[j+1:]
		for end, word := range command {
			if inList(word.text, ";", "+", `\;`) {
				command = command[:end]
				break
			}
		}
		if len(command) > 0 {
			commands = append(commands, command)
		}
	}
	return commands
}

func shellRuns(name string) bool {
	_, ok := nestedShellOf(name)
	return ok
}

func mentionsDelete(ws []guardWord) bool {
	for _, w := range ws {
		if deleteMention.MatchString(w.raw) {
			return true
		}
	}
	return false
}

// gitCleanTargets returns what `git clean -f` empties: the paths it names, or
// the folder it runs in. ok is false for any other git command and a dry run.
func gitCleanTargets(ws []guardWord, k int) (targets []guardWord, ok bool) {
	dir := guardWord{text: ".", raw: "."}
	j := k + 1
	for ; j < len(ws) && strings.HasPrefix(ws[j].text, "-"); j++ {
		if inList(ws[j].text, "-C", "-c", "--git-dir", "--work-tree", "--namespace") {
			if inList(ws[j].text, "-C", "--work-tree") && j+1 < len(ws) {
				dir = ws[j+1]
			}
			j++
		}
	}
	if wordText(ws, j) != "clean" {
		return nil, false
	}
	force, paths := false, []guardWord{}
	for i := j + 1; i < len(ws); i++ {
		w := ws[i]
		short := strings.HasPrefix(w.text, "-") && !strings.HasPrefix(w.text, "--")
		switch {
		case w.text == "--dry-run", short && strings.Contains(w.text, "n"):
			return nil, false
		case w.text == "--force", short && strings.Contains(w.text, "f"):
			force = true
		}
		if w.text == "-e" || w.text == "--exclude" {
			i++
		} else if !strings.HasPrefix(w.text, "-") {
			paths = append(paths, w)
		}
	}
	if len(paths) > 0 && dir.raw == "." && !strings.HasPrefix(paths[0].text, ":") {
		return paths, force
	}
	return []guardWord{dir}, force
}

// forfilesTargets returns the folder whose files forfiles hands to a delete.
func forfilesTargets(ws []guardWord, k int) (targets []guardWord, ok bool) {
	dir, deletes := guardWord{text: ".", raw: "."}, false
	for j := k + 1; j+1 < len(ws); j++ {
		switch strings.ToLower(ws[j].text) {
		case "/p", "-p":
			dir = ws[j+1]
		case "/c", "-c":
			deletes = deleteMention.MatchString(ws[j+1].raw)
		}
	}
	return []guardWord{dir}, deletes
}

// mirrorTargets returns the folder robocopy /mir and rsync --delete remove
// files from: the destination, unless it is on another machine.
func mirrorTargets(name string, ws []guardWord, k int) (targets []guardWord, ok bool) {
	for _, w := range ws[k+1:] {
		if name == "robocopy" && mirRe.MatchString(w.text) {
			if pos := cmdTargets(ws, k+1); len(pos) > 1 {
				return []guardWord{pos[1]}, true
			}
			return nil, false
		}
		if name == "rsync" && strings.HasPrefix(w.text, "--delete") {
			for _, p := range posixTargets(ws, k+1) {
				if !remoteRe.MatchString(p.text) {
					targets = []guardWord{p}
				}
			}
			return targets, len(targets) > 0
		}
	}
	return nil, false
}
