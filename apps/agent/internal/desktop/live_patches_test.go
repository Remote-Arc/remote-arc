package desktop

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"testing"
	"time"
)

// paced sets what a pacing Relay's watch sets, without starting the loop.
func paced(m *Manager, patches bool) {
	m.live.mu.Lock()
	m.live.patch.paced, m.live.patch.allowed = true, patches
	m.live.mu.Unlock()
}

// paintRect paints a black rectangle in physical pixels on every capture.
func paintRect(f *fakePlatform, r image.Rectangle) {
	f.paint = func(img *image.RGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetRGBA(x, y, color.RGBA{A: 255})
			}
		}
	}
}

func decodePart(t *testing.T, data string) image.Image {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func gray(img image.Image, x, y int) uint8 {
	return color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y
}

func TestLivePatchesSendOnlyTheChangedRegion(t *testing.T) {
	m, f, _ := fixture(t)
	paced(m, true)
	first := m.liveFrame()
	if first["data"] == nil || first["seq"] != int64(1) || first["base"] != nil {
		t.Fatalf("the first frame is whole and numbered: seq=%v base=%v", first["seq"], first["base"])
	}
	// Physical 1000..1100 x 800..850 is about 468..516 x 375..399 in the
	// 1280x720 frame: tiles 7-8 across and 5-6 down.
	paintRect(f, image.Rect(1000, 800, 1100, 850))
	second := m.liveFrame()
	if second["data"] != nil || second["seq"] != int64(2) || second["base"] != int64(1) {
		t.Fatalf("a small change sends only regions over frame 1: seq=%v base=%v data=%v", second["seq"], second["base"], second["data"] != nil)
	}
	patches := second["patches"].([]map[string]any)
	if len(patches) != 1 {
		t.Fatalf("one region: %v", len(patches))
	}
	p := patches[0]
	if p["x"] != 448 || p["y"] != 320 || p["w"] != 128 || p["h"] != 128 {
		t.Fatalf("the region is the changed tiles: %v,%v %vx%v", p["x"], p["y"], p["w"], p["h"])
	}
	img := decodePart(t, p["data"].(string))
	if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
		t.Fatalf("the region's picture is its size: %v", img.Bounds())
	}
	if gray(img, 490-448, 385-320) > 60 || gray(img, 5, 5) < 200 {
		t.Fatalf("the region shows the change: inside %d, outside %d", gray(img, 42, 65), gray(img, 5, 5))
	}
	if second["width"] != 1280 || second["cursor"] == nil || second["masked_windows"] != nil {
		t.Fatalf("a region frame keeps the frame's size, pointers and masking count: %v", second)
	}
	if m.liveFrame() != nil {
		t.Fatal("nothing changed: nothing is sent")
	}
}

func TestLivePatchesShowTheOwnerAProtectedWindow(t *testing.T) {
	m, f, _ := fixture(t)
	paced(m, true)
	m.liveFrame()
	// A change next to the protected window (physical 1300..1900 x 0..400):
	// the region that covers both shows the window, which the owner sees.
	paintRect(f, image.Rect(1250, 100, 1320, 200))
	msg := m.liveFrame()
	patches, _ := msg["patches"].([]map[string]any)
	if len(patches) != 1 {
		t.Fatalf("one region: %v", msg)
	}
	p := patches[0]
	img := decodePart(t, p["data"].(string))
	// Frame 630,30 is physical 1345,64: inside the window and not changed.
	x, y := 630-p["x"].(int), 30-p["y"].(int)
	if x < 0 || y < 0 || x >= p["w"].(int) || y >= p["h"].(int) {
		t.Fatalf("the region %v covers part of the window", p)
	}
	if gray(img, x, y) < 200 {
		t.Fatalf("the protected window shows in the region: %d", gray(img, x, y))
	}
}

func TestLivePatchesFallBackToWholeFrames(t *testing.T) {
	m, f, clock := fixture(t)
	if msg := m.liveFrame(); msg["seq"] != nil || msg["data"] == nil {
		t.Fatalf("without a pacing Relay frames are whole and unnumbered: %v", msg["seq"])
	}
	paced(m, false)
	paintRect(f, image.Rect(0, 0, 10, 10))
	if msg := m.liveFrame(); msg["data"] == nil || msg["seq"] != int64(1) {
		t.Fatalf("a viewer that cannot draw regions gets whole numbered frames: %v", msg["seq"])
	}
	paced(m, true)
	paintRect(f, image.Rect(0, 0, 20, 20))
	if msg := m.liveFrame(); msg["patches"] == nil || msg["base"] != int64(1) {
		t.Fatal("once every viewer draws regions, they go over the last whole frame")
	}
	paintRect(f, image.Rect(0, 0, 2000, 1536))
	if msg := m.liveFrame(); msg["data"] == nil {
		t.Fatal("most of the screen changed: a whole frame")
	}
	paintRect(f, image.Rect(0, 0, 40, 40))
	frame := m.liveFrame()
	m.liveNote(frame, time.Millisecond, false)
	paintRect(f, image.Rect(0, 0, 50, 50))
	if msg := m.liveFrame(); msg["data"] == nil {
		t.Fatal("after a frame the queue had no room for, the next is whole")
	}
	paintRect(f, image.Rect(0, 0, 60, 60))
	m.LiveOptions(-1, "low")
	if msg := m.liveFrame(); msg["data"] == nil || msg["width"] != liveLowMaxWidth {
		t.Fatal("a new size is a whole frame")
	}
	paintRect(f, image.Rect(0, 0, 70, 70))
	if msg := m.liveFrame(); msg["patches"] == nil {
		t.Fatal("regions again at the new size")
	}
	*clock = clock.Add(liveKeyEvery)
	paintRect(f, image.Rect(0, 0, 80, 80))
	if msg := m.liveFrame(); msg["data"] == nil {
		t.Fatal("a whole frame at least every liveKeyEvery")
	}
	if m.liveFrame() != nil {
		t.Fatal("an unchanged screen sends nothing")
	}
	// A viewer joins: the watch asks for a whole frame, which comes at once
	// even though nothing changed. (running keeps LiveWatch from starting
	// the loop, which would take the frame first.)
	m.live.mu.Lock()
	m.live.running = true
	m.live.mu.Unlock()
	m.LiveWatch(true, true)
	if msg := m.liveFrame(); msg == nil || msg["data"] == nil {
		t.Fatal("a viewer that asks for a whole frame gets one next, changed or not")
	}
	if m.liveFrame() != nil {
		t.Fatal("and then nothing until the screen changes")
	}
	*clock = clock.Add(liveKeyEvery)
	if msg := m.liveFrame(); msg == nil || msg["data"] == nil {
		t.Fatal("an unchanged screen is resent whole every liveKeyEvery, before a viewer calls it stale")
	}
}

