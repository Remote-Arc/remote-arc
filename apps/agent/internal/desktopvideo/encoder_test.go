package desktopvideo

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// screen draws a desktop-like picture with a box that moves with n.
func screen(w, h, n int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 160, A: 255})
		}
	}
	for y := 100; y < 200; y++ {
		for x := 40 + 8*n; x < 140+8*n && x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	return img
}

// This computer's encoder (VideoToolbox on macOS, Media Foundation on
// Windows, the Agent's own VP8 encoder on Linux) against the Frame contract;
// where there is none these skip.
func TestSystemEncoderEncodesKeyAndDeltaFrames(t *testing.T) {
	const w, h = 1280, 800
	enc, err := New(Config{Width: w, Height: h, FPS: 15, Bitrate: 1_500_000})
	if errors.Is(err, ErrUnsupported) {
		t.Skip("no video encoder starts here:", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()

	first, err := enc.Encode(screen(w, h, 0), false)
	if err != nil || !first.Key {
		t.Fatalf("the first frame is a key frame: key=%v err=%v", first.Key, err)
	}
	if gw, gh := keyFrameSize(t, first.Data); gw != w || gh != h {
		t.Fatalf("the key frame describes %dx%d, want %dx%d", gw, gh, w, h)
	}

	var total time.Duration
	deltas := 0
	for n := 1; n <= 10; n++ {
		start := time.Now()
		frame, err := enc.Encode(screen(w, h, n), false)
		total += time.Since(start)
		if err != nil {
			t.Fatalf("frame %d: %v", n, err)
		}
		if frame.Data == nil {
			continue // dropped by rate control
		}
		if !frame.Key {
			deltas++
			if isKeyFrame(frame.Data) {
				t.Fatalf("frame %d: a delta frame is not coded as a key frame", n)
			}
		}
	}
	if deltas < 5 {
		t.Fatalf("only %d of 10 later frames were delta frames", deltas)
	}
	t.Logf("%dx%d: %v a frame on average, key frame %d bytes", w, h, total/10, len(first.Data))

	forced, err := enc.Encode(screen(w, h, 11), true)
	if err != nil || !forced.Key {
		t.Fatalf("a key frame when asked: key=%v err=%v", forced.Key, err)
	}
	keyFrameSize(t, forced.Data)

	if _, err := enc.Encode(screen(640, 400, 0), false); err == nil {
		t.Fatal("a frame of another size is refused")
	}
	enc.Close()
	enc.Close()
	if _, err := enc.Encode(screen(w, h, 0), false); err == nil {
		t.Fatal("a closed encoder encodes nothing")
	}
}

func TestSystemEncoderRunsSeveralEncoders(t *testing.T) {
	a, err := New(Config{Width: 640, Height: 360})
	if errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := New(Config{Width: 320, Height: 180})
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	fa, errA := a.Encode(screen(640, 360, 0), false)
	fb, errB := b.Encode(screen(320, 180, 0), false)
	if errA != nil || errB != nil || !fa.Key || !fb.Key {
		t.Fatalf("both encode: %v %v", errA, errB)
	}
	wa, ha := keyFrameSize(t, fa.Data)
	wb, hb := keyFrameSize(t, fb.Data)
	if wa != 640 || ha != 360 || wb != 320 || hb != 180 {
		t.Fatalf("each encoder gets back its own frames: %dx%d and %dx%d", wa, ha, wb, hb)
	}
}

// Live Desktop's probe (live_video.go) encodes 64×64. On an Intel Mac that
// size gets VideoToolbox's software encoder, which takes only Baseline: when
// it was refused, the Mac offered no video at all.
func TestSystemEncoderTakesTheProbeSize(t *testing.T) {
	full, err := New(Config{Width: 1280, Height: 800})
	if errors.Is(err, ErrUnsupported) {
		t.Skip("no video encoder starts here:", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	full.Close()
	enc, err := New(Config{Width: 64, Height: 64})
	if err != nil {
		t.Fatal("an encoder of the probe's size:", err)
	}
	defer enc.Close()
	first, err := enc.Encode(screen(64, 64, 0), true)
	if err != nil || !first.Key {
		t.Fatalf("the probe's key frame: key=%v err=%v", first.Key, err)
	}
	if w, h := keyFrameSize(t, first.Data); w != 64 || h != 64 {
		t.Fatalf("the key frame describes %dx%d, want 64x64", w, h)
	}
	for n := 1; n <= 3; n++ {
		frame, err := enc.Encode(screen(64, 64, n), false)
		if err != nil {
			t.Fatalf("frame %d: %v", n, err)
		}
		if frame.Key || isKeyFrame(frame.Data) {
			t.Fatalf("frame %d is another key frame", n)
		}
	}
}

func hasType(stream []byte, want int) bool {
	for _, kind := range nalTypes(stream) {
		if kind == want {
			return true
		}
	}
	return false
}

// keyFrameSize checks that a key frame in this computer's format is one a
// viewer can start from and returns the size it describes.
func keyFrameSize(t *testing.T, frame []byte) (int, int) {
	t.Helper()
	if videoCodec == webrtc.MimeTypeVP8 {
		// RFC 6386 section 9.1: the frame tag, the start code, then the size.
		if len(frame) < 10 || frame[0]&1 != 0 || !bytes.Equal(frame[3:6], []byte{0x9d, 0x01, 0x2a}) {
			t.Fatalf("not a VP8 key frame: % x", frame[:min(len(frame), 10)])
		}
		return int(binary.LittleEndian.Uint16(frame[6:]) & 0x3fff), int(binary.LittleEndian.Uint16(frame[8:]) & 0x3fff)
	}
	w, h, ok := spsSize(paramsBeforeIDR(t, frame))
	if !ok {
		t.Fatal("the key frame's SPS has no size")
	}
	return w, h
}

// isKeyFrame reports whether a frame is coded as a key frame: a VP8 key
// frame, or H.264 with an SPS or IDR slice.
func isKeyFrame(frame []byte) bool {
	if videoCodec == webrtc.MimeTypeVP8 {
		return len(frame) > 0 && frame[0]&1 == 0
	}
	return hasType(frame, nalSPS) || hasType(frame, nalIDR)
}

// paramsBeforeIDR checks that a key frame carries its SPS and PPS ahead of
// its IDR slice, so a viewer can start from it, and returns the SPS.
func paramsBeforeIDR(t *testing.T, stream []byte) []byte {
	t.Helper()
	var sps []byte
	pps := false
	for _, unit := range splitAnnexB(stream) {
		switch unit[0] & 0x1f {
		case nalSPS:
			sps = unit
		case nalPPS:
			pps = true
		case nalIDR:
			if sps == nil || !pps {
				t.Fatalf("a key frame has its SPS and PPS before its IDR slice: %v", nalTypes(stream))
			}
			return sps
		}
	}
	t.Fatalf("a key frame has an IDR slice: %v", nalTypes(stream))
	return nil
}

// A system encoder takes only pictures of the size it was made for
// (DESKTOP_VIDEO_BAD_SIZE otherwise), so a frame from a screen that changed
// size never goes into a stream of the old size.
func TestSizedTakesOnlyTheEncodersPictureSize(t *testing.T) {
	cfg := Config{Width: 1280, Height: 800}
	if !sized(image.NewRGBA(image.Rect(0, 0, 1280, 800)), cfg) {
		t.Fatal("a picture of the encoder's size is taken")
	}
	if !sized(image.NewRGBA(image.Rect(40, 20, 1320, 820)), cfg) {
		t.Fatal("a crop of the encoder's size is taken wherever it starts")
	}
	for _, img := range []*image.RGBA{nil, image.NewRGBA(image.Rect(0, 0, 1280, 802)), image.NewRGBA(image.Rect(0, 0, 1440, 900))} {
		if sized(img, cfg) {
			t.Fatalf("a picture of another size was taken: %v", img)
		}
	}
}

// A streamed display keeps its shape when it is scaled to the largest size
// the video takes, and its sides stay even.
func TestFitSizeKeepsTheShapeAndEvenSides(t *testing.T) {
	for _, c := range []struct{ w, h, maxW, maxH, wantW, wantH int }{
		{1920, 1080, 2560, 4096, 1920, 1080}, // fits as it is
		{3024, 1964, 2560, 4096, 2560, 1662}, // a Retina laptop
		{1920, 1080, 1280, 4096, 1280, 720},  // data saver
		{1081, 1921, 4096, 1080, 608, 1080},  // a tall display, odd sides
		{5120, 2880, 4096, 4096, 4096, 2304},
	} {
		if w, h := fitSize(c.w, c.h, c.maxW, c.maxH); w != c.wantW || h != c.wantH {
			t.Fatalf("%dx%d in %dx%d: %dx%d, want %dx%d", c.w, c.h, c.maxW, c.maxH, w, h, c.wantW, c.wantH)
		}
	}
}
