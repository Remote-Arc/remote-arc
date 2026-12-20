// Package beforelogin runs the owner's Agent on a Mac while they have no
// session: after a restart, before anyone signs in, and after they sign out.
// launchd starts `remotelink before-login` at boot as the owner's own
// account (loginwindow.BeforeLoginPlist). While the owner has no window
// server session it runs the Agent, which takes the execution lease, so the
// computer is in Remote Arc and Live Desktop shows its login window through
// the login window helper. Once the owner has signed in, it stops that
// Agent, and their usual one, which macOS starts in their session and which
// waits for the lease, takes over with a screen of its own.
package beforelogin

import (
	"context"
	"errors"
	"time"
)

// Runner is the before-login loop.
type Runner struct {
	// HasSession reports whether the owner has a window server session, on
	// the screen or switched out. An error counts as yes, so this never
	// holds the lease from the owner's usual Agent.
	HasSession func() (bool, error)
	// Agent runs the owner's Agent until ctx ends. It returns at once while
	// background recovery is off.
	Agent func(ctx context.Context) error
	// Poll is how often the session is checked. Grace keeps the Agent
	// running after the owner signed in, so the answer to the sign-in that
	// brought them reaches the Relay. Rest is the wait after the Agent
	// ended by itself, before it runs again.
	Poll, Grace, Rest time.Duration
	Log               func(message string)
	// Refresh, while the Agent runs before sign-in, brings the login window
	// helper's copy of the app up to the account's Agent and reports whether
	// this process must restart to run it (loginwindow.Refresher). It is
	// called at most once every RefreshEvery.
	Refresh      func(ctx context.Context) bool
	RefreshEvery time.Duration
}

// ErrRestart ends Run so launchd starts this service again from the
// updated copy of the app.
var ErrRestart = errors.New("the login window helper's copy of the app was updated")

// Default timings.
const (
	DefaultPoll  = 2 * time.Second
	DefaultGrace = 5 * time.Second
	DefaultRest  = 30 * time.Second
	// DefaultRefreshEvery spaces the checks for a newer Agent.
	DefaultRefreshEvery = 30 * time.Second
)

// Run runs until ctx ends.
func (r Runner) Run(ctx context.Context) error {
	for ctx.Err() == nil {
		if r.signedIn() {
			if !sleep(ctx, r.Poll) {
				break
			}
			continue
		}
		r.log("Nobody is signed in as this account: running the Agent until they sign in.")
		switch r.runUntilSignedIn(ctx) {
		case signedIn:
			r.log("This account signed in: its own Agent takes over.")
			continue
		case restart:
			return ErrRestart
		}
		// The Agent ended by itself: background recovery is off, or it failed.
		if !sleep(ctx, r.Rest) {
			break
		}
	}
	return ctx.Err()
}

// How a run of the Agent ended.
type ending int

const (
	ended    ending = iota // by itself, or ctx ended
	signedIn               // the owner signed in
	restart                // the helper's copy was updated (Refresh)
)

// runUntilSignedIn runs the Agent until the owner signs in, it ends by
// itself or the helper's copy of the app is updated.
func (r Runner) runUntilSignedIn(ctx context.Context) ending {
	agentCtx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- r.Agent(agentCtx) }()
	ticker := time.NewTicker(r.Poll)
	defer ticker.Stop()
	var refreshed time.Time
	for {
		select {
		case err := <-done:
			if err != nil && ctx.Err() == nil {
				r.log("The Agent ended: " + err.Error())
			}
			return ended
		case <-ctx.Done():
			<-done
			return ended
		case <-ticker.C:
			if !r.signedIn() {
				if r.Refresh == nil || time.Since(refreshed) < r.RefreshEvery {
					continue
				}
				refreshed = time.Now()
				if !r.Refresh(ctx) {
					continue
				}
				stop()
				<-done
				return restart
			}
			sleep(ctx, r.Grace)
			stop()
			<-done
			return signedIn
		}
	}
}

func (r Runner) signedIn() bool {
	yes, err := r.HasSession()
	return err != nil || yes
}

func (r Runner) log(message string) {
	if r.Log != nil {
		r.Log(message)
	}
}

// sleep waits d, or less when ctx ends; it reports whether ctx is still live.
func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
