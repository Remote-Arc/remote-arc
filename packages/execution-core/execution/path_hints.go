package execution

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// A path the AI guessed wrong gets, after the system's own words, what it
// needs to get it right next time: the nearest folder that is there and the
// names in it that look like the one it asked for.
//
// The hint shows only what list_directory would show the AI. Each folder on the
// way up is checked as list_directory checks its path, before anything is read
// from it, and the walk stops at the first one the policy refuses, whether it is
// there or not. Each name is checked as list_directory checks the names it
// lists, and one it would leave out is passed over as if it were not there. So a
// protected name never appears, and the hint reads the same as it would without
// it. Paths were already turned into the one this computer opens
// (policy.Expand) before the policy checked them; this reads, it changes
// nothing.

// pathHintArgs names, for each tool that gets a hint, the argument holding the
// path and whether the policy checked it as a place to write.
var pathHintArgs = map[string]struct {
	key       string
	workspace bool
}{
	"list_directory":     {"path", false},
	"browse_directories": {"path", false},
	"read_file":          {"path", false},
	"read_binary_file":   {"path", false},
	"get_file_info":      {"path", false},
	"send_file":          {"path", false},
	"start_process":      {"cwd", true},
}

const (
	// hintBudget is how long a failed call may wait for its hint. A network
	// drive or a cloud-only folder that is slower gets no hint.
	hintBudget = 300 * time.Millisecond
	// hintMaxEntries is how many names a folder is searched for. A bigger
	// folder is searched only that far.
	hintMaxEntries = 4096
	hintMaxNames   = 5
	// hintMaxChecks is how many look-alike names are checked against the
	// policy. When that many are not enough to find hintMaxNames it allows,
	// no names are given.
	hintMaxChecks = 64
	// hintMaxLevels is how many folders up the walk looks.
	hintMaxLevels = 32
	// hintMaxName is the longest name compared letter by letter.
	hintMaxName = 128
)

// hintSlot lets one hint be worked out at a time. A hint still waiting on a
// stuck network drive holds it, and other calls go without one until it returns.
var hintSlot = make(chan struct{}, 1)

// pathHintError adds the hint after the coded error, which stays first and is
// what errors.Is and the Relay read.
type pathHintError struct {
	err  error
	hint string
}

func (e pathHintError) Error() string { return e.err.Error() + "\n\n" + e.hint }
func (e pathHintError) Unwrap() error { return e.err }

// hinter reaches the file system and the policy through functions, so tests
// can make a folder slow or another platform's known folders appear.
type hinter struct {
	policy      protocol.Policy
	goos        string
	home        string
	enforce     func(string, protocol.Policy, bool) (string, error)
	stat        func(string) (fs.FileInfo, error)
	readDir     func(string, int) ([]fs.DirEntry, error)
	knownFolder func(string) string
	budget      time.Duration
}

// callHintBudget is hintBudget; only tests lengthen it, so a busy test machine
// does not lose a hint the product would give.
var callHintBudget = hintBudget

func newHinter(p protocol.Policy, goos string) hinter {
	return hinter{policy: p, goos: goos, home: config.Home(), enforce: policy.Enforce, stat: os.Stat, readDir: readDirUpTo, knownFolder: knownFolder, budget: callHintBudget}
}

func readDirUpTo(dir string, n int) ([]fs.DirEntry, error) {
	f, e := os.Open(dir)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	return f.ReadDir(n)
}

// withPathHint adds a hint to a PATH_NOT_FOUND error from a tool that names a
// path. Anything else, and a hint that cannot be worked out in time, leaves the
// error as it is.
func (c *Core) withPathHint(name string, args map[string]any, p protocol.Policy, err error) error {
	if err == nil {
		return nil
	}
	return c.hintPath(name, args, p, err, newHinter(p, runtime.GOOS))
}

func (c *Core) hintPath(name string, args map[string]any, p protocol.Policy, err error, h hinter) error {
	var coded codedFileError
	if !errors.As(err, &coded) || coded.code != "PATH_NOT_FOUND" {
		return err
	}
	spec, ok := pathHintArgs[name]
	if !ok || !c.offers("list_directory") {
		return err
	}
	raw := protocol.OptionalString(args, spec.key)
	if strings.TrimSpace(raw) == "" {
		return err
	}
	h.policy = protocol.Normalize(p)
	hint := h.within(func() string { return h.hint(raw, spec.workspace, err) })
	if hint == "" {
		return err
	}
	return pathHintError{err, hint}
}

func (c *Core) offers(tool string) bool {
	for _, d := range c.ListTools() {
		if d.Name == tool {
			return true
		}
	}
	return false
}

