package cli

import (
	"context"
	"errors"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lease"
)

// errNoAnswer: something holds the execution lease, and no Go Agent answers. It
// is almost always an Agent that was cut off less than 15 seconds ago, or one
// that is starting. The Agents of 0.6.5 and earlier, written in TypeScript, use
// the same lease and never answer either.
var errNoAnswer = errors.New("Remote Arc closed unexpectedly a moment ago, or another copy of it is still starting. Wait 15 seconds, then try again. If you still see this, an old version (0.6.5 or earlier) may be running: turn it off with npx remotelink@0.6.5 --ts --no-background, or restart the computer.")

// A force-terminated owner cannot remove its execution.lock directory.
// Its 15-second heartbeat lease must expire before Go recovery can safely
// start. Never remove or take over a fresh lock: a live owner may still hold it.
func waitForPriorOwnerRelease(ctx context.Context, dir string) error {
	deadline := time.Now().Add(lease.Stale + lease.Interval + time.Second)
	for lease.Active(dir, "execution") {
		if time.Now().After(deadline) {
			return errors.New("Another Agent still owns the execution lease. Stop it locally before enabling Go recovery.")
		}
		if err := wait(ctx, 250*time.Millisecond); err != nil {
			return err
		}
	}
	// Confirming absence of the lease does not claim ownership. The new
	// supervisor/worker still must acquire its own atomic mkdir lease.
	return nil
}
