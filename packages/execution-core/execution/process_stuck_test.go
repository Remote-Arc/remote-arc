package execution

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// inTime fails the test when work has not ended after 10 seconds.
func inTime(t *testing.T, what string, work func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); work() }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s is held up", what)
	}
}

// holdNextLaunch keeps the next command in the system call that starts it, as
// Windows does while antivirus looks at a program. reached closes once it is
// there, and release lets it go.
func holdNextLaunch(t *testing.T) (reached <-chan struct{}, release func()) {
	t.Helper()
	usual, at, held := startCommand, make(chan struct{}), make(chan struct{})
	var taken atomic.Bool
	startCommand = func(cmd *exec.Cmd) error {
		if taken.CompareAndSwap(false, true) {
			close(at)
			<-held
		}
		return usual(cmd)
	}
	t.Cleanup(func() { startCommand = usual })
	return at, sync.OnceFunc(func() { close(held) })
}

// A command the system does not let start held the lock of every other: no
// command could start, no status could be read, and the Agent's report on
// itself, which counts them, stopped too.
func TestACommandThatCannotStartHoldsUpNoOther(t *testing.T) {
	p := NewProcesses()
	defer p.Close()
	running, e := p.Background(helper(t, "wait"), "", 60)
	if e != nil {
		t.Fatal(e)
	}
	reached, release := holdNextLaunch(t)
	defer release()
	held := make(chan error, 1)
	go func() { _, e := p.Background("echo held", "", 60); held <- e }()
	<-reached
	inTime(t, "another command", func() {
		if r, e := p.Run(context.Background(), helper(t, "success"), "", 5000); e != nil || r["stdout"] != "hello" {
			t.Errorf("another command: %v %v", r, e)
		}
	})
	inTime(t, "a status", func() {
		if s, e := p.Status(running["process_id"].(string)); e != nil || s["status"] != "running" {
			t.Errorf("status: %v %v", s, e)
		}
	})
	inTime(t, "the count", func() {
		if n := p.BackgroundCount(); n != 2 {
			t.Errorf("%d background commands, want the one running and the one starting", n)
		}
	})
	release()
	if e := <-held; e != nil {
		t.Fatal("the held command never started", e)
	}
	if n := p.BackgroundCount(); n > 2 {
		t.Fatalf("a command that started is counted twice: %d", n)
	}
}

// A place is taken before the command starts, so two quick starts cannot both
// slip under the plan's allowance while one of them is held up.
func TestACommandThatIsStartingHoldsItsPlace(t *testing.T) {
	p := NewProcesses()
	defer p.Close()
	reached, release := holdNextLaunch(t)
	defer release()
	first := make(chan error, 1)
	command := helper(t, "wait")
	go func() {
		_, e := p.BackgroundWithin(context.Background(), command, "", 60, "", 1)
		first <- e
	}()
	<-reached
	if _, e := p.BackgroundWithin(context.Background(), command, "", 60, "", 1); e == nil || !strings.HasPrefix(e.Error(), "BACKGROUND_TASK_LIMIT:") {
		t.Fatalf("a second command under an allowance of one: %v", e)
	}
	release()
	if e := <-first; e != nil {
		t.Fatal(e)
	}
	if n := p.BackgroundCount(); n != 1 {
		t.Fatalf("%d background commands counted, want 1", n)
	}
}

// The Agent keeps a short record of its background commands on disk. While that
// write was held up, by antivirus or a full disk, every other command was too.
func TestARecordThatCannotBeWrittenHoldsUpNoOther(t *testing.T) {
	p := NewWithProcessHistory("managed", t.TempDir(), "device").Processes
	defer p.Close()
	usual, reached, held := writeHistoryFile, make(chan struct{}), make(chan struct{})
	t.Cleanup(func() { writeHistoryFile = usual })
	release := sync.OnceFunc(func() { close(held) })
	defer release()
	var taken atomic.Bool
	writeHistoryFile = func(path string, data []byte, mode os.FileMode, durability string) error {
		if taken.CompareAndSwap(false, true) {
			close(reached)
			<-held
		}
		return usual(path, data, mode, durability)
	}
	started := make(chan error, 1)
	command := helper(t, "wait")
	go func() { _, e := p.Background(command, "", 60); started <- e }()
	<-reached
	inTime(t, "another command", func() {
		if r, e := p.Run(context.Background(), helper(t, "success"), "", 5000); e != nil || r["stdout"] != "hello" {
			t.Errorf("another command: %v %v", r, e)
		}
	})
	inTime(t, "the list", func() {
		if n := len(p.List()); n != 1 || p.ActiveCount() != 1 {
			t.Errorf("%d commands listed and %d active, want the one that started", n, p.ActiveCount())
		}
	})
	release()
	if e := <-started; e != nil {
		t.Fatal(e)
	}
}

