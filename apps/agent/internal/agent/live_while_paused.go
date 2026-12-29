package agent

import (
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/secrets"
)

// Pausing a computer takes everything from AI and leaves the owner their own Live
// Desktop. The process that runs meanwhile (NewWake) has no execution core, no browser
// and no coding agents, and of the desktop only what is in this file: the owner's view,
// their mouse and keyboard in it, and locking and unlocking the screen. Whatever is not
// named here is refused. A Relay that does not know liveWhilePaused offers no view of a
// paused computer.

// liveWhilePaused, said while running too, tells the apps that pausing this computer
// leaves its owner's Live Desktop open.
const liveWhilePaused = "desktop_view_while_paused_v1"

// NewWake connects to the same authenticated Relay using a minimal control channel. It
// creates NO filesystem/process execution core while paused, and its desktop serves
// nobody but the owner.
func NewWake(cfg config.Config, version string, log *journal.Journal) *Agent {
	return (&Agent{Config: cfg, Version: version, BackgroundProcess: true,
		WakeOnly: true, Client: NewClient(), Journal: log,
		Desktop: newDesktop(), pausedSecrets: secrets.New(),
		Background: service.New(version), Save: config.Save, Load: config.Load, capacity: &capacityProbe{}}).takeSharedWay()
}

// takesWhilePaused reports whether a paused Agent takes this call: resuming and the
// background connection, as ever, and the owner's own lock and unlock. The Relay marks
// those (policy.OwnerUnlock) on the Dashboard's routes alone, and no AI's call carries
// the mark. Restarting and shutting down wait until the computer is resumed. An Agent
// that is about to give way to the paused one starts nothing.
func (a *Agent) takesWhilePaused(call protocol.Call) bool {
	switch call.Tool {
	case "set_device_runtime", "set_background_agent", "background_agent_status", startupSettingsTool:
		return true
	case desktop.UnlockUse:
		if !a.WakeOnly || !call.Policy.OwnerUnlock {
			return false
		}
		action, _ := call.Arguments["action"].(string)
		return action == "prepare" || action == "unlock" || action == "lock"
	}
	return false
}

// liveMessageWhilePaused reports whether a paused Agent takes this kind of Live Desktop
// message: the picture, its video, and the owner's mouse and keyboard. Pausing and
// resuming the AI on this screen is not one: there is no AI here, and the Agent that
// comes back finds that pause as its owner left it (desktop/pause_mark.go).
func liveMessageWhilePaused(kind string) bool {
	switch kind {
	case "desktop_view", "desktop_input", desktopvideo.SignalType:
		return true
	}
	return false
}

// liveReady reports whether this computer can serve its owner's Live Desktop: its
// operating system supports it and the Agent is in terminal mode. With an execution core
// that is also when it serves desktop control (desktopReady).
func (a *Agent) liveReady() bool {
	if a.Desktop == nil {
		return false
	}
	if a.WakeOnly {
		// The mode as saved, which New reads the same way: all but safe run as managed.
		return a.cfg().Mode != "safe" && a.Desktop.Available()
	}
	return a.Core != nil && a.Core.Mode != "safe" && a.Core.Mode != "developer" && a.Desktop.Available()
}

// unlockSecrets carry the owner's password to the lock screen: the execution core's, or
// a paused Agent's own, which holds nothing else.
func (a *Agent) unlockSecrets() *secrets.Store {
	if a.Core != nil {
		return a.Core.Secrets
	}
	return a.pausedSecrets
}

// pausedTools are what a paused Agent lists in its hello.
func (a *Agent) pausedTools() []string {
	tools := []string{"background_agent_status", "set_background_agent"}
	if a.desktopUnlockReady() {
		tools = append(tools, desktop.UnlockUse)
	}
	return tools
}

// liveCapabilities are what the owner's Live Desktop can do here, paused or not.
func (a *Agent) liveCapabilities() []string {
	capabilities := []string{"desktop_view_v1", "desktop_input_v1", liveWhilePaused}
	if a.Desktop.VideoAvailable() {
		capabilities = append(capabilities, "desktop_video_v1", "desktop_stream_limits_v1")
	}
	if a.desktopUnlockReady() {
		capabilities = append(capabilities, "desktop_unlock_v1")
		if a.Desktop.OwnSessionOffered() {
			capabilities = append(capabilities, "desktop_own_session_v1")
		}
	}
	return capabilities
}
