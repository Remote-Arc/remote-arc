package execution

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

func init() {
	// The product waits 300 ms; a busy test machine may need far longer. The
	// tests of the limit itself set their own.
	callHintBudget, homeFolderBudget = 30*time.Second, 30*time.Second
}

// tempDir is t.TempDir as the policy resolves it: on macOS /var is a link to
// /private/var, and on Windows a temp folder can have a short name. (Not
// policy.Canonical, which gives a comparison key: lower case on Windows.)
func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func touch(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if strings.HasSuffix(p, "/") {
			if err := os.MkdirAll(p, 0o700); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// callError runs one tool and returns its error text.
func callError(t *testing.T, tool string, args map[string]any, p protocol.Policy) error {
	t.Helper()
	_, err := (&Core{Mode: "full", Processes: NewProcesses()}).Call(context.Background(), tool, args, p)
	if err == nil {
		t.Fatalf("%s %v: expected an error", tool, args)
	}
	return err
}

func TestMissingPathNamesNearestFolderAndLookAlikes(t *testing.T) {
	dir := tempDir(t)
	touch(t, filepath.Join(dir, "Reports", "q3-summary.docx"), filepath.Join(dir, "Reports", "q3_summary.md"),
		filepath.Join(dir, "Reports", "Q3-Summary"), filepath.Join(dir, "Reports", "unrelated.txt"), filepath.Join(dir, "Reports", "archive")+"/")
	missing := filepath.Join(dir, "Reports", "q3-sumary.docx")
	for _, tool := range []string{"read_file", "get_file_info", "read_binary_file", "list_directory"} {
		err := callError(t, tool, map[string]any{"path": missing}, protocol.Policy{})
		text := err.Error()
		if !strings.HasPrefix(text, "PATH_NOT_FOUND: ") || !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("%s: the code and cause must stay: %q", tool, text)
		}
		first, hint, ok := strings.Cut(text, "\n\n")
		if !ok || !strings.Contains(first, "q3-sumary.docx") {
			t.Fatalf("%s: the system's own words must come first: %q", tool, text)
		}
		want := "Nearest existing folder: " + filepath.Join(dir, "Reports") + "\nSimilar names there: [FILE] q3-summary.docx, [FILE] Q3-Summary, [FILE] q3_summary.md"
		if hint != want {
			t.Fatalf("%s hint:\n%s\nwant:\n%s", tool, hint, want)
		}
	}
	// Several folders missing: the hint starts where the path is still there.
	err := callError(t, "read_file", map[string]any{"path": filepath.Join(dir, "Report", "2026", "a.txt")}, protocol.Policy{})
	if !strings.HasSuffix(err.Error(), "Nearest existing folder: "+dir+"\nSimilar names there: [DIR] Reports") {
		t.Fatalf("walk up: %q", err.Error())
	}
	// Nothing alike: say so instead of listing the folder.
	err = callError(t, "read_file", map[string]any{"path": filepath.Join(dir, "Reports", "zzzz.bin")}, protocol.Policy{})
	if !strings.HasSuffix(err.Error(), "No similar names there; list_directory shows what it holds.") {
		t.Fatalf("no look-alikes: %q", err.Error())
	}
}

func TestMissingCwdGetsTheSameHint(t *testing.T) {
	dir := tempDir(t)
	touch(t, filepath.Join(dir, "project")+"/")
	p := protocol.Policy{WorkspaceRoots: []string{dir}}
	err := callError(t, "start_process", map[string]any{"command": "echo hi", "cwd": filepath.Join(dir, "projet")}, p)
	if !strings.HasPrefix(err.Error(), "PATH_NOT_FOUND: chdir ") || !strings.HasSuffix(err.Error(), "Similar names there: [DIR] project") {
		t.Fatalf("cwd hint: %q", err.Error())
	}
}

func TestAtMostFiveNamesBestFirst(t *testing.T) {
	dir := tempDir(t)
	for _, n := range []string{"data1.csv", "data2.csv", "data3.csv", "data4.csv", "data5.csv", "data6.csv", "data.csv"} {
		touch(t, filepath.Join(dir, n))
	}
	err := callError(t, "read_file", map[string]any{"path": filepath.Join(dir, "data.cvs")}, protocol.Policy{})
	if !strings.HasSuffix(err.Error(), "Similar names there: [FILE] data.csv, [FILE] data1.csv, [FILE] data2.csv, [FILE] data3.csv, [FILE] data4.csv") {
		t.Fatalf("five, closest first: %q", err.Error())
	}
}

// Attack: a protected or sensitive name that looks like the one asked for must
// not appear, and the error must read exactly as it would if it were not there.
func TestHintNeverShowsWhatTheListingWouldHide(t *testing.T) {
	home := tempDir(t)
	t.Setenv("REMOTEARC_HOME", home)
	touch(t, filepath.Join(home, "notes.txt"))
	ask := func(path string, p protocol.Policy) string {
		return callError(t, "read_file", map[string]any{"path": path}, p).Error()
	}
	cases := []struct {
		name    string
		visible string // a folder the AI may list, there both times
		secret  string // the name that must never show
		hidden  []string
		ask     string
		policy  protocol.Policy
	}{
		{"default protected folder", "", ".ssh", []string{filepath.Join(home, ".ssh", "id_ed25519")}, filepath.Join(home, ".ssj", "id_ed25519"), protocol.Policy{}},
		{"agent credentials", filepath.Join(home, ".codex"), "auth.json", []string{filepath.Join(home, ".codex", "auth.json")}, filepath.Join(home, ".codex", "auth.jsn"), protocol.Policy{}},
		{"sensitive file", "", ".env", []string{filepath.Join(home, ".env")}, filepath.Join(home, ".envv"), protocol.Policy{}},
		{"owner's protected path", "", "Taxes", []string{filepath.Join(home, "Taxes", "2025.pdf")}, filepath.Join(home, "Taxe", "2025.pdf"), protocol.Policy{SensitivePaths: []string{filepath.Join(home, "Taxes")}}},
	}
	for _, tc := range cases {
		if tc.visible != "" {
			touch(t, tc.visible+"/")
		}
		without := ask(tc.ask, tc.policy)
		touch(t, tc.hidden...)
		with := ask(tc.ask, tc.policy)
		if with != without {
			t.Errorf("%s: the hint changed when the protected name appeared:\n%q\n---\n%q", tc.name, without, with)
		}
		if _, hint, _ := strings.Cut(with, "\n\n"); strings.Contains(hint, tc.secret) {
			t.Errorf("%s: %q leaked: %s", tc.name, tc.secret, with)
		}
	}
}

// Attack: a link whose name looks like the one asked for, pointing into a
// protected place, reads as not there; a link to an ordinary place still shows.
func TestLinkIntoProtectedPlaceReadsAsNotThere(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	home := tempDir(t)
	t.Setenv("REMOTEARC_HOME", home)
	touch(t, filepath.Join(home, ".ssh", "id_ed25519"), filepath.Join(home, ".env"), filepath.Join(home, "Taxes", "2025.pdf"),
		filepath.Join(home, "work", "notes.txt"), filepath.Join(home, "plain")+"/")
	p := protocol.Policy{SensitivePaths: []string{filepath.Join(home, "Taxes")}}
	ask := func() string {
		return callError(t, "read_file", map[string]any{"path": filepath.Join(home, "work", "keyz")}, p).Error()
	}
	without := ask()
	for name, target := range map[string]string{"keys": filepath.Join(home, ".ssh"), "key": filepath.Join(home, ".ssh", "id_ed25519"), "keys.env": filepath.Join(home, ".env"), "keyz.pdf": filepath.Join(home, "Taxes", "2025.pdf")} {
		if err := os.Symlink(target, filepath.Join(home, "work", name)); err != nil {
			t.Fatal(err)
		}
	}
	if with := ask(); with != without {
		t.Fatalf("links into protected places changed the answer:\n%q\n---\n%q", without, with)
	}
	if err := os.Symlink(filepath.Join(home, "plain"), filepath.Join(home, "work", "keyz2")); err != nil {
		t.Fatal(err)
	}
	if got := ask(); !strings.Contains(got, "keyz2") {
		t.Fatalf("a link to an ordinary folder should show: %q", got)
	}
}

// Attack: a protected folder on the way up stops the walk before it is read,
// so the answer is the same whether it is there or not.
func TestProtectedAncestorStopsTheWalk(t *testing.T) {
	home := tempDir(t)
	t.Setenv("REMOTEARC_HOME", home)
	secret := filepath.Join(home, "Vault")
	p := protocol.Policy{SensitivePaths: []string{secret}, SensitiveAllowPaths: []string{filepath.Join(secret, "public")}}
	ask := filepath.Join(secret, "public", "drafts", "a.txt")
	without := callError(t, "read_file", map[string]any{"path": ask}, p).Error()
	touch(t, filepath.Join(secret, "keys.txt"), filepath.Join(secret, "publik")+"/")
	with := callError(t, "read_file", map[string]any{"path": ask}, p).Error()
	if with != without || strings.Contains(with, "\n\n") {
		t.Fatalf("no hint either way, and the same words:\n%s\n---\n%s", without, with)
	}
	// Inside the allowed part, the hint works as usual.
	touch(t, filepath.Join(secret, "public", "draft")+"/")
	got := callError(t, "read_file", map[string]any{"path": ask}, p).Error()
	if !strings.HasSuffix(got, "Similar names there: [DIR] draft") {
		t.Fatalf("allowed part: %q", got)
	}
}

// Attack: a task's candidate folder is the edge of what the AI may see, and the
// hint does not look past it.
func TestTaskWorkspaceBoundsTheWalk(t *testing.T) {
	dir := tempDir(t)
	candidate := filepath.Join(dir, "candidate")
	touch(t, candidate+"/", filepath.Join(dir, "candidat-other", "x.txt"))
	p := protocol.Policy{TaskWorkspaceRoot: filepath.Join(candidate, "sub")}
	got := callError(t, "read_file", map[string]any{"path": filepath.Join(candidate, "sub", "a.txt")}, p).Error()
	if strings.Contains(got, "\n\n") {
		t.Fatalf("the walk left the task's folder: %q", got)
	}
}

// Attack: start_process checks its cwd as a place to write; the hint shows only
// what list_directory shows, inside the write location.
func TestCwdHintStaysInsideWriteLocation(t *testing.T) {
	dir := tempDir(t)
	root := filepath.Join(dir, "root")
	touch(t, root+"/", filepath.Join(dir, "rooot")+"/")
	p := protocol.Policy{WorkspaceRoots: []string{root}}
	err := callError(t, "start_process", map[string]any{"command": "echo hi", "cwd": filepath.Join(dir, "roo")}, p)
	if !strings.HasPrefix(err.Error(), "Blocked by Remote Arc Trusted Write Locations") {
		t.Fatalf("outside the root: %q", err.Error())
	}
	err = callError(t, "start_process", map[string]any{"command": "echo hi", "cwd": filepath.Join(root, "a", "b")}, p)
	if !strings.HasSuffix(err.Error(), "Nearest existing folder: "+root+"\nNo similar names there; list_directory shows what it holds.") {
		t.Fatalf("inside the root: %q", err.Error())
	}
}

func testHinter(t *testing.T, p protocol.Policy) hinter {
	t.Helper()
	return newHinter(p, runtime.GOOS)
}

func missingError(path string) error {
	return fileErrorCode(&fs.PathError{Op: "open", Path: path, Err: fs.ErrNotExist})
}

// A slow folder, such as a network drive or a cloud-only one, costs the call
// no more than the budget, and gets no hint.
func TestSlowFolderGivesNoHintInTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) { // time passes only while everything here waits for it
		dir := tempDir(t)
		target := filepath.Join(dir, "a.txt")
		h := testHinter(t, protocol.Policy{})
		h.budget = 50 * time.Millisecond
		release := make(chan struct{})
		free := sync.OnceFunc(func() { close(release) })
		// A wait for the slot passes time only when the slot is of this bubble.
		slot := hintSlot
		hintSlot = make(chan struct{}, 1)
		defer func() { free(); synctest.Wait(); hintSlot = slot }()
		h.stat = func(string) (fs.FileInfo, error) { <-release; return nil, fs.ErrNotExist }
		core := &Core{Mode: "full"}
		start := time.Now()
		err := core.hintPath("read_file", map[string]any{"path": target}, protocol.Policy{}, missingError(target), h)
		if took := time.Since(start); took != h.budget {
			t.Fatalf("waited %v for a hint, want %v", took, h.budget)
		}
		if strings.Contains(err.Error(), "\n\n") {
			t.Fatalf("a late hint was used: %q", err.Error())
		}
		// While that one is stuck, others go without a hint and do not wait.
		h2 := newHinter(protocol.Policy{}, runtime.GOOS)
		start = time.Now()
		err = core.hintPath("read_file", map[string]any{"path": target}, protocol.Policy{}, missingError(target), h2)
		if took := time.Since(start); took > 0 || strings.Contains(err.Error(), "\n\n") {
			t.Fatalf("a second hint waited %v behind a stuck one: %q", took, err.Error())
		}
		free()
		synctest.Wait()
		if len(hintSlot) > 0 {
			t.Fatal("the slot stayed taken after the stuck work returned")
		}
	})
}

