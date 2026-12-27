package codingagent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// Lines as Claude Code 2.1.358 prints them, without what nobody here reads.
const (
	lineInit     = `{"type":"system","subtype":"init","cwd":"/work"}`
	lineRunning  = `{"type":"system","subtype":"session_state_changed","state":"running"}`
	lineAsks     = `{"type":"system","subtype":"session_state_changed","state":"requires_action"}`
	lineIdle     = `{"type":"system","subtype":"session_state_changed","state":"idle"}`
	lineResult   = `{"is_error":false,"num_turns":1,"subtype":"success","result":"done","type":"result"}`
	lineStopped  = `{"is_error":true,"num_turns":2,"subtype":"error_during_execution","type":"result"}`
	lineQuestion = `{"type":"control_request","request_id":"req-1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"npm test"},"tool_use_id":"tu-1"}}`
	lineTasks    = `{"type":"system","subtype":"background_tasks_changed","tasks":[{"task_id":"b1","task_type":"local_bash"}]}`
	lineNoTasks  = `{"type":"system","subtype":"background_tasks_changed","tasks":[]}`
	lineTask     = `{"type":"system","subtype":"task_started","task_id":"b1","task_type":"local_bash"}`
	lineTaskOver = `{"type":"system","subtype":"task_notification","task_id":"b1","status":"completed"}`
	lineTaskGone = `{"type":"system","subtype":"task_updated","task_id":"b1","patch":{"status":"killed"}}`
	lineTaskOn   = `{"type":"system","subtype":"task_updated","task_id":"b1","patch":{"status":"running"}}`
	lineQueued   = `{"type":"command_lifecycle","command_uuid":"m-1","state":"queued"}`
	lineStarted  = `{"type":"command_lifecycle","command_uuid":"m-1","state":"started"}`
	lineReply    = `{"type":"assistant","message":{"content":[{"type":"text","text":"done"}]}}`
	// Words of its state inside a tool call are not its state.
	lineQuotes = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Write","input":{"type":"result","subtype":"success","state":"system"}}]}}`
	message    = "message" // the person's or the Relay's, written to it
)

func TestASessionIsFreeOnlyWhenNothingWouldBeLost(t *testing.T) {
	first := []string{message, lineRunning, lineInit}
	old := []string{message, lineInit} // a Claude Code that does not say its state
	for _, c := range []struct {
		name  string
		lines []string
		quiet time.Duration
		free  bool
	}{
		{"it has just been opened", []string{message}, time.Hour, false},
		{"it works", first, time.Hour, false},
		{"its turn is over", append(first, lineReply, lineResult, lineIdle), settleFor, true},
		{"its turn was over a moment ago", append(first, lineReply, lineResult, lineIdle), settleFor - time.Millisecond, false},
		{"it says result before idle", append(first, lineReply, lineResult), time.Hour, false},
		{"it waits for the person", append(first, lineAsks, lineQuestion), 24 * time.Hour, false},
		{"it was stopped by the person", append(first, lineAsks, lineQuestion, lineRunning, lineStopped, lineIdle), settleFor, true},
		{"it works on its second message", append(first, lineResult, lineIdle, message, lineRunning), time.Hour, false},
		{"its second message is on the way", append(first, lineResult, lineIdle, message), settleFor, false},
		// One it read during a turn became part of that turn.
		{"a message joined its turn", append(first, message, lineResult, lineIdle), takenUpWithin, true},
		{"a message may still start a turn", append(first, message, lineResult, lineIdle), takenUpWithin - time.Millisecond, false},
		{"a command runs in the background", append(first, lineTasks, lineTask, lineResult, lineIdle), 24 * time.Hour, false},
		{"that command is over", append(first, lineTasks, lineTask, lineResult, lineIdle, lineTaskOver, lineNoTasks, lineRunning, lineInit, lineResult, lineIdle), settleFor, true},
		{"its task still runs", append(first, lineTask, lineTaskOn, lineResult, lineIdle), time.Hour, false},
		{"its task was ended", append(first, lineTask, lineTaskGone, lineResult, lineIdle), settleFor, true},
		{"it quotes such lines", append(first, lineQuotes), time.Hour, false},
		// It says itself what became of a message, so nothing is waited for.
		{"it says that it read a message in its turn", append(first, message, lineQueued, lineStarted, lineResult, lineIdle), settleFor, true},
		{"it says that a message still waits", append(first, message, lineQueued, lineResult, lineIdle), takenUpWithin - time.Millisecond, false},

		{"old: it works", old, time.Hour, false},
		{"old: it quotes such lines", append(old, lineQuotes), time.Hour, false},
		{"old: its turn is over", append(old, lineReply, lineResult), settleFor, true},
		{"old: it waits for the person", append(old, lineQuestion), 24 * time.Hour, false},
		{"old: a command runs in the background", append(old, lineTask, lineResult), 24 * time.Hour, false},
		{"old: its next turn began", append(old, message, lineResult, lineInit), time.Hour, false},
	} {
		var a activity
		for _, line := range c.lines {
			if line == message {
				a.messages = append(a.messages, &sentMessage{id: fmt.Sprintf("m-%d", len(a.messages)), written: true})
			} else if own := a.saw(line); own != (strings.Contains(line, "session_state_changed") || strings.Contains(line, "command_lifecycle")) {
				t.Errorf("%s: kept from the Relay: %v for %s", c.name, own, line)
			}
		}
		if got := a.free(c.quiet); got != c.free {
			t.Errorf("%s: free %v, want %v", c.name, got, c.free)
		}
	}
}

