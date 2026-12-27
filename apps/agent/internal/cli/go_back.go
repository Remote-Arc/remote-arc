package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/agent"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lease"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/release"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/stopreason"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/trial"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// An update that cannot connect takes itself back (internal/trial says when).
// The release before it is still on this computer, and this release puts it in
// its place as the background service, because an old release cannot know how to
// come back:
//   - Linux: the systemd unit is pointed at the old program and this worker
//     exits, as a remote update does the other way round.
//   - macOS and Windows: this program starts itself detached with --go-back,
//     which ends the worker and its service and installs the old one.

// tryOut returns this release's trial on this computer: nil when there is no
// earlier release to go back to, or when it is over. The first time, it keeps
// the configuration as the earlier release left it, so call it before anything
// here writes that. again is a deliberate new try of a release that went back.
func tryOut(dir string, bg *service.Controller, log *journal.Journal, version string, again bool) *trial.Trial {
	if _, err := releaseBefore(dir, bg); err != nil {
		return nil
	}
	t, err := trial.Begin(dir, version, again)
	if t != nil && err == nil {
		err = config.KeepBeforeUpdate()
	}
	if err != nil {
		log.Log("warn", "This update cannot be taken back by itself: "+err.Error())
		return nil
	}
	return t
}

func releaseBefore(dir string, bg *service.Controller) (service.Registration, error) {
	return bg.Before(func(version string) bool { return trial.Unproven(dir, version) })
}

// wentBackMessage is the answer to a launch that would replace the running
// Agent with a release that has already been taken back here.
func wentBackMessage(running, version string) string {
	return fmt.Sprintf("Agent v%s was installed on this computer before and could not connect, so v%s returned and was kept. To try it again, run npx %s@%s --force-update.", version, running, release.NPMPackage(version), version)
}

// goingBack is what the background worker needs to give way.
type goingBack struct {
	dir     string
	bg      *service.Controller
	log     *journal.Journal
	version string
	trial   *trial.Trial
}

// inService reports whether this worker is the one the background service
// starts, and on trial: only that one can be put back.
func (g goingBack) inService() bool {
	executable, err := os.Executable()
	return err == nil && g.trial != nil && g.bg.Runs(executable)
}

// start gives way to the release before this one, and reports whether that is
// under way. end ends this worker.
func (g goingBack) start(ctx context.Context, end context.CancelCauseFunc) bool {
	before, err := g.usable(ctx)
	if err == nil {
		g.log.Log("warn", fmt.Sprintf("Remote Arc can be reached from this computer, but Agent v%s cannot connect to it. Going back to v%s.", g.version, before.Version))
		if g.bg.Platform == "linux" {
			if err = g.putBack(ctx, before); err == nil {
				end(gaveWayTo(before.Version))
			}
		} else {
			var executable string
			if executable, err = os.Executable(); err == nil {
				err = startDetached(config.Home(), executable, "--background", "--go-back")
			}
		}
	}
	if err != nil {
		g.log.Log("error", "Could not go back to the release before: "+err.Error())
	}
	return err == nil
}

// warnOfLostPause says that before does not know of the owner's pause. The
// release that returns cannot say it, and neither can the Dashboard: such a
// release does not report that it returned.
func (g goingBack) warnOfLostPause(before string) {
	if _, err := os.Lstat(config.AIPausePath()); errors.Is(err, os.ErrNotExist) || !release.Older(before, config.AIPauseSince) {
		return
	}
	g.log.Log("warn", fmt.Sprintf("You paused the AI on this computer's screen, and Agent v%s does not keep that pause: the AI can use the screen, mouse and keyboard again. Pause it again in Live Desktop.", before))
}

var startDetached = agent.StartDetached

// detachedTakes is more than the detached process needs to end this worker.
var detachedTakes = 2 * time.Minute

// usable is the release before this one, after its program has said its name.
func (g goingBack) usable(ctx context.Context) (service.Registration, error) {
	before, err := releaseBefore(g.dir, g.bg)
	if err != nil {
		return before, err
	}
	if got, err := agent.ProbeVersion(ctx, before.Binary); err != nil || got != before.Version {
		return before, fmt.Errorf("The kept Agent v%s does not run any more.", before.Version)
	}
	return before, nil
}