func TestBigFolderIsSearchedOnlySoFar(t *testing.T) {
	dir := tempDir(t)
	for i := range hintMaxEntries + 2000 {
		touch(t, filepath.Join(dir, fmt.Sprintf("file-%05d.log", i)))
	}
	target := filepath.Join(dir, "file-0001.log")
	h := testHinter(t, protocol.Policy{})
	read, checked := 0, 0
	readDir, enforce := h.readDir, h.enforce
	h.readDir = func(dir string, n int) ([]fs.DirEntry, error) {
		entries, err := readDir(dir, n)
		read += len(entries)
		return entries, err
	}
	h.enforce = func(path string, p protocol.Policy, workspace bool) (string, error) {
		checked++
		return enforce(path, p, workspace)
	}
	core := &Core{Mode: "full"}
	err := core.hintPath("read_file", map[string]any{"path": target}, protocol.Policy{}, missingError(target), h)
	_, hint, _ := strings.Cut(err.Error(), "\n\n")
	if n := strings.Count(hint, "[FILE]"); n == 0 || n > hintMaxNames {
		t.Fatalf("names: %q", hint)
	}
	if read != hintMaxEntries || checked > hintMaxLevels+hintMaxChecks {
		t.Fatalf("read %d names and checked %d against the policy", read, checked)
	}
}

