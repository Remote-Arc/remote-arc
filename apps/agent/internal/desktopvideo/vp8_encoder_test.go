package desktopvideo

import (
	"testing"
	"time"
)

// stepClock is a clock that moves on by step each time it is read.
type stepClock struct {
	now  time.Time
	step time.Duration
}

func (c *stepClock) read() time.Time {
	c.now = c.now.Add(c.step)
	return c.now
}

// A picture that stops changing is coded again finely with the bitrate
// left over, until Refining says nothing is left to sharpen; what the
// viewer decodes is the encoder's own picture all along.
func TestVP8EncoderSharpensAStillPicture(t *testing.T) {
	const w, h = 320, 192
	e := newVP8Encoder(Config{Width: w, Height: h, FPS: 60, Bitrate: 2_000_000, KeyEvery: 3 * time.Second})
	e.now = (&stepClock{step: time.Second / 60}).read
	defer e.Close()
	screen := newVP8Screen(w, h)
	var frames [][]byte
	encode := func(key bool) Frame {
		t.Helper()
		frame, err := e.encodeLocked(screen.nv12, key)
		if err != nil || frame.Data == nil {
			t.Fatalf("frame %d: %v, %d bytes", len(frames), err, len(frame.Data))
		}
		frames = append(frames, frame.Data)
		return frame
	}
	for n := 0; n < 4; n++ {
		screen.draw(n)
		if frame := encode(false); frame.Key != (n == 0) {
			t.Fatalf("frame %d: key %v", n, frame.Key)
		}
	}
	source := nv12ToI420(screen.nv12, w, h)[:w*h]
	coarse := psnr(source, e.frames.ref.i420(w, h)[:w*h])
	if !e.Refining() {
		t.Fatal("a picture coded while it changed is refined once it is still")
	}
	for len(frames) < 200 && e.Refining() {
		encode(false)
	}
	if e.Refining() {
		t.Fatal("a still picture is sharp after 200 frames")
	}
	fine := psnr(source, e.frames.ref.i420(w, h)[:w*h])
	if fine < 44 || fine < coarse+2 {
		t.Fatalf("refining took luma from %.1f to %.1f dB", coarse, fine)
	}
	t.Logf("%d frames: %.1f dB to %.1f dB", len(frames), coarse, fine)
	for _, decoder := range vp8Decoders {
		decoded := decodeVP8(t, decoder, w, h, frames)
		if got := psnr(source, decoded[len(decoded)-1][:w*h]); got != fine {
			t.Fatalf("%s decodes the still picture at %.1f dB, the encoder holds %.1f dB", decoder, got, fine)
		}
	}
}

// A picture that keeps changing more than the bitrate carries is coded
// coarser, then frames are dropped, so the stream keeps to about the
// bitrate; key frames come when asked and, at the longest, every
// vp8KeyEvery.
func TestVP8EncoderKeepsToTheBitrate(t *testing.T) {
	const w, h, fps, bitrate = 320, 192, 60, 300_000
	e := newVP8Encoder(Config{Width: w, Height: h, FPS: fps, Bitrate: bitrate, KeyEvery: 3 * time.Second})
	clock := &stepClock{step: time.Second / fps}
	e.now = clock.read
	defer e.Close()
	noise := make([]byte, w*h*3/2)
	seed := uint32(1)
	sent, dropped := 0, 0
	for n := 0; n < 2*fps; n++ {
		for i := range noise {
			seed = seed*1664525 + 1013904223
			noise[i] = byte(seed >> 24)
		}
		frame, err := e.encodeLocked(noise, false)
		if err != nil {
			t.Fatal(err)
		}
		if frame.Key != (n == 0) {
			t.Fatalf("frame %d: key %v", n, frame.Key)
		}
		if frame.Data == nil {
			dropped++
		}
		sent += len(frame.Data)
	}
	// Two seconds of bitrate, the second a frame may run over by and the
	// first key frame, which no budget holds back.
	if limit := 3 * bitrate / 8 * 3 / 2; sent > limit || dropped == 0 || e.rate.q != vp8MaxQ {
		t.Fatalf("%d bytes in 2 s at %d bit/s (limit %d), %d frames dropped, q %d", sent, bitrate, limit, dropped, e.rate.q)
	}

	still := append([]byte(nil), noise...)
	if frame, _ := e.encodeLocked(still, true); !frame.Key {
		t.Fatal("a key frame when asked, however far over budget")
	}
	clock.step = vp8KeyEvery / 4
	keys := 0
	for n := 0; n < 4; n++ {
		if frame, _ := e.encodeLocked(still, false); frame.Key {
			keys++
		}
	}
	if keys != 1 {
		t.Fatalf("%d key frames in %v, want one every %v", keys, vp8KeyEvery, vp8KeyEvery)
	}
	e.Close()
	if _, err := e.encodeLocked(still, false); err == nil || e.Refining() {
		t.Fatal("a closed encoder encodes nothing")
	}
}
