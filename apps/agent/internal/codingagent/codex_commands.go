package codingagent

import (
	"regexp"
	"strings"
)

// Codex takes no command in a message: `/compact` and `/review` are methods of
// their own (`thread/compact/start`, `review/start`), each a turn that takes no
// other message. One runs only where the Relay says the message is that command
// (`command`); any other message is words, whatever it begins with.

// CodexCommandsCapability tells the Relay that a message with `command` runs
// Codex's own compaction or review.
const CodexCommandsCapability = "agent_session_codex_commands_v1"

var codexCommands = map[string]bool{"compact": true, "review": true}

// codexReviewAll is what /review looks at when nothing follows it.
const codexReviewAll = "Review the changes on this branch, committed or not, against the branch it was started from."

// codexNoCompact is the user agent of those before 0.96.0, which cannot compact
// when asked; all from 0.80.0 can review.
var codexNoCompact = regexp.MustCompile(`^[^/ ]+/0\.(\d|[1-8]\d|9[0-5])\.`)

// codexTooOld is what the person reads where Codex cannot run the command.
const codexTooOld = "The Codex on this computer is too old for this command. Update Codex, then try again."

// codexCommand is the method and its params for the command a message is.
func codexCommand(thread string, sent *sentMessage) (string, map[string]any) {
	if sent.command == "compact" {
		return "thread/compact/start", map[string]any{"threadId": thread}
	}
	// What follows /review, on its line and the lines after it, is what to look at.
	what := strings.TrimSpace(sent.text)
	if rest, ok := cutFold(what, "/review"); ok && (rest == "" || strings.ContainsRune(" \t\n", rune(rest[0]))) {
		what = strings.TrimSpace(rest)
	}
	if what == "" {
		what = codexReviewAll
	}
	return "review/start", map[string]any{"threadId": thread, "target": map[string]any{"type": "custom", "instructions": what}}
}

// unknownMethod reports whether Codex did not know what it was asked to do.
func unknownMethod(code int, message string) bool {
	return code == -32601 || strings.Contains(message, "unknown variant") || strings.Contains(strings.ToLower(message), "method not found")
}

// cutFold is what follows prefix, in any case.
func cutFold(text, prefix string) (string, bool) {
	if len(text) < len(prefix) || !strings.EqualFold(text[:len(prefix)], prefix) {
		return text, false
	}
	return text[len(prefix):], true
}
