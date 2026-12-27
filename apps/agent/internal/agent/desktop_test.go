package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

func hasTool(a *Agent, name string) bool {
	for _, tool := range a.hello(context.Background())["tools"].([]string) {
		if tool == name {
			return true
		}
	}
	return false
}

// Desktop control reaches as far as the terminal, so it follows the same
// mode and pause gates, and is advertised only where the computer can serve
// it (Windows, or Linux with an X11 display).
func TestDesktopControlFollowsModePauseAndPlatform(t *testing.T) {
	for _, mode := range []string{"safe", "developer", "managed"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("REMOTEARC_HOME", t.TempDir())
			cfg := config.Config{DeviceID: "fixture", DeviceToken: "secret", Origin: "https://example.com", Mode: mode}
			if e := config.Save(cfg); e != nil {
				t.Fatal(e)
			}
			a := New(cfg, "test", false, nil)
			defer a.Browser.Close()
			if mode == "developer" {
				a.Core.Mode = "developer"
			}
			advertised := hasTool(a, "desktop_snapshot")
			if mode != "managed" || !a.Desktop.Available() {
				if advertised {
					t.Fatalf("%s mode on %s advertised desktop control", mode, runtime.GOOS)
				}
				_, e := a.dispatch(context.Background(), protocol.Call{Tool: "desktop_act", Arguments: map[string]any{}, Policy: protocol.Policy{DesktopControlEnabled: true}})
				if e == nil || !strings.HasPrefix(e.Error(), "DESKTOP_UNSUPPORTED:") {
					t.Fatalf("want DESKTOP_UNSUPPORTED, got %v", e)
				}
				return
			}
			if !advertised {
				t.Fatal("an Agent in terminal mode on a computer that can serve it advertises desktop control")
			}
			// The owner's setting arrives with every call; without it nothing runs.
			_, e := a.dispatch(context.Background(), protocol.Call{Tool: "desktop_snapshot", Arguments: map[string]any{}})
			if e == nil || !strings.HasPrefix(e.Error(), "DESKTOP_CONTROL_DISABLED:") {
				t.Fatalf("want DESKTOP_CONTROL_DISABLED, got %v", e)
			}
		})
	}
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	cfg := config.Config{DeviceID: "fixture", DeviceToken: "secret", Origin: "https://example.com", Mode: "managed", ExecutionPaused: true}
	if e := config.Save(cfg); e != nil {
		t.Fatal(e)
	}
	wake := NewWake(cfg, "test", nil)
	if wake.desktopReady() || hasTool(wake, "desktop_snapshot") || hasTool(wake, "desktop_act") {
		t.Fatal("a wake-only Agent has no desktop control")
	}
	if _, e := wake.dispatch(context.Background(), protocol.Call{Tool: "desktop_snapshot", Arguments: map[string]any{}, Policy: protocol.Policy{DesktopControlEnabled: true}}); e == nil || !strings.Contains(e.Error(), "paused") {
		t.Fatalf("a paused Agent ran a desktop tool: %v", e)
	}
}

