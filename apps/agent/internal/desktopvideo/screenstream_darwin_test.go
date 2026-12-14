package desktopvideo

import (
	"image"
	"testing"
	"time"
)

// On a Mac whose screen this test may record (CI runners usually may not,
// and skip), the main display streams at its shape scaled to the width asked
// for, or at its own width when narrower (never enlarged), each frame says
// when it was shown, a frame can be painted, and VideoToolbox encodes it as
// it is into a key frame of that size.
func TestScreenStreamFramesEncodeWithoutACopy(t *testing.T) {
	if !ScreenStreamAvailable() {
		t.Skip("ScreenCaptureKit is missing or this process may not record the screen")
	}
	r := sc.displayBounds(sc.mainDisplay())
	bounds := image.Rect(round(r.X), round(r.Y), round(r.X+r.W), round(r.Y+r.H))
	// The first frame is composed while the stream starts, before it is
	// asked for (110 to 165 ms before, on a GitHub macOS runner).
	asked := HostTime()
	stream, err := StartScreenStream(bounds, 1280, 60)
	if err != nil {
		t.Fatalf("the main display %v did not stream: %v", bounds, err)
	}
	defer stream.Stop()
	w, h := stream.Size()
	if w > 1280 || w < bounds.Dx()&^1 && w != 1280 || w&1 != 0 || h < minSide || h > maxSide || h&1 != 0 {
		t.Fatalf("a %v display streams at %dx%d, want 1280 wide (or the display's own width when narrower) and even", bounds, w, h)
	}
	if d := h*bounds.Dx() - w*bounds.Dy(); d > 2*bounds.Dx() || d < -2*bounds.Dx() {
		t.Fatalf("a %v display streams at %dx%d, not its shape", bounds, w, h)
	}
	frame := stream.Next(3 * time.Second)
	if frame == nil {
		t.Fatal("no frame within 3 s of the start")
	}
	defer frame.Release()
	if fw, fh := frame.Size(); fw != w || fh != h {
		t.Fatalf("frame %dx%d, want %dx%d", fw, fh, w, h)
	}
	// Live Desktop compares when a frame is shown with its own checks: in
	// nanoseconds, after the stream started and at most a few refreshes from
	// when it arrived.
	now := HostTime()
	if at := frame.(*macSurface).At(); at < asked || at > now+uint64(100*time.Millisecond) {
		t.Fatalf("the frame is shown at %d ns, the stream started at %d, now %d", at, asked, now)
	}
	if err := frame.Paint([]image.Rectangle{image.Rect(10, 10, 200, 120)}); err != nil {
		t.Fatalf("paint: %v", err)
	}
	enc, err := New(Config{Width: w, Height: h, FPS: 60, Bitrate: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	surfaces, ok := enc.(SurfaceEncoder)
	if !ok {
		t.Fatal("the Mac encoder does not take surfaces")
	}
	start := time.Now()
	out, err := surfaces.EncodeSurface(frame, true)
	if err != nil || !out.Key {
		t.Fatalf("key=%v err=%v", out.Key, err)
	}
	t.Logf("encoded a %dx%d frame as it is in %v (%d bytes)", w, h, time.Since(start), len(out.Data))
	if gw, gh, ok := spsSize(paramsBeforeIDR(t, out.Data)); !ok || gw != w || gh != h {
		t.Fatalf("the SPS describes %dx%d (ok=%v)", gw, gh, ok)
	}
}
