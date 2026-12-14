package desktopvideo

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/pion/rtcp"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media"
)

// SignalType is the Relay message type for Live Desktop video signaling.
const SignalType = "desktop_video"

// Signal is video signaling with the Relay. Encoded video never uses the
// Relay socket: it goes to the Realtime SFU over WebRTC.
type Signal struct {
	Type     string `json:"type"`
	Action   string `json:"action"`
	StreamID string `json:"stream_id"`
	SDP      string `json:"sdp,omitempty"`
	Mid      string `json:"mid,omitempty"`
	// Reason says why a publication ended, for this computer's own log; it
	// is never sent.
	Reason string `json:"-"`
}

const (
	// setupTimeout bounds the offer, the answer and the connection together.
	setupTimeout = 15 * time.Second
	maxAnswerSDP = 65536
	// minKeyGap keeps viewers' key frame requests from flooding the encoder.
	minKeyGap = 500 * time.Millisecond
)

// Publisher sends one video track, in this computer's format (Codec), to the
// Realtime SFU. The Relay brokers the
// offer and answer; Publisher only ever offers a send-only video track.
type Publisher struct {
	id      string
	ctx     context.Context
	cancel  context.CancelFunc
	answers chan string
	signal  func(Signal) bool
	ice     []webrtc.ICEServer

	mu      sync.Mutex
	reason  string
	track   *webrtc.TrackLocalStaticSample
	last    time.Time
	keyAt   time.Time
	wantKey atomic.Bool
	done    chan struct{}
}

// Publish starts a publication. signal sends a message to the Relay and
// reports whether it was queued; a message that cannot be queued ends the
// publication, so video fails closed to JPEG.
func Publish(streamID string, signal func(Signal) bool) *Publisher {
	return publish(streamID, signal, []webrtc.ICEServer{{URLs: []string{"stun:stun.cloudflare.com:3478"}}})
}

func publish(streamID string, signal func(Signal) bool, ice []webrtc.ICEServer) *Publisher {
	ctx, cancel := context.WithCancel(context.Background())
	p := &Publisher{id: streamID, ctx: ctx, cancel: cancel, answers: make(chan string, 1), signal: signal, ice: ice, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		p.run()
		p.cancel()
		p.mu.Lock()
		p.track = nil
		reason := p.reason
		p.mu.Unlock()
		if reason == "" {
			reason = "stopped"
		}
		if !p.signal(Signal{Type: SignalType, Action: "ended", StreamID: p.id, Reason: reason}) {
			p.cancel()
		}
	}()
	return p
}

// ID is the Relay's name for this publication.
func (p *Publisher) ID() string { return p.id }

// Answer hands over the SFU's answer, once.
func (p *Publisher) Answer(sdp string) {
	if !AnswerOnly(sdp) {
		return
	}
	select {
	case p.answers <- sdp:
	default:
	}
}

// Ready reports whether the track is connected and takes frames.
func (p *Publisher) Ready() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.track != nil
}

// TakeKey reports whether a viewer asked for a key frame since the last call.
func (p *Publisher) TakeKey() bool { return p.wantKey.Swap(false) }

// Write sends one encoded frame. Its duration is the time since the last one.
func (p *Publisher) Write(f Frame) error {
	p.mu.Lock()
	track := p.track
	now := time.Now()
	duration := time.Second / defaultFPS
	if !p.last.IsZero() {
		duration = min(max(now.Sub(p.last), time.Millisecond), time.Second)
	}
	p.last = now
	p.mu.Unlock()
	if track == nil || len(f.Data) == 0 {
		return nil
	}
	return track.WriteSample(media.Sample{Data: f.Data, Duration: duration})
}

// Done is closed once the publication has ended and said so to the Relay.
func (p *Publisher) Done() <-chan struct{} { return p.done }

// Stop ends the publication.
func (p *Publisher) Stop() { p.cancel() }

func (p *Publisher) send(action, sdp, mid string) {
	if !p.signal(Signal{Type: SignalType, Action: action, StreamID: p.id, SDP: sdp, Mid: mid}) {
		p.cancel()
	}
}

// fail records the first reason the publication could not go on.
func (p *Publisher) fail(reason string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.reason == "" {
		p.reason = reason
	}
}

