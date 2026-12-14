//go:build !darwin && !windows && !linux

package desktopvideo

// macOS (VideoToolbox), Windows (Media Foundation) and Linux (the Agent's own
// VP8 encoder) have an encoder here; elsewhere Live Desktop keeps sending JPEG
// frames.
func newEncoder(Config) (Encoder, error) { return nil, ErrUnsupported }
