package desktop

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"
)

func drainControl(m *Manager) []map[string]any {
	out := []map[string]any{}
	messages := m.ControlMessages()
	for {
		select {
		case msg := <-messages:
			out = append(out, msg)
		default:
			return out
		}
	}
}

func TestRemoteInputGoesToTheComputerInOrder(t *testing.T) {
	m, f, _ := fixture(t)
	// A click in the middle of the screen: fractions of the display.
	m.RemoteInput("s1", 1, map[string]any{"kind": "click", "x": 0.25, "y": 0.25, "display": 0.0})
	if !hasButtonAt(f.sent, 683, 384) {
		t.Fatalf("the owner's click lands at the physical point: %+v", f.sent)
	}
	// The same message again, or an older one, is dropped.
	f.sent = nil
	m.RemoteInput("s1", 1, map[string]any{"kind": "click", "x": 0.25, "y": 0.25, "display": 0.0})
	m.RemoteInput("s1", 0, map[string]any{"kind": "move", "x": 0.5, "y": 0.5, "display": 0.0})
	if len(f.sent) != 0 {
		t.Fatalf("replayed or stale input is dropped: %+v", f.sent)
	}
	// Another viewer has its own sequence.
	m.RemoteInput("s2", 1, map[string]any{"kind": "move", "x": 0.5, "y": 0.5, "display": 0.0})
	if len(f.sent) != 1 || f.sent[0].X != 1366 || f.sent[0].Y != 768 {
		t.Fatalf("a second viewer's move: %+v", f.sent)
	}
	// Scrolling is bounded; typing goes in as text.
	f.sent = nil
	m.RemoteInput("s1", 2, map[string]any{"kind": "scroll", "x": 0.1, "y": 0.1, "display": 0.0, "dy": -500.0})
	m.RemoteInput("s1", 3, map[string]any{"kind": "text", "text": "hé"})
	if f.sent[1].Kind != StepWheel || f.sent[1].DY != -maxRemoteScroll {
		t.Fatalf("scroll is clamped: %+v", f.sent[1])
	}
	chars := 0
	for _, s := range f.sent {
		if s.Kind == StepChar {
			chars++
		}
	}
	if chars != 2 {
		t.Fatalf("text is typed as characters: %+v", f.sent)
	}
}

// The owner's input reaches every window of their own computer, password
// managers included (protected.go), but never a locked computer.
func TestRemoteInputReachesEveryWindowButNeverALockedComputer(t *testing.T) {
	m, f, _ := fixture(t)
	drainControl(m)
	// The 1Password window is at physical 1300..1900, 0..400.
	f.at = f.windows[1]
	m.RemoteInput("s1", 1, map[string]any{"kind": "click", "x": 0.55, "y": 0.1, "display": 0.0})
	if !hasButtonAt(f.sent, 1502, 153) {
		t.Fatalf("the owner clicks in the password manager: %+v", f.sent)
	}
	// Typing while it is in front.
	f.windows[0].Foreground, f.windows[1].Foreground = false, true
	m.RemoteInput("s1", 2, map[string]any{"kind": "text", "text": "s"})
	m.RemoteInput("s1", 3, map[string]any{"kind": "key", "key": "enter", "down": true})
	if last := f.sent[len(f.sent)-1]; last.Kind != StepKeyDown {
		t.Fatalf("the owner types into it: %+v", f.sent)
	}
	if refused := drainControl(m); len(refused) != 0 {
		t.Fatalf("nothing refused: %v", refused)
	}
	m.RemoteInput("s1", 4, map[string]any{"kind": "key", "key": "enter", "down": false})
	f.sent = nil
	f.windows[0].Foreground, f.windows[1].Foreground = true, false
	f.locked = true
	m.RemoteInput("s1", 5, map[string]any{"kind": "move", "x": 0.1, "y": 0.1, "display": 0.0})
	if len(f.sent) != 0 {
		t.Fatal("nothing reaches a locked computer")
	}
	f.locked = false
	// Points off the screen and screens that are gone are refused.
	m.RemoteInput("s1", 6, map[string]any{"kind": "move", "x": 1.5, "y": 0.1, "display": 0.0})
	m.RemoteInput("s1", 7, map[string]any{"kind": "move", "x": 0.5, "y": 0.1, "display": 3.0})
	m.RemoteInput("s1", 8, map[string]any{"kind": "launch", "x": 0.5, "y": 0.1})
	if len(f.sent) != 0 {
		t.Fatalf("bad input is refused: %+v", f.sent)
	}
}

func TestALeavingViewerReleasesWhatItHeld(t *testing.T) {
	m, f, _ := fixture(t)
	m.RemoteInput("s1", 1, map[string]any{"kind": "key", "key": "shift", "down": true})
	m.RemoteInput("s1", 2, map[string]any{"kind": "down", "x": 0.1, "y": 0.1, "display": 0.0})
	f.sent = nil
	m.EndInput("s1")
	ups := map[StepKind]bool{}
	for _, s := range f.sent {
		ups[s.Kind] = true
	}
	if !ups[StepKeyUp] || !ups[StepButtonUp] || len(f.sent) != 2 {
		t.Fatalf("held shift and button are released: %+v", f.sent)
	}
	// A dropped Relay connection releases every viewer's keys.
	m.RemoteInput("s2", 1, map[string]any{"kind": "key", "key": "ctrl", "down": true})
	f.sent = nil
	m.EndAllInput()
	if len(f.sent) != 1 || f.sent[0].Kind != StepKeyUp || f.sent[0].Key != "ctrl" {
		t.Fatalf("ctrl is released when the connection drops: %+v", f.sent)
	}
}

