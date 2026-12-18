// Package desktopvideo turns Live Desktop frames into video: H.264 from the
// encoder the operating system already has on macOS (VideoToolbox) and
// Windows (Media Foundation), and VP8 from the Agent's own encoder on Linux
// (vp8_encoder.go), so video needs nothing installed. Where no encoder
// starts, New returns an error and Live Desktop keeps sending JPEG frames
// (docs/live-computer.md).
package desktopvideo

import (
	"errors"
	"image"
	"time"

	"github.com/pion/webrtc/v4"
)

// ErrUnsupported means this computer has no video encoder Live Desktop can
// use.
var ErrUnsupported = errors.New("DESKTOP_VIDEO_UNSUPPORTED")

// ErrEncode means the encoder refused a frame or gave back nothing.
var ErrEncode = errors.New("DESKTOP_VIDEO_ENCODE_FAILED")

// ErrNoDisplay means no display has the bounds a stream was asked for.
var ErrNoDisplay = errors.New("DESKTOP_VIDEO_NO_DISPLAY")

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

// Frame is one encoded picture in this computer's video format (Codec): H.264
// in Annex B form (start codes), with the SPS and PPS ahead of every key frame
// so a viewer can start from any key, or one VP8 frame.
type Frame struct {
	Data []byte
	Key  bool
	// At is when the picture was on the screen, for its RTP timestamp; zero
	// for a picture sent again, which is stamped when it is sent.
	At time.Time
}

// Encoder encodes frames of one size, one at a time.
type Encoder interface {
	// Encode encodes img, which must be the configured size. key asks for a
	// key frame. A nil Data with no error means the encoder dropped the frame.
	Encode(img *image.RGBA, key bool) (Frame, error)
	Close()
}

// Surface is one captured frame that stays in the operating system's own
// memory (an IOSurface on a Mac), so it reaches the system encoder without a
// copy (ScreenStream).
type Surface interface {
	// Size is the picture's size in pixels.
	Size() (width, height int)
	// Paint fills each rectangle, in the surface's pixels, with black. Live
	// Desktop paints protected windows before the frame is encoded.
	Paint(rects []image.Rectangle) error
	// Release gives the frame back to the system; it is not used after.
	Release()
}

// Refiner is an encoder that keeps sharpening a still picture: while
// Refining reports true, the same frame encoded again comes out finer.
type Refiner interface {
	Refining() bool
}

// SurfaceEncoder is an Encoder that also takes a Surface of its size.
type SurfaceEncoder interface {
	Encoder
	EncodeSurface(s Surface, key bool) (Frame, error)
}

const (
	minSide    = 16
	maxSide    = 4096
	defaultFPS = 15
)

// fitSize scales width by height down, keeping its shape, to at most
// maxWidth by maxHeight, with the even sides 4:2:0 video needs.
func fitSize(width, height, maxWidth, maxHeight int) (int, int) {
	if width > maxWidth {
		width, height = maxWidth, (height*maxWidth+width/2)/width
	}
	if height > maxHeight {
		width, height = (width*maxHeight+height/2)/height, maxHeight
	}
	return width &^ 1, height &^ 1
}

// Codec names the video format this computer's encoder makes, for logs.
func Codec() string {
	if videoCodec == webrtc.MimeTypeVP8 {
		return "VP8"
	}
	return "H.264"
}

// New starts this computer's encoder for cfg, or returns ErrUnsupported.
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