// askKey records a viewer's request (an RTCP PLI or FIR), at most once in minKeyGap.
func (p *Publisher) askKey() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if now := time.Now(); now.Sub(p.keyAt) >= minKeyGap {
		p.keyAt = now
		p.wantKey.Store(true)
	}
}

func (p *Publisher) run() {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{ICEServers: p.ice})
	if err != nil {
		p.fail("WebRTC did not start")
		return
	}
	defer pc.Close()
	track, err := webrtc.NewTrackLocalStaticSample(trackCodec(), "screen", "desktop")
	if err != nil {
		p.fail("the video track did not start")
		return
	}
	transceiver, err := pc.AddTransceiverFromTrack(track, webrtc.RTPTransceiverInit{Direction: webrtc.RTPTransceiverDirectionSendonly})
	if err != nil {
		p.fail("the video track did not start")
		return
	}
	if transceiver.SetCodecPreferences([]webrtc.RTPCodecParameters{{RTPCodecCapability: track.Codec(), PayloadType: 106}}) != nil {
		p.fail(Codec() + " was not accepted")
		return
	}
	// Read RTCP so retransmission works, and so a viewer that lost the
	// picture or just joined gets a key frame.
	go func() {
		for {
			packets, _, err := transceiver.Sender().ReadRTCP()
			if err != nil {
				return
			}
			for _, packet := range packets {
				switch packet.(type) {
				case *rtcp.PictureLossIndication, *rtcp.FullIntraRequest:
					p.askKey()
				}
			}
		}
	}()
	connected := make(chan struct{})
	var once sync.Once
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		switch state {
		case webrtc.PeerConnectionStateConnected:
			once.Do(func() { close(connected) })
		case webrtc.PeerConnectionStateFailed, webrtc.PeerConnectionStateDisconnected:
			p.fail("the connection to the Realtime SFU " + state.String())
			p.cancel()
		case webrtc.PeerConnectionStateClosed:
			// Closed here after a stop, or after a failure that gave its own
			// reason; closed while still live, the SFU ended it (pion closes
			// on the far side's DTLS close).
			if p.ctx.Err() == nil {
				p.fail("the Realtime SFU closed the connection")
			}
			p.cancel()
		}
	})
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		p.fail("the offer was not made")
		return
	}
	gathered := webrtc.GatheringCompletePromise(pc)
	if pc.SetLocalDescription(offer) != nil {
		p.fail("the offer was not made")
		return
	}
	setup, cancel := context.WithTimeout(p.ctx, setupTimeout)
	defer cancel()
	// A stop from the Relay also ends setup; only a timeout is a reason.
	timedOut := func(reason string) {
		if p.ctx.Err() == nil {
			p.fail(reason)
		}
	}
	select {
	case <-gathered:
	case <-setup.Done():
		timedOut("network addresses were not found in time")
		return
	}
	p.send("offer", pc.LocalDescription().SDP, transceiver.Mid())
	select {
	case answer := <-p.answers:
		if pc.SetRemoteDescription(webrtc.SessionDescription{Type: webrtc.SDPTypeAnswer, SDP: answer}) != nil {
			p.fail("the Realtime SFU's answer was not accepted")
			return
		}
	case <-setup.Done():
		timedOut("the Realtime SFU did not answer in time")
		return
	}
	select {
	case <-connected:
	case <-setup.Done():
		timedOut("no connection to the Realtime SFU in time (UDP may be blocked)")
		return
	}
	p.mu.Lock()
	p.track = track
	p.mu.Unlock()
	p.wantKey.Store(true) // the first frame on the track is a key frame
	p.send("ready", "", "")
	<-p.ctx.Done()
}

// trackCodec is the track's format: VP8, or H.264 Constrained Baseline, as
// the Browser Runner's video and every browser takes.
func trackCodec() webrtc.RTPCodecCapability {
	if videoCodec == webrtc.MimeTypeVP8 {
		return webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeVP8, ClockRate: 90000}
	}
	return webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypeH264, ClockRate: 90000, SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f"}
}

// AnswerOnly accepts an answer with no audio or data channel, whatever else
// the SFU puts in it.
func AnswerOnly(sdp string) bool {
	return sdp != "" && len(sdp) <= maxAnswerSDP && !strings.Contains(sdp, "\nm=audio ") && !strings.Contains(sdp, "\nm=application ")
}