func TestPausingTheAIStopsItUntilTheOwnerResumes(t *testing.T) {
	m, f, _ := fixture(t)
	snap(t, m, map[string]any{})
	drainControl(m)
	m.PauseAI()
	if state := drainControl(m); len(state) != 1 || state[0]["ai_paused"] != true {
		t.Fatalf("viewers learn the AI is paused: %v", state)
	}
	_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "click", "x": 10.0, "y": 10.0})
	wantCode(t, err, ErrAIPaused)
	_, err = snapCall(m)
	wantCode(t, err, ErrAIPaused)
	// The owner's own input still works while the AI is paused.
	m.RemoteInput("s1", 1, map[string]any{"kind": "move", "x": 0.1, "y": 0.1, "display": 0.0})
	if len(f.sent) != 1 {
		t.Fatal("the owner keeps working while the AI is paused")
	}
	m.ResumeAI()
	if m.AIPaused() {
		t.Fatal("resumed")
	}
	_, err = act(m, map[string]any{"snapshot_id": "d1", "action": "click", "x": 10.0, "y": 10.0})
	wantCode(t, err, ErrStaleSnapshot)
}

func TestPausingStopsAnAIActionAtItsNextStep(t *testing.T) {
	m, f, _ := fixture(t)
	snap(t, m, map[string]any{})
	paused := make(chan struct{})
	f.onSend = func(i int) {
		if i == 3 {
			go func() {
				m.PauseAI()
				close(paused)
			}()
			// Wait until the pause is waiting for this action.
			for !m.ctl.pausing.Load() {
				time.Sleep(time.Millisecond)
			}
		}
	}
	_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "type", "text": "hello world"})
	wantCode(t, err, ErrAIPaused)
	<-paused
	if len(f.sent) != 3 || !m.AIPaused() {
		t.Fatalf("the action stopped after 3 steps and the AI is paused: %d %v", len(f.sent), m.AIPaused())
	}
}

func TestCaptureMasksAWindowThatOpensDuringIt(t *testing.T) {
	m, f, _ := fixture(t)
	f.windows = f.windows[:1] // only the editor before the capture
	vault := Window{Handle: 2, App: "1password.exe", Bounds: Rect{100, 100, 200, 200}}
	f.onCapture = func() { f.windows = append(f.windows, vault) }
	pixels, masked, err := m.captureMasked(f.displays[0].Bounds, f.windows)
	if err != nil || len(masked) != 1 || masked[0].kind != KindPasswordManager {
		t.Fatalf("the window that appeared is masked: %v %v", masked, err)
	}
	if c := pixels.RGBAAt(150, 150); c.R != 40 || c.G != 40 || c.B != 46 {
		t.Fatalf("its pixels are painted over: %+v", c)
	}

	// Locking during the capture, or losing the window list, sends nothing.
	f.onCapture = func() { f.locked = true }
	if _, _, err := m.captureMasked(f.displays[0].Bounds, f.windows); !errors.Is(err, errCaptureLocked) {
		t.Fatalf("locked during capture: %v", err)
	}
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["data"] != nil {
		t.Fatalf("the live view says locked: %v", msg)
	}
	f.locked = false
	f.onCapture = func() { f.windowsErr = errors.New("gone") }
	if _, _, err := m.captureMasked(f.displays[0].Bounds, f.windows); err == nil {
		t.Fatal("no pixels without the second window list")
	}
}

func TestLiveFramesSkipAnUnchangedScreenAndSpeedUpForTheOwner(t *testing.T) {
	m, _, clock := fixture(t)
	if m.liveFrame() == nil {
		t.Fatal("the first frame is sent")
	}
	if m.liveFrame() != nil {
		t.Fatal("an unchanged screen sends no new frame")
	}
	*clock = clock.Add(liveUnchangedKeepalive)
	if m.liveFrame() == nil {
		t.Fatal("an unchanged screen is still sent now and then")
	}
	if m.liveFrameEvery() != liveFrameEvery {
		t.Fatal("normal pace")
	}
	m.RemoteInput("s1", 1, map[string]any{"kind": "move", "x": 0.1, "y": 0.1, "display": 0.0})
	if m.liveFrameEvery() != liveControlFrameEvery {
		t.Fatal("frames come faster while the owner uses the computer")
	}
	m.LiveOptions(-1, "low")
	if m.liveFrameEvery() != liveLowControlEvery {
		t.Fatal("a slow connection gets fewer frames")
	}
	if w, _, q := m.liveFrameSize(Rect{0, 0, 2732, 1536}); w != liveLowMaxWidth || q != liveLowQuality {
		t.Fatalf("and smaller ones: %d q%d", w, q)
	}
	*clock = clock.Add(remoteActiveFor + time.Second)
	if m.liveFrameEvery() != liveLowFrameEvery {
		t.Fatal("back to the slow pace once the owner stops")
	}
}

