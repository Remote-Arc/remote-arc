package agent

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/secrets"
)

// desktopReady advertises desktop control where the operating system
// supports it (Windows, or Linux with an X11 display), on an execution Agent in terminal mode: seeing the screen and
// using the mouse and keyboard reach as far as the terminal does. The Relay
// still requires the owner to enable it for this computer.
func (a *Agent) desktopReady() bool {
	return a.Desktop != nil && a.Core != nil && a.Core.Mode != "safe" && a.Core.Mode != "developer" && a.Desktop.Available()
}

// desktopReleaseWait is how long the Agent, before it ends, waits for the
// computer to let go of what viewers held, and for the disk to take the
// owner's last pause or resume. A long text that is still being typed takes
// about 2 seconds. With callStopWait it stays below the 10 seconds after which
// the supervisor ends the process (cli/supervisor.go). Tests shorten it.
var desktopReleaseWait = 3 * time.Second

// startDesktop pauses the AI again when the owner had paused it before this
// Agent started, and starts the system encoder check, both before the first
// connection: the hello offers video only once it has passed, and waits for it
// only briefly. The function it returns runs when the Agent ends, after
// everything else has: no key or button that a viewer held may stay down, and
// nobody lets it go once the process is gone. The end of the connection has
// already asked for the release, which goes on while the rest of the Agent ends.
func (a *Agent) startDesktop() (end func()) {
	if a.Desktop == nil {
		return func() {}
	}
	if a.Desktop.KeepPause(config.AIPausePath(), a.pauseNotSaved) {
		a.log("info", "Live Desktop: the AI is still paused on this computer's screen, as before this Agent started. Only you can resume it, in Live Desktop or from the desktop app's menu.")
	}
	if a.desktopReady() {
		a.Desktop.CheckVideo()
	}
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), desktopReleaseWait)
		defer cancel()
		released, saved := a.Desktop.EndAllInput(), make(chan error, 1)
		go func() { saved <- a.Desktop.SavePause(ctx) }()
		select {
		case <-released:
		case <-ctx.Done():
			a.log("warn", "Live Desktop: this computer did not take input while the Agent stopped, so a key or mouse button may still be held. Press and release it at the computer.")
		}
		if err := <-saved; err != nil {
			a.log("warn", "Live Desktop: the Agent stopped before this computer could save whether the AI is paused, so "+a.pauseAfterRestart()+": "+err.Error())
		}
	}
}

// pauseNotSaved is told once when the disk refuses it; the Agent goes on trying.
func (a *Agent) pauseNotSaved(err error) {
	a.log("warn", "Live Desktop: could not save yet whether the AI is paused, and keeps trying. Until then, "+a.pauseAfterRestart()+": "+err.Error())
}

// pauseAfterRestart says what comes of a pause or a resume that is not saved.
func (a *Agent) pauseAfterRestart() string {
	if a.Desktop.AIPaused() {
		return "it is no longer paused after the Agent restarts"
	}
	return "it is paused again after the Agent restarts"
}

// desktopCapabilities: desktop_control_v1 with desktop control;
// desktop_view_v1, the owner's Live Desktop view (desktop_view);
// desktop_input_v1, shared control from it (desktop_input, desktop_ai);
// desktop_video_v1, its picture as video (desktop_video): H.264 from the
// system encoder, or VP8 from the Agent's own on Linux, where it works;
// desktop_stream_limits_v1 beside it, a watch says how wide and how many
// frames a second the streamed screen may be; desktop_unlock_v1, the owner
// can lock and unlock this user's own screen from Live Desktop, and an AI
// can with desktop_act (unlocking with a password the owner entered);
// desktop_own_session_v1, while another person is at a Mac's screen, the
// owner's Unlock opens their own session beside theirs (desktop/own_session.go);
// desktop_restart_v1 and desktop_shutdown_v1, the owner can restart or shut
// down this computer from there (desktop_power.go), and no AI can;
// desktop_restart_offline_v1 instead of desktop_restart_v1 where, after a
// restart, the Agent stays offline until someone signs in at the computer
// (a Relay that does not know it offers no Restart);
// desktop_power_confirm_v1, they only confirm it, with no password (Windows);
// desktop_actions_v2, desktop_act opens and quits apps, waits for windows and
// runs several actions in one call (desktop/launch.go, desktop/batch.go).
func (a *Agent) desktopCapabilities() []string {
	if !a.desktopReady() {
		return nil
	}
	capabilities := []string{"desktop_control_v1", "desktop_view_v1", "desktop_input_v1", "private_file_v1"}
	if a.Desktop.VideoAvailable() {
		capabilities = append(capabilities, "desktop_video_v1", "desktop_stream_limits_v1")
	}
	if a.Desktop.AppsAvailable() {
		capabilities = append(capabilities, "desktop_actions_v2")
	}
	if a.desktopUnlockReady() {
		capabilities = append(capabilities, "desktop_unlock_v1")
		if a.Desktop.OwnSessionOffered() {
			capabilities = append(capabilities, "desktop_own_session_v1")
		}
	}
	offer := a.powerOffer()
	switch {
	case offer.Restart && offer.StaysOffline:
		capabilities = append(capabilities, "desktop_restart_offline_v1")
	case offer.Restart:
		capabilities = append(capabilities, "desktop_restart_v1")
	}
	if offer.Restart && offer.StaysOffline && offer.SetUp {
		capabilities = append(capabilities, "desktop_restart_setup_v1")
	}
	if offer.ShutDown {
		capabilities = append(capabilities, "desktop_shutdown_v1")
	}
	if offer.NoPassword && (offer.Restart || offer.ShutDown) {
		capabilities = append(capabilities, "desktop_power_confirm_v1")
	}
	return capabilities
}

