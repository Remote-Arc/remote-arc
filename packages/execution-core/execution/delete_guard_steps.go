package execution

// What a line has done so far when some of its commands may fail or not run at
// all. `cd x; rm -rf *` deletes in the first folder when x is missing, while
// `cd x && rm -rf *` does not. So a cd is certain up to the end of its && chain
// or block, and after that a delete is judged for both folders. A loop's body is
// judged a second time, from where the first pass left things.

import (
	"regexp"
	"sort"
	"strings"
)

type guardFolder struct {
	path  string
	known bool
}

// guardBlock is an if, a loop, a case or { } that is still open.
type guardBlock struct {
	start guardFolder
	// ends is where the branches before this one left the line.
	ends *guardFolder
	// body is the segment a loop's body starts at, or -1.
	body     int
	repeated bool
	// function: { } right after name().
	function bool
}

type guardSubshell struct {
	folder guardFolder
	vars   map[string]*string
	blocks int
	// What `|| exit` had settled before it. An exit inside leaves only the ( ).
	after       *guardFolder
	afterBlocks int
}

type guardSteps struct {
	// op is the operator before this segment.
	op     string
	opened []guardBlock
	shells []guardSubshell
	maybe  []maybeValue
	// failed holds the folders the line is in if a cd of this chain did not work.
	failed *guardFolder
	// moved: this segment is a cd. condition: it decides an if or a while.
	moved, condition bool
	// errexit: `set -e`, where the line stops at a command that fails.
	errexit bool
	// after is the folder once `|| { …; exit; }` has been passed.
	after       *guardFolder
	afterBlocks int
	folders     []guardFolder
	previous    *guardFolder
	// onlyAfterAnd: the folder comes from a command, and holds in this chain only.
	onlyAfterAnd bool
}

// A loop inside more than this many blocks is judged once.
const maxRepeatedLoops = 4

// Of more folders than this, the ones nearest the root are followed: those are
// the ones where a delete does harm.
const maxFolders = 16

var errexitRe = regexp.MustCompile(`^[-+][a-zA-Z]*e[a-zA-Z]*$`)

func (s guardSteps) child(fresh bool) guardSteps {
	return guardSteps{errexit: s.errexit && !fresh, folders: s.folders, previous: s.previous}
}

func (st *guardState) folder() guardFolder { return guardFolder{st.cwd, st.cwdKnown} }

// mayFail notes the folder the line stays in if the cd that follows fails.
func (st *guardState) mayFail() {
	stays := st.folder()
	if st.failed != nil {
		stays = st.either(stays, *st.failed)
	}
	st.failed, st.moved = &stays, true
}

// either is one of two folders. It is unknown when one of them is.
func (st *guardState) either(a, b guardFolder) guardFolder {
	first, second := st.expand(a.path), st.expand(b.path)
	if !a.known || !b.known || first == nil || second == nil {
		return guardFolder{}
	}
	all := []string{}
	for _, folder := range append(first, second...) {
		if !inList(folder, all...) {
			all = append(all, folder)
		}
	}
	if len(all) > maxFolders {
		// The first is where the line goes when everything works.
		rest := all[1:]
		sort.SliceStable(rest, func(i, j int) bool { return folderDepth(rest[i]) < folderDepth(rest[j]) })
		all = all[:maxFolders]
	}
	if text, ok := st.choose(all); ok {
		return guardFolder{text, true}
	}
	return a
}

