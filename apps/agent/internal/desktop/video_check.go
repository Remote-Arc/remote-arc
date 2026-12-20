package desktop

import (
	"image"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// videoCheckWait is how long asking whether video works waits for the
// system encoder check. The check usually takes a fraction of a second, but
// on a Mac, VideoToolbox can wait on the window server for as long as it
// likes and nothing can cancel it: on a busy CI Mac it once held the
// Agent's hello, and with it the connection and a stop, for 25 seconds.
const videoCheckWait = 3 * time.Second

// videoCheck runs an encoder check once, in the background, and answers
// whether it passed without waiting longer than wait.
type videoCheck struct {
	run  func() bool
	wait time.Duration

	once sync.Once
	done chan struct{}
	ok   bool // written before done is closed
}

// systemVideo checks this computer's video encoder, once per process.
var systemVideo = &videoCheck{run: encodesOneFrame, wait: videoCheckWait}

// start begins the check if it has not begun.
func (c *videoCheck) start() {
	c.once.Do(func() {
		c.done = make(chan struct{})
		go func() {
			defer close(c.done)
			c.ok = c.run()
		}()
	})
}

// passed is the check's answer, or false while it is still running after
// wait. A later call gives the answer once the check has finished.
func (c *videoCheck) passed() bool {
	c.start()
	timer := time.NewTimer(c.wait)
	defer timer.Stop()
	select {
	case <-c.done:
		return c.ok
	case <-timer.C:
		return false
	}
}

// encodesOneFrame starts this computer's encoder and encodes one frame.
func encodesOneFrame() bool {
	enc, err := desktopvideo.New(desktopvideo.Config{Width: 64, Height: 64})
	if err != nil {
		return false
	}
	defer enc.Close()
	frame, err := enc.Encode(image.NewRGBA(image.Rect(0, 0, 64, 64)), true)
	return err == nil && frame.Key
}

func (m *Manager) videoCheck() *videoCheck {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	if m.live.video.check != nil {
		return m.live.video.check
	}
	return systemVideo
}

// CheckVideo starts the encoder check in the background, so it has
// usually finished by the time the Agent says hello.
func (m *Manager) CheckVideo() {
	if m != nil {
		m.videoCheck().start()
	}
}

// VideoAvailable reports whether this computer's video encoder works, so
// the Agent can offer video (desktop_video_v1). While the check is still
// running after videoCheckWait it reports false: that hello leaves video out
// and Live Desktop sends pictures, and the next hello offers video once the
// check has passed. While Live Desktop shows the login window through the
// helper, or this Agent has no screen of its own (loginWindowPictures), it
// offers no video either: the login window goes as the helper's JPEG
// pictures. Once the owner's own session is on the screen, video is offered
// as before.
func (m *Manager) VideoAvailable() bool {
	return m != nil && !m.loginWindowPictures() && m.videoCheck().passed()
}
