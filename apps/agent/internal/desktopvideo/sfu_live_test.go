package desktopvideo

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// A live check against the real Cloudflare Realtime SFU (docs/live-computer.md,
// "Encoded video"): this computer's system encoder feeds the real Publisher,
// the SFU takes the track exactly as the Relay asks it to, and a real browser
// on this computer pulls the track back and decodes it. Each frame carries the
// time it was drawn as black and white blocks, so the page measures the delay
// from drawing to decoding on the same clock. It needs the Realtime app's ID
// and secret, so it runs only when asked:
//
//	REMOTEARC_VIDEO_SFU=1 REMOTEARC_SFU_APP_ID=... REMOTEARC_SFU_APP_SECRET=... \
//	  go test ./internal/desktopvideo -run TestLiveSFU -v -timeout 5m
//
// Then open the viewer page it prints in a browser on this computer.
// REMOTEARC_VIDEO_SFU_ADDR fixes its address (default a free port on
// 127.0.0.1). The secret goes only to the SFU, never to the page or the log.

//go:embed testdata/sfu-viewer.html
var sfuViewerPage []byte

const (
	liveW, liveH = 1280, 720
	liveFPS      = 15
	// The drawing time, in milliseconds since the check began, as 24 blocks;
	// the row below holds its complement, so a misread block is caught. The
	// page reads them at the same places (testdata/sfu-viewer.html).
	stampBits, stampX, stampStep, stampSize = 24, 32, 40, 32
	stampRow, checkRow                      = 40, 88
)

