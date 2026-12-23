package execution

// The folder each command of a line runs in: cd, pushd and popd, and what is
// known of it when one of them can fail.

import "strings"

// changeFolder moves to a folder named by w, for each value it can have.
func (st *guardState) changeFolder(w guardWord, shell shellKind) {
	st.previous = &guardFolder{st.cwd, st.cwdKnown}
	failed := st.failed
	st.mayFail()
	if !w.choice && !st.hasChoice(st.cwd) {
		st.cwd, st.cwdKnown = resolveCwd(w, st, shell)
		if st.cwdKnown && st.works(st.cwd) {
			st.failed = failed
		}
		return
	}
	from, texts, reached := st.expand(st.cwd), []string{w.text}, []string{}
	if w.choice {
		texts = st.expand(w.text)
	}
	works, named := true, true
	known := st.cwdKnown && from != nil && texts != nil && (w.choice || !w.unresolved)
	for _, folder := range from {
		for _, text := range texts {
			st.spendOn(folder)
			if text == "" {
				// cd "" stays, and cd without a folder goes home.
				reached, works, named = append(reached, folder, st.ctx.Home), false, false
				continue
			}
			one := *st
			one.cwd = folder
			next, ok := resolveCwd(guardWord{text: text, raw: w.raw, quoted: true}, &one, shell)
			known, works = known && ok, works && st.works(next)
			reached = append(reached, next)
		}
	}
	text, ok := st.choose(reached)
	st.cwd, st.cwdKnown = text, known && ok
	if !st.cwdKnown {
		st.cwd = ""
	}
	if known && works {
		st.failed = failed
		return
	}
	// A name that a command gives can be missing altogether, so it holds only
	// while the line goes on with &&.
	st.onlyAfterAnd = st.onlyAfterAnd || !named
}

// works reports whether a cd to a folder is certain: it runs whatever the
// command before it did, and the folder is there.
func (st *guardState) works(folder string) bool {
	return st.op != "&&" && st.op != "||" && st.ctx.FolderExists != nil && st.ctx.FolderExists(folder)
}

// returnFolder is popd, and `cd -` right after a cd that worked.
func (st *guardState) returnFolder(name string, hasArgs bool) {
	back := guardFolder{}
	st.mayFail()
	if name == "cd" {
		if st.previous != nil {
			back = *st.previous
		}
		st.previous = &guardFolder{st.cwd, st.cwdKnown}
	} else if n := len(st.folders); n > 0 && !hasArgs {
		// A pushd that failed left nothing to return from, so any of them may be next.
		paths := []string{}
		back.known = true
		for _, f := range st.folders {
			back.known = back.known && f.known
			paths = append(paths, f.path)
		}
		text, ok := st.choose(paths)
		back.path, back.known = text, back.known && ok
		st.folders = st.folders[:n-1]
	}
	if !back.known {
		back.path = ""
	}
	st.cwd, st.cwdKnown = back.path, back.known
}

// repositoryFolders are the folders `git rev-parse --show-toplevel` can name:
// this one or one above it, up to the first the guard protects.
func (st *guardState) repositoryFolders() []string {
	if !st.cwdKnown || st.cwd == "" {
		return nil
	}
	win, out := st.ctx.Platform == "win32", []string{}
	for _, folder := range st.expand(st.cwd) {
		for ; ; folder = parentOf(win, folder) {
			out = append(out, folder)
			if st.rules.reason(folder) != "" {
				break
			}
		}
	}
	return out
}

// followFolder applies a command that changes the current folder. It reports
// whether the command was one.
func (st *guardState) followFolder(name string, ws []guardWord, k int, shell shellKind) bool {
	if inList(name, "cd", "chdir", "pushd", "set-location", "sl", "push-location") {
		var args []guardWord
		if shell == shellPS {
			args = psTargets(ws, k+1, false)
		} else {
			for _, w := range ws[k+1:] {
				if w.quoted || (!(strings.HasPrefix(w.text, "/") && shell == shellCmd && len(w.text) == 2) && !(shell == shellSh && strings.HasPrefix(w.text, "-") && w.text != "-")) {
					args = append(args, w)
				}
			}
		}
		if inList(name, "pushd", "push-location") {
			st.folders = append(st.folders[:len(st.folders):len(st.folders)], guardFolder{st.cwd, st.cwdKnown})
			if len(args) == 0 {
				st.folders, st.cwd, st.cwdKnown = nil, "", false
				return true
			}
		}
		if len(args) == 0 {
			if shell == shellPS {
				// Windows PowerShell stays, and PowerShell 7 goes home.
				text, ok := st.choose(append(st.expand(st.cwd), st.ctx.Home))
				st.cwd, st.cwdKnown = text, ok && st.cwdKnown && psSplatted(ws) == nil
			}
			if shell == shellSh {
				failed := st.failed
				st.mayFail()
				st.cwd, st.cwdKnown = st.ctx.Home, true
				if st.op != "&&" && st.op != "||" {
					st.failed = failed
				}
			}
			return true
		}
		if args[0].text == "-" && shell != shellCmd {
			st.returnFolder("cd", false)
			return true
		}
		st.changeFolder(args[0], shell)
		return true
	}
	if inList(name, "popd", "pop-location") {
		st.returnFolder(name, len(ws) > k+1)
		return true
	}
	return false
}
