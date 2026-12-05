//go:build !darwin && !(windows && desktopvideo_mf)

package desktopvideo

// Only macOS has a system encoder here (Windows with -tags desktopvideo_mf
// while Media Foundation is checked); elsewhere Live Desktop keeps sending
// JPEG frames.
func newEncoder(Config) (Encoder, error) { return nil, ErrUnsupported }
