package desktopvideo

import (
	"errors"
	"image"
	"sync"
	"time"
)

// vp8Encoder is the Agent's own VP8 encoder (vp8_*.go), written from the
// VP8 specification (RFC 6386). It needs nothing installed and no cgo, so
// Live Desktop sends video on every Linux computer. Screens mostly stay
// still, so a frame codes only the macroblocks that changed, follows a
// scroll with motion vectors, and uses its spare bitrate to code what has
// stopped changing again more finely, so a still picture sharpens.
type vp8Encoder struct {
	cfg      Config
	keyEvery time.Duration
	now      func() time.Time

	mu     sync.Mutex
	frames *vp8Frames // nil once closed
	nv12   []byte     // Encode's pictures
	rate   vp8Rate
	keyAt  time.Time
}

// vp8KeyEvery is the shortest gap between key frames the encoder makes by
// itself. A key frame of a whole screen costs a quarter of a second of the
// bitrate, and a viewer that needs one asks for it (RTCP PLI or FIR).
const vp8KeyEvery = 20 * time.Second

func newVP8Encoder(cfg Config) *vp8Encoder {
	return &vp8Encoder{
		cfg:      cfg,
		keyEvery: max(cfg.KeyEvery, vp8KeyEvery),
		now:      time.Now,
		frames:   newVP8Frames(cfg.Width, cfg.Height),
		rate:     newVP8Rate(cfg),
	}
}

func (e *vp8Encoder) Encode(img *image.RGBA, key bool) (Frame, error) {
	if !sized(img, e.cfg) {
		return Frame{}, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.nv12 == nil {
		e.nv12 = make([]byte, e.cfg.Width*e.cfg.Height*3/2)
	}
	toNV12(e.nv12, img)
	return e.encodeLocked(e.nv12, key)
}

func (e *vp8Encoder) encodeLocked(nv12 []byte, key bool) (Frame, error) {
	f := e.frames
	if f == nil {
		return Frame{}, ErrEncode
	}
	now := e.now()
	key = key || !f.started || now.Sub(e.keyAt) >= e.keyEvery
	plan := e.rate.plan(now, f, key)
	if plan.drop {
		return Frame{}, nil
	}
	f.q = plan.q
	data, isKey := f.encodeFrame(nv12Picture{nv12, e.cfg.Width, e.cfg.Height}, key, plan.refine)
	if isKey {
		e.keyAt = now
	}
	e.rate.spent(f.lastCoded, len(data))
	return Frame{Data: data, Key: isKey}, nil
}

// Refining reports whether part of the picture is still coarser than a
// still picture becomes, so encoding the same frame again sharpens it.
func (e *vp8Encoder) Refining() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.frames != nil && e.frames.started && e.frames.coarse() > 0
}

func (e *vp8Encoder) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.frames, e.nv12 = nil, nil
}

// coarse is how many macroblocks were last coded coarser than a refined
// one.
func (f *vp8Frames) coarse() int {
	n := 0
	for _, q := range f.quality {
		if int(q) > vp8FineQ {
			n++
		}
	}
	return n
}