// When the policy leaves out more look-alikes than it checks, no names are
// given, rather than a short list that would show how many were left out.
func TestTooManyHiddenLookAlikesGiveNoNames(t *testing.T) {
	dir := tempDir(t)
	for i := range hintMaxChecks + 1 {
		touch(t, filepath.Join(dir, fmt.Sprintf("secret%02d", i)))
	}
	touch(t, filepath.Join(dir, "secret-plain"))
	target := filepath.Join(dir, "secret")
	h := testHinter(t, protocol.Policy{})
	h.enforce = func(path string, p protocol.Policy, w bool) (string, error) {
		if strings.HasPrefix(filepath.Base(path), "secret") && filepath.Base(path) != "secret-plain" && path != target {
			return "", errors.New("Blocked")
		}
		return policy.Enforce(path, p, w)
	}
	err := (&Core{Mode: "full"}).hintPath("read_file", map[string]any{"path": target}, protocol.Policy{}, missingError(target), h)
	if !strings.HasSuffix(err.Error(), "Nearest existing folder: "+dir) {
		t.Fatalf("got %q", err.Error())
	}
}

func TestHintOnlyForTheNamedPathAndCoded(t *testing.T) {
	dir := tempDir(t)
	core := &Core{Mode: "full"}
	target := filepath.Join(dir, "a.txt")
	for name, err := range map[string]error{
		"another path":   missingError(filepath.Join(dir, "other", "b.txt")),
		"not coded":      &fs.PathError{Op: "open", Path: target, Err: fs.ErrNotExist},
		"permission":     fileErrorCode(&fs.PathError{Op: "open", Path: target, Err: fs.ErrPermission}),
		"plain sentence": errors.New("Path is not a directory: " + target),
	} {
		got := core.hintPath("read_file", map[string]any{"path": target}, protocol.Policy{}, err, testHinter(t, protocol.Policy{}))
		if got != err {
			t.Errorf("%s: changed to %q", name, got.Error())
		}
	}
	// A tool without a path argument.
	err := missingError(target)
	if got := core.hintPath("write_file", map[string]any{"path": target}, protocol.Policy{}, err, testHinter(t, protocol.Policy{})); got != err {
		t.Errorf("write_file got a hint: %q", got.Error())
	}
	if core.withPathHint("read_file", nil, protocol.Policy{}, nil) != nil {
		t.Error("no error must stay no error")
	}
}

