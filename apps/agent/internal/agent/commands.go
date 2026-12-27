package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/stopreason"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// CommandsDir is where the watchers of background commands can be reached
// (execution/process_watcher.go).
func CommandsDir() string { return filepath.Join(config.Dir(), "agent", "run") }

// startCommands takes over the background commands that go on from before, and
// returns what ends this Agent's. Call it with the execution lease held and before
// the first connection, which reports how many run.
//
// They go on only when another release takes this one's place, or when this Agent
// ends without a word. Every other end stops them: a pause, --stop, a sign-out, a
// removed pairing, and any that is added later without a thought for this.
func (a *Agent) startCommands(ctx context.Context) (end func()) {
	if a.Core == nil { // paused: nothing may run
		if n := execution.StopLeftCommands(CommandsDir()); n > 0 {
			a.log("info", fmt.Sprintf("Stopped %d background command(s), because this computer is paused.", n))
		}
		return func() {}
	}
	device := a.cfg().DeviceID
	if n := a.Core.AdoptCommands(CommandsDir(), device); n > 0 {
		a.log("info", fmt.Sprintf("%d background command(s) went on while the Agent was replaced.", n))
	}
	// One in a terminal ends its commands when it ends, as it always has.
	if program, err := os.Executable(); err == nil && a.BackgroundProcess {
		a.Core.Processes.OutliveAgent(CommandsDir(), program, a.Version, device, a.logMissingWatcher())
	}
	return func() {
		if errors.Is(context.Cause(ctx), stopreason.Replaced) {
			a.Core.Leave()
		} else {
			a.Core.Close()
		}
	}
}

// logMissingWatcher says why an update has to wait for a background command, once for
// each reason in a row: a computer that has the reason has it for every command.
func (a *Agent) logMissingWatcher() func(why error) {
	var mu sync.Mutex
	said := ""
	return func(why error) {
		mu.Lock()
		defer mu.Unlock()
		if said != why.Error() {
			said = why.Error()
			a.log("warn", "An update waits for background commands here. They have "+said+".")
		}
	}
}

// watcherVersions names the releases that still watch a command, for the clean-up.
func (a *Agent) watcherVersions() []string {
	if a.Core == nil {
		return nil
	}
	return a.Core.Processes.WatcherVersions()
}