// Live Desktop follows the same gates as desktop control: viewing and shared
// control are advertised with it, and a watch, input or AI control on a
// computer that cannot serve it, or in safe or developer mode, does nothing.
func TestDesktopViewFollowsDesktopControl(t *testing.T) {
	for _, mode := range []string{"safe", "managed"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("REMOTEARC_HOME", t.TempDir())
			cfg := config.Config{DeviceID: "fixture", DeviceToken: "secret", Origin: "https://example.com", Mode: mode}
			if e := config.Save(cfg); e != nil {
				t.Fatal(e)
			}
			a := New(cfg, "test", false, nil)
			defer a.Browser.Close()
			defer a.Desktop.StopLive()
			// The encoder check runs once, in the background; its answer is
			// known here unless it is still running after a few seconds.
			passedBefore := a.desktopReady() && a.Desktop.VideoAvailable()
			hello := a.hello(context.Background())
			capabilities := hello["capabilities"].([]string)
			// Without desktop control the hello says why, so the Dashboard can.
			reason, _ := hello["device"].(map[string]any)["desktopUnavailable"].(string)
			switch {
			case a.desktopReady() && reason != "":
				t.Fatalf("a ready computer sent a reason: %q", reason)
			case !a.desktopReady() && mode == "safe" && reason != desktop.UnavailableAgentMode:
				t.Fatalf("safe mode gives %q", reason)
			case !a.desktopReady() && mode != "safe" && (reason == "" || reason != a.Desktop.UnavailableCode()):
				t.Fatalf("the computer's reason is sent: %q", reason)
			}
			for _, name := range []string{"desktop_view_v1", "desktop_input_v1"} {
				advertised := false
				for _, c := range capabilities {
					advertised = advertised || c == name
				}
				if advertised != a.desktopReady() {
					t.Fatalf("%s advertised=%v, desktop control ready=%v", name, advertised, a.desktopReady())
				}
			}
			video := false
			for _, c := range capabilities {
				video = video || c == "desktop_video_v1"
			}
			if video && !(a.desktopReady() && a.Desktop.VideoAvailable()) {
				t.Fatal("desktop_video_v1 advertised without desktop control and a working system encoder")
			}
			if passedBefore && !video {
				t.Fatal("desktop_video_v1 left out although the encoder check had passed")
			}
			if slices.Contains(capabilities, "desktop_stream_limits_v1") != video {
				t.Fatal("desktop_stream_limits_v1 goes with desktop_video_v1")
			}
			for _, msg := range []string{
				`{"type":"desktop_view","action":"watch","video_only":true}`,
				`{"type":"desktop_view","action":"watch","video_only":true,"max_width":1920,"max_fps":30}`,
				`{"type":"desktop_video","action":"start","stream_id":"s1"}`,
				`{"type":"desktop_video","action":"answer","stream_id":"s1","sdp":"v=0"}`,
				`{"type":"desktop_video","action":"stop","stream_id":"s1"}`,
				// A point off the screen, so a computer that can serve input
				// refuses it instead of clicking: CI runs other packages'
				// window tests on the same desktop at the same time.
				`{"type":"desktop_input","session":"s1","seq":1,"event":{"kind":"click","x":2,"y":0.5,"display":0}}`,
				`{"type":"desktop_ai","action":"state"}`,
			} {
				var kind struct{ Type string }
				_ = json.Unmarshal([]byte(msg), &kind)
				if !a.desktopMessage(kind.Type, []byte(msg)) {
					t.Fatalf("%s is a Live Desktop message", kind.Type)
				}
			}
			if !a.desktopReady() {
				select {
				case msg := <-a.Desktop.LiveMessages():
					t.Fatalf("a computer without desktop control sent %v", msg)
				case msg := <-a.Desktop.ControlMessages():
					t.Fatalf("a computer without desktop control answered %v", msg)
				case <-time.After(300 * time.Millisecond):
				}
			}
			if a.desktopMessage("runner_view", []byte(`{}`)) {
				t.Fatal("other messages are left to the read loop")
			}
			if !a.desktopMessage("desktop_view", []byte(`{`)) {
				t.Fatal("a Live Desktop message that does not parse is dropped, not left to the read loop")
			}
			a.desktopViewControl(desktopEvent{Action: "anything else"})
		})
	}
	var wake Agent
	if !wake.desktopMessage("desktop_input", []byte(`{}`)) {
		t.Fatal("an Agent without desktop control drops Live Desktop messages")
	}
}

// The owner's pause and resume from Live Desktop reach the computer, and its
// answer goes back to the Relay; a Relay that can no longer take messages
// ends the connection.
func TestDesktopPauseAndResumeReachTheRelay(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	cfg := config.Config{DeviceID: "fixture", DeviceToken: "secret", Origin: "https://example.com", Mode: "managed"}
	if e := config.Save(cfg); e != nil {
		t.Fatal(e)
	}
	a := New(cfg, "test", false, nil)
	defer a.Browser.Close()
	defer a.Desktop.StopLive()
	if !a.desktopServes() {
		t.Skipf("this %s computer serves no desktop control", runtime.GOOS)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	sent := make(chan any, 16)
	ended := make(chan struct{})
	var closed atomic.Bool
	a.forwardDesktop(ctx, func(message any) error {
		if closed.Load() {
			return errors.New("the connection closed")
		}
		sent <- message
		return nil
	}, func() { close(ended) })
	paused := func(want bool) {
		deadline := time.After(5 * time.Second)
		for {
			select {
			case message := <-sent:
				state, _ := message.(map[string]any)
				if state["type"] != desktop.ControlStateType {
					continue
				}
				if state["ai_paused"] != want {
					t.Fatalf("want ai_paused=%v, the Relay got %v", want, state)
				}
				return
			case <-deadline:
				t.Fatalf("the Relay got no state with ai_paused=%v", want)
			}
		}
	}
	a.desktopMessage("desktop_ai", []byte(`{"type":"desktop_ai","action":"pause"}`))
	paused(true)
	a.desktopMessage("desktop_ai", []byte(`{"type":"desktop_ai","action":"resume"}`))
	paused(false)
	closed.Store(true)
	a.desktopMessage("desktop_ai", []byte(`{"type":"desktop_ai","action":"state"}`))
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("a Relay that cannot take messages did not end the connection")
	}
}