func TestFileWhereAFolderShouldBe(t *testing.T) {
	dir := tempDir(t)
	file := filepath.Join(dir, "notes.txt")
	touch(t, file)
	target := filepath.Join(file, "a.txt")
	// Windows reports this as a missing path; elsewhere it is "not a
	// directory" and never reaches the hint, so stand in for Windows here.
	h := testHinter(t, protocol.Policy{})
	h.enforce = func(path string, p protocol.Policy, w bool) (string, error) {
		if path == target {
			return target, nil
		}
		return policy.Enforce(path, p, w)
	}
	got := (&Core{Mode: "full"}).hintPath("read_file", map[string]any{"path": target}, protocol.Policy{}, missingError(target), h)
	if !strings.HasSuffix(got.Error(), file+" is a file, not a folder.") {
		t.Fatalf("got %q", got.Error())
	}
}

func TestMovedHomeFolderIsSuggested(t *testing.T) {
	home := tempDir(t)
	t.Setenv("REMOTEARC_HOME", home)
	cloud := filepath.Join(home, "OneDrive", "Desktop")
	touch(t, cloud+"/")
	target := filepath.Join(home, "Desktop", "plan.md")
	for _, tc := range []struct {
		name   string
		policy protocol.Policy
		want   string
	}{
		{"moved", protocol.Policy{}, keeper() + " keeps Desktop at " + cloud + ", so this may be " + filepath.Join(cloud, "plan.md") + "."},
		{"moved somewhere protected", protocol.Policy{SensitivePaths: []string{filepath.Join(home, "OneDrive")}}, ""},
	} {
		h := testHinter(t, tc.policy)
		h.homeFolder = func(name string) string {
			if name == "Desktop" {
				return cloud
			}
			return ""
		}
		got := (&Core{Mode: "full"}).hintPath("read_file", map[string]any{"path": target}, tc.policy, missingError(target), h).Error()
		if tc.want != "" && !strings.Contains(got, tc.want) || tc.want == "" && strings.Contains(got, "keeps Desktop") {
			t.Errorf("%s: %q", tc.name, got)
		}
	}
}