func TestLiveSFU(t *testing.T) {
	if os.Getenv("REMOTEARC_VIDEO_SFU") != "1" {
		t.Skip("set REMOTEARC_VIDEO_SFU=1 and the Realtime app's ID and secret to check against the real SFU")
	}
	sfu := &liveSFU{app: os.Getenv("REMOTEARC_SFU_APP_ID"), secret: os.Getenv("REMOTEARC_SFU_APP_SECRET"), client: &http.Client{Timeout: 10 * time.Second}}
	if sfu.app == "" || sfu.secret == "" {
		t.Fatal("set REMOTEARC_SFU_APP_ID and REMOTEARC_SFU_APP_SECRET")
	}
	enc, err := New(Config{Width: liveW, Height: liveH, FPS: liveFPS, Bitrate: 1_500_000})
	if err != nil {
		t.Fatal("this computer's system encoder did not start:", err)
	}
	defer enc.Close()
	base := time.Now()
	trackName := fmt.Sprintf("live-check-%d", base.UnixNano())

	// Publish, as the Relay does when a viewer asks for video.
	signals := make(chan Signal, 8)
	p := Publish("live-check", func(s Signal) bool {
		select {
		case signals <- s:
			return true
		default:
			return false
		}
	})
	defer p.Stop()
	offer := nextSignal(t, signals, "offer")
	pub, err := sfu.create()
	if err != nil {
		t.Fatal(err)
	}
	var tracks sfuTracks
	if err := sfu.call("POST", "push", "sessions/"+pub+"/tracks/new", sfuTracks{SessionDescription: &sfuDescription{Type: "offer", SDP: offer.SDP}, Tracks: []sfuTrack{{Location: "local", Mid: offer.Mid, TrackName: trackName}}}, &tracks); err != nil {
		t.Fatal(err)
	}
	pubMids := []string{offer.Mid}
	defer func() { report(t, "close the published track", sfu.close(pub, pubMids)) }()
	if tracks.SessionDescription == nil || tracks.SessionDescription.Type != "answer" || !videoOnly(tracks.SessionDescription.SDP, "recvonly") {
		t.Fatal("the SFU's answer to the publication is not a receive-only " + Codec() + " video answer")
	}
	p.Answer(tracks.SessionDescription.SDP)
	nextSignal(t, signals, "ready")
	published := time.Since(base)

	// Frames, drawn and encoded as the live loop does, until the page reports.
	stop := make(chan struct{})
	var stats encodeStats
	var drawing sync.WaitGroup
	drawing.Add(1)
	cpuStart, wallStart := processCPU(), time.Now()
	go func() {
		defer drawing.Done()
		frame, background := image.NewRGBA(image.Rect(0, 0, liveW, liveH)), liveBackground()
		tick := time.NewTicker(time.Second / liveFPS)
		defer tick.Stop()
		for n := 0; ; n++ {
			select {
			case <-stop:
				return
			case <-tick.C:
			}
			copy(frame.Pix, background.Pix)
			drawLiveFrame(frame, n, time.Since(base).Milliseconds())
			key := p.TakeKey()
			start := time.Now()
			f, err := enc.Encode(frame, key)
			stats.add(time.Since(start), f, err)
			if err == nil {
				_ = p.Write(f)
			}
		}
	}()

	// The viewer page: it gets the SFU's offer for the published track, as a
	// Dashboard viewer does through the Relay, and reports what it decoded.
	var viewMu sync.Mutex // one viewer, whose SFU session and track
	var sub string
	var subMids []string
	reports := make(chan viewerReport, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("content-type", "text/html; charset=utf-8")
		_, _ = w.Write(sfuViewerPage)
	})
	mux.HandleFunc("GET /offer", func(w http.ResponseWriter, _ *http.Request) {
		viewMu.Lock()
		defer viewMu.Unlock()
		if sub != "" {
			http.Error(w, "one viewer only", http.StatusConflict)
			return
		}
		var err error
		if sub, err = sfu.create(); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		var pulled sfuTracks
		err = sfu.call("POST", "pull", "sessions/"+sub+"/tracks/new", sfuTracks{Tracks: []sfuTrack{{Location: "remote", SessionID: pub, TrackName: trackName}}}, &pulled)
		if err == nil && (pulled.SessionDescription == nil || pulled.SessionDescription.Type != "offer" || !videoOnly(pulled.SessionDescription.SDP, "sendonly") || len(pulled.Tracks) != 1 || pulled.Tracks[0].ErrorCode != "") {
			err = errors.New("the SFU's offer for a viewer is not one send-only " + Codec() + " video track")
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		subMids = []string{pulled.Tracks[0].Mid}
		_ = json.NewEncoder(w).Encode(map[string]any{"sdp": pulled.SessionDescription.SDP, "base": base.UnixMilli(), "seconds": 12})
	})
	mux.HandleFunc("POST /answer", func(w http.ResponseWriter, r *http.Request) {
		viewMu.Lock()
		defer viewMu.Unlock()
		var answer sfuDescription
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxAnswerSDP+1024)).Decode(&answer) != nil || sub == "" || !AnswerOnly(answer.SDP) {
			http.Error(w, "invalid", http.StatusBadRequest)
			return
		}
		answer.Type = "answer"
		if err := sfu.call("PUT", "renegotiate", "sessions/"+sub+"/renegotiate", map[string]any{"sessionDescription": answer}, nil); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
	})
	mux.HandleFunc("POST /report", func(w http.ResponseWriter, r *http.Request) {
		var value viewerReport
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&value) != nil {
			http.Error(w, "invalid", http.StatusBadRequest)
			return
		}
		select {
		case reports <- value:
		default:
		}
	})
	addr := os.Getenv("REMOTEARC_VIDEO_SFU_ADDR")
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() { _ = server.Serve(listener) }()
	defer server.Close()
	t.Logf("published in %v; open http://%s/ in a browser on this computer", published.Round(time.Millisecond), listener.Addr())

	var got viewerReport
	select {
	case got = <-reports:
	case <-time.After(3 * time.Minute):
		t.Fatal("no viewer reported within 3 minutes")
	}
	close(stop)
	drawing.Wait()
	cpu := processCPU() - cpuStart
	wall := time.Since(wallStart)
	viewMu.Lock()
	if sub != "" {
		report(t, "close the viewer's track", sfu.close(sub, subMids))
	}
	viewMu.Unlock()

	summary := map[string]any{
		"published_ms":        published.Milliseconds(),
		"encoded_frames":      stats.frames,
		"key_frames":          stats.keys,
		"encode_errors":       stats.errors,
		"encode_ms_median":    ms(percentile(stats.times, 50)),
		"encode_ms_p95":       ms(percentile(stats.times, 95)),
		"bitrate_kbps":        stats.bytes * 8 / max(int(wall.Milliseconds()), 1),
		"process_cpu_percent": 100 * cpu.Seconds() / wall.Seconds(),
		"viewer":              got,
		"delay_ms_median":     percentile(got.Latency, 50),
		"delay_ms_p95":        percentile(got.Latency, 95),
	}
	out, _ := json.MarshalIndent(summary, "", "  ")
	t.Logf("result:\n%s", out)
	if path := os.Getenv("REMOTEARC_VIDEO_REPORT"); path != "" {
		_ = os.WriteFile(path, out, 0o600)
	}
	switch {
	case got.Error != "":
		t.Fatalf("the viewer failed: %s", got.Error)
	case !strings.Contains(strings.ToLower(got.Codec), strings.ToLower(strings.TrimPrefix(videoCodec, "video/"))):
		t.Fatalf("the viewer decoded %q, not %s", got.Codec, Codec())
	case got.Width != liveW || got.Height != liveH:
		t.Fatalf("the viewer decoded %dx%d, want %dx%d", got.Width, got.Height, liveW, liveH)
	case got.FramesDecoded < liveFPS*got.Seconds/2:
		t.Fatalf("the viewer decoded %d frames in %d seconds, under half of %d a second", got.FramesDecoded, got.Seconds, liveFPS)
	case len(got.Latency) < got.Frames/2:
		t.Fatalf("the drawing time was read from only %d of %d frames", len(got.Latency), got.Frames)
	case stats.errors > 0:
		t.Fatalf("%d frames failed to encode", stats.errors)
	}
}

