//go:build !linux

package desktopvideo

import "github.com/pion/webrtc/v4"

// macOS and Windows encode H.264 with the system's own encoder.
const videoCodec = webrtc.MimeTypeH264