// desktopTools are the desktop tools this Agent lists in its hello:
// desktop_unlock, the owner's, where it can unlock, restart or shut down.
func (a *Agent) desktopTools() []string {
	if offer := a.powerOffer(); a.desktopUnlockReady() || offer.Restart || offer.ShutDown {
		return append(append([]string{}, desktop.Tools...), desktop.UnlockUse)
	}
	return desktop.Tools
}

// desktopUnlockReady: this platform can lock its screen and type into its
// lock screen, and one-time secrets carry the password to it.
func (a *Agent) desktopUnlockReady() bool {
	return a.desktopReady() && a.Core.Secrets != nil && a.Desktop.Unlockable() && a.Desktop.Lockable()
}

// desktopReplyTime is how long before the Relay stops waiting a desktop call
// stops, so its answer, with what it did, still reaches the Relay.
const desktopReplyTime = 3 * time.Second

// desktopDeadline is how long a desktop call may run when the Relay waits
// remaining for it.
func desktopDeadline(remaining time.Duration) time.Duration {
	if remaining > 2*desktopReplyTime {
		return remaining - desktopReplyTime
	}
	return remaining
}

// desktopCall runs a desktop tool. desktop_unlock, which carries the
// password with the call, is the owner's alone: the Relay marks the
// Dashboard's unlock, restart and shutdown routes (ownerUnlock), which no
// AI's call carries. An AI unlocks with desktop_act action=unlock and a
// secret the owner entered for it (agent_secrets.go), so it never chooses or
// tries a password, and it never restarts or shuts down from here.
func (a *Agent) desktopCall(ctx context.Context, tool string, args map[string]any, policy protocol.Policy, remaining time.Duration) (any, error) {
	if tool != desktop.UnlockUse {
		if remaining > 0 {
			// Several actions in one call stop, and say how far they got,
			// before the Relay stops waiting for the answer.
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, desktopDeadline(remaining))
			defer cancel()
		}
		return a.Desktop.Call(ctx, tool, args, policy)
	}
	if !policy.OwnerUnlock {
		return nil, errors.New("DESKTOP_UNLOCK_OWNER_ONLY: only the computer's owner can unlock it, from Live Desktop in the Remote Arc Dashboard.")
	}
	if action, _ := args["action"].(string); isPowerAction(action) {
		return a.desktopPower(ctx, a.powerOffer(), action, args)
	}
	if !a.desktopUnlockReady() {
		return nil, errors.New("DESKTOP_UNSUPPORTED: this computer cannot be unlocked from Remote Arc. Unlock it at the computer.")
	}
	if action, _ := args["action"].(string); action == "lock" {
		wasLocked, err := a.Desktop.Lock(ctx)
		if err != nil {
			return nil, err
		}
		if !wasLocked {
			a.log("info", "Live Desktop: the owner locked the screen")
		}
		return map[string]any{"locked": true, "was_locked": wasLocked}, nil
	}
	handle, err := protocol.String(args, "handle")
	if err != nil || !secrets.ValidHandle(handle) {
		return nil, errors.New("DESKTOP_INVALID_REQUEST: handle must be a one-time secret handle.")
	}
	switch action, _ := args["action"].(string); action {
	case "prepare":
		// Refused before the owner types anything when there is nothing this
		// computer can unlock and no login window to sign in at.
		if err := a.Desktop.CanOwnerUnlock(); err != nil {
			return nil, err
		}
		key, err := a.Core.Secrets.PrepareFor(handle, desktop.UnlockUse)
		if err != nil {
			return nil, err
		}
		return map[string]any{"handle": handle, "public_key": key}, nil
	case "unlock":
		if err := a.Core.Secrets.Deliver(handle, protocol.OptionalString(args, "epk"), protocol.OptionalString(args, "iv"), protocol.OptionalString(args, "ciphertext")); err != nil {
			return nil, err
		}
		password, err := a.Core.Secrets.TakeFor(handle, desktop.UnlockUse)
		if err != nil {
			return nil, err
		}
		if a.Desktop.CanSignIn() == nil {
			// The Mac's login window, after a restart (desktop/login_window.go).
			if err := a.Desktop.SignIn(ctx, password); err != nil {
				a.log("info", "Live Desktop: the owner's sign-in did not reach their desktop")
				return nil, err
			}
			a.log("success", "Live Desktop: the owner signed in at the login window")
			return map[string]any{"unlocked": true, "was_locked": true}, nil
		}
		wasLocked, err := a.Desktop.Unlock(ctx, password)
		if err != nil {
			a.log("info", "Live Desktop: the owner's unlock did not unlock the screen")
			return nil, err
		}
		if wasLocked {
			a.log("success", "Live Desktop: the owner unlocked the screen")
		}
		return map[string]any{"unlocked": true, "was_locked": wasLocked}, nil
	}
	return nil, errors.New("DESKTOP_INVALID_REQUEST: action must be prepare, unlock, lock, prepare_restart, restart, prepare_shutdown or shutdown.")
}