// TestHelperBusyClaude stands in for a Claude Code that does as its message
// says: "reply", "work" (and never end), "ask", or "leave" a command running.
func TestHelperBusyClaude(t *testing.T) {
	if os.Getenv("FAKE_BUSY_CLAUDE") != "1" {
		return
	}
	say := func(lines ...string) { fmt.Println(strings.Join(lines, "\n")) }
	if os.Getenv(sessionStateEnv) != "1" {
		os.Exit(9) // nobody asked for its state
	}
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var line struct {
			Type    string
			Message struct{ Content string }
		}
		json.Unmarshal(in.Bytes(), &line)
		if line.Type != "user" {
			continue
		}
		say(lineRunning, lineInit)
		switch line.Message.Content {
		case "reply":
			say(lineReply, lineResult, lineIdle)
		case "work":
			say(lineReply)
		case "ask":
			say(lineAsks, lineQuestion)
		case "leave":
			say(lineTasks, lineTask, lineResult, lineIdle)
		}
	}
	os.Exit(0)
}

// computer is a Manager whose clock the test moves, and which keeps at most
// `limit` sessions.
type computer struct {
	*Manager
	t      *testing.T
	policy protocol.Policy
	clock  sync.Mutex
	now    time.Time
	tags   atomic.Int64
}

func newComputer(t *testing.T, limit int) *computer {
	root := t.TempDir()
	c := &computer{Manager: New(), t: t, now: time.Unix(1_800_000_000, 0),
		policy: protocol.Policy{WorkspaceRoots: []string{root}, BackgroundTaskLimit: limit}}
	c.Now = func() time.Time { c.clock.Lock(); defer c.clock.Unlock(); return c.now }
	c.Command = func(string, ...string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=TestHelperBusyClaude")
		cmd.Env = append(os.Environ(), "FAKE_BUSY_CLAUDE=1")
		return cmd
	}
	// Wait for all of them, so Windows can remove the folder they ran in.
	t.Cleanup(func() {
		c.StopAll()
		for _, s := range c.sessions {
			<-s.gone
		}
	})
	return c
}

func (c *computer) later(d time.Duration) { c.clock.Lock(); c.now = c.now.Add(d); c.clock.Unlock() }

func (c *computer) open(prompt string, extra ...map[string]any) (string, error) {
	args := map[string]any{"agent": "claude", "tag": fmt.Sprintf("ar_%012x", c.tags.Add(1)), "session_ref": ref, "mode": "acceptEdits",
		"cwd": c.policy.WorkspaceRoots[0], "prompt": prompt, "resume": true}
	for _, more := range extra {
		maps.Copy(args, more)
	}
	started, err := c.Call("agent_session_start", args, c.policy)
	if err != nil {
		return "", err
	}
	return started.(map[string]any)["session"].(string), nil
}

