package policy

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// alternate flips the case of every other letter: ".ssh" becomes ".sSh".
func alternate(s string) string {
	flip := false
	return strings.Map(func(r rune) rune {
		if !unicode.IsLetter(r) {
			return r
		}
		flip = !flip
		if flip {
			return unicode.ToUpper(r)
		}
		return r
	}, s)
}

// A Mac's default volume ignores letter case, so ~/.SSH/id_ecdsa opens
// ~/.ssh/id_ecdsa. Under the Mac's rules every protected root is matched
// whatever its case; the path a tool opens keeps the caller's spelling.
func TestProtectedRootsIgnoreLetterCaseOnMac(t *testing.T) {
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", home)
	env := func(string) string { return "" }
	check := func(goos, target string, p protocol.Policy) error {
		_, e := enforce(target, p, false, goos, env)
		return e
	}
	roots := defaultRootsFor(home, "darwin", env)
	for _, want := range []string{".ssh", ".remotearc", ".codex/auth.json", "Library/Application Support/Google/Chrome"} {
		if !strings.Contains(filepath.ToSlash(strings.Join(roots, "\n")), want) {
			t.Fatalf("Mac roots lack %s: %v", want, roots)
		}
	}
	for _, root := range roots {
		rel, err := filepath.Rel(home, root)
		if err != nil {
			t.Fatal(err)
		}
		for _, target := range []string{
			root,
			filepath.Join(root, "secret"),
			filepath.Join(home, strings.ToUpper(rel)),
			filepath.Join(home, strings.ToUpper(rel), "secret"),
			filepath.Join(home, alternate(rel), "secret"),
			strings.ToUpper(filepath.Join(root, "secret")),
		} {
			if check("darwin", target, protocol.Policy{}) == nil {
				t.Fatalf("protected path reachable under the Mac's rules: %s", target)
			}
		}
	}
	// Each case variant Unicode folds together, not only ASCII letters.
	if check("darwin", filepath.Join(home, ".ſsh", "id_ecdsa"), protocol.Policy{}) == nil {
		t.Fatal("a folded spelling of .ssh is reachable")
	}
	// The person's own protected paths are matched the same way.
	vault := protocol.Policy{SensitivePaths: []string{filepath.Join(home, "Vault")}}
	if check("darwin", filepath.Join(home, "VAULT", "keys.txt"), vault) == nil {
		t.Fatal("an added protected path is reachable in another case")
	}

	// Unrelated paths, including look-alike names, stay readable, and the
	// path returned for the tool to open is the caller's own spelling.
	for _, target := range []string{
		filepath.Join(home, "Projects", "ReadMe.md"),
		filepath.Join(home, ".SSH-backup", "notes.txt"),
		filepath.Join(home, "Library", "Application Support", "Google", "ChromeCast", "x"),
		filepath.Join(home, ".RemoteArc-goals", "g1", "a.txt"),
	} {
		got, e := enforce(target, protocol.Policy{}, false, "darwin", env)
		if e != nil {
			t.Fatalf("unrelated path blocked: %s: %v", target, e)
		}
		// Windows paths are lower-cased by Canonical itself.
		if got != target && runtime.GOOS != "windows" {
			t.Fatalf("opened %s instead of %s", got, target)
		}
	}

	// An exception still names one exact path, and is not widened by case.
	known := protocol.Policy{SensitiveAllowPaths: []string{filepath.Join(home, ".ssh", "known_hosts")}}
	if check("darwin", filepath.Join(home, ".ssh", "known_hosts"), known) != nil {
		t.Fatal("exception refused")
	}
	if check("darwin", filepath.Join(home, ".SSH", "id_ecdsa"), known) == nil {
		t.Fatal("an exception for known_hosts opened another key")
	}

	// Linux file systems tell case apart: ~/.SSH is another folder there.
	if runtime.GOOS != "windows" && check("linux", filepath.Join(home, ".SSH", "notes"), protocol.Policy{}) != nil {
		t.Fatal("Linux rules folded letter case")
	}
	if check("linux", filepath.Join(home, ".ssh", "id_ecdsa"), protocol.Policy{}) == nil {
		t.Fatal("Linux rules lost the exact root")
	}
}
