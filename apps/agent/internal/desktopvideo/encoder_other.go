//go:build !darwin && !windows

package desktopvideo

// Only macOS (VideoToolbox) and Windows (Media Foundation) have a system
// encoder here; elsewhere Live Desktop keeps sending JPEG frames.
func newEncoder(Config) (Encoder, error) { return nil, ErrUnsupported }