func TestNotesOnHowThePathIsSpelled(t *testing.T) {
	for _, tc := range []struct{ goos, raw, want string }{
		{"linux", `"/home/ada/a.txt"`, "The path is wrapped in quotes; send it without them."},
		{"darwin", `C:\Users\ada`, "This computer runs macOS, so Windows paths and variables do not apply; use a / path."},
		{"linux", `%APPDATA%/x`, "This computer runs Linux"},
		{"linux", `/home/ada/a.txt`, ""},
		{"windows", `%NOPE%\x`, "Only APPDATA, LOCALAPPDATA"},
		{"windows", `/home/ada`, "This computer runs Windows, where a path starting with / begins at the current drive's root"},
		{"windows", `C:\Users\ada`, ""},
	} {
		got := strings.Join(hinter{goos: tc.goos}.notes(tc.raw), "\n")
		if tc.want == "" && got != "" || !strings.Contains(got, tc.want) {
			t.Errorf("%s %q: %q", tc.goos, tc.raw, got)
		}
	}
}

func TestSimilarity(t *testing.T) {
	close := [][2]string{{"Report.DOCX", "report.docx"}, {"q3 summary", "q3-summary"}, {"notes", "notes.txt"}, {"recieve.go", "receive.go"}, {"pro", "project"}, {"budget", "2026-budget.xlsx"}}
	for _, c := range close {
		if _, ok := similarity(c[0], c[1]); !ok {
			t.Errorf("%q and %q should look alike", c[0], c[1])
		}
	}
	far := [][2]string{{"a", "b"}, {"ab", "cd"}, {"notes", "photos"}, {"x.txt", strings.Repeat("y", 300)}}
	for _, c := range far {
		if _, ok := similarity(c[0], c[1]); ok {
			t.Errorf("%q and %q should not", c[0], c[1])
		}
	}
	a, _ := similarity("data.csv", "data.csv.bak")
	b, _ := similarity("data.csv", "data.CSV")
	if b >= a {
		t.Errorf("a case slip must rank before a longer name: %d %d", b, a)
	}
}

