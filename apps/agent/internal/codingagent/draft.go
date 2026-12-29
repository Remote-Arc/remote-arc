package codingagent

import (
	"slices"
	"time"
	"unicode/utf8"
)

// A draft is the sentence an agent is writing, before it has printed the whole.
// It is for the pages that show the conversation at that moment and for nothing
// else: the Relay passes it on to them and keeps none of it, and a page takes it
// away once it has the whole sentence, which comes as a line like every other.
//
//   - Where nobody looks, nothing is sent: the Relay says which runs a page
//     shows (Follow).
//   - Only what the agent says to the person, and what its AI lets see of its
//     thinking where the Relay asks for that too (`thought`): never the input of a
//     tool. A thought is told as it begins, without a word, so that a page can say
//     that the agent thinks.
//   - At most one piece in m.pace (pace.go), of what is new since the last.
//   - The first piece says how many lines came before the sentence, and the last
//     one which line has it whole, so a page knows whether it has all there is
//     between them. The last one goes out before that line does.

// DraftsCapability tells the Relay that this Agent takes `agent_drafts`, the
// runs whose drafts it wants, and sends them.
const DraftsCapability = "agent_session_drafts_v1"

const (
	draftPiece = 8 << 10  // the most one piece carries, in bytes
	draftMost  = 64 << 10 // what comes after that is only in the whole sentence
	noLine     = -1       // no line will have it: the agent began anew
)

// Draft is one piece. Those of a draft are numbered from 0, so whoever misses
// one can tell, and waits for the whole sentence.
type Draft struct {
	Type    string `json:"type"`
	Session string `json:"session"`
	Tag     string `json:"tag"`
	Turn    int    `json:"turn,omitempty"` // the Relay's count, when it gave one
	Draft   int    `json:"draft"`          // which one of the session
	Piece   int    `json:"piece"`
	Text    string `json:"text"`
	Thought bool   `json:"thought,omitempty"` // with every piece of one
	After   *int   `json:"after,omitempty"`   // with the first piece: how many lines came before
	Line    *int   `json:"line,omitempty"`    // with the last piece: the line that has it whole, or noLine
}

// draft is what one session is writing now.
type draft struct {
	followed bool // a page shows this run
	thoughts bool // and what it thinks
	thought  bool // it is one
	number   int
	text     string
	open     bool    // it is being written
	begun    bool    // with the line just heard
	after    int     // how many lines came before
	lines    int     // how many lines there are, but for those of the line just heard
	full     bool    // too long to go on with
	printed  bool    // the line just heard has it whole
	sent     int     // how much of text went out
	pieces   int     // in so many pieces
	ends     []Draft // last pieces that did not go out yet
	timed    bool    // the next piece waits for its time
	sentAt   time.Time
}

// begin is a new sentence, or a thought. If the one before was not over, no line
// will have it.
func (d *draft) begin(thought bool) {
	d.end(noLine)
	d.open, d.begun, d.full, d.text, d.thought = true, true, false, "", thought
	d.anew()
}

// anew numbers what is written as another draft, to be sent from its beginning.
func (d *draft) anew() {
	d.number++
	d.sent, d.pieces = 0, 0
}

func (d *draft) write(text string) {
	d.full = d.full || len(d.text)+len(text) > draftMost
	if d.open && !d.full {
		d.text += text
	}
}

// end is where it is whole. Pages hear of it when they had a piece of it.
func (d *draft) end(line int) {
	if d.open && d.pieces > 0 {
		d.ends = append(d.ends, Draft{Draft: d.number, Piece: d.pieces, Thought: d.thought, Line: &line})
	}
	d.open, d.text = false, ""
}

// kept hears how many lines there are, with those of the line just heard.
func (d *draft) kept(lines int) {
	if d.printed {
		d.end(lines - 1)
	}
	if d.begun {
		d.after = lines
	}
	d.begun, d.printed, d.lines = false, false, lines
}

// follow hears whether a page shows the run, and what it thinks. One that begins to
// in the middle of a sentence gets it from its beginning.
func (d *draft) follow(followed, thoughts bool) {
	if (followed && !d.followed) || (thoughts && !d.thoughts && d.thought) {
		d.anew()
	}
	if d.followed, d.thoughts = followed, thoughts; !followed {
		d.ends = nil
	}
}

func (d *draft) waits() bool {
	return d.followed && (len(d.ends) > 0 || d.has())
}

// has reports whether there is more of it to send. Of a thought the first piece says
// only that it began.
func (d *draft) has() bool {
	return d.open && (!d.thought || d.thoughts) && (d.sent < len(d.text) || (d.thought && d.pieces == 0))
}

func (d *draft) takeEnds() []Draft {
	ends := d.ends
	d.ends = nil
	return ends
}

// next is what goes out now.
func (d *draft) next() []Draft {
	out := d.takeEnds()
	if !d.has() {
		return out
	}
	to := min(d.sent+draftPiece, len(d.text))
	for to < len(d.text) && !utf8.RuneStart(d.text[to]) {
		to--
	}
	piece := Draft{Draft: d.number, Piece: d.pieces, Thought: d.thought, Text: d.text[d.sent:to]}
	if after := d.after; d.pieces == 0 {
		piece.After = &after
	}
	out = append(out, piece)
	d.sent, d.pieces = to, d.pieces+1
	return out
}

// Followed are the runs a page shows, and those of them of which it shows the
// thoughts.
type Followed struct{ Runs, Thoughts []string }

// Follow says which runs a page shows now. Only what they write is sent as it is
// written. It never waits: the sessions see it at their next line.
func (m *Manager) Follow(runs, thoughts []string) {
	if m != nil {
		m.follows.Store(&Followed{runs, thoughts})
	}
}

func (m *Manager) followed(tag string) (run, thoughts bool) {
	now := m.follows.Load()
	return now != nil && slices.Contains(now.Runs, tag), now != nil && slices.Contains(now.Thoughts, tag)
}

// draftLocked sees to it that what was just written goes out: at once after a
// pause, else when its time has come.
func (m *Manager) draftLocked(s *session) {
	d := &s.activity.draft
	d.follow(m.followed(s.tag))
	if d.timed || !d.waits() {
		return
	}
	d.timed = true
	time.AfterFunc(m.untilDraftLocked(s), func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		d.timed = false
		m.dueLocked(s)
		m.draftLocked(s) // when it was more than one piece carries
	})
}

func (m *Manager) untilDraftLocked(s *session) time.Duration {
	return max(pushFirst, m.pace-time.Since(s.activity.draft.sentAt))
}

func (m *Manager) dueLocked(s *session) {
	d := &s.activity.draft
	if d.follow(m.followed(s.tag)); d.waits() {
		m.sendDraftsLocked(s, d.next())
		d.sentAt = time.Now()
	}
}

// sendDraftsLocked keeps their order. A full queue drops one, and the pages wait
// for the whole sentence.
func (m *Manager) sendDraftsLocked(s *session, pieces []Draft) {
	for _, piece := range pieces {
		piece.Type, piece.Session, piece.Tag, piece.Turn = "agent_session_draft", s.id, s.tag, s.activity.turn
		select {
		case m.events <- Event{Draft: &piece}:
		default:
		}
	}
}
