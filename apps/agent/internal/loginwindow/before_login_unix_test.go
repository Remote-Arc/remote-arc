//go:build !windows

package loginwindow

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBeforeLoginCountsOnlyWhenBothFilesServeTheAccount(t *testing.T) {
	dir := t.TempDir()
	plist, config := filepath.Join(dir, "daemon.plist"), filepath.Join(dir, "config.json")
	me := uint32(os.Getuid())
	installed := func(uid int) bool { return beforeLoginInstalled(plist, config, uid, me) }
	if installed(501) {
		t.Fatal("nothing installed")
	}
	if err := os.WriteFile(plist, []byte(BeforeLoginPlist("/app", "example", "/Users/example", 501)), 0o644); err != nil {
		t.Fatal(err)
	}
	if installed(501) {
		t.Fatal("no helper settings")
	}
	if err := os.WriteFile(config, ConfigJSON(501), 0o644); err != nil {
		t.Fatal(err)
	}
	if !installed(501) {
		t.Fatal("both installed for 501")
	}
	if installed(502) {
		t.Fatal("the helper serves 501, not 502")
	}
	// Another account that shares the Mac installs it for itself too.
	if err := os.WriteFile(config, ConfigJSON(501, 502), 0o644); err != nil {
		t.Fatal(err)
	}
	if !installed(501) || !installed(502) || installed(503) {
		t.Fatal("the helper serves both accounts and no other")
	}
	// Files someone else owns do not count: only root installs them.
	if beforeLoginInstalled(plist, config, 501, me+1) {
		t.Fatal("files another account owns counted")
	}
	// Nor does a link to them.
	link := filepath.Join(dir, "link.plist")
	if err := os.Symlink(plist, link); err != nil {
		t.Fatal(err)
	}
	if beforeLoginInstalled(link, config, 501, me) {
		t.Fatal("a symbolic link counted")
	}
	if err := os.WriteFile(config, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if installed(501) {
		t.Fatal("unreadable settings counted")
	}
}
