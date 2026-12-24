package execution

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// startOnlyChecks asks start_process to run command in cwd, set up so that a
// command the checks let through still never starts: a background run with no
// duration is refused after every check, before a process exists. It returns
// whether the delete guard refused the command.
func startOnlyChecks(t *testing.T, command, cwd string, p protocol.Policy) bool {
	t.Helper()
	_, err := New("full").Call(context.Background(), "start_process", map[string]any{
		"command": command, "cwd": cwd, "background": true, "max_duration_seconds": 0,
	}, p)
	if err == nil {
		t.Fatalf("%q in %q started", command, cwd)
	}
	if strings.HasPrefix(err.Error(), "Blocked by Remote Arc Safety Guard") {
		return true
	}
	if err.Error() != "Invalid managed process duration." {
		t.Fatalf("%q in %q: %v", command, cwd, err)
	}
	return false
}

// tempHome points the Agent and the guard at a home folder made for the test,
// with a protected folder and a file that must outlive it.
func tempHome(t *testing.T) (home, keep string) {
	t.Helper()
	home = tempDir(t)
	t.Setenv("REMOTEARC_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	keep = filepath.Join(home, "keep.txt")
	if err := os.WriteFile(keep, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	return home, keep
}

// The guard judges the folder the command starts in, however cwd is written.
func TestDeleteGuardJudgesTheFolderTheCommandStartsIn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell commands; see the Windows test")
	}
	home, keep := tempHome(t)
	link := filepath.Join(t.TempDir(), "home-link")
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	for _, cwd := range []string{home, "~", "$HOME", "%USERPROFILE%", link, link + "/"} {
		for _, command := range []string{"rm -rf *", "rm -rf .", "rm -rf ./*"} {
			if !startOnlyChecks(t, command, cwd, protocol.Policy{}) {
				t.Errorf("%q in %q was not refused", command, cwd)
			}
		}
	}
	// A link to a system folder.
	system := filepath.Join(t.TempDir(), "system-link")
	if err := os.Symlink("/usr", system); err != nil {
		t.Fatal(err)
	}
	if !startOnlyChecks(t, "rm -rf *", system, protocol.Policy{}) {
		t.Error("a link to /usr was not refused")
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("the home folder lost a file")
	}
}

// Narrow cleanups keep working, through a link too.
func TestDeleteGuardStillAllowsNarrowCleanup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell commands; see the Windows test")
	}
	home, _ := tempHome(t)
	project := filepath.Join(home, "code", "app")
	if err := os.MkdirAll(filepath.Join(project, "build"), 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "app-link")
	if err := os.Symlink(project, link); err != nil {
		t.Fatal(err)
	}
	for _, cwd := range []string{project, link, "~/code/app"} {
		for _, command := range []string{"rm -rf build", "rm -rf ./build node_modules", "rm -f build/out.log"} {
			if startOnlyChecks(t, command, cwd, protocol.Policy{}) {
				t.Errorf("%q in %q was refused", command, cwd)
			}
		}
	}
	// macOS's /tmp is a link to /private/tmp.
	tmp, err := os.MkdirTemp("/tmp", "guard-cwd-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmp)
	if startOnlyChecks(t, "rm -rf build", tmp, protocol.Policy{}) {
		t.Errorf("a cleanup in %s was refused", tmp)
	}
}

// A cwd the policy refuses is still refused, and a Trusted Write Location
// still holds, whatever the guard decided.
func TestCwdOutsideTheWriteLocationIsStillRefused(t *testing.T) {
	home, _ := tempHome(t)
	root := filepath.Join(home, "work")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	_, err := New("full").Call(context.Background(), "start_process", map[string]any{"command": "echo hi", "cwd": home, "background": true, "max_duration_seconds": 0}, protocol.Policy{WorkspaceRoots: []string{root}})
	if err == nil || !strings.HasPrefix(err.Error(), "Blocked by Remote Arc Trusted Write Locations") {
		t.Fatalf("got %v", err)
	}
}

// linkedHome makes a home folder that is itself a link, as when it was moved
// to another disk, with Documents a link to a third place, and points the
// Agent and the guard at the link.
func linkedHome(t *testing.T) (home, docs string) {
	t.Helper()
	base := t.TempDir()
	real := filepath.Join(base, "data", "ada")
	docs = filepath.Join(base, "disk", "Docs")
	for _, dir := range []string{filepath.Join(real, ".ssh"), filepath.Join(real, "code", "app", "build"), docs} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	home = filepath.Join(base, "home-ada")
	if err := os.Symlink(real, home); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(docs, filepath.Join(real, "Documents")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home, docs
}

// A home folder, or a folder in it, reached through links is judged as the
// home folder or that folder.
func TestDeleteGuardKnowsAHomeFolderThatIsALink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell commands; see the Windows test")
	}
	home, _ := linkedHome(t)
	other := filepath.Join(t.TempDir(), "to-home")
	if err := os.Symlink(home, other); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, cwd := range []string{home, "~", real, other, filepath.Join(home, "Documents"), "~/Documents", filepath.Join(real, "Documents")} {
		for _, command := range []string{"rm -rf *", "rm -rf ."} {
			if !startOnlyChecks(t, command, cwd, protocol.Policy{}) {
				t.Errorf("%q in %q was not refused", command, cwd)
			}
		}
	}
	for _, cwd := range []string{filepath.Join(home, "code", "app"), "~/code/app", filepath.Join(real, "code", "app")} {
		if startOnlyChecks(t, "rm -rf build", cwd, protocol.Policy{}) {
			t.Errorf("a cleanup in %q was refused", cwd)
		}
	}
}

// Refusals come in the same order as before: the guard, then a missing cwd,
// then the policy's refusal of cwd.
func TestStartProcessRefusalOrder(t *testing.T) {
	home, _ := tempHome(t)
	root := filepath.Join(home, "work")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	scoped := protocol.Policy{WorkspaceRoots: []string{root}}
	call := func(args map[string]any) string {
		args["background"], args["max_duration_seconds"] = true, 0
		_, err := New("full").Call(context.Background(), "start_process", args, scoped)
		if err == nil {
			t.Fatal("started")
		}
		return err.Error()
	}
	wipe := "rm -rf *"
	if runtime.GOOS == "windows" {
		wipe = `del /s /q *`
	}
	if got := call(map[string]any{"command": wipe, "cwd": home}); !strings.HasPrefix(got, "Blocked by Remote Arc Safety Guard") {
		t.Errorf("guard first: %s", got)
	}
	if got := call(map[string]any{"command": "echo hi"}); !strings.HasPrefix(got, "Trusted Write Locations are enabled") {
		t.Errorf("missing cwd: %s", got)
	}
	if got := call(map[string]any{"command": "echo hi", "cwd": home}); !strings.HasPrefix(got, "Blocked by Remote Arc Trusted Write Locations") {
		t.Errorf("policy last: %s", got)
	}
}

func TestGuardCwdsJudgesEachSpellingOnce(t *testing.T) {
	dir := t.TempDir()
	if got := guardCwds(dir, dir, dir, true, ""); len(got) != 1 || got[0] != dir {
		t.Fatalf("one folder, one spelling: %q", got)
	}
	if got := guardCwds(dir, dir, "", false, dir); len(got) != 1 {
		t.Fatalf("an unresolved cwd is judged as written: %q", got)
	}
}
