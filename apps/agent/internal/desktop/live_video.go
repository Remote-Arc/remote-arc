package desktop

import (
	"image"
	"regexp"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// Live Desktop video (docs/live-computer.md). When the Relay starts a
// publication, the live loop also encodes each masked frame as H.264 with the
// system encoder and sends it to the Realtime SFU. While every viewer plays
// the video, no JPEG frames are made: the Relay socket carries only the
// frame's details and the pointers. Anything that goes wrong ends the
// publication, and the viewers go back to JPEG.

const (
	// The fastest frames while the picture changes and every viewer plays
	// the video, normal and with data saver.
	liveVideoFastEvery    = 66 * time.Millisecond
	liveVideoFastLowEvery = 125 * time.Millisecond
	liveVideoStep         = 20 * time.Millisecond
	// The frame's details are sent when they change, and this often anyway,
	// well inside a viewer's 15 seconds before it calls a view stale.
	liveVideoDetailsEvery = 5 * time.Second
	// While the screen does not change, the last frame is encoded again this
	// often, so a viewer can tell a still screen from a stalled video.
	liveVideoStillEvery = 2 * time.Second
	liveVideoBitrate    = 1_500_000
	liveVideoLowBitrate = 600_000
)

var videoStreamID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// videoSink is a publication (desktopvideo.Publisher, or a fake in tests).
type videoSink interface {
	ID() string
	Ready() bool
	TakeKey() bool
	Write(desktopvideo.Frame) error
	Answer(sdp string)
	Stop()
	Done() <-chan struct{}
}

// liveVideo is guarded by liveState.mu. The encoder is only used by the live
// loop.
type liveVideo struct {
	sink    videoSink
	signals chan desktopvideo.Signal
	// only: the Relay said every viewer plays the video.
	only bool
	enc  desktopvideo.Encoder
	cfg  desktopvideo.Config
	// encFor is the publication enc was started for: each starts afresh.
	encFor videoSink
	// last is the last frame encoded and wroteAt when, to keep the video
	// going while the screen does not change.
	last       *image.RGBA
	wroteAt    time.Time
	detailsKey string
	detailsAt  time.Time

	// Tests replace these.
	newSink    func(id string, signal func(desktopvideo.Signal) bool) videoSink
	newEncoder func(desktopvideo.Config) (desktopvideo.Encoder, error)
	probe      func() bool
}

var videoProbe struct {
	once sync.Once
	ok   bool
}

// probeVideo starts the system encoder once and encodes one frame.
func probeVideo() bool {
	videoProbe.once.Do(func() {
		enc, err := desktopvideo.New(desktopvideo.Config{Width: 64, Height: 64})
		if err != nil {
			return
		}
		defer enc.Close()
		frame, err := enc.Encode(image.NewRGBA(image.Rect(0, 0, 64, 64)), true)
		videoProbe.ok = err == nil && frame.Key
	})
	return videoProbe.ok
}

// VideoAvailable reports whether this computer's own H.264 encoder works, so
// the Agent can offer video (desktop_video_v1).
func (m *Manager) VideoAvailable() bool {
	if m == nil {
		return false
	}
	m.live.mu.Lock()
	probe := m.live.video.probe
	m.live.mu.Unlock()
	if probe == nil {
		probe = probeVideo
	}
	return probe()
}

// VideoSignals are video signaling messages for the Relay.
func (m *Manager) VideoSignals() <-chan desktopvideo.Signal {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	return m.videoSignalsLocked()
}

func (m *Manager) videoSignalsLocked() chan desktopvideo.Signal {
	if m.live.video.signals == nil {
		m.live.video.signals = make(chan desktopvideo.Signal, 8)
	}
	return m.live.video.signals
}

// sendVideoSignal queues a message for the Relay, or reports that it could not.
func (m *Manager) sendVideoSignal(s desktopvideo.Signal) bool {
	m.live.mu.Lock()
	signals := m.videoSignalsLocked()
	m.live.mu.Unlock()
	select {
	case signals <- s:
		return true
	default:
		return false
	}
}

// VideoStart starts the publication the Relay asked for, while someone
// watches and the system encoder works. A start while another publication
// runs is answered with "ended" for the new one.
func (m *Manager) VideoStart(id string) {
	if m == nil || !videoStreamID.MatchString(id) {
		return
	}
	ended := func(reason string) {
		m.sendVideoSignal(desktopvideo.Signal{Type: desktopvideo.SignalType, Action: "ended", StreamID: id, Reason: reason})
	}
	if !m.VideoAvailable() {
		ended("this computer's H.264 encoder is not available")
		return
	}
	m.live.mu.Lock()
	if current := m.live.video.sink; current != nil || !m.live.running {
		m.live.mu.Unlock()
		if current == nil {
			ended("Live Desktop is not capturing")
		} else if current.ID() != id {
			ended("another publication is running")
		}
		return
	}
	newSink := m.live.video.newSink
	if newSink == nil {
		newSink = func(id string, signal func(desktopvideo.Signal) bool) videoSink {
			return desktopvideo.Publish(id, signal)
		}
	}
	m.videoSignalsLocked()
	sink := newSink(id, m.sendVideoSignal)
	m.live.video.sink, m.live.video.only = sink, false
	m.live.mu.Unlock()
	go func() {
		<-sink.Done()
		m.live.mu.Lock()
		if m.live.video.sink == sink {
			m.live.video.sink, m.live.video.only = nil, false
			// The viewers go back to JPEG, starting from a whole frame.
			m.live.patch.wantKey = true
		}
		m.live.mu.Unlock()
	}()
}

// VideoAnswer hands the SFU's answer to the publication it is for.
func (m *Manager) VideoAnswer(id, sdp string) {
	if sink := m.videoSink(id); sink != nil {
		sink.Answer(sdp)
	}
}

// VideoStop ends the publication with this name.
func (m *Manager) VideoStop(id string) {
	if sink := m.videoSink(id); sink != nil {
		sink.Stop()
	}
}

// LiveVideoOnly is the Relay saying whether every viewer plays the video, so
// no JPEG frames are needed.
func (m *Manager) LiveVideoOnly(only bool) {
	if m == nil {
		return
	}
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	if m.live.video.only && !only {
		m.live.patch.wantKey = true // a viewer back on JPEG starts from a whole frame
	}
	m.live.video.only = only
}

func (m *Manager) videoSink(id string) videoSink {
	if m == nil {
		return nil
	}
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	if sink := m.live.video.sink; sink != nil && sink.ID() == id {
		return sink
	}
	return nil
}

// liveVideoOnly reports whether the next frame goes out as video alone.
func (m *Manager) liveVideoOnly() bool {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	return m.liveVideoOnlyLocked()
}

func (m *Manager) liveVideoOnlyLocked() bool {
	return m.live.video.only && m.live.video.sink != nil && m.live.video.sink.Ready()
}

// liveVideoFrame encodes a frame for a ready publication (cropped to even
// sides, as 4:2:0 video needs) and reports whether the publication took it;
// the encoder's rate control may still drop it. key asks for a key frame on
// top of any a viewer asked for.
func (m *Manager) liveVideoFrame(img *image.RGBA, key bool) bool {
	return m.encodeVideo(img, key, true)
}

// encodeVideo encodes and sends one frame; changed says the picture changed,
// which keeps frames fast (live_pace.go).
func (m *Manager) encodeVideo(img *image.RGBA, key, changed bool) bool {
	m.live.mu.Lock()
	sink, low := m.live.video.sink, m.live.quality == "low"
	if sink == nil || !sink.Ready() {
		m.live.mu.Unlock()
		return false
	}
	cfg := desktopvideo.Config{Width: img.Rect.Dx() &^ 1, Height: img.Rect.Dy() &^ 1, FPS: 15, Bitrate: liveVideoBitrate}
	if low {
		cfg.Bitrate = liveVideoLowBitrate
	}
	enc, old, encFor, newEncoder := m.live.video.enc, m.live.video.cfg, m.live.video.encFor, m.live.video.newEncoder
	m.live.mu.Unlock()
	if newEncoder == nil {
		newEncoder = desktopvideo.New
	}
	if enc == nil || encFor != sink || old.Width != cfg.Width || old.Height != cfg.Height || old.Bitrate != cfg.Bitrate {
		if enc != nil {
			enc.Close()
		}
		var err error
		if enc, err = newEncoder(cfg); err != nil {
			m.setVideoEncoder(nil, cfg, nil)
			sink.Stop()
			return false
		}
		m.setVideoEncoder(enc, cfg, sink)
		key = true
	}
	if img.Rect.Dx() != cfg.Width || img.Rect.Dy() != cfg.Height {
		img = img.SubImage(image.Rect(0, 0, cfg.Width, cfg.Height)).(*image.RGBA)
	}
	frame, err := enc.Encode(img, sink.TakeKey() || key)
	if err == nil {
		err = sink.Write(frame)
	}
	if err != nil {
		sink.Stop()
		return false
	}
	m.live.mu.Lock()
	m.live.video.last, m.live.video.wroteAt = img, m.now()
	if changed {
		m.live.pace.changedAt = m.live.video.wroteAt
	}
	m.live.mu.Unlock()
	return true
}

func (m *Manager) setVideoEncoder(enc desktopvideo.Encoder, cfg desktopvideo.Config, sink videoSink) {
	m.live.mu.Lock()
	m.live.video.enc, m.live.video.cfg, m.live.video.encFor = enc, cfg, sink
	if enc == nil {
		m.live.video.last = nil
	}
	m.live.mu.Unlock()
}

// liveVideoStill keeps the video going while the screen does not change: the
// last frame again as a key frame when a viewer asks for one, and at least
// every liveVideoStillEvery anyway.
func (m *Manager) liveVideoStill() {
	m.live.mu.Lock()
	sink, last, wroteAt := m.live.video.sink, m.live.video.last, m.live.video.wroteAt
	m.live.mu.Unlock()
	if sink == nil || last == nil || !sink.Ready() {
		return
	}
	if key := sink.TakeKey(); key || m.now().Sub(wroteAt) >= liveVideoStillEvery {
		m.encodeVideo(last, key, false)
	}
}

// liveVideoDetails is the frame message while every viewer plays the video:
// the frame's details without its picture, or nil when nothing in it changed
// recently.
func (m *Manager) liveVideoDetails(width, height, index, count, masked int) map[string]any {
	key := fmtKey(width, height, index, count, masked)
	now := m.now()
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	if key == m.live.video.detailsKey && now.Sub(m.live.video.detailsAt) < liveVideoDetailsEvery {
		return nil
	}
	m.live.video.detailsKey, m.live.video.detailsAt = key, now
	return map[string]any{"video": true, "width": width &^ 1, "height": height &^ 1}
}

func fmtKey(values ...int) string {
	key := make([]byte, 0, 40)
	for _, v := range values {
		key = append(key, byte(v>>24), byte(v>>16), byte(v>>8), byte(v))
	}
	return string(key)
}

// endVideo stops the publication and closes the encoder when no one watches.
// The live loop calls it as it ends.
func (m *Manager) endVideo() {
	m.live.mu.Lock()
	sink, enc := m.live.video.sink, m.live.video.enc
	m.live.video.sink, m.live.video.only = nil, false
	m.live.video.enc, m.live.video.cfg, m.live.video.last, m.live.video.encFor = nil, desktopvideo.Config{}, nil, nil
	m.live.video.wroteAt = time.Time{}
	m.live.video.detailsKey = ""
	m.live.mu.Unlock()
	if sink != nil {
		sink.Stop()
	}
	if enc != nil {
		enc.Close()
	}
}
