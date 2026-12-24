package desktop

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/color"
	"image/jpeg"
	"sync"
	"testing"
	"time"
)

func TestLiveFrameIsTheOwnersWholeScreenBoundedAndScaled(t *testing.T) {
	m, _, _ := fixture(t)
	msg := m.liveFrame()
	if msg["type"] != LiveFrameType || msg["state"] != LiveStateLive {
		t.Fatalf("frame: %v", msg["state"])
	}
	if msg["width"] != 1280 || msg["height"] != 720 {
		t.Fatalf("a 2732x1536 display is sent at 1280x720, got %vx%v", msg["width"], msg["height"])
	}
	if msg["masked_windows"] != nil || msg["masked"] != nil {
		t.Fatalf("nothing is masked for the owner: %v", msg["masked_windows"])
	}
	data, err := base64.StdEncoding.DecodeString(msg["data"].(string))
	if err != nil || len(data) > liveMaxFrameBytes {
		t.Fatalf("frame must be base64 JPEG within %d bytes: %d %v", liveMaxFrameBytes, len(data), err)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	// The 1Password window (physical 1300..1900 x 0..400, about 609..890 x
	// 0..187 in the frame) shows, as the rest of the screen does.
	inside := color.GrayModel.Convert(decoded.At(750, 20)).(color.Gray)
	outside := color.GrayModel.Convert(decoded.At(300, 600)).(color.Gray)
	if inside.Y < 200 || outside.Y < 200 {
		t.Fatalf("window %d, elsewhere %d", inside.Y, outside.Y)
	}
	display := msg["display"].(map[string]any)
	if display["index"] != 0 || display["count"] != 1 {
		t.Fatalf("display: %v", display)
	}
}

func TestLiveFrameSendsNoPixelsWhenUnsafe(t *testing.T) {
	m, f, _ := fixture(t)
	f.locked = true
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["data"] != nil {
		t.Fatalf("a locked computer sends no pixels: %v", msg)
	}
	f.locked = false
	f.windowsErr = errors.New("window list unavailable")
	if msg := m.liveFrame(); msg["state"] != LiveStateError || msg["data"] != nil {
		t.Fatalf("without the window list nothing can be masked, so no pixels: %v", msg)
	}
}

// reasonPlatform is a platform that can tell why it is locked, as macOS can.
type reasonPlatform struct {
	*fakePlatform
	reason string
}

func (r *reasonPlatform) Locked() bool       { return r.reason != "" }
func (r *reasonPlatform) LockReason() string { return r.reason }

func TestLiveFrameSaysWhyTheComputerIsLocked(t *testing.T) {
	m, f, _ := fixture(t)
	f.locked = true
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["lock"] != LockScreen {
		t.Fatalf("a platform that cannot tell why counts as a locked screen: %v", msg)
	}
	f.locked = false
	r := &reasonPlatform{fakePlatform: f}
	m.p = r
	for _, reason := range []string{LockScreen, LockOtherUser, LockLoginWindow} {
		r.reason = reason
		msg := m.liveFrame()
		if msg["state"] != LiveStateLocked || msg["lock"] != reason || msg["data"] != nil || msg["patches"] != nil {
			t.Fatalf("%s: a locked frame says why and has no pixels: %v", reason, msg)
		}
	}
	captures := 0
	f.onCapture = func() { captures++ }
	r.reason = LockOtherUser
	m.liveFrame()
	if captures != 0 {
		t.Fatal("another user's session is never captured")
	}
	r.reason = ""
	if msg := m.liveFrame(); msg["state"] != LiveStateLive || msg["lock"] != nil {
		t.Fatalf("an unlocked screen is live again: %v", msg)
	}
}

func TestLiveFrameFollowsThePointerAcrossDisplays(t *testing.T) {
	m, f, _ := fixture(t)
	f.displays = []Display{{Bounds: Rect{0, 0, 1920, 1080}, Primary: true}, {Bounds: Rect{1920, 0, 1280, 1024}}}
	f.cursor = [2]int{2000, 500}
	msg := m.liveFrame()
	if msg["display"].(map[string]any)["index"] != 1 || msg["width"] != 1280 || msg["height"] != 1024 {
		t.Fatalf("frame shows the display under the pointer: %v %vx%v", msg["display"], msg["width"], msg["height"])
	}
	user := msg["cursor"].(map[string]any)["user"].(map[string]any)
	if user["x"] != 0.0629 || user["y"] != 0.4888 {
		t.Fatalf("pointer is a fraction of that display, got %v", user)
	}
}

func TestLiveCursorShowsBothPointersAtOnce(t *testing.T) {
	m, f, clock := fixture(t)
	m.liveFrame() // the viewer has a frame, so pointers can be placed on it

	cursor := m.liveCursor()
	if cursor["ai"] != nil || cursor["user"] == nil || cursor["ai_active"] != false {
		t.Fatalf("before any AI input only the person's pointer shows: %v", cursor)
	}

	snap(t, m, map[string]any{})
	if _, err := act(m, map[string]any{"snapshot_id": "d1", "action": "click", "x": 683.0, "y": 384.0}); err != nil {
		t.Fatal(err)
	}
	cursor = m.liveCursor()
	ai, _ := cursor["ai"].(map[string]any)
	if ai == nil || ai["action"] != "click" || ai["acting"] != false || ai["seq"] != 1 {
		t.Fatalf("after AI input Remote Arc's pointer shows: %v", cursor)
	}
	if ai["x"] != 0.5005 || ai["y"] != 0.5010 {
		t.Fatalf("AI pointer is where it clicked (physical 1367,769): %v", ai)
	}

	// The person moves their mouse: both pointers stay, each in its own place.
	*clock = clock.Add(time.Second)
	f.lastUser = *clock
	f.cursor = [2]int{200, 100}
	cursor = m.liveCursor()
	user, _ := cursor["user"].(map[string]any)
	ai, _ = cursor["ai"].(map[string]any)
	if user == nil || ai == nil || cursor["user_active"] != true {
		t.Fatalf("both pointers show while the person moves: %v", cursor)
	}
	if ai["x"] != 0.5005 || user["x"] != 0.0734 {
		t.Fatalf("each pointer keeps its own place: ai %v user %v", ai, user)
	}

	// Remote Arc's pointer stays while the AI is working, and goes once it
	// has been idle for a few minutes.
	*clock = clock.Add(indicatorLinger + time.Second)
	cursor = m.liveCursor()
	if cursor["ai"] == nil || cursor["ai_active"] != false {
		t.Fatalf("a pausing AI keeps its pointer: %v", cursor)
	}
	*clock = clock.Add(aiPointerShown)
	if m.liveCursor()["ai"] != nil {
		t.Fatal("an AI idle for minutes no longer shows a pointer")
	}
}

func TestLiveCursorWhileAClickBorrowsThePointer(t *testing.T) {
	m, f, _ := fixture(t)
	m.liveFrame()
	snap(t, m, map[string]any{})
	var during map[string]any
	f.onSend = func(i int) {
		if i == 2 && during == nil {
			during = m.liveCursor()
		}
	}
	if _, err := act(m, map[string]any{"snapshot_id": "d1", "action": "click", "x": 683.0, "y": 384.0}); err != nil {
		t.Fatal(err)
	}
	if during["user"] != nil || during["ai"].(map[string]any)["acting"] != true {
		t.Fatalf("while the AI's click holds the pointer only Remote Arc's is drawn: %v", during)
	}
}

func TestLiveCursorTypingKeepsThePointer(t *testing.T) {
	m, _, _ := fixture(t)
	m.liveFrame()
	snap(t, m, map[string]any{})
	if _, err := act(m, map[string]any{"snapshot_id": "d1", "action": "click", "x": 10.0, "y": 10.0}); err != nil {
		t.Fatal(err)
	}
	if _, err := act(m, map[string]any{"snapshot_id": "d1", "action": "type", "text": "hi"}); err != nil {
		t.Fatal(err)
	}
	ai := m.liveCursor()["ai"].(map[string]any)
	if ai["action"] != "type" || ai["seq"] != 2 || ai["x"] != 0.0079 {
		t.Fatalf("typing is a new AI action at the same pointer: %v", ai)
	}
}

func TestLiveCursorChangeSendsOnlyChanges(t *testing.T) {
	m, f, clock := fixture(t)
	if m.liveCursorChange() != nil {
		t.Fatal("no pointer message before the first frame")
	}
	m.liveFrame()
	if m.liveCursorChange() != nil {
		t.Fatal("an unchanged pointer is not sent again right after the frame")
	}
	f.cursor = [2]int{300, 300}
	if msg := m.liveCursorChange(); msg == nil || msg["type"] != LiveCursorType {
		t.Fatalf("a moved pointer is sent: %v", msg)
	}
	if m.liveCursorChange() != nil {
		t.Fatal("sent once per change")
	}
	*clock = clock.Add(liveCursorKeepalive)
	if m.liveCursorChange() == nil {
		t.Fatal("an unchanged pointer is resent periodically for late viewers")
	}
}

// liveClock is a clock the live loop's goroutine can read safely.
type liveClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *liveClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *liveClock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func TestLiveLoopRunsOnlyWhileLeased(t *testing.T) {
	_, f, _ := fixture(t)
	clock := &liveClock{t: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)}
	m := newManager(f, clock.now)
	messages := m.LiveMessages()
	m.LiveHeartbeat(true)
	select {
	case msg := <-messages:
		if msg["type"] != LiveFrameType || msg["state"] != LiveStateLive {
			t.Fatalf("first message is a frame: %v", msg["state"])
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no frame while watching")
	}
	// The lease runs out without another heartbeat.
	clock.add(liveLease + time.Second)
	deadline := time.Now().Add(5 * time.Second)
	for {
		m.live.mu.Lock()
		running := m.live.running
		m.live.mu.Unlock()
		if !running {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("capture kept running after the lease expired")
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Drain, then a stopped view sends nothing more.
	for len(messages) > 0 {
		<-messages
	}
	time.Sleep(3 * liveTick)
	if len(messages) != 0 {
		t.Fatal("no messages after the view stopped")
	}
}

// The local status says for a while longer that somebody watches: a page that
// loads again stops and starts the view.
func TestSomebodyWhoStoppedWatchingIsExpectedBackForAMinute(t *testing.T) {
	_, f, _ := fixture(t)
	clock := &liveClock{t: time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)}
	m := newManager(f, clock.now)
	watched := func(want bool, when string) {
		t.Helper()
		if got := m.LiveWatched(); got != want {
			t.Fatalf("%s: watched %v", when, got)
		}
	}
	watched(false, "at the start")
	m.StopLive()
	watched(false, "the end of a connection that nobody watched on")
	m.LiveHeartbeat(true)
	watched(true, "while someone watches")
	clock.add(20 * time.Second)
	m.StopLive()
	clock.add(liveReturn - time.Second)
	watched(true, "just before the minute is over")
	m.StopLive() // the connection ends too
	clock.add(time.Second)
	watched(false, "a minute after they stopped")
	m.LiveHeartbeat(true)
	watched(true, "once they are back")
	clock.add(liveReturn)
	watched(false, "a minute after the last heartbeat")
	m.LiveHeartbeat(true)
	clock.add(-24 * time.Hour)
	watched(false, "after the clock was set back a day")
	m.StopLive()
}

type notReady struct{ *fakePlatform }

func (notReady) Ready() error { return errors.New("no desktop session") }

func TestLiveStopEndsAtOnceAndUnsupportedSaysSo(t *testing.T) {
	m, _, _ := fixture(t)
	m.LiveHeartbeat(true)
	m.StopLive()
	m.live.mu.Lock()
	until := m.live.until
	m.live.mu.Unlock()
	if !until.IsZero() {
		t.Fatal("stop clears the lease")
	}

	_, f, _ := fixture(t)
	u := newManager(notReady{f}, time.Now)
	if u.UnavailableCode() != UnavailableOther || m.UnavailableCode() != "" {
		t.Fatalf("reason codes: %q %q", u.UnavailableCode(), m.UnavailableCode())
	}
	u.LiveHeartbeat(true)
	select {
	case msg := <-u.LiveMessages():
		if msg["state"] != LiveStateUnsupported || msg["data"] != nil {
			t.Fatalf("unsupported computer: %v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("an unsupported computer must say so")
	}
}

// The computer's own indicator (the desktop app's menu bar or tray) shows
// while the AI acts and for a short while after, then goes.
func TestAIActiveForTheLocalIndicator(t *testing.T) {
	m, _, clock := fixture(t)
	if m.AIActive() {
		t.Fatal("no AI input yet, so no indicator")
	}
	snap(t, m, map[string]any{})
	if !m.AIActive() {
		t.Fatal("looking at the screen counts as using the desktop")
	}
	if _, err := act(m, map[string]any{"snapshot_id": "d1", "action": "click", "x": 10.0, "y": 10.0}); err != nil {
		t.Fatal(err)
	}
	*clock = clock.Add(indicatorLinger - time.Second)
	if !m.AIActive() {
		t.Fatal("the indicator lingers between steps")
	}
	*clock = clock.Add(2 * time.Second)
	if m.AIActive() {
		t.Fatal("the indicator goes once the AI has stopped")
	}
	var none *Manager
	if none.AIActive() {
		t.Fatal("no desktop manager, no indicator")
	}
}