// opened starts a session that has done what its message says a minute ago.
func (c *computer) opened(prompt string) string {
	c.t.Helper()
	id, err := c.open(prompt)
	if err != nil {
		c.t.Fatalf("%s: %v", prompt, err)
	}
	c.settled(id, prompt, 1)
	return id
}

// settled waits until the session did what `times` messages like this one say,
// and lets a minute pass.
func (c *computer) settled(id, prompt string, times int) {
	c.t.Helper()
	last := map[string]string{"reply": lineResult, "work": lineReply, "ask": lineQuestion, "leave": lineResult}[prompt]
	s := c.session(id)
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(5 * time.Millisecond) {
		s.mu.Lock()
		said := 0
		for _, line := range s.lines {
			if line == last {
				said++
			}
		}
		// The line that says it is idle comes last and is not kept.
		done := said == times && s.activity.idle == (last == lineResult)
		s.mu.Unlock()
		if done {
			break
		}
		select {
		case <-s.gone:
			c.t.Fatalf("%s ended with %d: %q", prompt, s.exitCode, s.lines)
		default:
		}
		if time.Now().After(deadline) {
			c.t.Fatalf("%s did not get to %s: %+v", prompt, last, s.lines)
		}
	}
	c.later(time.Minute)
}

func (c *computer) session(id string) *session {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.sessions[id]
}