func TestChangedRectsJoinRunsDownRows(t *testing.T) {
	// 250x150 is 4x3 tiles; the last column is 58 pixels wide and the last row 22 high.
	prev := make([]uint64, 12)
	next := make([]uint64, 12)
	for _, i := range []int{1, 2, 5, 6, 11} {
		next[i] = 1
	}
	got := changedRects(prev, next, 250, 150)
	want := []image.Rectangle{image.Rect(64, 0, 192, 128), image.Rect(192, 128, 250, 150)}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("rects %v, want %v", got, want)
	}
	if rects := changedRects(prev, prev, 250, 150); len(rects) != 0 {
		t.Fatalf("no change, no rects: %v", rects)
	}
}

func TestLivePaceFollowsChangesAndTheConnection(t *testing.T) {
	m, _, clock := fixture(t)
	if m.liveFrameEvery() != liveFrameEvery || m.liveStepEvery() != liveTick {
		t.Fatal("without a pacing Relay the fixed pace stays")
	}
	paced(m, true)
	if m.liveFrameEvery() != liveIdleEvery || m.liveStepEvery() != liveStep {
		t.Fatalf("nothing happened yet: the idle pace, got %v", m.liveFrameEvery())
	}
	frame := map[string]any{"state": LiveStateLive, "patches": []map[string]any{{"data": "QUJD"}}}
	m.liveNote(frame, 30*time.Millisecond, true)
	if got := m.liveFrameEvery(); got != liveFastEvery {
		t.Fatalf("the picture is changing: the fast pace, got %v", got)
	}
	m.liveNote(frame, 300*time.Millisecond, true)
	if got := m.liveFrameEvery(); got != 450*time.Millisecond {
		t.Fatalf("capture takes 300 ms: at most two thirds of the time, got %v", got)
	}
	m.liveNote(map[string]any{"state": LiveStateLive, "data": string(make([]byte, 200_000))}, time.Millisecond, true)
	if got := m.liveFrameEvery(); got != 500*time.Millisecond {
		t.Fatalf("a 200 KB frame at 400 KB a second, got %v", got)
	}
	m.liveNote(frame, time.Millisecond, true)
	m.liveNote(frame, time.Millisecond, false)
	if got := m.liveFrameEvery(); got != 2*liveFastEvery {
		t.Fatalf("a full send queue doubles the interval, got %v", got)
	}
	m.liveNote(frame, time.Millisecond, true)
	m.liveNote(frame, time.Millisecond, true)
	m.liveNote(frame, time.Millisecond, true)
	m.liveNote(frame, time.Millisecond, true)
	if got := m.liveFrameEvery(); got != liveFastEvery {
		t.Fatalf("and recovers as frames go out, got %v", got)
	}
	*clock = clock.Add(liveChangeWindow)
	if got := m.liveFrameEvery(); got != liveFrameEvery {
		t.Fatalf("no change for a while: the normal pace, got %v", got)
	}
	m.RemoteInput("s1", 1, map[string]any{"kind": "move", "x": 0.1, "y": 0.1, "display": 0.0})
	if got := m.liveFrameEvery(); got != liveFastControlEvery {
		t.Fatalf("the owner uses the computer: the fastest pace, got %v", got)
	}
	*clock = clock.Add(liveIdleAfter)
	if got := m.liveFrameEvery(); got != liveIdleEvery {
		t.Fatalf("left alone: the idle pace, got %v", got)
	}
	m.noteAICall()
	m.LiveOptions(-1, "low")
	if got := m.liveFrameEvery(); got != liveFastLowEvery {
		t.Fatalf("the AI is working, with data saver, got %v", got)
	}
}

func TestLiveLoopWithAPacingRelaySendsRegions(t *testing.T) {
	_, f, _ := fixture(t)
	clock := &liveClock{t: time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)}
	m := newManager(f, clock.now)
	messages := m.LiveMessages()
	m.LiveWatch(true, true)
	defer m.StopLive()
	next := func() map[string]any {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case msg := <-messages:
				if msg["type"] == LiveFrameType {
					return msg
				}
			case <-deadline:
				t.Fatal("no frame")
			}
		}
	}
	if first := next(); first["data"] == nil || first["seq"] != int64(1) {
		t.Fatalf("the first frame is whole and numbered: %v", first["seq"])
	}
	f.mu.Lock()
	paintRect(f, image.Rect(0, 0, 100, 100))
	f.mu.Unlock()
	if second := next(); second["patches"] == nil || second["base"] != int64(1) {
		t.Fatalf("a change then sends a region: %v", second)
	}
}
