package execution

import (
	"context"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Some tests hold up the start or the stop of a command, as a busy computer does.
// A test that then waits for what it holds up itself would take the time of the
// whole package with it, so everything here ends by itself, with a failure.
const heldTooLong = 30 * time.Second

// holdUp is something a test holds up: hold returns once it calls release, or by itself
// after heldTooLong, which fails the test.
func holdUp(t *testing.T, what string) (hold, release func()) {
	t.Helper()
	free := make(chan struct{})
	release = sync.OnceFunc(func() { close(free) })
	t.Cleanup(release)
	return func() {
		select {
		case <-free:
		case <-time.After(heldTooLong):
			t.Errorf("%s was held up for %s and goes on: this test waits for what it holds up itself", what, heldTooLong)
			release()
		}
	}, release
}

// await is what c brings. It fails the test when that takes too long.
func await[T any](t *testing.T, what string, c <-chan T) (value T) {
	t.Helper()
	select {
	case value = <-c:
	case <-time.After(heldTooLong + 10*time.Second): // after holdUp has said why
		t.Fatalf("%s: nothing after %s", what, heldTooLong+10*time.Second)
	}
	return value
}

// awaitClosing returns once Close has begun.
func awaitClosing(t *testing.T, p *Processes) {
	t.Helper()
	begun := make(chan struct{})
	go func() {
		defer close(begun)
		for end := time.Now().Add(heldTooLong); time.Now().Before(end); time.Sleep(time.Millisecond) {
			p.mu.Lock()
			closed := p.closed
			p.mu.Unlock()
			if closed {
				return
			}
		}
		t.Error("Close never began")
	}()
	await(t, "the start of Close", begun)
}

// holdNextLaunch keeps the next command in the system call that starts it, as
// Windows does while antivirus looks at a program. reached closes once it is
// there, and release lets it go.
func holdNextLaunch(t *testing.T) (reached <-chan struct{}, release func()) {
	t.Helper()
	at := make(chan struct{})
	hold, release := holdUp(t, "the start of a command")
	usual := startCommand
	var taken atomic.Bool
	startCommand = func(cmd *exec.Cmd) error {
		if taken.CompareAndSwap(false, true) {
			close(at)
			hold()
		}
		return usual(cmd)
	}
	t.Cleanup(func() { startCommand = usual })
	return at, release
}

// holdStop keeps commands from stopping until release. Call it before the test
// makes what it closes in a Cleanup: that begins every stop before this is undone.
func holdStop(t *testing.T) (release func()) {
	t.Helper()
	usual := stopTree
	var stopping sync.RWMutex
	t.Cleanup(func() { // A command has ended a moment before its stop returns.
		stopping.Lock()
		defer stopping.Unlock()
		stopTree = usual
	})
	hold, release := holdUp(t, "the stop of a command")
	stopTree = func(cmd *exec.Cmd) {
		stopping.RLock()
		defer stopping.RUnlock()
		hold()
		usual(cmd)
	}
	return release
}

// startedCall is a call whose time only runs once its command is up.
type startedCall struct {
	context.Context
	left     time.Duration
	mu       sync.Mutex
	up       bool
	deadline time.Time
}

// Deadline counts from the first look at it after the command is up, so no pause
// of a slow computer comes in between.
func (c *startedCall) Deadline() (time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.up && c.deadline.IsZero() {
		c.deadline = time.Now().Add(c.left)
	}
	return c.deadline, !c.deadline.IsZero()
}

// callOnceUp is a call that has left of its time when its command is up: the system
// takes as long as it likes to start one, so a deadline set before says nothing about
// what is left then.
func callOnceUp(t *testing.T, left time.Duration, up func(*exec.Cmd) bool) *startedCall {
	t.Helper()
	call, usual := &startedCall{Context: context.Background(), left: left}, startCommand
	startCommand = func(cmd *exec.Cmd) error {
		if err := usual(cmd); err != nil {
			return err
		}
		for end := time.Now().Add(heldTooLong); !up(cmd); time.Sleep(5 * time.Millisecond) {
			if time.Now().After(end) {
				t.Errorf("the command was not up after %s", heldTooLong)
				break
			}
		}
		call.mu.Lock()
		call.up = true
		call.mu.Unlock()
		return nil
	}
	t.Cleanup(func() { startCommand = usual })
	return call
}