func folderDepth(folder string) int {
	return strings.Count(folder, "/") + strings.Count(folder, `\`)
}

func (st *guardState) stand(f guardFolder) { st.cwd, st.cwdKnown = f.path, f.known }

// startSegment brings back what stops being certain at the operator before a segment.
func (st *guardState) startSegment(segments []guardSegment, si int, shell shellKind) {
	before, moved := st.op, st.moved
	st.op, st.moved = segments[si].op, false
	if shell == shellSh {
		st.enterSubshell()
	}
	if st.after != nil && len(st.opened) == st.afterBlocks {
		st.stand(*st.after)
		st.after = nil
	}
	if st.op == "&&" && before != "||" {
		return
	}
	st.settle(func(m maybeValue) bool { return m.chain })
	st.previous = nil
	failed := st.failed
	st.failed = nil
	if st.onlyAfterAnd {
		st.onlyAfterAnd = false
		st.stand(guardFolder{})
		return
	}
	if failed == nil {
		return
	}
	if st.op == "||" && st.leavesLine(segments, si, shell) {
		worked := st.folder()
		if before == "||" {
			// It may not have been needed at all.
			worked = st.either(worked, *failed)
		}
		st.after, st.afterBlocks = &worked, len(st.opened)
		st.stand(*failed)
		return
	}
	if moved && st.errexit && !st.condition && before != "&&" && before != "||" && st.op != "||" && st.op != "&" && st.op != "|" {
		return
	}
	if before == "||" {
		// The cd ran only if what stands before it failed.
		st.stand(st.either(st.folder(), *failed))
		return
	}
	st.stand(st.either(st.folder(), *failed))
}

// enterSubshell keeps what ( … ) changes inside it.
func (st *guardState) enterSubshell() {
	switch st.op {
	case "(":
		vars := map[string]*string{}
		for name, v := range st.vars {
			vars[name] = v
		}
		st.shells = append(st.shells, guardSubshell{st.folder(), vars, len(st.opened), st.after, st.afterBlocks})
		st.after = nil
	case ")":
		n := len(st.shells)
		if n == 0 || st.shells[n-1].blocks != len(st.opened) {
			// The ) of a case pattern closes nothing and starts another branch.
			st.nextBranch()
		} else {
			outer := st.shells[n-1]
			st.shells = st.shells[:n-1]
			st.stand(outer.folder)
			st.vars, st.failed, st.onlyAfterAnd = outer.vars, nil, false
			st.after, st.afterBlocks = outer.after, outer.afterBlocks
		}
	}
}

// leavesLine reports whether what follows || ends the line: exit, or { …; exit; }.
// return does so in a function or a sourced file, break and continue in a loop;
// anywhere else the shell complains and goes on.
func (st *guardState) leavesLine(segments []guardSegment, si int, shell shellKind) bool {
	if shell != shellSh {
		return false
	}
	group := false
	for ; si < len(segments); si++ {
		words := strings.Fields(segments[si].raw)
		if len(words) > 0 && words[0] == "{" {
			group, words = true, words[1:]
		}
		if len(words) > 0 {
			switch words[0] {
			case "exit":
				return true
			case "return":
				return st.sourced || st.inBlock(func(b guardBlock) bool { return b.function })
			case "break", "continue":
				return st.inBlock(func(b guardBlock) bool { return b.body > 0 })
			}
		}
		if !group || (len(words) > 0 && inList(words[0], "}", "if", "for", "while", "until", "case")) {
			return false
		}
	}
	return false
}

func (st *guardState) inBlock(is func(guardBlock) bool) bool {
	for _, block := range st.opened {
		if is(block) {
			return true
		}
	}
	return false
}

func (st *guardState) openBlock(body int) {
	st.opened = append(st.opened, guardBlock{start: st.folder(), body: body})
}

// nextBranch is at an else, or at the next pattern of a case.
func (st *guardState) nextBranch() {
	n := len(st.opened)
	if n == 0 {
		return
	}
	block := &st.opened[n-1]
	// What the branch before did may not have happened here.
	st.settle(func(m maybeValue) bool { return m.block >= n })
	end := st.folder()
	if block.ends != nil {
		end = st.either(end, *block.ends)
	}
	block.ends = &end
	st.stand(block.start)
}

// closeBlock ends the innermost block, which may not have run.
func (st *guardState) closeBlock() {
	n := len(st.opened)
	if n == 0 {
		return
	}
	block := st.opened[n-1]
	st.opened = st.opened[:n-1]
	st.settle(func(m maybeValue) bool { return m.block >= n })
	st.stand(st.either(st.folder(), block.start))
	if block.ends != nil {
		st.stand(st.either(st.folder(), *block.ends))
	}
}

// endLoop ends a round of the innermost loop. It returns the segment its body
// starts at when that is to be judged again, from where the first round left
// things, and otherwise closes the block.
func (st *guardState) endLoop() (again int) {
	n := len(st.opened)
	if n == 0 {
		return 0
	}
	block := &st.opened[n-1]
	was := st.folder()
	changed := st.settle(func(m maybeValue) bool { return m.block >= n })
	st.stand(st.either(was, block.start))
	if (changed || was != block.start) && !block.repeated && block.body > 0 && n <= maxRepeatedLoops {
		block.repeated = true
		return block.body
	}
	st.closeBlock()
	return 0
}

// followKeywords opens and closes the blocks a segment names. It returns the
// index of its first word that is not a keyword and, at the end of a loop to be
// judged again, the segment its body starts at.
func (st *guardState) followKeywords(ws []guardWord, si int) (first, again int) {
	st.condition = false
	for ; first < len(ws) && !ws[first].quoted && (inList(ws[first].text, "time", "-p") || inList(ws[first].text, shKeywords...)); first++ {
		switch ws[first].text {
		case "if":
			st.openBlock(-1)
		case "{":
			st.openBlock(-1)
			st.opened[len(st.opened)-1].function = first == 0 && st.op == ")"
		case "while", "until":
			st.openBlock(si + 1)
		case "else", "elif":
			st.nextBranch()
		case "}":
			st.closeBlock()
		}
		st.condition = inList(ws[first].text, "if", "elif", "while", "until")
	}
	if first >= len(ws) || ws[first].quoted {
		return first, 0
	}
	switch ws[first].text {
	case "for", "select":
		st.openBlock(si + 1)
	case "case":
		st.openBlock(-1)
	case "fi", "esac":
		st.closeBlock()
	case "done":
		return first, st.endLoop()
	case "set":
		for _, w := range ws[first+1:] {
			if errexitRe.MatchString(w.text) || w.text == "errexit" {
				st.errexit = !strings.HasPrefix(ws[first+1].text, "+")
			}
		}
	}
	return first, 0
}