// desktopUnavailable says why this Agent serves no desktop control, for the
// Dashboard and phone app to explain: its mode, or the computer's reason.
// Empty when desktop control is served or there is no desktop manager (a
// wake-only Agent).
func (a *Agent) desktopUnavailable() string {
	if a.Desktop == nil || a.Core == nil || a.desktopReady() {
		return ""
	}
	if a.Core.Mode == "safe" || a.Core.Mode == "developer" {
		return desktop.UnavailableAgentMode
	}
	return a.Desktop.UnavailableCode()
}

// desktopServes reports whether Live Desktop may run now: desktop control is
// served here, the Agent's identity is valid and the owner has not paused it.
func (a *Agent) desktopServes() bool {
	return a.desktopReady() && a.identityValid() && !a.cfg().ExecutionPaused
}

// forwardDesktop sends Live Desktop's frames, pointers and control changes
// to the Relay until ctx ends. send is safe to call from any goroutine.
func (a *Agent) forwardDesktop(ctx context.Context, send func(any) error, cancel func()) {
	if a.Desktop == nil {
		return
	}
	a.Desktop.UseLog(a.log) // a line per Live session (desktop/live_log.go)
	live, control, video := a.Desktop.LiveMessages(), a.Desktop.ControlMessages(), a.Desktop.VideoSignals()
	go func() {
		for {
			var message any
			select {
			case <-ctx.Done():
				return
			case message = <-control:
			case message = <-live:
			case signal := <-video:
				a.logVideo(signal)
				message = signal
			}
			if send(message) != nil {
				cancel()
				return
			}
		}
	}()
}

// logVideo writes the publication's steps to this computer's log, so a
// view that stays on JPEG says why. Nothing of the SDP or names is logged.
func (a *Agent) logVideo(signal desktopvideo.Signal) {
	switch signal.Action {
	case "offer":
		a.log("info", "Live Desktop video: offering "+desktopvideo.Codec()+" to the Realtime SFU")
	case "ready":
		a.log("success", "Live Desktop video: connected; sending "+desktopvideo.Codec())
	case "ended":
		a.log("info", "Live Desktop video: ended ("+signal.Reason+"); viewers use JPEG frames")
	}
}

// stopDesktop ends watching and releases every key and button a viewer held,
// when the Relay connection ends. The release may come later, once the
// computer takes input again: neither the next connection nor the loop that
// reads from the Relay waits for it. A paused AI stays paused.
func (a *Agent) stopDesktop() {
	if a.Desktop == nil {
		return
	}
	a.Desktop.StopLive()
	a.Desktop.EndAllInput()
}

