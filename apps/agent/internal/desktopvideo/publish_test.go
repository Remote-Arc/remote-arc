package desktopvideo

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
)

// Two real WebRTC peers on this computer, no SFU: a packet arriving at the
// receiver, not a ready signal, is the evidence that publication works.
func TestPublisherSendsFramesAndKeyRequests(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	signals := make(chan Signal, 8)
	p := publish("stream-1", func(s Signal) bool { signals <- s; return true }, nil)
	defer p.Stop()
	next := func() Signal {
		select {
		case s := <-signals:
			if s.Type != SignalType || s.StreamID != "stream-1" {
				t.Fatalf("signal for another stream: %+v", s)
			}
			return s
		case <-ctx.Done():
			t.Fatal("no signal", ctx.Err())
		}
		return Signal{}
	}

	offer := next()
	if offer.Action != "offer" || offer.Mid == "" || !strings.Contains(offer.SDP, "m=video ") || strings.Contains(offer.SDP, "m=audio ") || !strings.Contains(offer.SDP, "a=sendonly") {
		t.Fatalf("a send-only video offer: %+v", offer)
	}
	receiver, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer receiver.Close()
	packets := make(chan *webrtc.TrackRemote, 1)
	receiver.OnTrack(func(track *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		if packet, _, err := track.ReadRTP(); err == nil && len(packet.Payload) > 0 {
			select {
			case packets <- track:
			default:
			}
		}
	})
	answer := answerFrom(t, receiver, offer.SDP)
	if p.Ready() {
		t.Fatal("not ready before the answer")
	}
	p.Answer("v=0\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\n") // refused: audio
	p.Answer(answer)
	if ready := next(); ready.Action != "ready" || !p.Ready() {
		t.Fatalf("ready after the answer: %+v", ready)
	}
	if !p.TakeKey() || p.TakeKey() {
		t.Fatal("the first frame on the track is a key frame, asked for once")
	}

	key := []byte{0, 0, 0, 1, 0x67, 0x42, 0xc0, 0x1f, 0, 0, 0, 1, 0x68, 0xce, 0x3c, 0x80, 0, 0, 0, 1, 0x65, 0x88, 0x84, 0x21}
	var track *webrtc.TrackRemote
	for track == nil {
		if err := p.Write(Frame{Data: key, Key: true}); err != nil {
			t.Fatal(err)
		}
		select {
		case track = <-packets:
		case <-time.After(50 * time.Millisecond):
		case <-ctx.Done():
			t.Fatal("connected, but no video arrived", ctx.Err())
		}
	}
	if track.Codec().MimeType != webrtc.MimeTypeH264 {
		t.Fatalf("codec %s", track.Codec().MimeType)
	}

	// A viewer that lost the picture asks for a key frame.
	deadline := time.Now().Add(5 * time.Second)
	for !p.TakeKey() {
		if time.Now().After(deadline) {
			t.Fatal("a picture loss report did not ask for a key frame")
		}
		_ = receiver.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{MediaSSRC: uint32(track.SSRC())}})
		time.Sleep(100 * time.Millisecond)
	}

	p.Stop()
	ended := next()
	if ended.Action != "ended" || ended.Reason != "stopped" {
		t.Fatalf("ended when stopped: %+v", ended)
	}
	if wire, _ := json.Marshal(ended); strings.Contains(strings.ToLower(string(wire)), "reason") || strings.Contains(string(wire), "stopped") {
		t.Fatalf("the reason stays on this computer: %s", wire)
	}
	<-p.Done()
	if p.Ready() || p.Write(Frame{Data: key}) != nil {
		t.Fatal("a stopped publication takes no frames, without an error")
	}
}

// answerFrom has receiver, a local WebRTC peer standing in for the SFU,
// answer the publication's offer with all its network addresses.
func answerFrom(t *testing.T, receiver *webrtc.PeerConnection, offer string) string {
	t.Helper()
	if err := receiver.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeOffer, SDP: offer}); err != nil {
		t.Fatal(err)
	}
	answer, err := receiver.CreateAnswer(nil)
	if err != nil {
		t.Fatal(err)
	}
	gathered := webrtc.GatheringCompletePromise(receiver)
	if err := receiver.SetLocalDescription(answer); err != nil {
		t.Fatal(err)
	}
	<-gathered
	return receiver.LocalDescription().SDP
}

