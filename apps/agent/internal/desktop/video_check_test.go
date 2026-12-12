package desktop

import (
	"sync/atomic"
	"testing"
	"time"
)

// checked is an encoder check that has already given its answer.
func checked(ok bool) *videoCheck {
	c := &videoCheck{run: func() bool { return ok }, wait: time.Second}
	c.start()
	<-c.done
	return c
}

// The system encoder check can wait on the window server for as long as it
// likes, and nothing cancels it. Asking whether video works, as every hello
// does, waits only briefly: a check still running then means no video for
// now, and its answer counts once it arrives.
func TestVideoAvailableDoesNotWaitForAStuckEncoderCheck(t *testing.T) {
	m, _, _ := fixture(t)
	release := make(chan struct{})
	var runs atomic.Int32
	m.live.video.check = &videoCheck{
		run: func() bool {
			runs.Add(1)
			<-release
			return true
		},
		wait: 20 * time.Millisecond,
	}
	m.CheckVideo()
	started := time.Now()
	if m.VideoAvailable() {
		t.Fatal("a check still running offered video")
	}
	if waited := time.Since(started); waited > time.Second {
		t.Fatalf("asking waited %v for a stuck check", waited)
	}
	m.VideoStart("s1")
	if s := nextSignal(t, m); s.Action != "ended" || s.StreamID != "s1" || s.Reason != "this computer's H.264 encoder is not available" {
		t.Fatalf("a publication started before the check passed: %+v", s)
	}
	close(release)
	waitVideo(t, "the finished check offers video", m.VideoAvailable)
	if n := runs.Load(); n != 1 {
		t.Fatalf("the check ran %d times; it runs once however often it is asked", n)
	}
}

// A check that fails keeps video off, and is not tried again.
func TestVideoAvailableFollowsTheFinishedCheck(t *testing.T) {
	m, _, _ := fixture(t)
	var runs atomic.Int32
	m.live.video.check = &videoCheck{run: func() bool { runs.Add(1); return false }, wait: time.Second}
	for range 3 {
		if m.VideoAvailable() {
			t.Fatal("a failed check offered video")
		}
	}
	if n := runs.Load(); n != 1 {
		t.Fatalf("the check ran %d times", n)
	}
	var none *Manager
	none.CheckVideo()
	if none.VideoAvailable() {
		t.Fatal("no desktop manager offers no video")
	}
}