func TestAFailedStartGivesItsPlaceBack(t *testing.T) {
	p := NewProcesses()
	defer p.Close()
	if _, e := p.BackgroundWithin(context.Background(), "echo never", t.TempDir()+"/missing", 60, "", 1); e == nil {
		t.Fatal("a command started in a folder that does not exist")
	}
	if active, background := p.ActiveCount(), p.BackgroundCount(); active != 0 || background != 0 {
		t.Fatalf("%d active, %d background after a failed start", active, background)
	}
}

// Its caller was told that the result is unknown and may have started the
// command again, so a start held up before it began does not go on.
func TestACommandDoesNotStartAfterItsCallEnded(t *testing.T) {
	p := NewProcesses()
	defer p.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	usual := startCommand
	defer func() { startCommand = usual }()
	startCommand = func(*exec.Cmd) error { t.Error("the command started"); return errors.New("started") }
	if _, e := p.BackgroundWithin(ctx, "echo never", t.TempDir(), 60, "", 0); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	if _, e := p.Run(ctx, "echo never", "", 1000); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

func TestACommandStartingWhileTheCoreClosesIsStopped(t *testing.T) {
	p := NewProcesses()
	reached, release := holdNextLaunch(t)
	defer release()
	command := helper(t, "wait")
	started := make(chan error, 1)
	go func() { _, e := p.Background(command, "", 60); started <- e }()
	<-reached
	closed := make(chan struct{})
	go func() { defer close(closed); p.Close() }()
	for refused := false; !refused; { // until Close has begun
		p.mu.Lock()
		refused = p.closed
		p.mu.Unlock()
	}
	release()
	<-closed
	if e := <-started; !errors.Is(e, errCoreClosed) {
		t.Fatalf("a command that started while the core closed: %v", e)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, m := range p.items {
		select {
		case <-m.done:
		case <-time.After(10 * time.Second):
			t.Fatal("it is still running")
		}
	}
}

// holdStop keeps the one command a test stops from stopping.
func holdStop(t *testing.T) (release func()) {
	t.Helper()
	usual, held, stopped := stopTree, make(chan struct{}), make(chan struct{})
	stopTree = func(cmd *exec.Cmd) { defer close(stopped); <-held; usual(cmd) }
	t.Cleanup(func() { <-stopped; stopTree = usual })
	return sync.OnceFunc(func() { close(held) })
}

// The Relay waits 5 seconds longer than the time limit. A stop that takes
// longer used to cost the AI the answer and everything the command had printed.
func TestACommandThatDoesNotStopIsReportedInTime(t *testing.T) {
	p := NewProcesses()
	defer p.Close()
	release := holdStop(t)
	defer release()
	const limit = 3 * time.Second
	deadline := time.Now().Add(limit + 5*time.Second)
	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	result, e := p.Run(ctx, helper(t, "wait"), "", int(limit.Milliseconds()))
	if e != nil || time.Until(deadline) <= 0 {
		t.Fatalf("answered %s after the deadline: %v", -time.Until(deadline), e)
	}
	if result["timed_out"] != true || result["status"] != "running" || result["exit_code"] != (*int)(nil) || result["note"] == nil {
		t.Fatalf("a command that is still being stopped: %v", result)
	}
	if out := result["stdout"].(string); !strings.Contains(out, "ready") {
		t.Fatalf("its output so far is missing: %q", out)
	}
	id := result["process_id"].(string)
	if s, e := p.Status(id); e != nil || s["status"] != "running" {
		t.Fatalf("its status: %v %v", s, e)
	}
	release()
	if s, e := p.WaitStatus(context.Background(), id, 20000, ""); e != nil || s["status"] != "exited" {
		t.Fatalf("after it stopped: %v %v", s, e)
	}
}

// With no answer due, the command has ended when its result is given.
func TestACommandWithoutADeadlineIsAwaited(t *testing.T) {
	p := NewProcesses()
	defer p.Close()
	result, e := p.Run(context.Background(), helper(t, "wait"), "", 100)
	if e != nil || result["timed_out"] != true || result["process_id"] != nil {
		t.Fatalf("%v %v", result, e)
	}
	if len(p.List()) != 0 {
		t.Fatal("a finished foreground command stays listed")
	}
}
