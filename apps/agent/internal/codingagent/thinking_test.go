package codingagent

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func thinkingPart(text string) string {
	return part(`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":` + quoted(text) + `}}`)
}

func claudeThinks(text string) string {
	return `{"type":"assistant","message":{"content":[{"type":"thinking","thinking":` + quoted(text) + `,"signature":"x"}]},"parent_tool_use_id":null}`
}

const (
	partThinking = `{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}},"parent_tool_use_id":null}`
	claudeRuns   = `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls"}}]},"parent_tool_use_id":null}`
)

// Only the Relay decides that thoughts are shown, and an AI that is not asked for
// them is started as ever.
func TestThoughtsAreAskedForWhereTheRelaySaysSo(t *testing.T) {
	for _, asked := range []bool{false, true} {
		args := map[string]any{"session_ref": codexThread, "mode": "manual", thinkingArg: asked}
		start, err := New().claudeStart(args, "as_1")
		if err != nil {
			t.Fatal(err)
		}
		at := slices.Index(start.cmd.Args, "--settings")
		var settings map[string]any
		if json.Unmarshal([]byte(start.cmd.Args[at+1]), &settings) != nil || (settings["showThinkingSummaries"] == true) != asked {
			t.Fatalf("asked %v: %s", asked, start.cmd.Args[at+1])
		}
		if slices.Contains(start.cmd.Args, "--thinking-display") {
			t.Fatal("older versions do not start with it")
		}
		c := newCodexTalk(t, "0.180.0", map[string]any{thinkingArg: asked})
		c.writes()
		c.hears(`{"id":1,"result":{"userAgent":"remote_arc/0.180.0 (Ubuntu)"}}`)
		params, _ := c.writes()[1]["params"].(map[string]any)
		config, _ := params["config"].(map[string]any)
		if (config["model_reasoning_summary"] == "concise") != asked || (len(config) > 0) != asked {
			t.Fatalf("asked %v: %v", asked, config)
		}
	}
}