func (c *computer) running() (ids []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, s := range c.sessions {
		select {
		case <-s.gone:
		default:
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func (c *computer) runs(what string, want ...string) {
	c.t.Helper()
	slices.Sort(want)
	if got := c.running(); !slices.Equal(got, want) {
		c.t.Fatalf("%s: %v run, want %v", what, got, want)
	}
}

// A full computer makes room by ending the session that was idle the longest.
// One that works, waits for the person or left a command running is never
// ended, however long it is quiet.
func TestAFullComputerEndsTheSessionIdleTheLongest(t *testing.T) {
	c := newComputer(t, 5)
	work, ask, leave := c.opened("work"), c.opened("ask"), c.opened("leave")
	older, newer := c.opened("reply"), c.opened("reply")
	c.runs("up to the limit", work, ask, leave, older, newer)

	// The older one is used again, so the other was idle longer.
	if _, err := c.Call("agent_session_input", map[string]any{"session": older, "message": "reply"}, c.policy); err != nil {
		t.Fatal(err)
	}
	c.settled(older, "reply", 2)
	next := c.opened("work")
	c.runs("one more", work, ask, leave, older, next)

	// The Relay hears that it ended, with every line it printed, and a message
	// to it says so too: the Relay then opens a session that goes on with it.
	timeout := time.After(time.Minute)
	for heard := false; !heard; {
		select {
		case e := <-c.Events():
			if slices.ContainsFunc(e.Lines, func(line string) bool { return strings.Contains(line, "session_state_changed") }) {
				t.Fatalf("the Relay was sent the state that only this Agent asked for: %q", e.Lines)
			}
			if heard = e.Exited; heard && e.Session != newer {
				t.Fatalf("the Relay heard that %s ended, want %s", e.Session, newer)
			}
		case <-timeout:
			t.Fatal("the Relay did not hear of the end")
		}
	}
	if _, err := c.Call("agent_session_input", map[string]any{"session": newer, "message": "reply"}, c.policy); err == nil || !strings.HasPrefix(err.Error(), "AGENT_SESSION_ENDED") {
		t.Fatalf("a message to the ended session: %v", err)
	}
	read, err := c.Call("agent_session_read", map[string]any{"session": newer}, c.policy)
	if err != nil || !contains(read.(map[string]any)["lines"].([]string), lineResult) {
		t.Fatalf("its last reply can no longer be read: %v %v", read, err)
	}

	// The last idle one goes as well. Then nothing can, a day later either.
	last := c.opened("work")
	c.runs("a second one more", work, ask, leave, next, last)
	c.later(time.Hour) // under the two hours after which a silent session is stopped
	if _, err := c.open("work"); err == nil || !strings.HasPrefix(err.Error(), "BACKGROUND_TASK_LIMIT:") {
		t.Fatalf("a computer full of work took one more: %v", err)
	}
	c.runs("after a refusal", work, ask, leave, next, last)
}

// A session that waits for something, such as another agent's answer or a
// reminder, is the last to make room, and only as long as it waits.
func TestASessionTheRelayKeepsOpenIsTheLastToMakeRoom(t *testing.T) {
	c := newComputer(t, 3)
	keep := func(id string, keep bool) {
		t.Helper()
		if _, err := c.Call("agent_session_input", map[string]any{"session": id, "keep_open": keep}, c.policy); err != nil {
			t.Fatal(err)
		}
	}
	waits, err := c.open("reply", map[string]any{"keep_open": true})
	if err != nil {
		t.Fatal(err)
	}
	c.settled(waits, "reply", 1)
	later, plain := c.opened("reply"), c.opened("reply")
	keep(later, true) // it began to wait after it was opened
	first := c.opened("work")
	c.runs("the only one that waits for nothing goes", waits, later, first)

	// Its wait is over. It was used later than the other, but that one waits still.
	keep(later, false)
	second := c.opened("work")
	c.runs("one that no longer waits goes", waits, first, second)

	// With no other left it goes too: the next message opens it again.
	third := c.opened("work")
	c.runs("the last one", first, second, third)
	for _, gone := range []string{plain, later, waits} {
		if _, err := c.Call("agent_session_input", map[string]any{"session": gone, "keep_open": true}, c.policy); err == nil || !strings.HasPrefix(err.Error(), "AGENT_SESSION_ENDED") {
			t.Fatalf("the Relay is not told that %s ended: %v", gone, err)
		}
	}
}

// From the moment a session is chosen no message goes to it, although its
// process may still take one: the message would be lost with it.
func TestNoMessageReachesASessionThatIsBeingEnded(t *testing.T) {
	m := New()
	in, out := io.Pipe()
	defer in.Close()
	go io.Copy(io.Discard, in)
	s := &session{lastActive: m.Now().Add(-time.Minute), stdin: out, activity: activity{idle: true}}
	s.speaker = &claudeCode{a: &s.activity, id: s.id}
	if !s.endIfFree(m.Now()) || s.endIfFree(m.Now()) {
		t.Fatal("an idle session is chosen once")
	}
	if _, err := m.say(s, incoming{text: "hello"}); err == nil || !strings.HasPrefix(err.Error(), "AGENT_SESSION_ENDED") {
		t.Fatalf("a message to a session that is being ended: %v", err)
	}

	// The other way round: a message that is on its way keeps the session.
	s.ending = false
	if _, err := m.say(s, incoming{text: "hello"}); err != nil || s.endIfFree(m.Now().Add(2*settleFor)) {
		t.Fatalf("a session with a message on its way was chosen (%v)", err)
	}
}

// Nothing is ended for a session that cannot start.
func TestARefusedStartEndsNoSession(t *testing.T) {
	c := newComputer(t, 1)
	idle := c.opened("reply")
	for name, change := range map[string]map[string]any{
		"a model that is not one":       {"model": "a b"},
		"an account that is not one":    {"account": "../x"},
		"a desktop that is not ours":    {"desktop": map[string]any{"url": "https://x.example/", "token": "t"}},
		"a folder outside its own ones": {"cwd": os.TempDir()},
	} {
		args := map[string]any{"agent": "claude", "tag": "ar_0123456789ab", "session_ref": ref, "mode": "acceptEdits",
			"cwd": c.policy.WorkspaceRoots[0], "prompt": "work"}
		for key, value := range change {
			args[key] = value
		}
		if _, err := c.Call("agent_session_start", args, c.policy); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	c.runs("after four refusals", idle)

	// One that this computer cannot run gives its place back.
	real := c.Command
	c.Command = func(string, ...string) *exec.Cmd { return exec.Command(c.policy.WorkspaceRoots[0] + "/no-such-claude") }
	if _, err := c.open("work"); err == nil || !strings.HasPrefix(err.Error(), "Claude Code did not start") {
		t.Fatalf("a Claude Code that is not there: %v", err)
	}
	c.Command = real
	work := c.opened("work")
	c.runs("after it", work)

	// Nor when ending every idle one would not be enough.
	c.policy.BackgroundTaskLimit = 3
	idle, other := c.opened("reply"), c.opened("reply")
	c.policy.BackgroundTaskLimit = 1
	if _, err := c.open("work"); err == nil || !strings.HasPrefix(err.Error(), "BACKGROUND_TASK_LIMIT:") {
		t.Fatalf("over a lower limit: %v", err)
	}
	c.runs("over a lower limit", work, idle, other)
	if _, err := c.Call("agent_session_input", map[string]any{"session": idle, "message": "reply"}, c.policy); err != nil {
		t.Fatalf("a message to a session that was kept: %v", err)
	}
}

// Starts that arrive together are counted together.
func TestStartsAtOnceStayWithinTheLimit(t *testing.T) {
	c := newComputer(t, 3)
	idle := c.opened("reply")
	var starts sync.WaitGroup
	results := make(chan error, 8)
	for range cap(results) {
		starts.Go(func() { _, err := c.open("work"); results <- err })
	}
	starts.Wait()
	close(results)
	opened := 0
	for err := range results {
		if err == nil {
			opened++
		} else if !strings.HasPrefix(err.Error(), "BACKGROUND_TASK_LIMIT:") {
			t.Fatal(err)
		}
	}
	if running := c.running(); opened != 3 || len(running) != 3 || slices.Contains(running, idle) {
		t.Fatalf("%d of 8 opened and %v run, want 3 and not %s", opened, running, idle)
	}
}

// Without a plan's limit a computer keeps twelve.
func TestAComputerKeepsTwelveSessions(t *testing.T) {
	m := New()
	for i := range 11 {
		m.sessions[fmt.Sprint(i)] = &session{id: fmt.Sprint(i), lastActive: time.Now(), gone: make(chan struct{})}
	}
	place, err := m.makeRoom(protocol.Policy{BackgroundTaskLimit: 40}, "ar_ffffffffffff")
	if err != nil {
		t.Fatalf("the twelfth: %v", err)
	}
	if _, err := m.makeRoom(protocol.Policy{}, "ar_ffffffffffff"); err == nil || !strings.Contains(err.Error(), "at most 12 agent sessions") {
		t.Fatalf("the thirteenth, while the twelfth opens: %v", err)
	}
	place(nil)
	if _, err := m.makeRoom(protocol.Policy{}, "ar_ffffffffffff"); err != nil {
		t.Fatalf("after the twelfth did not open: %v", err)
	}
}

// Nobody used it for two hours: that ends an idle session. A test that prints nothing
// and a question that waits for the morning keep theirs, though not for ever.
func TestAQuietSessionAtWorkIsKeptLonger(t *testing.T) {
	c := newComputer(t, 5)
	unused := map[string]bool{}
	sessions := map[string]string{}
	for _, does := range []string{"work", "ask", "leave", "reply"} {
		sessions[does] = c.opened(does)
	}
	for _, at := range []struct {
		quiet time.Duration
		want  map[string]bool
	}{
		{idleLimit, map[string]bool{"work": false, "ask": false, "leave": false, "reply": false}},
		{3 * time.Hour, map[string]bool{"work": false, "ask": false, "leave": false, "reply": true}},
		{busyLimit, map[string]bool{"work": false, "ask": false, "leave": false, "reply": true}},
		{busyLimit + time.Second, map[string]bool{"work": true, "ask": true, "leave": true, "reply": true}},
	} {
		for does, id := range sessions {
			s := c.session(id)
			s.mu.Lock()
			unused[does] = s.unusedLocked(s.lastActive.Add(at.quiet))
			s.mu.Unlock()
		}
		if !maps.Equal(unused, at.want) {
			t.Errorf("quiet for %v: %v are unused, want %v", at.quiet, unused, at.want)
		}
	}
	// And the idle one is what a look ends.
	c.later(3 * time.Hour)
	c.sweep()
	<-c.session(sessions["reply"]).gone
}