func TestTheViewerCanChooseADisplay(t *testing.T) {
	m, f, _ := fixture(t)
	f.displays = []Display{{Bounds: Rect{0, 0, 1920, 1080}, Primary: true}, {Bounds: Rect{1920, 0, 1280, 1024}}}
	m.LiveOptions(1, "")
	msg := m.liveFrame()
	if msg["display"].(map[string]any)["index"] != 1 {
		t.Fatalf("the chosen display is shown: %v", msg["display"])
	}
	m.LiveOptions(-1, "")
	if m.liveFrame()["display"].(map[string]any)["index"] != 0 {
		t.Fatal("following the pointer again")
	}
}

func TestQueuedInputRunsInOrderAndNeverAfterTheConnectionEnds(t *testing.T) {
	m, f, _ := fixture(t)
	m.QueueInput("s1", 1, map[string]any{"kind": "key", "key": "shift", "down": true}, false)
	m.QueueInput("s1", 2, map[string]any{"kind": "text", "text": "ab"}, false)
	m.QueueInput("s1", 0, nil, true)
	waitFor(t, func() bool { return len(sentSteps(f)) == 4 })
	sent := sentSteps(f)
	if sent[0].Kind != StepKeyDown || sent[1].Char != 'a' || sent[2].Char != 'b' || sent[3].Kind != StepKeyUp {
		t.Fatalf("queued input keeps its order and the end releases shift: %+v", sent)
	}

	// Input queued before the connection dropped is not sent after it.
	generation := m.ctl.generation.Load()
	m.EndAllInput()
	m.remoteInput("s2", 1, map[string]any{"kind": "key", "key": "ctrl", "down": true}, generation)
	if len(sentSteps(f)) != 4 {
		t.Fatalf("a key from the old connection was pressed: %+v", sentSteps(f))
	}
}

func moveTo(x, y float64) map[string]any {
	return map[string]any{"kind": "move", "x": x, "y": y, "display": 0.0}
}

// A computer slower than the mouse (a Mac posting through osascript took
// 100 to 300 ms a move) must not fall behind it: moves waiting their turn
// collapse into the newest, the Relay connection is never held up, and a
// click after them is neither refused nor reordered.
func TestPointerMovesNeverBackUpBehindASlowComputer(t *testing.T) {
	m, f, _ := fixture(t)
	drainControl(m)
	busy, release := make(chan struct{}), make(chan struct{})
	var first sync.Once
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	// The computer takes its time with the first move.
	f.onSend = func(int) { first.Do(func() { close(busy); <-release }) }
	m.QueueInput("s1", 1, moveTo(0.1, 0.1), false)
	<-busy
	queued := make(chan struct{})
	go func() {
		for i := 2; i <= 200; i++ {
			m.QueueInput("s1", int64(i), moveTo(float64(i)/1000, 0.2), false)
		}
		m.QueueInput("s1", 201, map[string]any{"kind": "down", "x": 0.5, "y": 0.5, "display": 0.0}, false)
		m.QueueInput("s1", 202, moveTo(0.6, 0.6), false)
		m.QueueInput("s1", 203, moveTo(0.7, 0.7), false)
		m.QueueInput("s1", 204, map[string]any{"kind": "up", "x": 0.7, "y": 0.7, "display": 0.0}, false)
		close(queued)
	}()
	select {
	case <-queued:
	case <-time.After(2 * time.Second):
		t.Fatal("queuing input waited for the computer, holding up the Relay connection")
	}
	close(release)
	waitFor(t, func() bool {
		sent := sentSteps(f)
		return len(sent) > 0 && sent[len(sent)-1].Kind == StepButtonUp
	})
	want := []Step{
		{Kind: StepMove, X: 273, Y: 153}, // the move the computer was busy with
		{Kind: StepMove, X: 546, Y: 307}, // the newest of the 199 that waited
		{Kind: StepMove, X: 1366, Y: 768}, {Kind: StepButtonDown, Button: "left"},
		{Kind: StepMove, X: 1912, Y: 1075}, // the newest of 0.6 and 0.7, after the press
		{Kind: StepMove, X: 1912, Y: 1075}, {Kind: StepButtonUp, Button: "left"},
	}
	if got := sentSteps(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("sent\n%+v\nwant\n%+v", got, want)
	}
	if refused := drainControl(m); len(refused) != 0 {
		t.Fatalf("no input was refused: %v", refused)
	}
}

// sentSteps is what reached the computer, without the pauses between steps.
func sentSteps(f *fakePlatform) []Step {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []Step{}
	for _, s := range f.sent {
		if s.Kind != StepPause {
			out = append(out, s)
		}
	}
	return out
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out")
}

func snapCall(m *Manager) (any, error) {
	return m.Call(context.Background(), "desktop_snapshot", map[string]any{}, enabled)
}
