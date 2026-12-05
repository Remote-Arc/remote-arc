// Package desktopvideo turns Live Desktop frames into H.264 video with the
// encoder the operating system already has (VideoToolbox on macOS, Media
// Foundation on Windows), so video needs nothing installed. Where no system
// encoder starts, New returns an error and Live Desktop keeps sending JPEG
// frames (docs/live-computer.md).
package desktopvideo

import (
	"errors"
	"image"
	"time"
)

// ErrUnsupported means this computer has no system H.264 encoder Live Desktop
// can use.
var ErrUnsupported = errors.New("DESKTOP_VIDEO_UNSUPPORTED")

// ErrEncode means the system encoder refused a frame or gave back nothing.
var ErrEncode = errors.New("DESKTOP_VIDEO_ENCODE_FAILED")

// Config is the picture an encoder makes. Width and Height are rounded down
// to even numbers, as 4:2:0 video needs.
type Config struct {
	Width, Height int
	// FPS is the frame rate the rate control expects; frames may come slower.
	FPS int
	// Bitrate is the average in bits a second.
	Bitrate int
	// KeyEvery is the longest gap between key frames.
	KeyEvery time.Duration
}

// Frame is one encoded picture: H.264 in Annex B form (start codes), with the
// SPS and PPS ahead of every key frame so a viewer can start from any key.
type Frame struct {
	Data []byte
	Key  bool
}

// Encoder encodes frames of one size, one at a time.
type Encoder interface {
	// Encode encodes img, which must be the configured size. key asks for a
	// key frame. A nil Data with no error means the encoder dropped the frame.
	Encode(img *image.RGBA, key bool) (Frame, error)
	Close()
}

const (
	minSide    = 16
	maxSide    = 4096
	defaultFPS = 15
)

// New starts the system encoder for cfg, or returns ErrUnsupported.
func New(cfg Config) (Encoder, error) {
	cfg.Width &^= 1
	cfg.Height &^= 1
	if cfg.Width < minSide || cfg.Height < minSide || cfg.Width > maxSide || cfg.Height > maxSide {
		return nil, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	if cfg.FPS <= 0 {
		cfg.FPS = defaultFPS
	}
	if cfg.Bitrate <= 0 {
		cfg.Bitrate = 1_500_000
	}
	if cfg.KeyEvery <= 0 {
		cfg.KeyEvery = 3 * time.Second
	}
	return newEncoder(cfg)
}

// sized reports whether img is exactly the encoder's picture size.
func sized(img *image.RGBA, cfg Config) bool {
	return img != nil && img.Rect.Dx() == cfg.Width && img.Rect.Dy() == cfg.Height
}
