package codingagent

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Claude Code 2.1.358's answer, shortened: the names in its lists stay on the computer.
const claudeContextAnswer = `{"type":"control_response","response":{"subtype":"success","request_id":"context-as_1","response":{` +
	`"categories":[{"id":"system_prompt","name":"System prompt","tokens":2079,"color":"promptBorder","kind":"used"},` +
	`{"id":"system_tools","name":"System tools","tokens":13264,"color":"inactive","kind":"used"},` +
	`{"id":"system_tools_deferred","name":"System tools (deferred)","tokens":17578,"color":"inactive","isDeferred":true,"kind":"deferred"},` +
	`{"id":"mcp:secret-server","name":"secret-server","tokens":900,"kind":"used"},` +
	`{"id":"messages","name":"Messages","tokens":311657,"color":"purple_FOR_SUBAGENTS_ONLY","kind":"used"},` +
	`{"id":"autocompact_buffer","name":"Autocompact buffer","tokens":33000,"color":"inactive","kind":"buffer"},` +
	`{"id":"free_space","name":"Free space","tokens":139100,"color":"promptBorder","kind":"free"}],` +
	`"totalTokens":327900,"maxTokens":500000,"rawMaxTokens":1000000,"percentage":66,"model":"main-model",` +
	`"autoCompactThreshold":467000,"isAutoCompactEnabled":true,` +
	`"memoryFiles":[{"path":"/home/someone/private/CLAUDE.md","tokens":120}],"mcpTools":[{"name":"mcp__secret-server__read","serverName":"secret-server","tokens":900}]}}}`

func TestClaudeCodeIsAskedHowFullItsContextIsAfterEachTurn(t *testing.T) {
	c := &claudeCode{a: &activity{}, id: "as_1"}
	for _, line := range []string{lineResult, `{"type":"system","subtype":"compact_boundary","compact_metadata":{"trigger":"auto","pre_tokens":467000}}`} {
		_, back := c.hear(line)
		asked, _ := json.Marshal(back)
		if !strings.Contains(string(asked), `"subtype":"get_context_usage"`) || !strings.Contains(string(asked), `"detail":"summary"`) {
			t.Fatalf("after %s it asked %s", line, asked)
		}
	}
	if _, back := c.hear(`{"type":"assistant","message":{"content":[{"type":"text","text":"result"}]}}`); len(back) != 0 {
		t.Fatalf("asked in the middle of a turn: %v", back)
	}

	lines, back := c.hear(claudeContextAnswer)
	if len(back) != 0 || len(lines) != 1 {
		t.Fatalf("its answer gave %v and %v", lines, back)
	}
	var told struct {
		Type, Subtype string
		Used, Size    int
		CompactsAt    int  `json:"compacts_at"`
		Auto          bool `json:"auto_compact"`
		Parts         []struct {
			ID, Kind string
			Tokens   int
		}
	}
	if err := json.Unmarshal([]byte(lines[0]), &told); err != nil {
		t.Fatal(err)
	}
	// The window is the one Claude Code works in (500K here), not its model's.
	if told.Type != "remote_arc" || told.Subtype != "context" || told.Used != 327900 || told.Size != 500000 ||
		told.CompactsAt != 467000 || !told.Auto {
		t.Fatalf("the Relay was told %s", lines[0])
	}
	ids := []string{}
	for _, part := range told.Parts {
		ids = append(ids, part.ID+"/"+part.Kind)
	}
	if strings.Join(ids, " ") != "system_prompt/used system_tools/used other/used messages/used autocompact_buffer/buffer free_space/free" {
		t.Fatalf("parts %v", ids)
	}
	for _, name := range []string{"secret-server", "CLAUDE.md", "someone", "main-model", "System prompt"} {
		if strings.Contains(lines[0], name) {
			t.Fatalf("%q left the computer: %s", name, lines[0])
		}
	}

	// A Claude Code from before the request: nothing to say, and nothing of it reaches the Relay.
	old := `{"type":"control_response","response":{"subtype":"error","request_id":"context-as_2","error":"Unsupported control request subtype: get_context_usage","error_code":"unsupported_request"}}`
	if lines, back := c.hear(old); len(lines) != 0 || len(back) != 0 {
		t.Fatalf("an old Claude Code gave %v and %v", lines, back)
	}
	// An answer to anything else is not its.
	if own, _ := contextAnswer(`{"type":"control_response","response":{"subtype":"success","request_id":"init-as_1","response":{}}}`); own {
		t.Fatal("took the answer to initialize")
	}
}

// With the Claude Code on this computer, when there is one: it answers at once,
// with no model and no sign-in, and its answer goes through as it will.
func TestTheClaudeCodeHereSaysHowFullItsContextIs(t *testing.T) {
	path, err := exec.LookPath("claude")
	if err != nil {
		t.Skip("no Claude Code on this computer")
	}
	cmd := exec.Command(path, "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--session-id", "6f1c2a3b-4d5e-4f60-8a7b-9c0d1e2f3a4b")
	cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+t.TempDir())
	cmd.Dir = t.TempDir()
	in, _ := cmd.StdinPipe()
	out, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	ask, _ := json.Marshal(askContext())
	_, _ = in.Write(append(ask, '\n'))
	answer := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(out)
		scanner.Buffer(make([]byte, 64<<10), 8<<20)
		for scanner.Scan() {
			if own, told := contextAnswer(scanner.Text()); own {
				answer <- told
				return
			}
		}
		close(answer)
	}()
	select {
	case told := <-answer:
		var context struct {
			Used, Size int
			Parts      []struct{ ID string }
		}
		if json.Unmarshal([]byte(told), &context) != nil || context.Used <= 0 || context.Size < context.Used || len(context.Parts) == 0 {
			t.Fatalf("Claude Code here answered %q", told)
		}
	case <-time.After(60 * time.Second):
		t.Fatal("Claude Code here did not answer")
	}
}