// putBack installs before as the background service with the configuration it
// had. When that does not work, everything is as it was.
func (g goingBack) putBack(ctx context.Context, before service.Registration) error {
	undo, err := config.RestoreBeforeUpdate()
	if err != nil {
		return err
	}
	if _, err = g.bg.EnableRelease(ctx, before); err != nil {
		err = errors.Join(err, undo())
		_, again := g.bg.Enable(ctx)
		return errors.Join(err, again)
	}
	if !takesCommands(before.Version) {
		execution.StopLeftCommands(agent.CommandsDir()) // it would not know of them
	}
	if err = errors.Join(g.trial.GoneBack(time.Now()), config.ForgetBeforeUpdate()); err != nil {
		g.log.Log("warn", "Could not note that Agent v"+g.version+" was taken back: "+err.Error())
	}
	g.warnOfLostPause(before.Version)
	return nil
}

// endsAtOnce handles a release whose worker ends as soon as it starts, before
// it can find out that it does not connect. It reports whether this worker must
// do nothing more because the release before it returns. When that one cannot
// return, this worker carries on as usual: it may work this time.
func (g goingBack) endsAtOnce(ctx context.Context) bool {
	again, err := g.trial.Started()
	if err != nil {
		g.log.Log("warn", "Could not note that this release has started: "+err.Error())
	}
	cfg, err := config.Load()
	if !again || err != nil || !agent.NewClient().Healthy(ctx, cfg.Origin) {
		return false
	}
	left := false
	if !g.start(ctx, func(error) { left = true }) {
		return false
	}
	// On macOS and Windows the detached process ends this worker. Until then it
	// stays, so the supervisor does not start another one.
	for deadline := time.Now().Add(detachedTakes); !left && enabled() && time.Now().Before(deadline); {
		if wait(ctx, 250*time.Millisecond) != nil {
			return true
		}
	}
	return left || !enabled()
}

// finish is --go-back: the detached part of going back on macOS and Windows.
func (g goingBack) finish(ctx context.Context) error {
	if g.trial == nil {
		return errors.New("This release has connected, or there is none before it. Nothing was changed.")
	}
	before, err := g.usable(ctx)
	if err != nil {
		return err
	}
	if err = g.retire(ctx, before.Version); err != nil {
		return err
	}
	if err = g.putBack(ctx, before); err != nil {
		return err
	}
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); {
		if status, err := control.Request(ctx, g.dir, "GET", "/status"); err == nil && status["version"] == before.Version {
			g.log.Log("success", "Agent v"+before.Version+" runs again.")
			return nil
		}
		if err = wait(ctx, 250*time.Millisecond); err != nil {
			return err
		}
	}
	return fmt.Errorf("Agent v%s is installed again but did not start within a minute.", before.Version)
}

// retire ends this release's worker and its service for before.
func (g goingBack) retire(ctx context.Context, before string) error {
	if _, err := control.Request(ctx, g.dir, "GET", "/status"); err == nil {
		if err = retireRunning(ctx, g.dir, g.bg, g.version, g.version, before); err != nil {
			return err
		}
	} else {
		// No worker answers: it ends as soon as it starts. With recovery off, its
		// supervisor starts no other one.
		if err = setRecovery(false); err != nil {
			return err
		}
		if err = waitForPriorOwnerRelease(ctx, g.dir); err != nil {
			return errors.Join(err, setRecovery(true))
		}
		_ = g.bg.Disable(ctx)
		g.bg.StopSupervision(ctx)
	}
	// A Windows supervisor that was ended by force leaves its lease, and an older
	// one that finds it exits at once instead of waiting (supervisor.go).
	for deadline := time.Now().Add(lease.Stale + lease.Interval); lease.Active(g.dir, "supervisor") && time.Now().Before(deadline); {
		if err := wait(ctx, 100*time.Millisecond); err != nil {
			return errors.Join(err, setRecovery(true))
		}
	}
	return nil
}

// gaveWayTo is why this worker ends for before, the release that returns. Only one
// that finds the background commands may have them.
func gaveWayTo(before string) error {
	if takesCommands(before) {
		return stopreason.Replaced
	}
	return stopreason.WentBack
}

func setRecovery(on bool) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	cfg.BackgroundEnabled = &on
	return config.Save(cfg)
}
