package agent

import (
	"maps"
	"os"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// desktopStatusWait is how long the local status waits for the desktop. Its
// readers give up after 3 seconds (apps/desktop/src-tauri/src/agent.rs). Tests
// change it.
var desktopStatusWait = 500 * time.Millisecond

// desktopReading asks for the desktop's status, one question at a time: a
// desktop that does not answer costs one goroutine, however often it is asked.
type desktopReading struct {
	mu      sync.Mutex
	last    map[string]any
	running chan struct{} // closed when the question under way is answered; nil when none is
}

// read is what ask returns or, when that takes longer than desktopStatusWait,
// the last answer there was with "unknown" added: what the desktop does now is
// not known, which is not the same as nil, a computer without desktop control.
func (r *desktopReading) read(ask func() map[string]any) map[string]any {
	r.mu.Lock()
	running := r.running
	if running == nil {
		running = make(chan struct{})
		r.running = running
		go func() {
			answer := ask()
			r.mu.Lock()
			defer r.mu.Unlock()
			r.last, r.running = answer, nil
			close(running)
		}()
	}
	r.mu.Unlock()
	timer := time.NewTimer(desktopStatusWait)
	defer timer.Stop()
	known := true
	select {
	case <-running:
	case <-timer.C:
		known = false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if known {
		return r.last
	}
	stale := map[string]any{"unknown": true}
	maps.Copy(stale, r.last)
	return stale
}

// Status is what the Agent says about itself on this computer's local control
// channel, to the desktop app, the CLI and an update.
func (a *Agent) Status() map[string]any {
	// Work that stopping this Agent would interrupt, reported as counts only so
	// a newer CLI can decide whether an automatic upgrade is safe.
	work := map[string]any{"managedProcesses": 0, "browser_runner_sessions": 0, "processes_that_stay": 0}
	if a.Core != nil && a.Core.Processes != nil {
		work["managedProcesses"] = a.Core.Processes.ActiveCount()
		// Of these, an update does not interrupt so many. Releases that do not know
		// the field also do not know how to take a command over.
		work["processes_that_stay"] = a.Core.Processes.StayCount()
	}
	if a.Browser != nil {
		work["browser_runner_sessions"] = a.Browser.ActiveSessions()
	}
	// rc.5 launchers still read this field before deciding whether work is idle.
	// Keep the deprecated alias so mixed-version upgrades cannot lose sessions.
	work["browserRunnerSessions"] = work["browser_runner_sessions"]
	// Stopping this Agent cuts off the picture of whoever watches Live Desktop.
	// That holds up what starts by itself (apps/desktop/src/lib/agent-upgrade.ts),
	// and not an update that a person asks for (busySummary, update.go).
	work["live_desktop_views"] = 0
	if a.Desktop.LiveWatched() {
		work["live_desktop_views"] = 1
	}
	desktop := a.desktopSeen.read(a.DesktopStatus)
	// Every call needs a.mu, so nothing that can wait belongs below this line.
	a.mu.Lock()
	defer a.mu.Unlock()
	return map[string]any{
		"activeWork":         work,
		"executionPaused":    a.WakeOnly || a.Config.ExecutionPaused,
		"engine":             "go",
		"version":            a.Version,
		"pid":                os.Getpid(),
		"deviceId":           a.Config.DeviceID,
		"mode":               a.Config.Mode,
		"connected":          a.connected,
		"connectedAt":        a.connectedAt,
		"connectionSequence": a.connectionSequence,
		"liveSequence":       a.liveSequence,
		"fileDurability":     config.FileDurability(),
		"undoDurability":     config.UndoDurability(),
		"backgroundProcess":  a.BackgroundProcess,
		"desktop":            desktop,
	}
}