// viewerReport is what the page saw (testdata/sfu-viewer.html).
type viewerReport struct {
	Error          string  `json:"error,omitempty"`
	Method         string  `json:"method"`
	Browser        string  `json:"browser"`
	Seconds        int     `json:"seconds"`
	FirstFrameMS   int     `json:"first_frame_ms"`
	Frames         int     `json:"frames"`
	Latency        []int   `json:"latency_ms"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Codec          string  `json:"codec"`
	Decoder        string  `json:"decoder"`
	FramesDecoded  int     `json:"frames_decoded"`
	FramesDropped  int     `json:"frames_dropped"`
	KeyFrames      int     `json:"key_frames_decoded"`
	PacketsLost    int     `json:"packets_lost"`
	JitterSeconds  float64 `json:"jitter_s"`
	FreezeCount    int     `json:"freeze_count"`
	ConnectedState string  `json:"connection_state"`
}

func (r viewerReport) MarshalJSON() ([]byte, error) {
	type plain viewerReport
	value := plain(r)
	value.Latency = nil // the summary gives its median and 95th percentile
	return json.Marshal(value)
}

type encodeStats struct {
	mu                          sync.Mutex
	times                       []int
	frames, keys, errors, bytes int
}

func (s *encodeStats) add(took time.Duration, f Frame, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.errors++
		return
	}
	s.times = append(s.times, int(took.Microseconds()))
	if f.Data != nil {
		s.frames++
		s.bytes += len(f.Data)
		if f.Key {
			s.keys++
		}
	}
}

func ms(us int) float64 { return float64(us) / 1000 }

func percentile(values []int, p int) int {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return sorted[min(len(sorted)-1, len(sorted)*p/100)]
}

func report(t *testing.T, what string, err error) {
	if err != nil {
		t.Errorf("%s: %v", what, err)
	}
}

func nextSignal(t *testing.T, signals <-chan Signal, action string) Signal {
	t.Helper()
	select {
	case s := <-signals:
		if s.Action != action {
			t.Fatalf("the publisher said %q, want %q", s.Action, action)
		}
		return s
	case <-time.After(setupTimeout + 5*time.Second):
		t.Fatalf("the publisher did not say %q", action)
	}
	return Signal{}
}

// liveBackground is a desktop-like picture that does not change.
func liveBackground() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, liveW, liveH))
	for y := range liveH {
		for x := range liveW {
			i := img.PixOffset(x, y)
			img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(x), uint8(y), 160, 255
		}
	}
	fill(img, image.Rect(0, 0, liveW, 140), 20)
	return img
}

// drawLiveFrame draws a box that moves with n and the drawing time as blocks.
func drawLiveFrame(img *image.RGBA, n int, at int64) {
	x := 40 + (n*12)%(liveW-200)
	fill(img, image.Rect(x, 300, x+160, 460), 255)
	for i := range stampBits {
		bit := at>>i&1 == 1
		left := stampX + i*stampStep
		fill(img, image.Rect(left, stampRow, left+stampSize, stampRow+stampSize), map[bool]uint8{true: 255, false: 0}[bit])
		fill(img, image.Rect(left, checkRow, left+stampSize, checkRow+stampSize), map[bool]uint8{true: 0, false: 255}[bit])
	}
}

func fill(img *image.RGBA, r image.Rectangle, grey uint8) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		row := img.Pix[img.PixOffset(r.Min.X, y):img.PixOffset(r.Max.X, y)]
		for i := 0; i < len(row); i += 4 {
			row[i], row[i+1], row[i+2], row[i+3] = grey, grey, grey, 255
		}
	}
}

// videoOnly mirrors the Relay's check of the SFU's SDP (realtime-sfu.ts).
func videoOnly(sdp, direction string) bool {
	if len(sdp) > 65536 || !strings.HasPrefix(sdp, "v=0") {
		return false
	}
	lines := strings.Split(strings.ReplaceAll(sdp, "\r\n", "\n"), "\n")
	media, video, dir, codec := 0, false, false, false
	for _, line := range lines {
		media += map[bool]int{true: 1}[strings.HasPrefix(line, "m=")]
		video = video || strings.HasPrefix(line, "m=video ")
		dir = dir || line == "a="+direction
		upper := strings.ToUpper(line)
		codec = codec || strings.Contains(upper, "H264/90000") || strings.Contains(upper, "VP8/90000")
	}
	return media == 1 && video && dir && codec
}

// liveSFU makes the Realtime SFU calls the Relay makes. Errors name the call
// and the provider's status, never the app, a session or the secret.
type liveSFU struct {
	app, secret string
	client      *http.Client
}

type sfuDescription struct {
	Type string `json:"type"`
	SDP  string `json:"sdp"`
}

type sfuTrack struct {
	Location  string `json:"location,omitempty"`
	Mid       string `json:"mid,omitempty"`
	TrackName string `json:"trackName,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	ErrorCode string `json:"errorCode,omitempty"`
}