// within runs work in the background and waits for it no longer than the
// budget. A hint that is late, or one asked for while another is still being
// worked out, is "".
func (h hinter) within(work func() string) string {
	select {
	case hintSlot <- struct{}{}:
	default:
		return ""
	}
	done := make(chan string, 1)
	go func() {
		defer func() { <-hintSlot }()
		defer func() {
			if recover() != nil {
				done <- ""
			}
		}()
		done <- work()
	}()
	timer := time.NewTimer(h.budget)
	defer timer.Stop()
	select {
	case s := <-done:
		return s
	case <-timer.C:
		return ""
	}
}

func (h hinter) hint(raw string, workspace bool, err error) string {
	lines := h.notes(raw)
	target, e := h.enforce(raw, h.policy, workspace)
	var pathErr *fs.PathError
	// Only the path the AI named: an error about some other path says nothing
	// about this one.
	if e != nil || !errors.As(err, &pathErr) || !policy.Same(pathErr.Path, target) {
		return strings.Join(lines, "\n")
	}
	lines = append(lines, h.moved(target)...)
	switch dir, child, kind := h.nearest(target); kind {
	case "file":
		lines = append(lines, dir+" is a file, not a folder.")
	case "dir":
		lines = append(lines, "Nearest existing folder: "+dir)
		if names, ok := h.similar(dir, child); ok && len(names) > 0 {
			lines = append(lines, "Similar names there: "+strings.Join(names, ", "))
		} else if ok {
			lines = append(lines, "No similar names there; list_directory shows what it holds.")
		}
	}
	return strings.Join(lines, "\n")
}

// nearest walks up from target to the first folder that is there. kind is
// "dir" for a folder, "file" when a file stands where a folder should, and ""
// when the walk found nothing it may show.
func (h hinter) nearest(target string) (dir, child, kind string) {
	child, dir = filepath.Base(target), filepath.Dir(target)
	for range hintMaxLevels {
		// Checked before it is read, so the answer does not depend on
		// whether a folder the AI may not see is there.
		if _, e := h.enforce(dir, h.policy, false); e != nil {
			return "", "", ""
		}
		info, e := h.stat(dir)
		if e == nil {
			if info.IsDir() {
				return dir, child, "dir"
			}
			return dir, child, "file"
		}
		if !errors.Is(e, fs.ErrNotExist) {
			return "", "", ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", "", ""
		}
		child, dir = filepath.Base(dir), parent
	}
	return "", "", ""
}

// similar gives up to hintMaxNames names in dir that look like want, best
// first, each one the policy lets list_directory show. ok is false when the
// folder could not be read or the policy left out too many to be sure.
func (h hinter) similar(dir, want string) ([]string, bool) {
	entries, e := h.readDir(dir, hintMaxEntries)
	if e != nil && !errors.Is(e, io.EOF) && len(entries) == 0 {
		return nil, false
	}
	type candidate struct {
		entry fs.DirEntry
		score int
	}
	found := []candidate{}
	for _, entry := range entries {
		if score, ok := similarity(want, entry.Name()); ok {
			found = append(found, candidate{entry, score})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].score != found[j].score {
			return found[i].score < found[j].score
		}
		a, b := strings.ToLower(found[i].entry.Name()), strings.ToLower(found[j].entry.Name())
		if a != b {
			return a < b
		}
		return found[i].entry.Name() < found[j].entry.Name()
	})
	names := []string{}
	for checks, c := range found {
		if len(names) == hintMaxNames {
			break
		}
		if checks == hintMaxChecks {
			return nil, false
		}
		if _, e := h.enforce(filepath.Join(dir, c.entry.Name()), h.policy, false); e != nil {
			continue
		}
		label := "[FILE]"
		if c.entry.IsDir() {
			label = "[DIR]"
		} else if c.entry.Type()&fs.ModeSymlink != 0 {
			label = "[LINK]"
		}
		names = append(names, label+" "+c.entry.Name())
	}
	return names, true
}

// similarity scores how much name looks like want; lower is closer. Letter
// case, spaces, dashes and underscores, a different extension, a few typing
// slips in the whole name or in the part before the extension, and a name that
// starts with or holds want count as close; anything else is not a match.
func similarity(want, name string) (int, bool) {
	a, b := strings.ToLower(want), strings.ToLower(name)
	if a == b {
		return 0, true
	}
	if loose(a) != "" && loose(a) == loose(b) {
		return 1, true
	}
	if stem(a) != "" && stem(a) == stem(b) {
		return 2, true
	}
	ra, rb := []rune(a), []rune(b)
	limit := max(1, min(3, len(ra)/4))
	if len(ra) >= 3 && len(ra) <= hintMaxName && len(rb) <= hintMaxName {
		if d, ok := distance(ra, rb, limit); ok {
			return 2 + d, true
		}
	}
	if sa, sb := []rune(stem(a)), []rune(stem(b)); len(sa) >= 3 && len(sb) > 0 && len(sa) <= hintMaxName && len(sb) <= hintMaxName {
		if d, ok := distance(sa, sb, max(1, min(3, len(sa)/4))); ok {
			return 6 + d, true
		}
	}
	if len(ra) >= 3 && strings.HasPrefix(b, a) {
		return 10, true
	}
	if len(ra) >= 4 && strings.Contains(b, a) {
		return 11, true
	}
	return 0, false
}

