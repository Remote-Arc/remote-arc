package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// Expand runs before the policy, so a protected folder spelled any of the new
// ways is refused just as its plain path is.
func TestNewWindowsSpellingsStillMeetThePolicy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	appdata := filepath.Join(home, "AppData", "Roaming")
	t.Setenv("APPDATA", appdata)
	for _, dir := range []string{filepath.Join(home, ".ssh"), filepath.Join(appdata, "Mozilla", "Firefox")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	gitBash := "/" + strings.ToLower(home[:1]) + "/" + filepath.ToSlash(home[3:])
	p := protocol.Normalize(protocol.Policy{})
	for _, path := range []string{
		`"` + home + `\.ssh\id_ed25519"`,
		`'` + home + `\.ssh'`,
		`%USERPROFILE%\.ssh`,
		`$env:USERPROFILE\.ssh\config`,
		`%APPDATA%\Mozilla\Firefox\profiles.ini`,
		`$env:APPDATA\Mozilla\Firefox`,
		gitBash + "/.ssh/id_ed25519",
		"/mnt" + gitBash + "/.ssh",
	} {
		if _, err := Enforce(path, p, false); err == nil || !strings.HasPrefix(err.Error(), "Blocked by Remote Arc Sensitive Path Policy") {
			t.Errorf("%s: got %v, want the sensitive path refusal", path, err)
		}
	}
	// A Trusted Write Location holds for the rewritten path too.
	work := filepath.Join(home, "work")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	scoped := protocol.Normalize(protocol.Policy{WorkspaceRoots: []string{work}})
	if _, err := Enforce(gitBash+"/work/a.txt", scoped, true); err != nil {
		t.Fatalf("inside the write location: %v", err)
	}
	if _, err := Enforce(`"`+home+`\elsewhere\a.txt"`, scoped, true); err == nil {
		t.Fatal("a quoted path left the write location")
	}
}

// A Git Bash path's meaning depends on whether \c is at the drive's root, which
// can change between two looks. EnforceWritten looks once, so the spelling it
// returns and the path it checked are the same place even when it does.
func TestEnforceWrittenExpandsOnce(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	work := filepath.Join(home, "work")
	if err := os.Mkdir(work, 0o700); err != nil {
		t.Fatal(err)
	}
	real, err := Canonical(work)
	if err != nil {
		t.Fatal(err)
	}
	looks := 0
	saved := driveRootHas
	t.Cleanup(func() { driveRootHas = saved })
	// No \c the first time; one appears straight after.
	driveRootHas = func(string) bool { looks++; return looks > 1 }
	gitBash := "/" + strings.ToLower(home[:1]) + "/" + filepath.ToSlash(home[3:]) + "/work"
	p := protocol.Normalize(protocol.Policy{WorkspaceRoots: []string{work}})
	written, target, err := EnforceWritten(gitBash, p, true)
	if err != nil {
		t.Fatalf("inside the write location: %v", err)
	}
	if looks != 1 {
		t.Fatalf("looked for the drive-root folder %d times, want 1", looks)
	}
	// Checked: the folder itself. Written: the drive path, before links.
	if key(target) != real || !strings.EqualFold(written, work) {
		t.Fatalf("written %q and checked %q, want %q and %q", written, target, work, real)
	}
}