type sfuTracks struct {
	SessionDescription *sfuDescription `json:"sessionDescription,omitempty"`
	Tracks             []sfuTrack      `json:"tracks"`
	Force              bool            `json:"force,omitempty"`
}

type sfuStatus struct {
	status int
	code   string
}

func (e sfuStatus) Error() string { return fmt.Sprintf("HTTP %d %s", e.status, e.code) }

func (s *liveSFU) call(method, name, path string, body, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, "https://rtc.live.cloudflare.com/v1/apps/"+url.PathEscape(s.app)+"/"+path, reader)
	if err != nil {
		return fmt.Errorf("SFU %s: bad request", name)
	}
	req.Header.Set("authorization", "Bearer "+s.secret)
	req.Header.Set("content-type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("SFU %s: no response", name)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var result struct {
		ErrorCode string `json:"errorCode"`
	}
	_ = json.Unmarshal(data, &result)
	if resp.StatusCode/100 != 2 || result.ErrorCode != "" {
		return fmt.Errorf("SFU %s: %w", name, sfuStatus{resp.StatusCode, result.ErrorCode})
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(data, out)
}

func (s *liveSFU) create() (string, error) {
	var session struct {
		SessionID string `json:"sessionId"`
	}
	if err := s.call("POST", "new session", "sessions/new", nil, &session); err != nil {
		return "", err
	}
	if session.SessionID == "" || strings.ContainsAny(session.SessionID, "/?#") {
		return "", errors.New("SFU new session: no usable session ID")
	}
	return session.SessionID, nil
}

// close force-closes tracks, as the Relay's cleanup does; a session the SFU
// already ended (410 session_error) counts as closed.
func (s *liveSFU) close(session string, mids []string) error {
	tracks := make([]sfuTrack, len(mids))
	for i, mid := range mids {
		tracks[i] = sfuTrack{Mid: mid}
	}
	var result sfuTracks
	err := s.call("PUT", "close tracks", "sessions/"+session+"/tracks/close", sfuTracks{Force: true, Tracks: tracks}, &result)
	var status sfuStatus
	if errors.As(err, &status) && status.status == http.StatusGone && status.code == "session_error" {
		return nil
	}
	if err != nil {
		return err
	}
	for _, mid := range mids {
		if !slices.ContainsFunc(result.Tracks, func(t sfuTrack) bool {
			return t.Mid == mid && (t.ErrorCode == "" || t.ErrorCode == "close_track_error")
		}) {
			return fmt.Errorf("SFU close tracks: track %s not closed", mid)
		}
	}
	return nil
}
