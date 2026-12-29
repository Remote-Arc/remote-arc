package codingagent

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// TestHelperCloudClaude stands in for `claude`: `auth status` prints an account, and
// `-p --cloud` records its arguments and message, then ends as FAKE_CLOUD says.
func TestHelperCloudClaude(t *testing.T) {
	if os.Getenv("FAKE_CLOUD") == "" {
		return
	}
	args := os.Args[len(os.Args)-5:]
	if args[3] == "status" {
		fmt.Print(`{"loggedIn":true,"email":"you@example.test"}`)
		os.Exit(0)
	}
	message, _ := io.ReadAll(os.Stdin)
	log, _ := os.OpenFile(os.Getenv("FAKE_CLOUD_LOG"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	fmt.Fprintf(log, "%s|%s\n", strings.Join(args, " "), message)
	log.Close()
	switch os.Getenv("FAKE_CLOUD") {
	case "refused":
		fmt.Println(`{"ok":false,"session_id":"session_01AbCdEfGhIjKlMnOp","error":"Session not found"}`)
		fmt.Fprintln(os.Stderr, "Error: failed to send message to cloud session session_01AbCdEfGhIjKlMnOp: Session not found")
		os.Exit(1)
	case "signed-out":
		// What Claude Code 2.1.358 printed with an empty configuration.
		fmt.Println(`{"ok":false,"session_id":"session_01AbCdEfGhIjKlMnOp","error":"Unable to get organization UUID"}`)
		fmt.Fprintln(os.Stderr, "Error: failed to send message to cloud session session_01AbCdEfGhIjKlMnOp: Unable to get organization UUID")
		os.Exit(1)
	case "expired":
		// What Claude Code 2.1.358 printed in a cloud session whose sign-in ran out.
		fmt.Println(`{"ok":false,"session_id":"session_01AbCdEfGhIjKlMnOp","error":"Session expired. Please run /login to sign in again."}`)
		os.Exit(1)
	case "hangs":
		time.Sleep(time.Minute)
	}
	fmt.Print(`{"ok":true,"session_id":"session_01AbCdEfGhIjKlMnOp","url":"https://claude.ai/code/session_01AbCdEfGhIjKlMnOp"}`)
	os.Exit(0)
}

func cloudManager(t *testing.T, mode string) (*Manager, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	clouds = cloudState{}
	log := filepath.Join(home, "calls.log")
	m := &Manager{sessions: map[string]*session{}, Now: time.Now}
	m.Command = func(_ string, args ...string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=TestHelperCloudClaude", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "FAKE_CLOUD="+mode, "FAKE_CLOUD_LOG="+log)
		return cmd
	}
	return m, log
}

func calls(t *testing.T, log string) []string {
	t.Helper()
	data, _ := os.ReadFile(log)
	return strings.Fields(strings.ReplaceAll(strings.TrimSpace(string(data)), " ", "_"))
}

func TestCloudSendGivesEachAttemptOnce(t *testing.T) {
	m, log := cloudManager(t, "ok")
	args := map[string]any{"id": "msg_000000001#1", "session": "session_01AbCdEfGhIjKlMnOp", "text": "Ship it"}
	got, err := m.Call(cloudSendTool, args, protocol.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	answer := got.(map[string]any)
	if answer["outcome"] != "given" || *answer["account"].(*string) != "you@example.test" {
		t.Fatalf("answer = %#v", answer)
	}
	if want := []string{"-p_--cloud_session_01AbCdEfGhIjKlMnOp_--output-format_json|Ship_it"}; strings.Join(calls(t, log), ",") != strings.Join(want, ",") {
		t.Fatalf("calls = %v, want %v", calls(t, log), want)
	}
	// Asked again, even after the Agent restarted, it is not given to Claude again.
	clouds = cloudState{}
	got, _ = m.Call(cloudSendTool, args, protocol.Policy{})
	if got.(map[string]any)["outcome"] != "already" || len(calls(t, log)) != 1 {
		t.Fatalf("again: %#v, calls %v", got, calls(t, log))
	}
	// The next attempt of the same message is the person's choice: it goes.
	args["id"] = "msg_000000001#2"
	if got, _ = m.Call(cloudSendTool, args, protocol.Policy{}); got.(map[string]any)["outcome"] != "given" || len(calls(t, log)) != 2 {
		t.Fatalf("next attempt: %#v, calls %v", got, calls(t, log))
	}
}

func TestCloudSendSaysWhyClaudeRefused(t *testing.T) {
	for mode, want := range map[string]string{"refused": "claude_error", "signed-out": "no_claude", "expired": "no_claude"} {
		m, _ := cloudManager(t, mode)
		got, err := m.Call(cloudSendTool, map[string]any{"id": "msg_000000002#1", "session": "session_01AbCdEfGhIjKlMnOp", "text": "x"}, protocol.Policy{})
		if err != nil || got.(map[string]any)["outcome"] != want {
			t.Fatalf("%s: %#v %v, want %s", mode, got, err, want)
		}
	}
	m, _ := cloudManager(t, "hangs")
	cloudWatch = 200 * time.Millisecond
	defer func() { cloudWatch = 20 * time.Second }()
	got, _ := m.Call(cloudSendTool, map[string]any{"id": "msg_000000005#1", "session": "session_01AbCdEfGhIjKlMnOp", "text": "x"}, protocol.Policy{})
	if got.(map[string]any)["outcome"] != "unknown" {
		t.Fatalf("a Claude that does not end: %#v", got)
	}
	m, _ = cloudManager(t, "ok")
	m.Command = func(string, ...string) *exec.Cmd { return exec.Command(filepath.Join(t.TempDir(), "no-claude-here")) }
	got, _ = m.Call(cloudSendTool, map[string]any{"id": "msg_000000003#1", "session": "session_01AbCdEfGhIjKlMnOp", "text": "x"}, protocol.Policy{})
	if got.(map[string]any)["outcome"] != "no_claude" {
		t.Fatalf("without Claude Code: %#v", got)
	}
}

func TestCloudSendCountsCharactersAsTheRelayDoes(t *testing.T) {
	m, log := cloudManager(t, "ok")
	// Twenty thousand Chinese characters are 60,000 bytes: still one message.
	args := map[string]any{"id": "msg_000000006#1", "session": "session_01AbCdEfGhIjKlMnOp", "text": strings.Repeat("字", 20_000)}
	if got, err := m.Call(cloudSendTool, args, protocol.Policy{}); err != nil || got.(map[string]any)["outcome"] != "given" {
		t.Fatalf("a long Chinese message: %#v %v", got, err)
	}
	if len(calls(t, log)) != 1 {
		t.Fatal("it was not sent")
	}
}

func TestCloudSendRefusesWhatIsNotASession(t *testing.T) {
	m, log := cloudManager(t, "ok")
	for _, args := range []map[string]any{
		{"id": "msg_000000004#1", "session": "../../etc", "text": "x"},
		{"id": "no", "session": "session_01AbCdEfGhIjKlMnOp", "text": "x"},
		{"id": "msg_000000004#1", "session": "session_01AbCdEfGhIjKlMnOp", "text": " "},
		{"id": "msg_000000004#1", "session": "session_01AbCdEfGhIjKlMnOp", "text": strings.Repeat("字", 20_001)},
	} {
		if _, err := m.Call(cloudSendTool, args, protocol.Policy{}); err == nil {
			t.Fatalf("accepted %#v", args)
		}
	}
	if len(calls(t, log)) != 0 {
		t.Fatal("Claude was started for a refused call")
	}
}
