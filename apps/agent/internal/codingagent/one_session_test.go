package codingagent

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

// The Agent ends what it holds if it cannot do so itself (lifeline). A session is
// held from its start to its end, and no longer.
func TestASessionIsHeldWhileItRuns(t *testing.T) {
	c := newComputer(t, 5)
	var mu sync.Mutex
	held := map[string]int{}
	c.Hold = func(name string, pid int) func() {
		mu.Lock()
		defer mu.Unlock()
		held[name] = pid
		return func() { mu.Lock(); defer mu.Unlock(); delete(held, name) }
	}
	holds := func(name string) int { mu.Lock(); defer mu.Unlock(); return held[name] }
	id := c.opened("work")
	if pid := holds(id); pid == 0 || pid != c.session(id).cmd.Process.Pid {
		t.Fatalf("%d is held", pid)
	}
	c.StopAll()
	<-c.session(id).gone
	for limit := time.Now().Add(10 * time.Second); holds(id) != 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatal("it is held after its end")
		}
	}
}

// Two sessions of one run would work in the same folder.
func TestARunHasOneSession(t *testing.T) {
	c := newComputer(t, 2)
	same := map[string]any{"tag": "ar_0123456789ab"}
	other := c.opened("work")
	old, err := c.open("ask", same)
	if err != nil {
		t.Fatal(err)
	}
	c.settled(old, "ask", 1)
	if out, err := c.Call("agent_session_input", map[string]any{"session": old, "message": "blue", "message_id": blueID}, c.policy); err != nil {
		t.Fatal(out, err)
	}
	// One that cannot be opened takes nothing away.
	if _, err := c.open("work", same, map[string]any{"mode": "no such mode"}); err == nil {
		t.Fatal("a mode nobody knows")
	}
	c.runs("after a refusal", other, old)

	// It is at work, as all here are, and goes all the same.
	next, err := c.open("work", same)
	if err != nil {
		t.Fatal(err)
	}
	c.runs("one for each run", other, next)
	// The new one starts once the old one is gone, which is a moment before the
	// old one has said so. Until then it counts as running.
	var read any
	for limit := time.Now().Add(10 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		if read, err = c.Call("agent_session_read", map[string]any{"session": old}, c.policy); err != nil {
			t.Fatal(err)
		}
		if read.(map[string]any)["running"] == false {
			break
		}
		if time.Now().After(limit) {
			t.Fatalf("it runs on: %v", read)
		}
	}
	if lines := read.(map[string]any)["lines"].([]string); !strings.Contains(lines[len(lines)-1], `"state":"untaken"`) {
		t.Fatalf("what it did not read is not named: %q", lines)
	}
	if found, err := c.Call("agent_session_read", map[string]any{"tag": "ar_0123456789ab"}, c.policy); err != nil || found.(map[string]any)["session"] != next {
		t.Fatalf("%v %v", found, err)
	}
}

// Two starts for one run at the same time leave one session as well.
func TestTwoStartsAtOnceLeaveOneSession(t *testing.T) {
	c := newComputer(t, 5)
	first, err := c.makeRoom(c.policy, "ar_0123456789ab")
	if err != nil {
		t.Fatal(err)
	}
	next, err := c.open("work", map[string]any{"tag": "ar_0123456789ab"})
	if err != nil {
		t.Fatal(err)
	}
	process := exec.Command(os.Args[0], "-test.run=TestHelperBusyClaude")
	process.Env = append(os.Environ(), "FAKE_BUSY_CLAUDE=1")
	in, _ := process.StdinPipe()
	defer in.Close()
	prepare(process)
	if err := process.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { terminateTree(process); _ = process.Wait() }()
	late := &session{id: "as_late", tag: "ar_0123456789ab", cmd: process, gone: make(chan struct{})}
	first(late)
	select {
	case <-c.session(next).gone:
	case <-time.After(10 * time.Second):
		t.Fatal("both run on")
	}
	late.exited = true
	close(late.gone)
}
