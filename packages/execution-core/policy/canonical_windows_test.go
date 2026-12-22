package policy

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

func TestWindowsFinalPathMatchesExistingResolver(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "Mixed Case Space")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(file, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, dir, file, strings.ToUpper(file), `\\?\` + file} {
		want, err := filepath.EvalSymlinks(path)
		if err != nil {
			t.Fatal(err)
		}
		want = strings.TrimPrefix(want, `\\?\`)
		got, err := canonicalExisting(path)
		if err != nil || !strings.EqualFold(got, want) {
			t.Fatalf("%q: got %q (%v), want %q", path, got, err, want)
		}
	}
	got, err := Canonical(filepath.Join(dir, "new", "missing.txt"))
	realDir, resolveErr := filepath.EvalSymlinks(dir)
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	want := strings.ToLower(filepath.Join(realDir, "new", "missing.txt"))
	if err != nil || got != want {
		t.Fatalf("missing descendants: %q (%v), want %q", got, err, want)
	}
	// The path to open keeps its capital letters: what exists as the disk
	// spells it, what does not exist yet as the caller did.
	for asked, want := range map[string]string{
		strings.ToLower(file): filepath.Join(realDir, "hello.txt"),
		strings.ToUpper(file): filepath.Join(realDir, "hello.txt"),
		filepath.Join(strings.ToLower(dir), "New", "Missing.TXT"): filepath.Join(realDir, "New", "Missing.TXT"),
	} {
		if got, err := Enforce(asked, protocol.Policy{}, true); err != nil || got != want {
			t.Fatalf("%q: opens %q (%v), want %q", asked, got, err, want)
		}
	}
}

// Enforce returns capital letters, and its rules ignore them: a protected or
// trusted folder is one folder in any case, there or not yet.
func TestWindowsRulesIgnoreLetterCase(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	blocked := func(when string, p protocol.Policy, names ...string) {
		t.Helper()
		for _, name := range names {
			for _, target := range []string{filepath.Join(home, name), strings.ToLower(filepath.Join(home, name)), strings.ToUpper(filepath.Join(home, name)), filepath.Join(home, alternate(name))} {
				if got, err := Enforce(target, p, false); err == nil {
					t.Errorf("%s: %s is reachable as %s", when, target, got)
				}
			}
		}
	}
	vault := protocol.Policy{SensitivePaths: []string{strings.ToLower(filepath.Join(home, "My Vault"))}}
	protected := []string{`.SSH\Id_Ecdsa`, `.RemoteArc\config.json`, `.Codex\Auth.json`, `.AWS\Config`, `Projects\.Env`}
	blocked("not there yet", vault, append(protected, `My Vault\Keys.txt`)...)
	for _, dir := range []string{".ssh", ".remotearc", ".codex", ".aws", "Projects", "My Vault"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	blocked("the folder is there", vault, append(protected, `My Vault\Keys.txt`)...)

	// An exception opens the one path it names, in any case, and no other.
	known := protocol.Policy{SensitiveAllowPaths: []string{strings.ToLower(filepath.Join(home, ".ssh", "Known_Hosts"))}}
	if _, err := Enforce(filepath.Join(home, ".SSH", "known_hosts"), known, false); err != nil {
		t.Error("exception refused:", err)
	}
	blocked("beside an exception", known, `.SSH\Id_Ecdsa`, `.SSH\Known_Hosts2`)

	// Trusted folders and task workspaces, as earlier releases saved them.
	root := filepath.Join(home, "Projects")
	for name, p := range map[string]protocol.Policy{
		"trusted folder": {WorkspaceRoots: []string{strings.ToLower(root)}},
		"task workspace": {TaskWorkspaceRoot: strings.ToLower(root)},
	} {
		for _, target := range []string{root, filepath.Join(root, "App", "Main.go"), strings.ToUpper(filepath.Join(root, "App", "Main.go"))} {
			if _, err := Enforce(target, p, true); err != nil {
				t.Errorf("%s saved in lower case refuses %s: %v", name, target, err)
			}
		}
		for _, target := range []string{home, filepath.Join(home, "Projects2", "x"), filepath.Join(root, "..", "Other")} {
			if _, err := Enforce(target, p, true); err == nil {
				t.Errorf("%s reaches %s", name, target)
			}
		}
	}
	// The Kelvin sign: "k" to Go's lower case, another letter to Windows. The
	// rules take it for the trusted folder, so that is what has to be opened.
	kelvin := protocol.Policy{WorkspaceRoots: []string{filepath.Join(home, "work")}}
	if got, err := Enforce(filepath.Join(home, "wor\u212a", "File.txt"), kelvin, true); err == nil && strings.Contains(got, "\u212a") {
		t.Errorf("a look-alike name opens %s, outside the trusted folder", got)
	}
	if !Same(`C:\Users\Me`, `c:\users\ME`) || Same(`C:\Users\Me`, `C:\Users\Me2`) {
		t.Error("Same")
	}
	if Respell(`c:\a\b.txt`, `C:\A\B.txt`) != `C:\A\B.txt` || Respell(`c:\a\b.txt`, `D:\B.txt`) != `c:\a\b.txt` {
		t.Error("Respell")
	}
}

func TestWindowsJunctionEscapeSensitiveRootAndRetarget(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	root := filepath.Join(home, "work")
	outside := filepath.Join(home, "outside")
	for _, dir := range []string{root, outside} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(root, "junction")
	junction := func(path, target string) {
		t.Helper()
		cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command", `New-Item -ItemType Junction -Path $env:RA_TEST_JUNCTION -Target $env:RA_TEST_TARGET | Out-Null`)
		cmd.Env = append(os.Environ(), "RA_TEST_JUNCTION="+path, "RA_TEST_TARGET="+target)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("junction: %v: %s", err, out)
		}
	}
	junction(link, outside)
	p := protocol.Policy{WorkspaceRoots: []string{root}}
	for _, spelled := range []string{root, strings.ToLower(root), strings.ToUpper(root)} {
		p := protocol.Policy{WorkspaceRoots: []string{spelled}, TaskWorkspaceRoot: spelled}
		for _, path := range []string{link, strings.ToLower(link), strings.ToUpper(link)} {
			if got, err := Enforce(filepath.Join(path, "New", "File.txt"), p, true); err == nil {
				t.Fatalf("junction %s left %s for %s", path, spelled, got)
			}
		}
	}
	if _, err := Enforce(filepath.Join(link, "new", "file.txt"), p, true); err == nil {
		t.Fatal("junction write escaped root")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	junction(link, root)
	if _, err := Enforce(filepath.Join(link, "new", "file.txt"), p, true); err != nil {
		t.Fatal("fresh junction target ignored:", err)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	junction(link, outside)
	if _, err := Enforce(filepath.Join(link, "new", "file.txt"), p, true); err == nil {
		t.Fatal("retargeted junction used stale path")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	// The protected root itself can be an alias for another directory.
	sensitive := filepath.Join(home, ".aws")
	junction(sensitive, outside)
	defer os.Remove(sensitive)
	if _, err := Enforce(filepath.Join(outside, "credentials.txt"), p, false); err == nil {
		t.Fatal("protected junction alias was ignored")
	}
	p.SensitiveAllowPaths = []string{filepath.Join(outside, "credentials.txt")}
	if _, err := Enforce(filepath.Join(outside, "credentials.txt"), p, false); err != nil {
		t.Fatal("narrow exception refused:", err)
	}
	if _, err := Enforce(filepath.Join(outside, "other.txt"), p, false); err == nil {
		t.Fatal("narrow exception broadened")
	}
}

func TestWindowsLongFinalPathAndAlternateStreamCompatibility(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 12; i++ {
		dir = filepath.Join(dir, "long-directory-component-abcdefghijklmnopqrstuvwxyz")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "hello.txt")
	if err := os.WriteFile(file, []byte("hello"), 0600); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(file)
	if err != nil {
		t.Fatal(err)
	}
	got, err := canonicalExisting(`\\?\` + file)
	if err != nil || !strings.EqualFold(got, want) {
		t.Fatalf("long resolved path: %q (%v), want %q", got, err, want)
	}
	stream := file + ":probe"
	if err := os.WriteFile(stream, []byte("stream"), 0600); err != nil {
		t.Fatal(err)
	}
	want, wantErr := filepath.EvalSymlinks(stream)
	got, err = canonicalExisting(stream)
	if (err == nil) != (wantErr == nil) || !strings.EqualFold(got, want) {
		t.Fatalf("alternate stream changed resolution: %q (%v), want %q (%v)", got, err, want, wantErr)
	}
}
