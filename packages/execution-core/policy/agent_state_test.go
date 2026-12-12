package policy

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// Remote Arc's own data folder holds this computer's credential, saved site
// passwords, browser runner profiles, Undo copies and the files local apps and
// agent sessions use to reach the Agent. The Agent uses them directly; the
// AI's file tools may not, unless the person makes an exception.
func TestAgentStateFolderIsProtected(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	state := config.Dir()
	if state != filepath.Join(home, ".remotearc") {
		t.Fatalf("REMOTEARC_HOME moved the data folder to %s", state)
	}
	// Existing files resolve through the file system; missing ones do not.
	vault := filepath.Join(state, "vault.json")
	os.MkdirAll(state, 0o700)
	os.WriteFile(vault, []byte(`{"sites":{}}`), 0o600)
	blocked := []string{
		state,
		filepath.Join(state, "config.json"),
		vault,
		filepath.Join(state, "browser-runner", "profiles", "work", "Default", "Cookies"),
		filepath.Join(state, "browser-runner", "profiles", "work", "Default", "Login Data"),
		filepath.Join(state, "undo", "a1b2", "content.bin"),
		filepath.Join(state, "agent", "control.json"),
		filepath.Join(state, "agent-desktop", "as_0123456789abcdef.json"),
		filepath.Join(state, "transfers", "t1.json"),
		filepath.Join(home, ".remote-link", "config.json"),
	}
	for _, target := range blocked {
		for _, write := range []bool{false, true} {
			_, e := Enforce(target, protocol.Policy{WorkspaceRoots: []string{home}}, write)
			if e == nil || !strings.Contains(e.Error(), "Sensitive Path Policy") {
				t.Fatalf("data folder path reachable (write=%v): %s: %v", write, target, e)
			}
		}
	}

	// What the Agent's own flows reach through the file tools stays reachable
	// in a trusted home folder: goal workspaces beside it, and Agent
	// Orchestration's run files and sign-in codes in .remote-arc.
	allowed := []string{
		filepath.Join(home, ".remotearc-goals", "g1", "candidate-0", "notes.md"),
		filepath.Join(home, ".remote-arc", ".gitignore"),
		filepath.Join(home, ".remote-arc", "claude-login-abc123.code"),
		filepath.Join(home, "app", ".remote-arc", "ar_0123456789ab.t1.jsonl"),
		filepath.Join(home, "app", "src", "remotearc.go"),
	}
	for _, target := range allowed {
		if _, e := Enforce(target, protocol.Policy{WorkspaceRoots: []string{home}}, true); e != nil {
			t.Fatalf("ordinary path blocked: %s: %v", target, e)
		}
	}

	// A narrow exception opens only what it names.
	logs := protocol.Policy{SensitiveAllowPaths: []string{filepath.Join(state, "logs")}}
	if _, e := Enforce(filepath.Join(state, "logs", "agent.log"), logs, false); e != nil {
		t.Fatalf("exception refused: %v", e)
	}
	if _, e := Enforce(vault, logs, false); e == nil {
		t.Fatal("an exception for the logs opened the vault")
	}
	off := false
	if _, e := Enforce(vault, protocol.Policy{ProtectSensitivePaths: &off}, false); e != nil {
		t.Fatalf("protection off still blocks: %v", e)
	}
}