// A path asked for through a link still gets its hint, in the folder's
// resolved name, and so does a home folder that is itself a link.
func TestHintThroughALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	real := tempDir(t)
	touch(t, filepath.Join(real, "Reports", "q3-summary.docx"), filepath.Join(real, "OneDrive", "Desktop")+"/")
	link := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", link)
	err := callError(t, "read_file", map[string]any{"path": filepath.Join(link, "Reports", "q3-sumary.docx")}, protocol.Policy{})
	if !strings.HasSuffix(err.Error(), "Nearest existing folder: "+filepath.Join(real, "Reports")+"\nSimilar names there: [FILE] q3-summary.docx") {
		t.Fatalf("through a link: %q", err.Error())
	}

	cloud := filepath.Join(real, "OneDrive", "Desktop")
	h := testHinter(t, protocol.Policy{})
	h.homeFolder = func(name string) string {
		if name == "Desktop" {
			return cloud
		}
		return ""
	}
	target := filepath.Join(real, "Desktop", "plan.md") // as the policy resolves it
	got := (&Core{Mode: "full"}).hintPath("read_file", map[string]any{"path": filepath.Join(link, "Desktop", "plan.md")}, protocol.Policy{}, missingError(target), h).Error()
	if !strings.Contains(got, keeper()+" keeps Desktop at "+cloud+", so this may be "+filepath.Join(cloud, "plan.md")+".") {
		t.Fatalf("home is a link: %q", got)
	}
}

// A hint gives the slot back before it hands over its words, so the next call
// straight after always finds it free.
func TestBackToBackHintsEachGetTheSlot(t *testing.T) {
	h := newHinter(protocol.Policy{}, runtime.GOOS)
	for i := range 20000 {
		if got := h.within(func() string { return "hint" }); got != "hint" {
			t.Fatalf("call %d went without a hint", i)
		}
	}
	// A hint that panics gives none, and still frees the slot.
	if got := h.within(func() string { panic("boom") }); got != "" {
		t.Fatalf("a panic gave %q", got)
	}
	if got := h.within(func() string { return "next" }); got != "next" {
		t.Fatalf("after a panic: %q", got)
	}
}