func loose(s string) string {
	return strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' || r == '_' || r == '.' {
			return -1
		}
		return r
	}, s)
}

func stem(s string) string { return strings.TrimSuffix(s, filepath.Ext(s)) }

// distance is the edit distance between a and b when it is at most limit.
func distance(a, b []rune, limit int) (int, bool) {
	if abs(len(a)-len(b)) > limit {
		return 0, false
	}
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		best := cur[0]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
			best = min(best, cur[j])
		}
		if best > limit {
			return 0, false
		}
		prev = cur
	}
	return prev[len(b)], prev[len(b)] <= limit
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// knownFolderNames are the folders in a Windows home that OneDrive or a
// redirection may move.
var knownFolderNames = []string{"Desktop", "Documents", "Downloads", "Pictures", "Music", "Videos"}

// moved says where Windows keeps a home folder the path names, when that is
// somewhere else, such as OneDrive. It only suggests: the old folder may still
// be there too.
func (h hinter) moved(target string) []string {
	// target is resolved, so a home folder that is a link is resolved too.
	rel, ok := relInside(h.home, target)
	if !ok {
		if real, e := policy.Canonical(h.home); e == nil {
			rel, ok = relInside(real, target)
		}
	}
	if !ok {
		return nil
	}
	first, rest, _ := strings.Cut(rel, string(filepath.Separator))
	for _, name := range knownFolderNames {
		if !strings.EqualFold(first, name) {
			continue
		}
		real := h.knownFolder(name)
		if real == "" || policy.Same(real, filepath.Join(h.home, first)) {
			return nil
		}
		if _, e := h.enforce(real, h.policy, false); e != nil {
			return nil
		}
		return []string{"Windows keeps " + name + " at " + real + ", so this may be " + filepath.Join(real, rest) + "."}
	}
	return nil
}

func relInside(base, path string) (string, bool) {
	rel, e := filepath.Rel(base, path)
	if e != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	return rel, true
}

var (
	quoted          = regexp.MustCompile(`^(?:"[^"]*"|'[^']*')$`)
	windowsSpelling = regexp.MustCompile(`(?i)^(?:[a-z]:[\\/]|\\\\|%[a-z0-9_()]+%|\$env:)`)
	leftVariable    = regexp.MustCompile(`(?i)^(?:%[a-z0-9_()]+%|\$env:[a-z0-9_()]+)`)
	unixDrive       = regexp.MustCompile(`(?i)^/(?:mnt/)?([a-z])(?:/|$)`)
)

// notes are about how the path is spelled, from the text the AI sent alone.
func (h hinter) notes(raw string) []string {
	s := strings.TrimSpace(raw)
	out := []string{}
	if quoted.MatchString(s) {
		out = append(out, "The path is wrapped in quotes; send it without them.")
		s = s[1 : len(s)-1]
	}
	if h.goos != "windows" {
		system := map[string]string{"darwin": "macOS", "linux": "Linux"}[h.goos]
		if system == "" {
			system = h.goos
		}
		if windowsSpelling.MatchString(s) {
			out = append(out, "This computer runs "+system+", so Windows paths and variables do not apply; use a / path.")
		}
		return out
	}
	// ~, $HOME and %USERPROFILE% are read (policy.Expand); other variables are not.
	expanded := policy.Expand(s)
	switch {
	case leftVariable.MatchString(expanded):
		out = append(out, "Variables such as %APPDATA% or $env:APPDATA are not read in a path here, only ~ and %USERPROFILE%; send the full path, such as C:\\Users\\….")
	case unixDrive.MatchString(expanded):
		m := unixDrive.FindStringSubmatch(expanded)
		out = append(out, "On Windows, write Git Bash's /c/… or WSL's /mnt/c/… as a drive path: "+strings.ToUpper(m[1])+":\\….")
	case strings.HasPrefix(expanded, "/") && !strings.HasPrefix(expanded, "//"):
		out = append(out, "This computer runs Windows, where a path starting with / begins at the current drive's root; use a drive path such as C:\\Users.")
	}
	return out
}
