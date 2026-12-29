package desktopvideo

import (
	"context"
	"encoding/binary"
	"slices"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// A viewer's player shows each frame at the time its RTP timestamp gives,
// so the timestamps must follow the clock: a frame sent after a still
// screen, and the frames right after it, are stamped as far apart as they
// were sent. Stamped with the gap before the previous frame instead, the
// frames that follow a pause run a whole pause ahead of the clock and the
// player holds them back by that much, which is a click that shows late.
func TestPublisherStampsFramesWhenTheyAreSent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	signals := make(chan Signal, 8)
	p := publish("stream-clock", func(s Signal) bool { signals <- s; return true }, nil)
	defer p.Stop()
	next := func() Signal {
		select {
		case s := <-signals:
			return s
		case <-ctx.Done():
			t.Fatal("no signal", ctx.Err())
		}
		return Signal{}
	}
	offer := next()
	receiver, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	// Each frame carries its number in its last two bytes, so a stamp is
	// matched to the frame it came with, however late it arrives.
	type stamp struct {
		n  uint16
		ts uint32
	}
	stamps := make(chan stamp, 4096)
	receiver.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		for {
			packet, _, err := track.ReadRTP()
			if err != nil {
				return
			}
			if n := len(packet.Payload); n >= 2 {
				stamps <- stamp{binary.BigEndian.Uint16(packet.Payload[n-2:]), packet.Timestamp}
			}
		}
	})
	p.Answer(answerFrom(t, receiver, offer.SDP))
	if ready := next(); ready.Action != "ready" {
		t.Fatalf("ready after the answer: %+v", ready)
	}
	sentAt := map[uint16]time.Time{}
	got := map[uint16]uint32{}
	var n uint16
	write := func() {
		t.Helper()
		n++
		data := []byte{0x10, 0x02, 0x00, 0x9d, 0x01, 0x2a, 1, 2, 0, 0}
		binary.BigEndian.PutUint16(data[len(data)-2:], n)
		sentAt[n] = time.Now()
		if err := p.Write(Frame{Data: data, Key: true}); err != nil {
			t.Fatal(err)
		}
	}
	take := func(s stamp) {
		if _, seen := got[s.n]; !seen {
			got[s.n] = s.ts
		}
	}
	// Frames until the receiver has the track, then a still screen, then a
	// click's burst of frames.
	for len(got) == 0 {
		write()
		select {
		case s := <-stamps:
			take(s)
		case <-time.After(30 * time.Millisecond):
		case <-ctx.Done():
			t.Fatal("no video arrived", ctx.Err())
		}
	}
	// Later frames are compared from the last one written so far, which has
	// been sent after one that arrived.
	from := n
	for _, gap := range []time.Duration{900 * time.Millisecond, 30 * time.Millisecond, 30 * time.Millisecond, 30 * time.Millisecond} {
		time.Sleep(gap)
		write()
	}
	for i := from; i <= n; {
		if _, ok := got[i]; ok {
			i++
			continue
		}
		select {
		case s := <-stamps:
			take(s)
		case <-ctx.Done():
			t.Fatalf("frame %d of %d to %d never arrived", i, from, n)
		}
	}
	for i := from + 1; i <= n; i++ {
		sent := sentAt[i].Sub(sentAt[i-1])
		stamped := time.Duration(got[i]-got[i-1]) * time.Second / 90000
		if diff := stamped - sent; diff > 15*time.Millisecond || diff < -15*time.Millisecond {
			t.Errorf("frame %d was sent %v after the one before, but stamped %v after it", i-from, sent.Round(time.Millisecond), stamped.Round(time.Millisecond))
		}
	}
}

// A publication can stay open for days while someone keeps Live Desktop
// open; its frames must still be stamped further on.
func TestRTPTicksStayExactForDays(t *testing.T) {
	for _, c := range []struct {
		d    time.Duration
		want uint64
	}{
		{-time.Second, 0},
		{0, 0},
		{11112 * time.Nanosecond, 1},
		{33 * time.Millisecond, 2970},
		{time.Second, 90000},
		{57 * time.Hour, 57 * 3600 * 90000},
		{30*24*time.Hour + 500*time.Millisecond, 30*24*3600*90000 + 45000},
	} {
		if got := rtpTicks(c.d, 90000); got != c.want {
			t.Errorf("%v is %d ticks, want %d", c.d, got, c.want)
		}
	}
	track, err := newStampedTrack()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	for _, after := range []time.Duration{0, 56 * time.Hour, 58 * time.Hour, 58*time.Hour + 16*time.Millisecond} {
		if err := track.write([]byte{1, 2, 3}, start.Add(after)); err != nil {
			t.Fatal(err)
		}
		if want := rtpTicks(after, 90000); track.ticks != want {
			t.Fatalf("after %v the track is at %d ticks, want %d", after, track.ticks, want)
		}
	}
}

// Smooth motion is captured at the display's steady pace but checked and
// encoded in varying time. Each frame is stamped with when its picture was
// on the screen, not when it was sent, so the player shows it as evenly as
// the display did; and two frames never share a stamp.
func TestStampedTrackStampsFramesWhenTheyWereShown(t *testing.T) {
	track, err := newStampedTrack()
	if err != nil {
		t.Fatal(err)
	}
	stamps := []uint64{}
	start := time.Now()
	vsync := 16_666_667 * time.Nanosecond // 1/60 s, rounded up to whole ticks
	for i, shown := range []time.Duration{0, vsync, 2 * vsync, 3 * vsync, 3 * vsync, 4 * vsync} {
		if err := track.write([]byte{byte(i)}, start.Add(shown)); err != nil {
			t.Fatal(err)
		}
		stamps = append(stamps, track.ticks)
	}
	want := []uint64{0, 1500, 3000, 4500, 4501, 6000}
	if !slices.Equal(stamps, want) {
		t.Fatalf("stamps %v, want %v: the display's pace, and a frame shown at the same moment a tick later", stamps, want)
	}
}

// A frame that says when it was shown is stamped then, however late it is
// written; one that does not, or says a time still to come, is stamped
// when it is written.
func TestPublisherStampsAFrameWithWhenItWasShown(t *testing.T) {
	p := &Publisher{}
	track, err := newStampedTrack()
	if err != nil {
		t.Fatal(err)
	}
	p.track = track
	shown := time.Now().Add(-40 * time.Millisecond)
	for _, f := range []Frame{
		{Data: []byte{1}, At: shown},
		{Data: []byte{2}, At: shown.Add(16_666_667 * time.Nanosecond)},
	} {
		time.Sleep(15 * time.Millisecond) // encoding takes a while, unevenly
		if err := p.Write(f); err != nil {
			t.Fatal(err)
		}
	}
	if track.ticks != 1500 {
		t.Fatalf("the second frame is stamped %d ticks after the first, want 1500 (1/60 s)", track.ticks)
	}
	before := track.ticks
	if err := p.Write(Frame{Data: []byte{3}, At: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if moved := time.Duration(track.ticks-before) * time.Second / 90000; moved > time.Second {
		t.Fatalf("a frame from the future moved the stamp %v ahead", moved)
	}
}
