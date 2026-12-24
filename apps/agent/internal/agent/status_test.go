package agent

import (
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
)

// silentScreen is a desktop that, once silent, answers nothing until release.
type silentScreen struct {
	*ownerScreen
	silent atomic.Bool
	asked  chan struct{} // one for each question it does not answer
	answer chan struct{}
}

func (s *silentScreen) Ready() error {
	if s.silent.Load() {
		s.asked <- struct{}{}
		<-s.answer
	}
	return nil
}

func silentDesktop(t *testing.T) (a *Agent, screen *silentScreen, release func()) {
	t.Helper()
	screen = &silentScreen{ownerScreen: &ownerScreen{}, asked: make(chan struct{}, 100), answer: make(chan struct{})}
	a = secretAgent(t, "managed")
	a.Desktop = desktop.NewOn(screen)
	release = sync.OnceFunc(func() { screen.silent.Store(false); close(screen.answer) })
	t.Cleanup(release)
	return a, screen, release
}

func statusWait(t *testing.T, wait time.Duration) {
	usual := desktopStatusWait
	t.Cleanup(func() { desktopStatusWait = usual })
	desktopStatusWait = wait
}

// The desktop app asks for the status every few seconds. While the desktop did
// not answer, the status kept a lock that every call needs, so the computer was
// online and answered nothing.
func TestCallsAreAnsweredWhileTheStatusWaitsForTheDesktop(t *testing.T) {
	a, screen, release := silentDesktop(t)
	statusWait(t, time.Hour)
	relay := &callingRelay{}
	relay.serve(t, a)
	defer release()
	screen.silent.Store(true)
	status := make(chan map[string]any, 1)
	go func() { status <- a.Status() }()
	<-screen.asked
	relay.call(t, "during", "get_file_info", 45*time.Second)
	if got := relay.answer(t, "during", 10*time.Second); got != "" {
		t.Fatalf("a call while the status waits: %q", got)
	}
	release()
	if got := (<-status)["desktop"].(map[string]any); got == nil || got["unknown"] != nil {
		t.Fatalf("the desktop answered, and the status says %v", got)
	}
}

// The status says that it does not know, which nobody may read as a computer
// without desktop control, and asks a silent desktop only once.
func TestTheStatusSaysWhenItDoesNotKnowTheDesktop(t *testing.T) {
	a, screen, release := silentDesktop(t)
	statusWait(t, time.Hour)
	a.SetAIPaused(true)
	want := map[string]any{"ai_active": false, "ai_paused": true}
	if got := a.Status()["desktop"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("a desktop that answers: %v", got)
	}
	screen.silent.Store(true)
	desktopStatusWait = time.Millisecond
	for range 3 {
		status := a.Status()
		if got := status["desktop"]; !reflect.DeepEqual(got, map[string]any{"ai_active": false, "ai_paused": true, "unknown": true}) {
			t.Fatalf("a desktop that does not answer: %v", got)
		}
		if status["version"] != "test" || status["activeWork"] == nil {
			t.Fatalf("the rest of the status is missing: %v", status)
		}
	}
	<-screen.asked
	if n := len(screen.asked); n != 0 {
		t.Fatalf("a silent desktop was asked %d more times", n)
	}
	desktopStatusWait = time.Hour
	release()
	a.Status() // the answer to the old question
	<-a.Desktop.ResumeAI()
	want["ai_paused"] = false
	if got := a.Status()["desktop"]; !reflect.DeepEqual(got, want) {
		t.Fatalf("once it answers again: %v", got)
	}
}

func TestTheStatusOfADesktopThatNeverAnswered(t *testing.T) {
	a, screen, _ := silentDesktop(t)
	screen.silent.Store(true)
	statusWait(t, time.Millisecond)
	if got := a.Status()["desktop"]; !reflect.DeepEqual(got, map[string]any{"unknown": true}) {
		t.Fatalf("reported %v", got)
	}
}

// It holds up what the desktop app starts by itself, and nothing that a person
// asks for: they are told first that the picture ends.
func TestTheStatusSaysWhetherSomebodyWatches(t *testing.T) {
	a, _, _ := silentDesktop(t)
	views := func() any { return a.Status()["activeWork"].(map[string]any)["live_desktop_views"] }
	if got := views(); got != 0 {
		t.Fatalf("nobody watches: %v", got)
	}
	a.desktopMessage("desktop_view", []byte(`{"action":"watch"}`))
	defer a.stopDesktop()
	if got := views(); got != 1 {
		t.Fatalf("somebody watches: %v", got)
	}
	if busy := busySummary(a.Status()); busy != "" {
		t.Fatalf("an update that a person asks for would be refused: %q", busy)
	}
	a.Desktop = nil
	if got := views(); got != 0 {
		t.Fatalf("a computer without a desktop: %v", got)
	}
}
