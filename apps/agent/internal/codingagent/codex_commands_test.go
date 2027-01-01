package codingagent

import (
	"strings"
	"testing"
)

func codexReview(kind, review string) string {
	line := `{"item":{"type":"` + kind + `","id":"r-` + kind + `","review":"` + review + `"},"#"}`
	return `{"method":"item/started","params":` + line + `}` + "\n" + `{"method":"item/completed","params":` + line + `}`
}

// command is the person's message that the Relay says is Codex's own command.
func (c *codexTalk) command(id, name, text string) {
	c.t.Helper()
	if state, err := c.m.say(c.s, incoming{id: id, text: text, command: name}); err != nil || state != messageWaiting {
		c.t.Fatalf("%s: %s %v", text, state, err)
	}
}

// The person's /compact runs Codex's own compaction: no message goes in while it
// works, and what came meanwhile begins the next turn.
func TestCodexCompactsForTheCommand(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	c.command(firstID, "compact", "/compact")
	sent := c.writes()
	if len(sent) != 1 || sent[0]["method"] != "thread/compact/start" || sent[0]["params"].(map[string]any)["threadId"] != codexThread {
		t.Fatalf("%v", sent)
	}
	compaction := `{"item":{"type":"contextCompaction","id":"cc1"},"#"}`
	c.told(c.hears(codexBegins("t1")), relayTaken(firstID, "next"))
	c.say(blueID, "blue")
	c.wrote() // the compaction's turn takes no message
	c.told(c.hears(`{"method":"item/started","params":`+compaction+`}`, `{"method":"item/completed","params":`+compaction+`}`, codexUsage, codexEnds("t1", "completed", "")),
		compactedLine, relayDone)
	c.wrote("turn/start blue")
}

// A command that comes during a turn waits for its end, and what comes after it
// waits behind it: none is steered in, and each goes once.
func TestACodexCommandWaitsForItsOwnTurn(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	c.say(firstID, "hello")
	c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "hello"))
	c.command(blueID, "review", "/review the coupon field")
	c.say(greenID, "green")
	c.wrote("turn/start hello")
	c.told(c.hears(codexUsage, codexEnds("t1", "completed", "")), relayDone)
	sent := c.writes()
	if len(sent) != 1 || sent[0]["method"] != "review/start" {
		t.Fatalf("%v", sent)
	}
	target := sent[0]["params"].(map[string]any)["target"].(map[string]any)
	if target["type"] != "custom" || target["instructions"] != "the coupon field" {
		t.Fatalf("%v", target)
	}
	c.told(c.hears(codexBegins("t2"), codexReview("enteredReviewMode", "the coupon field")), relayTaken(blueID, "next"))
	c.wrote()
	c.told(c.hears(codexReview("exitedReviewMode", "No problems found."), codexUsage, codexEnds("t2", "completed", "")),
		`{"type":"item.completed","item":{"id":"r-exitedReviewMode","type":"agent_message","text":"No problems found."}}`, relayDone)
	c.wrote("turn/start green")
}

// A review that is stopped, or that Codex refuses, is not asked for again: each
// costs the plan.
func TestACodexReviewIsAskedForOnce(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	c.command(firstID, "review", "/review")
	sent := c.writes()
	if target := sent[0]["params"].(map[string]any)["target"].(map[string]any); target["instructions"] != codexReviewAll {
		t.Fatalf("%v", target)
	}
	c.told(c.hears(codexBegins("t1")), relayTaken(firstID, "next"))
	c.told(c.hears(codexEnds("t1", "interrupted", "")), relayStop)
	c.wrote()

	c.command(blueID, "review", "/review")
	c.writes()
	failed := `{"type":"turn.failed","error":{"message":"not a git repository"}}`
	c.told(c.hears(`{"id":4,"error":{"code":-32600,"message":"not a git repository"}}`), relayTaken(blueID, "next"), failed)
	c.wrote()
}

// Everything after /review is what to look at, the lines after it too; and a
// message the Relay does not call a command is words, whatever it begins with.
func TestOnlyTheRelaySaysWhatIsACodexCommand(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	c.command(firstID, "review", "/review the export\n\nand the title")
	sent := c.writes()
	if target := sent[0]["params"].(map[string]any)["target"].(map[string]any); target["instructions"] != "the export\n\nand the title" {
		t.Fatalf("%q", target["instructions"])
	}
	c.hears(codexBegins("t1"), codexUsage, codexEnds("t1", "completed", ""))
	c.say(blueID, "/compact\nthe notes")
	c.wrote("turn/start /compact\nthe notes")
	if _, err := incomingMessage(map[string]any{"message": "/init", "command": "init"}, "message"); err == nil {
		t.Fatal("a command that is not one of the two was taken")
	}
}

// A Codex that cannot run the command says so in words the person can act on.
func TestAnOlderCodexSaysItIsTooOldForTheCommand(t *testing.T) {
	for version, answer := range map[string]string{
		"0.95.0":  `{"id":3,"error":{"code":-32600,"message":"Invalid request: unknown variant ` + "`thread/compact/start`" + `"}}`,
		"0.180.0": `{"id":3,"error":{"code":-32601,"message":"Method not found"}}`,
	} {
		c := newCodexTalk(t, version, nil).open()
		c.command(firstID, "compact", "/compact")
		c.writes()
		got := c.hears(answer)
		if len(got) != 2 || !strings.Contains(got[1], codexTooOld) {
			t.Fatalf("%s: %q", version, got)
		}
	}
	if codexNoCompact.MatchString("remote_arc/0.96.0 (Ubuntu)") || !codexNoCompact.MatchString("remote_arc/0.80.0 (Ubuntu)") {
		t.Fatal("0.96.0 is the first that compacts when asked")
	}
}

// A command that waited while a turn was stopped opens the conversation again, and then runs.
func TestACodexCommandRunsOnceItsConversationIsOpenAgain(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", map[string]any{"session_ref": codexThread, "resume": true})
	c.writes()
	c.command(firstID, "compact", "/compact")
	if sent := c.writes(); len(sent) != 0 {
		t.Fatalf("before the conversation is open: %v", sent)
	}
	c.hears(`{"id":1,"result":{"userAgent":"remote_arc/0.180.0 (Ubuntu)"}}`)
	if sent := c.writes(); len(sent) != 2 || sent[1]["method"] != "thread/resume" {
		t.Fatalf("%v", sent)
	}
	c.hears(`{"id":2,"result":{"thread":{"id":"` + codexThread + `"}}}`)
	sent := c.writes()
	if len(sent) != 1 || sent[0]["method"] != "thread/compact/start" {
		t.Fatalf("%v", sent)
	}
}
