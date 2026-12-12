package agent

import (
	"context"
	"encoding/json"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// desktopReady advertises desktop control where the operating system
// supports it (Windows, or Linux with an X11 display), on an execution Agent in terminal mode: seeing the screen and
// using the mouse and keyboard reach as far as the terminal does. The Relay
// still requires the owner to enable it for this computer.
func (a *Agent) desktopReady() bool {
	return a.Desktop != nil && a.Core != nil && a.Core.Mode != "safe" && a.Core.Mode != "developer" && a.Desktop.Available()
}

// checkDesktopVideo starts the system encoder check before the first
// connection: the hello offers video only once it has passed, and waits for
// it only briefly.
func (a *Agent) checkDesktopVideo() {
	if a.desktopReady() {
		a.Desktop.CheckVideo()
	}
}

// desktopCapabilities: desktop_control_v1 with desktop control;
// desktop_view_v1, the owner's Live Desktop view (desktop_view);
// desktop_input_v1, shared control from it (desktop_input, desktop_ai);
// desktop_video_v1, its picture as H.264 from the system encoder
// (desktop_video), where that encoder works.
func (a *Agent) desktopCapabilities() []string {
	if !a.desktopReady() {
		return nil
	}
	capabilities := []string{"desktop_control_v1", "desktop_view_v1", "desktop_input_v1", "private_file_v1"}
	if a.Desktop.VideoAvailable() {
		capabilities = append(capabilities, "desktop_video_v1")
	}
	return capabilities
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
		a.log("info", "Live Desktop video: offering H.264 to the Realtime SFU")
	case "ready":
		a.log("success", "Live Desktop video: connected; sending H.264")
	case "ended":
		a.log("info", "Live Desktop video: ended ("+signal.Reason+"); viewers use JPEG frames")
	}
}

// stopDesktop ends watching and releases every key and button a viewer held,
// when the Relay connection ends. A paused AI stays paused.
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
			a.log("info", "Live Desktop video: a viewer asked for H.264 video")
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
		case "pause":
			go a.Desktop.PauseAI() // waits for the AI's current step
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
// needed). Anything but a watch or options stops capture.
func (a *Agent) desktopViewControl(event desktopEvent) {
	switch event.Action {
	case "watch":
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

// SetAIPaused pauses or resumes the AI's desktop input from this computer.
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
