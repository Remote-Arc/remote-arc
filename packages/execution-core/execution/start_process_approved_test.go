package execution

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// approvedChecks runs start_process's checks for a command the owner allowed
// in approved, with the trusted folders the Relay sends then, and returns the
// refusal, or "" when every check let it through.
func approvedChecks(t *testing.T, command, cwd, approved string, roots ...string) string {
	t.Helper()
	p := protocol.Policy{WorkspaceRoots: append(roots, approved), ApprovedCwd: approved}
	_, err := New("full").Call(t.Context(), "start_process", map[string]any{
		"command": command, "cwd": cwd, "background": true, "max_duration_seconds": 0,
	}, p)
	if err == nil {
		t.Fatalf("%q in %q started", command, cwd)
	}
	if err.Error() == "Invalid managed process duration." {
		return ""
	}
	return err.Error()
}

func TestAnApprovedCommandRunsOnlyInTheFolderAllowed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX links and shell commands")
	}
	home, keep := tempHome(t)
	trusted := filepath.Join(home, "trusted")
	shop := filepath.Join(home, "shop")
	other := filepath.Join(home, "other")
	for _, dir := range []string{trusted, shop, filepath.Join(shop, "inner"), other} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	real, err := filepath.EvalSymlinks(shop)
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "shop-link")
	if err := os.Symlink(shop, link); err != nil {
		t.Fatal(err)
	}

	// The folder allowed, named directly or through a link to it.
	for _, cwd := range []string{shop, link} {
		if refused := approvedChecks(t, "pnpm test", cwd, real, trusted); refused != "" {
			t.Errorf("in %q: %s", cwd, refused)
		}
	}

	outside := "Blocked by Remote Arc Trusted Write Locations:"
	// A folder inside the one allowed is not the one allowed.
	if refused := approvedChecks(t, "pnpm test", filepath.Join(shop, "inner"), real, trusted); !strings.HasPrefix(refused, outside) {
		t.Errorf("a folder inside it: %q", refused)
	}
	// A trusted folder is not the one allowed either.
	if refused := approvedChecks(t, "pnpm test", trusted, real, trusted); !strings.HasPrefix(refused, outside) {
		t.Errorf("a trusted folder: %q", refused)
	}
	// No cwd: nowhere to check.
	if refused := approvedChecks(t, "pnpm test", "", real, trusted); !strings.HasPrefix(refused, outside) {
		t.Errorf("no cwd: %q", refused)
	}

	// The link now points elsewhere: refused as outside, so the owner is asked again.
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, link); err != nil {
		t.Fatal(err)
	}
	if refused := approvedChecks(t, "pnpm test", link, real, trusted); !strings.HasPrefix(refused, outside) {
		t.Errorf("a moved link: %q", refused)
	}

	// The guard still judges the command, in the folder allowed.
	realHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"rm -rf *", "rm -rf .", "rm -rf ~"} {
		refused := approvedChecks(t, command, home, realHome, trusted)
		if !strings.HasPrefix(refused, "Blocked by Remote Arc Safety Guard") {
			t.Errorf("%q in the home folder allowed: %q", command, refused)
		}
	}
	if _, err := os.Stat(keep); err != nil {
		t.Fatal("the home folder lost a file")
	}
}

// Without an approved folder, start_process behaves as before: a cwd outside
// the trusted folders is refused, and one inside them is not.
func TestWithoutAnApprovedFolderNothingChanges(t *testing.T) {
	home, _ := tempHome(t)
	trusted := filepath.Join(home, "trusted")
	outside := filepath.Join(home, "outside")
	for _, dir := range []string{trusted, outside} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	p := protocol.Policy{WorkspaceRoots: []string{trusted}}
	call := func(cwd string) error {
		_, err := New("full").Call(t.Context(), "start_process", map[string]any{
			"command": "echo hi", "cwd": cwd, "background": true, "max_duration_seconds": 0,
		}, p)
		return err
	}
	if err := call(outside); err == nil || !strings.HasPrefix(err.Error(), "Blocked by Remote Arc Trusted Write Locations:") {
		t.Errorf("outside: %v", err)
	}
	if err := call(trusted); err == nil || err.Error() != "Invalid managed process duration." {
		t.Errorf("inside: %v", err)
	}
}
