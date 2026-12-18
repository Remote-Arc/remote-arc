package desktopvideo

import (
	"errors"
	"sync"
	"time"

	"github.com/pion/rtp"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
)

// rtpMTU is the largest RTP packet sent, as pion's own sample tracks use.
const rtpMTU = 1200

// stampedTrack sends encoded frames, each stamped with the time the writer
// gives: when its picture was on the screen. A viewer's player shows a
// frame at the time its RTP timestamp gives, measured from the frames before
// it. Frames here come when the screen changes, not at a steady rate, so
// each one must say when it was captured: pion's sample track stamps a frame
// with the gap after the one before, which a writer only knows once the next
// frame is due, so a burst after a still screen would run a whole pause
// ahead of the clock and be held back by that much. Stamped when it is sent
// instead, a frame carries the time it took to check and encode, which
// varies, and the player shows smooth motion unevenly.
type stampedTrack struct {
	*webrtc.TrackLocalStaticRTP

	mu         sync.Mutex
	packetizer rtp.Packetizer
	clockRate  uint32
	start      time.Time
	ticks      uint64
}

func newStampedTrack() (*stampedTrack, error) {
	codec := trackCodec()
	track, err := webrtc.NewTrackLocalStaticRTP(codec, "screen", "desktop")
	if err != nil {
		return nil, err
	}
	var payloader rtp.Payloader = &codecs.H264Payloader{}
	if videoCodec == webrtc.MimeTypeVP8 {
		payloader = &codecs.VP8Payloader{EnablePictureID: true}
	}
	// The track sets each viewer's payload type and SSRC as it sends.
	packetizer := rtp.NewPacketizer(rtpMTU, 0, 0, payloader, rtp.NewRandomSequencer(), codec.ClockRate)
	return &stampedTrack{TrackLocalStaticRTP: track, packetizer: packetizer, clockRate: codec.ClockRate}, nil
}

// write sends one frame stamped at. Stamps only go forward, by at least a
// tick: a player takes packets with the same timestamp for one frame.
func (t *stampedTrack) write(data []byte, at time.Time) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	first := t.start.IsZero()
	if first {
		t.start = at
	}
	// Counted from the first frame, so rounding never adds up.
	ticks := rtpTicks(at.Sub(t.start), t.clockRate)
	if !first && ticks <= t.ticks {
		ticks = t.ticks + 1
	}
	if ticks > t.ticks {
		t.packetizer.SkipSamples(uint32(ticks - t.ticks))
		t.ticks = ticks
	}
	var errs []error
	for _, packet := range t.packetizer.Packetize(data, 0) {
		if err := t.WriteRTP(packet); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// rtpTicks is d in ticks of clockRate a second, rounded down. Whole seconds
// and the rest are converted apart, so a publication kept open for days
// never overflows (nanoseconds times 90,000 would after about 57 hours).
func rtpTicks(d time.Duration, clockRate uint32) uint64 {
	if d <= 0 {
		return 0
	}
	seconds, rest := uint64(d/time.Second), uint64(d%time.Second)
	return seconds*uint64(clockRate) + rest*uint64(clockRate)/uint64(time.Second)
}
