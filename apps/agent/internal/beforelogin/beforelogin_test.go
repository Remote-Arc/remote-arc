package beforelogin

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// account is the owner's window server session, as the console reports it.
type account struct {
	mu       sync.Mutex
	signedIn bool
	err      error
	checks   int
}

func (a *account) has() (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checks++
	return a.signedIn, a.err
}

func (a *account) set(signedIn bool) {
	a.mu.Lock()
	a.signedIn = signedIn
	a.mu.Unlock()
}

// agentRuns records the Agent's runs: when each started and whether it was
// still running when its context ended.
type agentRuns struct {
	started  chan struct{}
	stopped  chan time.Time
	runs     atomic.Int32
	quitWith error // the Agent returns by itself with this, at once
	quit     bool
}

func newAgentRuns() *agentRuns {
	return &agentRuns{started: make(chan struct{}, 16), stopped: make(chan time.Time, 16)}
}

func (r *agentRuns) agent(ctx context.Context) error {
	r.runs.Add(1)
	r.started <- struct{}{}
	if r.quit {
		return r.quitWith
	}
	<-ctx.Done()
	r.stopped <- time.Now()
	return ctx.Err()
}

func runner(a *account, r *agentRuns) Runner {
	return Runner{
		HasSession: a.has, Agent: r.agent,
		Poll: 5 * time.Millisecond, Grace: 80 * time.Millisecond, Rest: 5 * time.Millisecond,
	}
}

func wait[T any](t *testing.T, ch chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(3 * time.Second):
		t.Fatal(what)
	}
	var zero T
	return zero
}

func TestTheAgentRunsUntilTheOwnerSignsInAndHandsOver(t *testing.T) {
	a, r := &account{}, newAgentRuns()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- runner(a, r).Run(ctx) }()

	wait(t, r.started, "nobody is signed in: the Agent should run")
	signedIn := time.Now()
	a.set(true)
	stopped := wait(t, r.stopped, "the owner signed in: the Agent should stop")
	if held := stopped.Sub(signedIn); held < 80*time.Millisecond {
		t.Fatalf("the Agent stopped %v after sign-in; it keeps the grace so the sign-in's answer goes out", held)
	}
	// While the owner stays signed in, it does not run again.
	time.Sleep(60 * time.Millisecond)
	if n := r.runs.Load(); n != 1 {
		t.Fatalf("ran %d times while the owner was signed in", n)
	}

	// They sign out: it runs again.
	a.set(false)
	wait(t, r.started, "signed out: the Agent should run again")
	cancel()
	if err := wait(t, done, "Run should end with its context"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run returned %v", err)
	}
	wait(t, r.stopped, "the Agent should stop when Run ends")
}

func TestASignedInOwnerAtBootStartsNothing(t *testing.T) {
	a, r := &account{signedIn: true}, newAgentRuns()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	_ = runner(a, r).Run(ctx)
	if r.runs.Load() != 0 || a.checks < 2 {
		t.Fatalf("ran %d times, checked %d times", r.runs.Load(), a.checks)
	}
}

func TestAnUnreadableConsoleCountsAsSignedIn(t *testing.T) {
	// Never hold the lease from the owner's usual Agent on a guess.
	a, r := &account{err: errors.New("ioreg failed")}, newAgentRuns()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	_ = runner(a, r).Run(ctx)
	if r.runs.Load() != 0 {
		t.Fatalf("ran %d times without knowing who is signed in", r.runs.Load())
	}
}

func TestAnAgentThatEndsByItselfRunsAgainAfterARest(t *testing.T) {
	// Background recovery is off: the Agent returns at once, and the loop
	// waits between tries instead of spinning.
	a, r := &account{}, newAgentRuns()
	r.quit = true
	var logged atomic.Int32
	run := runner(a, r)
	run.Rest = 40 * time.Millisecond
	run.Log = func(string) { logged.Add(1) }
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	_ = run.Run(ctx)
	if n := r.runs.Load(); n < 2 || n > 5 {
		t.Fatalf("ran %d times in 150ms with a 40ms rest", n)
	}
	if logged.Load() == 0 {
		t.Fatal("nothing was logged")
	}

	r2 := newAgentRuns()
	r2.quit, r2.quitWith = true, errors.New("not paired")
	run = runner(&account{}, r2)
	var lines []string
	run.Log = func(s string) { lines = append(lines, s) }
	ctx, cancel = context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_ = run.Run(ctx)
	found := false
	for _, line := range lines {
		found = found || line == "The Agent ended: not paired"
	}
	if !found {
		t.Fatalf("the Agent's error is logged: %q", lines)
	}
}
