//go:build darwin

package desktop

import (
	"bufio"
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/mackeys"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// TestMacLockScreenTyping types into this user's own lock screen without
// pressing Return, then clears the field, with a screenshot after each step.
// It runs only on a locked Mac when REMOTE_ARC_LOCK_TYPING_DIR names a folder
// for the screenshots.
func TestMacLockScreenTyping(t *testing.T) {
	dir := os.Getenv("REMOTE_ARC_LOCK_TYPING_DIR")
	if dir == "" {
		t.Skip("set REMOTE_ARC_LOCK_TYPING_DIR on a locked Mac to run")
	}
	p := &macPlatform{}
	if reason := p.LockReason(); reason != LockScreen {
		t.Skipf("this user's screen is not locked (reason %q)", reason)
	}
	if err := mackeys.Load(); err != nil {
		t.Fatal(err)
	}
	if err := mackeys.Wake("10"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(mackeys.WakeSettle)
	shot := func(name string) {
		time.Sleep(500 * time.Millisecond)
		if out, err := exec.Command(screencapture, "-x", filepath.Join(dir, name)).CombinedOutput(); err != nil {
			t.Fatalf("screencapture: %v %s", err, out)
		}
	}
	shot("before.png")
	if err := mackeys.Type(utf16.Encode([]rune("ab€😀"))); err != nil {
		t.Fatal(err)
	}
	shot("typed.png")
	if err := mackeys.ClearField(); err != nil {
		t.Fatal(err)
	}
	shot("cleared.png")
	if reason := p.LockReason(); reason != LockScreen {
		t.Fatalf("the screen should still be locked, got %q", reason)
	}
}

// macLockScreenFrame waits for a Live Desktop frame of the lock screen that
// ok accepts, as a viewer gets it once the lock screen has settled.
func macLockScreenFrame(t *testing.T, m *Manager, what string, ok func(map[string]any) bool) map[string]any {
	t.Helper()
	var last map[string]any
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(400 * time.Millisecond) {
		msg := m.liveFrame()
		if msg != nil {
			last = msg
		}
		if msg != nil && msg["state"] == LiveStateLive && msg["lock"] == LockScreen && ok(msg) {
			return msg
		}
	}
	t.Fatalf("no %s of the lock screen; the last frame was state %v, lock %v", what, last["state"], last["lock"])
	return nil
}

// TestMacLockScreenLive checks, on a Mac locked at this user's own lock
// screen, what a viewer gets: Live Desktop's JPEG frame and its H.264 video
// (the system encoder, with the publication faked) both show the lock screen,
// marked "screen", with nothing painted over. It runs only when
// REMOTE_ARC_LOCK_LIVE_DIR names a folder for the frame and the video.
func TestMacLockScreenLive(t *testing.T) {
	dir := os.Getenv("REMOTE_ARC_LOCK_LIVE_DIR")
	if dir == "" {
		t.Skip("set REMOTE_ARC_LOCK_LIVE_DIR on a locked Mac to run")
	}
	if reason := (&macPlatform{}).LockReason(); reason != LockScreen {
		t.Skipf("this user's screen is not locked (reason %q)", reason)
	}

	// Video: every viewer plays it, so the frame carries only its details.
	video := newManager(&macPlatform{}, time.Now)
	sink := &fakeSink{id: "lock-check", ready: true, done: make(chan struct{})}
	video.live.mu.Lock()
	video.live.video.check = checked(true)
	video.live.video.sink = sink
	video.live.video.only = true
	video.live.mu.Unlock()
	details := macLockScreenFrame(t, video, "video", func(msg map[string]any) bool {
		_, hasData := msg["data"]
		return !hasData && len(sink.written()) > 0
	})
	if masked, ok := details["masked_windows"]; ok {
		t.Fatalf("the lock screen was painted over: %v windows", masked)
	}
	frames := sink.written()
	if !frames[0].Key || len(frames[0].Data) == 0 {
		t.Fatalf("the first video frame should be a key frame with data: key=%v bytes=%d", frames[0].Key, len(frames[0].Data))
	}
	var stream []byte
	for _, f := range frames {
		stream = append(stream, f.Data...)
	}
	if err := os.WriteFile(filepath.Join(dir, "lock-video.h264"), stream, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("video: %d frames, %d bytes, %vx%v", len(frames), len(stream), details["width"], details["height"])
	video.endVideo()

	// JPEG frames, for viewers without video.
	picture := newManager(&macPlatform{}, time.Now)
	msg := macLockScreenFrame(t, picture, "picture", func(msg map[string]any) bool {
		data, _ := msg["data"].(string)
		return data != ""
	})
	if masked, ok := msg["masked_windows"]; ok {
		t.Fatalf("the lock screen was painted over: %v windows", masked)
	}
	jpeg, err := base64.StdEncoding.DecodeString(msg["data"].(string))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "lock-frame.jpg"), jpeg, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Logf("picture: %d bytes, %vx%v", len(jpeg), msg["width"], msg["height"])
}

// TestMacUnlockFromStdin unlocks this user's own lock screen through
// desktop_act action=unlock, as the AI does, with the password read from
// standard input (one line) standing in for the owner's one-time secret. It
// checks the next Live Desktop frame is no longer marked as the lock screen
// (it is not saved), then locks the screen again with desktop_act
// action=lock. The password is read before anything else and never printed.
// It runs only on a locked Mac with REMOTE_ARC_UNLOCK_STDIN=1.
func TestMacUnlockFromStdin(t *testing.T) {
	if os.Getenv("REMOTE_ARC_UNLOCK_STDIN") != "1" {
		t.Skip("set REMOTE_ARC_UNLOCK_STDIN=1 on a locked Mac, with the password on standard input, to run")
	}
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		t.Fatal("no password on standard input")
	}
	password := strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	m := newManager(&macPlatform{}, time.Now)
	if reason := m.lockReason(); reason != LockScreen {
		t.Fatalf("this user's screen is not locked (reason %q)", reason)
	}
	// The AI's path: desktop_act with a handle, whose password the owner
	// entered (here, standard input stands in for the one-time secret).
	const handle = "sec_aaaaaaaaaaaaaaaaaaaaaaaa"
	m.SetUnlockSecrets(func(h string) (string, error) {
		if h != handle {
			t.Fatalf("asked for secret %q", h)
		}
		return password, nil
	})
	policy := protocol.Policy{DesktopControlEnabled: true}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	started := time.Now()
	out, err := m.Call(ctx, "desktop_act", map[string]any{"action": "unlock", "secret": handle}, policy)
	if err != nil {
		t.Fatalf("unlock: %v", err)
	}
	result := out.(map[string]any)
	t.Logf("unlocked in %v (was locked: %v)", time.Since(started).Round(time.Millisecond), result["was_locked"])
	if result["was_locked"] != true || m.lockReason() != "" {
		t.Fatalf("the screen should be unlocked: %v, reason %q", result, m.lockReason())
	}
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(300 * time.Millisecond) {
		if msg := m.liveFrame(); msg != nil && msg["state"] == LiveStateLive {
			if _, marked := msg["lock"]; marked {
				t.Fatal("an unlocked screen's frame is still marked as the lock screen")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no live frame after unlocking")
		}
	}

	// Lock it again, as the owner left it, as the AI does.
	started = time.Now()
	out, err = m.Call(ctx, "desktop_act", map[string]any{"action": "lock"}, policy)
	if err != nil {
		t.Fatalf("lock: %v (lock it at the computer)", err)
	}
	if result := out.(map[string]any); result["locked"] != true || result["was_locked"] != false || m.lockReason() != LockScreen {
		t.Fatalf("the screen should be locked again: %v, reason %q", result, m.lockReason())
	}
	t.Logf("locked again in %v", time.Since(started).Round(time.Millisecond))
}
