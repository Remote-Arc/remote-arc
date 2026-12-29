package codingagent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// The Relay gets the lines a program prints as they are. Some come by the thousand in
// one turn: a text word by word, a command's whole output again with each new line of
// it. The Relay reads and stores each line, and this Agent keeps only the last
// maxLines for one that missed a push. So the Relay names those updates (acpWords):
//
//   - A text that comes in pieces is one line, in the shape of its first piece. A page
//     that shows the conversation sees it as it is written (draft.go).
//   - Of what comes again and again, a line goes out when something new is said by it.
//     What changed in the quiet parts goes with the next, or at the end of the turn.
//
// Without names, every line goes out.

// acpLongest is the longest text in a line where the Relay does not say.
const acpLongest = 64 << 10

type acpLines struct {
	words  *acpWords
	draft  *draft
	thread string
	silent bool // the old conversation is told again

	text *acpText
	said map[string]acpFields // of each thing that comes again: how it is
	held map[string]acpUpdate // and what the Relay has not been told of it
	keys []string             // of held, in the order they came
}

type acpFields = map[string]json.RawMessage

// acpText is a text whose pieces are put together.
type acpText struct {
	key   string
	own   bool           // of the conversation itself, which a page follows
	line  map[string]any // the first piece
	words strings.Builder
}

// acpUpdate is what a `session/update` says.
type acpUpdate struct {
	session, kind string
	raw           json.RawMessage
	fields        acpFields
}

func newACPLines(words *acpWords, d *draft) acpLines {
	return acpLines{words: words, draft: d, said: map[string]acpFields{}, held: map[string]acpUpdate{}}
}

func readACPUpdate(params json.RawMessage) (update acpUpdate, ok bool) {
	var said struct {
		Session string          `json:"sessionId"`
		Update  json.RawMessage `json:"update"`
	}
	if json.Unmarshal(params, &said) != nil || json.Unmarshal(said.Update, &update.fields) != nil {
		return update, false
	}
	update.session, update.raw = said.Session, said.Update
	return update, json.Unmarshal(update.fields["sessionUpdate"], &update.kind) == nil
}

func (u acpUpdate) line() string {
	return string(plainJSON(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": u.session, "update": u.fields}}))
}

// Each of these takes the lines that go out before, and returns them with its own.

// pass lets a line out as it is, after the text before it.
func (l *acpLines) pass(lines []string, line string) []string {
	return append(l.written(lines), l.short(line))
}

// over is pass for the last line of a turn: nothing is held back after it.
func (l *acpLines) over(lines []string, line string) []string {
	return append(l.left(lines), l.short(line))
}

// left is what was held back.
func (l *acpLines) left(lines []string) []string {
	lines = l.written(lines)
	for _, key := range l.keys {
		lines = append(lines, l.short(l.held[key].line()))
	}
	clear(l.said)
	clear(l.held)
	l.keys = nil
	return lines
}

// heard is what goes out for an update.
func (l *acpLines) heard(lines []string, line string, update acpUpdate) []string {
	if l.dropped(update.kind) {
		return lines
	}
	if kind := l.words.Text[update.kind]; kind != "" {
		var content struct{ Type, Text string }
		if json.Unmarshal(update.fields["content"], &content) == nil && content.Type == "text" {
			return l.piece(lines, line, update, content.Text, kind == "thought")
		}
	}
	if how, ok := l.words.Latest[update.kind]; ok {
		if line = l.newest(line, update, how); line == "" {
			return lines
		}
	}
	return l.pass(lines, line)
}

func (l *acpLines) dropped(name string) bool {
	return slices.ContainsFunc(l.words.Drop, func(drop string) bool {
		begins, all := strings.CutSuffix(drop, "*")
		return name == drop || all && begins != "" && strings.HasPrefix(name, begins)
	})
}

// piece adds to the text that is being written, or begins one.
func (l *acpLines) piece(lines []string, line string, update acpUpdate, words string, thought bool) []string {
	key := update.key("messageId")
	if l.text != nil && (l.text.key != key || l.text.words.Len()+len(words) > l.longest()) {
		lines = l.written(lines)
	}
	if l.text == nil {
		l.text = &acpText{key: key, own: update.session == l.thread, line: wholeJSON(line)}
		if l.text.own {
			l.draft.begin(thought)
		}
	}
	l.text.words.WriteString(words)
	if l.text.own {
		l.draft.write(words)
	}
	return lines
}

// written ends the text that is being written, if there is one.
func (l *acpLines) written(lines []string) []string {
	text := l.text
	if text == nil {
		return lines
	}
	l.text = nil
	if text.own {
		l.draft.end(l.draft.lines + len(lines))
	}
	params, _ := text.line["params"].(map[string]any)
	update, _ := params["update"].(map[string]any)
	content, _ := update["content"].(map[string]any)
	content["text"] = text.words.String()
	return append(lines, l.short(string(plainJSON(text.line))))
}

// newest is the line for an update of something that comes again, or "" where it
// waits or says nothing new.
func (l *acpLines) newest(line string, update acpUpdate, how acpLatest) string {
	key := update.key(how.By)
	if l.said[key] == nil {
		l.said[key] = acpFields{}
	}
	changed, news := false, false
	for name, value := range update.fields {
		if name == "_meta" || bytes.Equal(l.said[key][name], value) {
			continue
		}
		l.said[key][name], changed = value, true
		news = news || !slices.Contains(how.Quiet, name) && !slices.Contains(how.Quiet, "*")
	}
	held, waits := l.held[key]
	switch {
	case !changed:
		return ""
	case waits:
		maps.Copy(held.fields, update.fields)
	case news:
		return line
	default:
		l.held[key], l.keys = update, append(l.keys, key)
	}
	if !news {
		return ""
	}
	delete(l.held, key)
	l.keys = slices.DeleteFunc(l.keys, func(one string) bool { return one == key })
	return held.line()
}

func (u acpUpdate) key(by string) string {
	return u.session + " " + u.kind + " " + string(u.fields[by])
}

func (l *acpLines) longest() int {
	if l.words.Longest <= 0 {
		return acpLongest
	}
	return max(l.words.Longest, 1<<10)
}

// short cuts the texts of a line that are too long, such as a whole file.
func (l *acpLines) short(line string) string {
	most := l.longest()
	if len(line) <= most {
		return line
	}
	value := wholeJSON(line)
	if value == nil {
		return line
	}
	return string(plainJSON(cutTexts(value, most)))
}

func cutTexts(value any, most int) any {
	switch value := value.(type) {
	case string:
		if len(value) <= most {
			return value
		}
		at := most
		for !utf8.RuneStart(value[at]) {
			at--
		}
		return fmt.Sprintf("%s\n[%d more bytes]", value[:at], len(value)-at)
	case []any:
		for i := range value {
			value[i] = cutTexts(value[i], most)
		}
	case map[string]any:
		for name := range value {
			value[name] = cutTexts(value[name], most)
		}
	}
	return value
}

// wholeJSON reads a line with its numbers as they are written.
func wholeJSON(line string) (value map[string]any) {
	decoder := json.NewDecoder(strings.NewReader(line))
	decoder.UseNumber()
	_ = decoder.Decode(&value)
	return value
}
