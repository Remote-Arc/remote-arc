package desktop

import (
	"strings"
	"testing"
	"time"
)

// startedPlatform says when a call is about to wait for its turn.
type startedPlatform struct {
	*fakePlatform
	started chan struct{}
}

func (p *startedPlatform) Start() error {
	p.started <- struct{}{}
	return nil
}

// later runs a desktop action and hands over its error.
func later(run func() error) chan error {
	done := make(chan error, 1)
	go func() { done <- run() }()
	return done
}

func TestPausingRefusesTheCallsThatWaitForTheirTurn(t *testing.T) {
	m, f, _ := fixture(t)
	snap(t, m, map[string]any{})
	p := &startedPlatform{fakePlatform: f, started: make(chan struct{}, 8)}
	m.p = p
	held, release := holdSend(t, f, 1)
	acting := later(func() error {
		_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "type", "text": "hello"})
		return err
	})
	<-held
	<-p.started
	waiting := []chan error{
		later(func() error { _, err := snapCall(m); return err }),
		later(func() error {
			_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "focus_window", "ref": "w1"})
			return err
		}),
	}
	for range waiting {
		<-p.started
	}
	atOnce(t, "pausing the AI", m.PauseAI)
	if !m.AIPaused() {
		t.Fatal("a pause counts before the action it stops has ended")
	}
	// One that comes now is refused without waiting for that action.
	atOnce(t, "a call after the pause", func() {
		if _, err := snapCall(m); err == nil || !strings.HasPrefix(err.Error(), ErrAIPaused) {
			t.Errorf("a call after the pause: %v", err)
		}
	})
	release()
	wantCode(t, <-acting, ErrAIPaused)
	for _, call := range waiting {
		wantCode(t, <-call, ErrAIPaused)
	}
	if sent := sentSteps(f); len(sent) != 0 || f.focused != 0 {
		t.Fatalf("after the pause the AI sent %+v and focused window %d", sent, f.focused)
	}
}

// The owner resumes before the stopped action noticed the pause: it must not
// go on, on a screen that may have changed.
func TestResumingWaitsForTheActionThePauseStopped(t *testing.T) {
	m, f, _ := fixture(t)
	snap(t, m, map[string]any{})
	held, release := holdSend(t, f, 1)
	acting := later(func() error {
		_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "type", "text": "hello"})
		return err
	})
	<-held
	m.PauseAI()
	resumed := m.ResumeAI()
	select {
	case <-resumed:
		t.Fatal("resumed while the stopped action was still going on")
	case <-time.After(100 * time.Millisecond):
	}
	if !m.AIPaused() {
		t.Fatal("the pause ended before the action it stopped")
	}
	release()
	wantCode(t, <-acting, ErrAIPaused)
	<-resumed
	if m.AIPaused() || len(sentSteps(f)) != 0 {
		t.Fatalf("paused %v, sent %+v", m.AIPaused(), sentSteps(f))
	}
}

func TestALateResumeDoesNotLiftANewerPause(t *testing.T) {
	m, f, _ := fixture(t)
	snap(t, m, map[string]any{})
	drainControl(m)
	held, release := holdSend(t, f, 1)
	acting := later(func() error {
		_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "type", "text": "hello"})
		return err
	})
	<-held
	m.PauseAI()
	resumed := m.ResumeAI()
	m.PauseAI()
	release()
	<-acting
	<-resumed
	if !m.AIPaused() {
		t.Fatal("the owner paused the AI last, and it is not paused")
	}
	for _, state := range drainControl(m) {
		if state["ai_paused"] != true {
			t.Fatalf("viewers were told the AI is not paused: %v", state)
		}
	}
}

// pausedMeanwhile pauses the AI in the middle of one of its actions, while the
// computer does something slow that no input step interrupts.
type pausedMeanwhile struct {
	*launchPlatform
	m                         *Manager
	inList, inLaunch, inInput bool
}

func (p *pausedMeanwhile) InstalledApps() ([]App, error) {
	if p.inList {
		p.m.PauseAI()
	}
	return p.launchPlatform.InstalledApps()
}

func (p *pausedMeanwhile) Launch(app App) error {
	if p.inLaunch {
		p.m.PauseAI()
	}
	return p.launchPlatform.Launch(app)
}

func (p *pausedMeanwhile) Send(steps []Step, abort func() bool) (int, error) {
	sent, err := p.launchPlatform.Send(steps, abort)
	if p.inInput {
		p.m.PauseAI()
	}
	return sent, err
}

func TestNoActionGoesOnToItsNextPartOncePaused(t *testing.T) {
	start := func(t *testing.T) *pausedMeanwhile {
		m, l := launchFixture(t)
		l.windows = append(l.windows, Window{Handle: 9, Title: "Library", App: "Photos", PID: 9, Bounds: Rect{0, 0, 900, 600}})
		p := &pausedMeanwhile{launchPlatform: l, m: m}
		m.p = p
		return p
	}
	// 照片 is not a window's name, so quit looks it up among the apps.
	for _, action := range []map[string]any{
		{"action": "open", "target": "Photos"},
		{"action": "open", "target": "example.com"},
		{"action": "quit", "target": "照片"},
	} {
		p := start(t)
		p.inList = true
		_, err := act(p.m, action)
		wantCode(t, err, ErrAIPaused)
		if p.listed != 1 || len(p.launched)+len(p.opened)+len(p.quit) != 0 {
			t.Fatalf("%v: listed %d times, launched %v, opened %v, quit %v", action, p.listed, p.launched, p.opened, p.quit)
		}
	}
	// The app opened behind another window: it is not brought forward.
	p := start(t)
	p.inLaunch, p.slow = true, true
	if _, err := act(p.m, map[string]any{"action": "open", "target": "Photos"}); err != nil || p.focused != 0 {
		t.Fatalf("window %d was brought forward after the pause: %v", p.focused, err)
	}
	// The action was done; the look that was to follow it is not taken.
	p = start(t)
	snap(t, p.m, map[string]any{})
	p.inInput = true
	out, err := act(p.m, map[string]any{"snapshot_id": "d1", "action": "type", "text": "a", "snapshot": true})
	if err != nil || out["snapshot"] != nil || !strings.HasPrefix(out["snapshot_error"].(string), ErrAIPaused) {
		t.Fatalf("got %v %v", out, err)
	}
}

// pausedWhile is a computer whose owner pauses the AI while it is asked whether
// it is locked, which every action of the AI begins with.
type pausedWhile struct {
	*fakePlatform
	pause func()
}

func (p *pausedWhile) Locked() bool { p.pause(); return false }

func TestNoWindowComesForwardAfterAPause(t *testing.T) {
	m, f, _ := fixture(t)
	snap(t, m, map[string]any{})
	m.p = &pausedWhile{fakePlatform: f, pause: m.PauseAI}
	_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "focus_window", "ref": "w1"})
	if err == nil || f.focused != 0 {
		t.Fatalf("a window came forward: %v", err)
	}
}