// How much Claude Code has thought is told each second, and nobody keeps it. The
// thought itself goes with what comes after it.
func TestAThoughtCostsTheRelayNothingOfItsOwn(t *testing.T) {
	w := newClaudeWriter(t)
	w.m.pace = 0
	pushed := func(what string, want ...string) {
		t.Helper()
		time.Sleep(10 * pushFirst)
		w.wants(what, want...)
	}
	w.prints(`{"type":"system","subtype":"thinking_tokens","estimated_tokens":50,"estimated_tokens_delta":50}`)
	pushed("how much it thought")
	w.prints(claudeThinks("The tests first."))
	pushed("a thought alone")
	w.prints(claudeRuns)
	pushed("with the step after it", "lines 0+2")
	// What a tool printed can name it, and stays.
	named := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"\"thinking_tokens\" \"thinking\""}]}}`
	w.prints(named)
	pushed("a tool's output", "lines 2+1")
	// The words that come with a thought in one line do not wait.
	both := `{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"So"},{"type":"text","text":"Done"}]},"parent_tool_use_id":null}`
	w.prints(both)
	pushed("words", "lines 3+1")
	// Nothing is lost where nothing comes after it.
	w.prints(claudeThinks("And now"))
	w.m.flush(w.s, true)
	w.wants("the end", "lines 4+1")

	c := newCodexTalk(t, "0.180.0", nil).open()
	c.say(firstID, "hello")
	c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "hello"))
	c.hears(`{"method":"item/started","params":{"item":{"type":"reasoning","id":"r1"},"#"}}`)
	c.hears(`{"method":"item/completed","params":{"item":{"type":"reasoning","id":"r1","summary":["**Look**"]},"#"}}`)
	if !c.s.activity.unhurried || c.s.hurriesLocked(1) {
		t.Fatal("a thought of Codex goes alone")
	}
	c.hears(codexSays("done"))
	if !c.s.hurriesLocked(1) {
		t.Fatal("its words wait")
	}
}

// A page that shows the run hears that the agent thinks as it begins to, and the
// words as they come, where the Relay asks for that.
func TestThoughtsAreDraftedForPagesThatShowThem(t *testing.T) {
	w := newClaudeWriter(t)
	w.m.Follow([]string{draftRun}, []string{draftRun})
	w.prints(partMessage, partThinking)
	w.now()
	w.wants("it began", "2/0 after 0: ")
	w.prints(thinkingPart("The tests "), thinkingPart("first."))
	w.now()
	w.wants("its words", "2/1 The tests first.")
	w.prints(claudeThinks("The tests first."), partText, partWords("I run them."))
	w.now()
	w.wants("where it is whole, and then the reply", "2/2 line 0", "3/0 after 1: I run them.")

	c := newCodexTalk(t, "0.180.0", nil).open()
	cw := newWriter(t, c.m, c.s)
	cw.m.Follow([]string{draftRun}, []string{draftRun})
	c.hears(codexBegins("t1"),
		`{"method":"item/started","params":{"item":{"type":"reasoning","id":"r1"},"#"}}`,
		`{"method":"item/reasoning/summaryPartAdded","params":{"summaryIndex":0,"#"}}`,
		`{"method":"item/reasoning/summaryTextDelta","params":{"delta":"**Look**","summaryIndex":0,"#"}}`,
		`{"method":"item/reasoning/summaryPartAdded","params":{"summaryIndex":1,"#"}}`,
		`{"method":"item/reasoning/summaryTextDelta","params":{"delta":"**Do**","summaryIndex":1,"#"}}`,
		`{"method":"item/reasoning/textDelta","params":{"delta":"what it thought itself","contentIndex":0,"#"}}`)
	cw.now()
	cw.wants("a summary of two parts", "2/0 after 1: **Look**\n\n**Do**")
	c.hears(`{"method":"item/completed","params":{"item":{"type":"reasoning","id":"r1","summary":["**Look**","**Do**"]},"#"}}`)
	cw.now()
	cw.wants("whole", "2/1 line 1")
	// One of which nothing is told: no line will have it.
	c.hears(`{"method":"item/started","params":{"item":{"type":"reasoning","id":"r2"},"#"}}`)
	cw.now()
	c.hears(`{"method":"item/completed","params":{"item":{"type":"reasoning","id":"r2","summary":[]},"#"}}`)
	cw.now()
	cw.wants("no summary", "3/0 after 2: ", "3/1 line -1")
}

// A page that follows a reply has to have all that was before it.
func TestAThoughtGoesBeforeTheReplyThatAPageFollows(t *testing.T) {
	w := newClaudeWriter(t)
	w.m.Follow([]string{draftRun}, nil)
	w.prints(claudeThinks("Hm"))
	if w.s.flushing {
		t.Fatal("the thought goes alone")
	}
	w.prints(partText, partWords("So"))
	if !w.s.flushing {
		t.Fatal("the page waits for a line that it was not sent")
	}
}

// The whole file goes with every edit, though the Relay keeps none of it.
func TestWhatAToolCopiedStaysOnTheComputer(t *testing.T) {
	line := `{"type":"user","message":{"role":"user","content":[{"tool_use_id":"t1","type":"tool_result","content":"a < b & c"}]},"timestamp":"2026-12-27T07:25:25.316Z","tool_use_result":{"filePath":"/w/a.ts","oldString":"1","newString":"2","originalFile":"all of it","structuredPatch":[{"oldStart":12345678901234567,"lines":["-1","+2"]}],"replaceAll":false}}`
	var got, want map[string]any
	short := withoutCopies(line)
	if json.Unmarshal([]byte(short), &got) != nil || strings.Contains(short, "all of it") || !strings.Contains(short, "a < b & c") || !strings.Contains(short, "12345678901234567") {
		t.Fatal(short)
	}
	json.Unmarshal([]byte(line), &want)
	for _, name := range copies {
		delete(want["tool_use_result"].(map[string]any), name)
	}
	if jsonLine(got) != jsonLine(want) {
		t.Fatalf("something else went too: %s", short)
	}
	for _, same := range []string{
		`{"type":"user","tool_use_result":"Error: Exit code 1"}`,
		`{"type":"user","tool_use_result":{"isAsync":true}}`,
		`{"type":"assistant","message":{"content":[{"type":"text","text":"\"tool_use_result\""}]}}`,
		`"tool_use_result" and no JSON`,
	} {
		if withoutCopies(same) != same {
			t.Errorf("changed: %s", same)
		}
	}
}

// What a real Codex 0.180.0 said of one small task, with an agent of its own
// (its model a stand-in).
func TestWhatCodexsOwnAgentDoesIsToldAsPartOfOneStep(t *testing.T) {
	recorded, err := os.ReadFile("testdata/codex-0.180.0-subagent.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	c := newCodexTalk(t, "0.180.0", map[string]any{thinkingArg: true})
	c.writes()
	c.hears(`{"id":1,"result":{"userAgent":"remote_arc/0.180.0 (Ubuntu)"}}`)
	c.hears(`{"id":2,"result":{"thread":{"id":"01a2b66a-274b-7731-82d3-6f328df9529e"}}}`)
	c.say(firstID, "The orders page is slow. Load it in pages.")
	lines := c.hears(strings.Split(strings.TrimSpace(string(recorded)), "\n")...)
	if to := os.Getenv("WRITE_TOLD"); to != "" {
		if err := os.WriteFile(to, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	type told struct {
		Type string `json:"type"`
		Item struct {
			ID, Type, Name, Status, By, Text, Command string
		} `json:"item"`
	}
	var got []string
	for _, line := range lines {
		var event told
		if json.Unmarshal([]byte(line), &event) != nil {
			t.Fatal(line)
		}
		if i := event.Item; i.Type != "" {
			got = append(got, strings.Join([]string{strings.TrimPrefix(event.Type, "item."), i.Type, i.Name + i.Command, i.Status, i.By}, " "))
		}
		if event.Item.Type == "sub_agent" && event.Type == "item.completed" && event.Item.Text != "`listOrders` is called in one place: `src/page.tsx`, for the orders page." {
			t.Errorf("what came of it: %q", event.Item.Text)
		}
	}
	want := []string{
		"completed reasoning   ",
		"started command_execution /bin/bash -lc 'npm test --silent' in_progress ",
		"completed command_execution /bin/bash -lc 'npm test --silent' completed ",
		"started sub_agent find_callers in_progress ",
		"started command_execution /bin/bash -lc 'grep -rn listOrders src' in_progress call_2",
		"completed command_execution /bin/bash -lc 'grep -rn listOrders src' completed call_2",
		"completed sub_agent find_callers completed ",
		"completed reasoning   ",
		"started file_change  in_progress ",
		"completed file_change  completed ",
		"started command_execution /bin/bash -lc 'npm run lint --silent' in_progress ",
		"completed command_execution /bin/bash -lc 'npm run lint --silent' failed ",
		"completed agent_message   ",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("told\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Before 0.17x an agent of its own is a call of a tool, and what came of it is said
// by the call that waits for it.
func TestAnOlderCodexsOwnAgents(t *testing.T) {
	c := newCodexTalk(t, "0.160.0", nil).open()
	c.say(firstID, "hello")
	c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "hello"))
	call := func(id, tool, more string) string {
		return `{"method":"item/completed","params":{"item":{"type":"collabAgentToolCall","id":"` + id + `","tool":"` + tool + `","status":"completed",` + more + `},"#"}}`
	}
	c.told(c.hears(call("a1", "spawnAgent", `"receiverThreadIds":["other"],"prompt":"Look around","agentsStates":{"other":{"status":"running","message":null}}`)),
		`{"type":"item.started","item":{"id":"a1","type":"sub_agent","name":"Look around","status":"in_progress"}}`)
	c.told(c.hears(`{"method":"item/completed","params":{"threadId":"other","item":{"type":"webSearch","id":"w1","query":"go"}}}`),
		`{"type":"item.completed","item":{"id":"w1","type":"web_search","query":"go","by":"a1"}}`)
	lines := c.hears(call("a2", "wait", `"receiverThreadIds":["other"],"agentsStates":{"other":{"status":"completed","message":"All fine"}}`))
	if len(lines) != 1 || !strings.Contains(lines[0], `"status":"completed"`) || !strings.Contains(lines[0], `"text":"All fine"`) {
		t.Fatalf("%q", lines)
	}
	c.told(c.hears(
		call("a3", "wait", `"receiverThreadIds":["other"],"agentsStates":{"other":{"status":"completed","message":"All fine"}}`),
		`{"method":"item/completed","params":{"threadId":"other","item":{"type":"webSearch","id":"w2","query":"later"}}}`))
}
