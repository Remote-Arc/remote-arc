package execution

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// junction makes link a directory junction to target, as mklink /J does.
func junction(t *testing.T, link, target string) {
	t.Helper()
	if out, err := exec.Command("cmd.exe", "/d", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v: %s", err, out)
	}
	t.Cleanup(func() { os.Remove(link) })
}

// On Windows, too, the guard judges the folder the command starts in: cwd
// however it is written, and through a junction.
func TestDeleteGuardJudgesTheFolderTheCommandStartsInOnWindows(t *testing.T) {
	home, keep := tempHome(t)
	links := t.TempDir()
	homeLink := filepath.Join(links, "home-link")
	junction(t, homeLink, home)
	for _, cwd := range []string{home, "~", "$HOME", "%USERPROFILE%", homeLink, homeLink + `\`} {
		for _, command := range []string{`rd /s /q .`, `del /s /q *`} {
			if !startOnlyChecks(t, command, cwd, protocol.Policy{}) {
				t.Errorf("%q in %q was not refused", command, cwd)
			}
		}
	}
	if root := os.Getenv("SystemRoot"); root != "" {
		systemLink := filepath.Join(links, "system-link")
		junction(t, systemLink, filepath.Join(root, "System32"))
		if !startOnlyChecks(t, `del /s /q *`, systemLink, protocol.Policy{}) {
			t.Error("a junction to System32 was not refused")
		}
	}
	// A narrow cleanup through a junction still works.
	project := filepath.Join(home, "code", "app")
	if err := os.MkdirAll(filepath.Join(project, "build"), 0o700); err != nil {
		t.Fatal(err)
	}
	projectLink := filepath.Join(links, "app-link")
	junction(t, projectLink, project)
	for _, cwd := range []string{project, projectLink} {
		if startOnlyChecks(t, `rd /s /q build`, cwd, protocol.Policy{}) {
			t.Errorf("a cleanup in %q was refused", cwd)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("the home folder lost a file")
	}
}

// A home folder that is a junction, and a Documents that is a junction, are
// judged as the home folder and Documents.
func TestDeleteGuardKnowsAHomeFolderThatIsAJunction(t *testing.T) {
	base := tempDir(t)
	real := filepath.Join(base, "data", "ada")
	docs := filepath.Join(base, "disk", "Docs")
	for _, dir := range []string{filepath.Join(real, ".ssh"), filepath.Join(real, "code", "app", "build"), docs} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	home := filepath.Join(base, "home-ada")
	junction(t, home, real)
	junction(t, filepath.Join(real, "Documents"), docs)
	t.Setenv("REMOTEARC_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	other := filepath.Join(base, "to-home")
	junction(t, other, home)
	for _, cwd := range []string{home, "~", real, other, filepath.Join(home, "Documents"), `~\Documents`, filepath.Join(real, "Documents")} {
		for _, command := range []string{`rd /s /q .`, `del /s /q *`} {
			if !startOnlyChecks(t, command, cwd, protocol.Policy{}) {
				t.Errorf("%q in %q was not refused", command, cwd)
			}
		}
	}
	for _, cwd := range []string{filepath.Join(home, "code", "app"), filepath.Join(real, "code", "app")} {
		if startOnlyChecks(t, `rd /s /q build`, cwd, protocol.Policy{}) {
			t.Errorf("a cleanup in %q was refused", cwd)
		}
	}
}