// desktopEvent is a Live Desktop message from the Relay. Every one is an
// authenticated owner action the Relay checked (docs/live-computer.md); none
// is an AI tool.
type desktopEvent struct {
	Action    string         `json:"action"`
	Display   *int           `json:"display"`
	Quality   string         `json:"quality"`
	Patches   *bool          `json:"patches"`
	Key       bool           `json:"key"`
	VideoOnly *bool          `json:"video_only"`
	MaxWidth  int            `json:"max_width"`
	MaxFPS    int            `json:"max_fps"`
	StreamID  string         `json:"stream_id"`
	SDP       string         `json:"sdp"`
	Session   string         `json:"session"`
	Seq       int64          `json:"seq"`
	End       bool           `json:"end"`
	Event     map[string]any `json:"event"`
}

// desktopMessage handles Live Desktop messages and reports whether data was
// one. Anything arriving while Live Desktop may not run stops it instead.
func (a *Agent) desktopMessage(kind string, data []byte) bool {
	if kind != "desktop_view" && kind != "desktop_input" && kind != "desktop_ai" && kind != desktopvideo.SignalType {
		return false
	}
	if a.Desktop == nil {
		return true
	}
	var event desktopEvent
	if json.Unmarshal(data, &event) != nil {
		return true
	}
	if kind == "desktop_ai" && event.Action == "pause" {
		a.Desktop.PauseAI() // before anything that can take time or refuse it
	}
	if !a.desktopServes() {
		a.stopDesktop()
		return true
	}
	switch kind {
	case "desktop_view":
		a.desktopViewControl(event)
	case desktopvideo.SignalType:
		switch event.Action {
		case "start":
			a.log("info", "Live Desktop video: a viewer asked for video")
			a.Desktop.VideoStart(event.StreamID)
		case "answer":
			a.Desktop.VideoAnswer(event.StreamID, event.SDP)
		case "stop":
			a.log("info", "Live Desktop video: the Relay stopped it")
			a.Desktop.VideoStop(event.StreamID)
		}
	case "desktop_input":
		a.Desktop.QueueInput(event.Session, event.Seq, event.Event, event.End)
	case "desktop_ai":
		switch event.Action {
		case "resume":
			a.Desktop.ResumeAI()
		case "state":
			a.Desktop.ControlState()
		}
	}
	return true
}

// desktopViewControl serves the owner's Live Desktop view: a 30-second lease
// the Relay renews while the owner watches, and the viewer's display and
// quality choices. A Relay that paces numbered frames says with each watch
// whether every viewer draws changed regions, and when one needs a whole
// frame, and whether every viewer plays the video (so no JPEG frames are
// needed) and how large and how often that video may be, which counts before
// a stream starts. Anything but a watch or options stops capture.
func (a *Agent) desktopViewControl(event desktopEvent) {
	switch event.Action {
	case "watch":
		a.Desktop.LiveStreamLimits(event.MaxWidth, event.MaxFPS)
		if event.VideoOnly != nil {
			a.Desktop.LiveVideoOnly(*event.VideoOnly)
		}
		if event.Patches != nil {
			a.Desktop.LiveWatch(*event.Patches, event.Key)
		} else {
			a.Desktop.LiveHeartbeat(true)
		}
	case "options":
		display := -1
		if event.Display != nil {
			display = *event.Display
		}
		a.Desktop.LiveOptions(display, event.Quality)
	default:
		a.Desktop.StopLive()
	}
}

// DesktopStatus is what the computer itself shows about Remote Arc's AI on
// its desktop (the desktop app's menu bar or tray), or nil without desktop
// control here.
func (a *Agent) DesktopStatus() map[string]any {
	if a.Desktop == nil || !a.desktopReady() {
		return nil
	}
	return map[string]any{"ai_active": a.Desktop.AIActive(), "ai_paused": a.Desktop.AIPaused()}
}

// SetAIPaused pauses or resumes the AI's desktop input from this computer. A
// pause counts at once, a resume as soon as the action it stopped has ended.
func (a *Agent) SetAIPaused(paused bool) {
	if a.Desktop == nil {
		return
	}
	if paused {
		a.Desktop.PauseAI()
	} else {
		a.Desktop.ResumeAI()
	}
}