// A connection the SFU closes after it was up ends the publication, with
// that reason for this computer's log, so viewers go back to JPEG frames.
func TestPublisherEndsWhenTheSFUClosesTheConnection(t *testing.T) {
	sent := make(chan Signal, 4)
	p := publish("stream-5", func(s Signal) bool { sent <- s; return true }, nil)
	defer p.Stop()
	next := func(within time.Duration) Signal {
		select {
		case s := <-sent:
			return s
		case <-time.After(within):
			t.Fatal("no signal within", within)
		}
		return Signal{}
	}
	offer := next(20 * time.Second)
	if offer.Action != "offer" {
		t.Fatalf("first signal %+v", offer)
	}
	receiver, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	p.Answer(answerFrom(t, receiver, offer.SDP))
	if ready := next(20 * time.Second); ready.Action != "ready" {
		t.Fatalf("ready after the answer: %+v", ready)
	}
	_ = receiver.Close()
	// Its DTLS close usually arrives and ends it at once; over UDP it can be
	// lost, and then ICE notices the silence within seconds. Either way the
	// reason is the SFU's side, never this computer's stop.
	ended := next(45 * time.Second)
	if ended.Action != "ended" || (ended.Reason != "the Realtime SFU closed the connection" && ended.Reason != "the connection to the Realtime SFU disconnected" && ended.Reason != "the connection to the Realtime SFU failed") {
		t.Fatalf("it says the SFU's side ended it, not that it was stopped: %+v", ended)
	}
	t.Log("ended:", ended.Reason)
	<-p.Done()
	if p.Ready() {
		t.Fatal("a dropped publication takes no frames")
	}
}

func TestPublisherEndsWhenTheRelayCannotTakeSignals(t *testing.T) {
	sent := make(chan Signal, 4)
	p := publish("stream-2", func(s Signal) bool { sent <- s; return s.Action != "offer" }, nil)
	select {
	case <-p.Done():
	case <-time.After(20 * time.Second):
		t.Fatal("a refused offer did not end the publication")
	}
	if first := <-sent; first.Action != "offer" {
		t.Fatalf("first signal %+v", first)
	}
	if last := <-sent; last.Action != "ended" {
		t.Fatalf("then it says it ended: %+v", last)
	}
}

func TestPublisherSaysWhyAnAnswerEndedIt(t *testing.T) {
	sent := make(chan Signal, 4)
	p := publish("stream-3", func(s Signal) bool { sent <- s; return true }, nil)
	defer p.Stop()
	if first := <-sent; first.Action != "offer" {
		t.Fatalf("first signal %+v", first)
	}
	p.Answer("v=0\r\nnot an answer\r\n")
	select {
	case <-p.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("an answer that cannot be used did not end the publication")
	}
	if last := <-sent; last.Action != "ended" || last.Reason != "the Realtime SFU's answer was not accepted" {
		t.Fatalf("it says why it ended: %+v", last)
	}
}

// A stop from the Relay while it waits for the answer is a stop, not a
// connection that closed: closing the connection is this side's doing.
func TestPublisherStoppedDuringSetupSaysStopped(t *testing.T) {
	sent := make(chan Signal, 4)
	p := publish("stream-4", func(s Signal) bool { sent <- s; return true }, nil)
	if p.ID() != "stream-4" {
		t.Fatalf("the publication goes by the Relay's name, got %q", p.ID())
	}
	if first := <-sent; first.Action != "offer" {
		t.Fatalf("first signal %+v", first)
	}
	p.Stop()
	select {
	case <-p.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("a stop did not end the publication")
	}
	if last := <-sent; last.Action != "ended" || last.Reason != "stopped" {
		t.Fatalf("it says it was stopped: %+v", last)
	}
}

func TestAnswerOnlyTakesVideoAnswers(t *testing.T) {
	for sdp, ok := range map[string]bool{
		"v=0\r\nm=video 9 UDP/TLS/RTP/SAVPF 106\r\n": true,
		"": false,
		"v=0\r\nm=video 9 UDP/TLS/RTP/SAVPF 106\r\nm=audio 9 UDP/TLS/RTP/SAVPF 111\r\n":     false,
		"v=0\r\nm=video 9 UDP/TLS/RTP/SAVPF 106\r\nm=application 9 UDP/DTLS/SCTP x\r\n":     false,
		"v=0\r\n" + strings.Repeat("a=x\r\n", maxAnswerSDP/5) + "m=video 9 RTP/SAVPF 1\r\n": false,
	} {
		if AnswerOnly(sdp) != ok {
			t.Errorf("AnswerOnly(%.40q) = %v", sdp, !ok)
		}
	}
}
