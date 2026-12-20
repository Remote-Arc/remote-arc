package beforelogin

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
)

// The console after a restart, at the login window: one session of a
// system account (uid 88, "unknown") whose login is not done. The owner
// (uid 501) has no session there. The UUID is made up.
var afterRestart = []byte(`  | "IOConsoleUsers" = ({"kCGSSessionOnConsoleKey"=Yes,` +
	`"CGSSessionUniqueSessionUUID"="7A6B5C4D-3E2F-4A1B-9C8D-7E6F5A4B3C2D",` +
	`"kCGSessionLongUserNameKey"="Unknown User","kCGSessionLoginDoneKey"=No,` +
	`"kCGSSessionUserIDKey"=88,"kCGSSessionGroupIDKey"=88,"kCGSSessionUserNameKey"="unknown"})`)

// At the login window after a restart, the before-login service runs the
// owner's Agent and checks for a newer one, spaced by RefreshEvery. Once the
// helper's copy is updated it stops the Agent and ends with ErrRestart, so
// launchd starts it again from the new copy.
func TestBeforeLoginRestartsOnceTheHelpersCopyIsUpdated(t *testing.T) {
	r := newAgentRuns()
	var checks atomic.Int32
	run := Runner{
		HasSession: func() (bool, error) { return desktop.ConsoleHasSession(afterRestart, 501), nil },
		Agent:      r.agent,
		Poll:       5 * time.Millisecond, Grace: 80 * time.Millisecond, Rest: 5 * time.Millisecond,
		RefreshEvery: 30 * time.Millisecond,
		Refresh:      func(context.Context) bool { return checks.Add(1) == 3 },
	}
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- run.Run(context.Background()) }()
	wait(t, r.started, "nobody is signed in: the Agent should run")
	if err := wait(t, done, "Run should end once the copy is updated"); !errors.Is(err, ErrRestart) {
		t.Fatalf("Run returned %v", err)
	}
	wait(t, r.stopped, "the Agent should stop before the restart")
	if n := checks.Load(); n != 3 {
		t.Fatalf("checked %d times", n)
	}
	if took := time.Since(start); took < 60*time.Millisecond {
		t.Fatalf("three checks took %v, closer than RefreshEvery", took)
	}
}

// While the owner is signed in the helper is not running, so nothing is
// checked; a Runner without Refresh never checks.
func TestBeforeLoginChecksOnlyWhileTheAgentRunsBeforeSignIn(t *testing.T) {
	var checks atomic.Int32
	run := runner(&account{signedIn: true}, newAgentRuns())
	run.Refresh = func(context.Context) bool { checks.Add(1); return true }
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	if err := run.Run(ctx); !errors.Is(err, context.DeadlineExceeded) || checks.Load() != 0 {
		t.Fatalf("signed in: Run %v, %d checks", err, checks.Load())
	}

	r := newAgentRuns()
	run = runner(&account{}, r)
	ctx, cancel = context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	if err := run.Run(ctx); !errors.Is(err, context.DeadlineExceeded) || r.runs.Load() != 1 {
		t.Fatalf("without Refresh: Run %v, %d runs", err, r.runs.Load())
	}
}
