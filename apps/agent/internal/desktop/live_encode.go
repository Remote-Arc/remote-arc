package desktop

import (
	"bytes"
	"encoding/base64"
	"hash/maphash"
	"image"
	"image/jpeg"

	"golang.org/x/image/draw"
)

// liveFrameSize is the frame size and starting JPEG quality for a display.
func (m *Manager) liveFrameSize(display Rect) (int, int, int) {
	m.live.mu.Lock()
	low := m.live.quality == "low"
	m.live.mu.Unlock()
	maxWidth, quality := liveMaxWidth, liveJPEGQuality
	if m.remoteActive() {
		quality = liveControlQuality
	}
	if low {
		maxWidth, quality = liveLowMaxWidth, liveLowQuality
	}
	scale := 1.0
	if display.W > maxWidth {
		scale = float64(maxWidth) / float64(display.W)
	}
	return max(1, int(float64(display.W)*scale+0.5)), max(1, int(float64(display.H)*scale+0.5)), quality
}

// unchanged reports whether the masked pixels are the same as a frame sent
// recently. Every pixel is hashed, so a single typed character still counts.
// While viewers draw changed regions, an unchanged screen is resent as a
// whole frame only every liveKeyEvery instead of liveUnchangedKeepalive.
func (m *Manager) unchanged(pixels *image.RGBA, display Rect) bool {
	sum := maphash.Bytes(liveHashSeed, pixels.Pix) ^ uint64(display.X*31+display.Y*17+display.W*7+display.H)
	now := m.now()
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	keepalive := liveUnchangedKeepalive
	if m.live.patch.allowed {
		keepalive = liveKeyEvery
	}
	// A viewer that asked for a whole frame (one that just joined) gets it
	// even when nothing changed.
	if sum == m.live.lastFrameHash && now.Sub(m.live.lastFrameAt) < keepalive && !m.live.patch.wantKey {
		return true
	}
	m.live.lastFrameHash, m.live.lastFrameAt = sum, now
	return false
}

// scaleLive returns the masked capture at the frame's size.
func scaleLive(img *image.RGBA, width, height int) *image.RGBA {
	if img.Bounds().Dx() == width && img.Bounds().Dy() == height {
		return img
	}
	scaled := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(scaled, scaled.Bounds(), img, img.Bounds(), draw.Src, nil)
	return scaled
}

// encodeLiveJPEG encodes a whole frame, lowering the quality until it fits
// liveMaxFrameBytes.
func encodeLiveJPEG(img image.Image, startQuality int) (string, bool) {
	for quality := startQuality; quality >= liveMinQuality; quality -= 10 {
		data, err := jpegBytes(img, quality)
		if err != nil {
			return "", false
		}
		if len(data) <= liveMaxFrameBytes {
			return base64.StdEncoding.EncodeToString(data), true
		}
	}
	return "", false
}

func jpegBytes(img image.Image, quality int) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