// A view that stays on JPEG says why in the computer's own log: each step of
// the video publication, with the reason it ended, and never the SDP.
func TestDesktopVideoStepsAreLogged(t *testing.T) {
	var out bytes.Buffer
	a := &Agent{Journal: &journal.Journal{Dir: t.TempDir(), Output: &out}}
	a.logVideo(desktopvideo.Signal{Action: "offer", SDP: "v=0 o=- secret-session"})
	a.logVideo(desktopvideo.Signal{Action: "ready"})
	a.logVideo(desktopvideo.Signal{Action: "ended", Reason: "no connection to the Realtime SFU in time (UDP may be blocked)"})
	a.logVideo(desktopvideo.Signal{Action: "keyframe"})
	got := out.String()
	for _, want := range []string{
		"info    Live Desktop video: offering " + desktopvideo.Codec() + " to the Realtime SFU",
		"success Live Desktop video: connected; sending " + desktopvideo.Codec(),
		"info    Live Desktop video: ended (no connection to the Realtime SFU in time (UDP may be blocked)); viewers use JPEG frames",
	} {
		if !strings.Contains(got, want) {
			t.Fatalf("the log lacks %q:\n%s", want, got)
		}
	}
	if n := strings.Count(got, "Live Desktop video:"); n != 3 {
		t.Fatalf("only the publication's steps are logged, got %d lines:\n%s", n, got)
	}
	if strings.Contains(got, "v=0") || strings.Contains(got, "secret-session") {
		t.Fatal("the SDP reached the log")
	}
}

// The desktop app's tray reads DesktopStatus from the local status endpoint:
// nothing where this Agent serves no desktop control, otherwise whether the
// AI is acting and whether the person paused it.
func TestDesktopStatusForTheTray(t *testing.T) {
	for _, mode := range []string{"safe", "managed"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("REMOTEARC_HOME", t.TempDir())
			cfg := config.Config{DeviceID: "fixture", DeviceToken: "secret", Origin: "https://example.com", Mode: mode}
			if e := config.Save(cfg); e != nil {
				t.Fatal(e)
			}
			a := New(cfg, "test", false, nil)
			defer a.Browser.Close()
			status := a.DesktopStatus()
			if !a.desktopReady() {
				if status != nil {
					t.Fatalf("%s mode on %s reports desktop status: %v", mode, runtime.GOOS, status)
				}
				return
			}
			if status["ai_active"] != false || status["ai_paused"] != false {
				t.Fatalf("an idle desktop: %v", status)
			}
			a.SetAIPaused(true)
			if a.DesktopStatus()["ai_paused"] != true {
				t.Fatal("pausing from the tray shows as paused")
			}
			a.SetAIPaused(false)
			<-a.Desktop.ResumeAI() // one more waits until the first has counted
			if a.DesktopStatus()["ai_paused"] != false {
				t.Fatal("resuming from the tray shows as running")
			}
		})
	}
	var bare Agent
	if bare.DesktopStatus() != nil {
		t.Fatal("a wake-only Agent has no desktop status")
	}
	bare.SetAIPaused(true) // must not panic without a desktop manager
}

func TestDesktopCallsStopBeforeTheRelayStopsWaiting(t *testing.T) {
	for remaining, want := range map[time.Duration]time.Duration{
		45 * time.Second: 42 * time.Second, // time left for the answer to reach the Relay
		10 * time.Second: 7 * time.Second,
		5 * time.Second:  5 * time.Second, // too little to keep any back
	} {
		if got := desktopDeadline(remaining); got != want {
			t.Fatalf("%v left: want %v, got %v", remaining, want, got)
		}
	}
}

// A watch says how large and how often the streamed screen may be; one from
// an older Relay says nothing.
func TestDesktopWatchCarriesTheStreamLimits(t *testing.T) {
	for raw, want := range map[string][2]int{
		`{"action":"watch","video_only":true,"max_width":1920,"max_fps":30}`: {1920, 30},
		`{"action":"watch","video_only":true}`:                               {0, 0},
	} {
		var event desktopEvent
		if err := json.Unmarshal([]byte(raw), &event); err != nil {
			t.Fatal(err)
		}
		if got := [2]int{event.MaxWidth, event.MaxFPS}; got != want {
			t.Fatalf("%s: %v, want %v", raw, got, want)
		}
	}
}
