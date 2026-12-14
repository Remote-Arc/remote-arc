//go:build linux

package desktopvideo

import "github.com/pion/webrtc/v4"

// Linux has no one system encoder, and the Agent is built without cgo, so it
// cannot load one into itself: it encodes with its own VP8 encoder
// (vp8_encoder.go), which needs nothing installed.
func newEncoder(cfg Config) (Encoder, error) { return newVP8Encoder(cfg), nil }

const videoCodec = webrtc.MimeTypeVP8
