package desktop

import (
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// holdSend makes the computer stop at the nth step it is sent. held is closed
// once it is there; release lets it go on, at the end of the test at the
// latest.
func holdSend(t *testing.T, f *fakePlatform, nth int32) (held chan struct{}, release func()) {
	t.Helper()
	held = make(chan struct{})
	free := make(chan struct{})
	var steps atomic.Int32
	f.onSend = func(int) {
		if steps.Add(1) == nth {
			close(held)
			<-free
		}
	}
	var done atomic.Bool
	release = func() {
		if done.CompareAndSwap(false, true) {
			close(free)
		}
	}
	t.Cleanup(release)
	return held, release
}

// atOnce fails the test when run waits for the computer.
func atOnce(t *testing.T, what string, run func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); run() }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("%s waited for the computer to take a viewer's input", what)
	}
}

func key(name string, down bool) map[string]any {
	return map[string]any{"kind": "key", "key": name, "down": down}
}

// The loop that reads from the Relay does all of these, and every other
// message and call waits behind them.
func TestNothingWaitsForAComputerThatIsBusyWithInput(t *testing.T) {
	m, f, _ := fixture(t)
	held, _ := holdSend(t, f, 1)
	m.QueueInput("s1", 1, moveTo(0.1, 0.1), false)
	<-held
	atOnce(t, "a new connection", func() { m.ControlMessages() })
	atOnce(t, "a viewer that joins", m.ControlState)
	atOnce(t, "pausing the AI", m.PauseAI)
	atOnce(t, "resuming the AI", func() { m.ResumeAI() })
	atOnce(t, "the picture", func() { m.liveCursor(); m.liveFrameEvery() })
	atOnce(t, "more input than the queue takes", func() {
		for i := range int64(2 * inputQueueSize) {
			m.QueueInput("s1", i+2, key("a", i%2 == 0), false)
		}
	})
	atOnce(t, "a viewer that leaves", func() { m.QueueInput("s1", 0, nil, true) })
	atOnce(t, "the end of the connection", func() { m.EndAllInput() })
}

// The connection ended while the computer was busy, and the viewer is back on
// the next one before the computer takes input again.
func TestALateReleaseFreesTheOldKeysAndNoNewOnes(t *testing.T) {
	m, f, _ := fixture(t)
	held, release := holdSend(t, f, 2)
	m.QueueInput("s1", 1, key("shift", true), false)
	m.QueueInput("s1", 2, moveTo(0.5, 0.5), false)
	<-held
	m.QueueInput("s1", 3, key("a", true), false) // never reaches the computer
	released := m.EndAllInput()
	m.QueueInput("s1", 1, key("shift", true), false)
	select {
	case <-released:
		t.Fatal("released while the computer takes no input")
	default:
	}
	release()
	<-released
	want := []Step{
		{Kind: StepKeyDown, Key: "shift"}, {Kind: StepMove, X: 1366, Y: 768},
		{Kind: StepKeyUp, Key: "shift"},
		{Kind: StepKeyDown, Key: "shift"}, // the new connection's, still held
	}
	waitFor(t, func() bool { return len(sentSteps(f)) >= len(want) })
	m.QueueInput("s1", 0, nil, true)
	want = append(want, Step{Kind: StepKeyUp, Key: "shift"})
	waitFor(t, func() bool { return len(sentSteps(f)) >= len(want) })
	if got := sentSteps(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("sent\n%+v\nwant\n%+v", got, want)
	}
}

// Every connection that ends meanwhile asks for the same release, and what
// their viewers sent is gone with them.
func TestConnectionsThatEndWhileTheComputerIsBusyShareOneRelease(t *testing.T) {
	m, f, _ := fixture(t)
	held, release := holdSend(t, f, 2)
	m.QueueInput("s1", 1, key("shift", true), false)
	m.QueueInput("s1", 2, moveTo(0.5, 0.5), false)
	<-held
	first := m.EndAllInput()
	m.QueueInput("s2", 1, key("ctrl", true), false)
	second := m.EndAllInput()
	release()
	<-first
	<-second
	want := []Step{{Kind: StepKeyDown, Key: "shift"}, {Kind: StepMove, X: 1366, Y: 768}, {Kind: StepKeyUp, Key: "shift"}}
	if got := sentSteps(f); !reflect.DeepEqual(got, want) {
		t.Fatalf("sent\n%+v\nwant\n%+v", got, want)
	}
}

// The rest of the text would go wherever the AI clicked.
func TestAnAIActionDoesNotLandInTheMiddleOfTheOwnersText(t *testing.T) {
	m, f, _ := fixture(t)
	snap(t, m, map[string]any{})
	held, release := holdSend(t, f, 2)
	m.QueueInput("s1", 1, map[string]any{"kind": "text", "text": "owner"}, false)
	<-held
	acting := later(func() error {
		_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "type", "text": "AI"})
		return err
	})
	select {
	case err := <-acting:
		t.Fatalf("the AI acted while the owner's text was still going in: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	release()
	if err := <-acting; err != nil {
		t.Fatal(err)
	}
	if got := typed(sentSteps(f)); got != "ownerAI" {
		t.Fatalf("typed %q", got)
	}
}

// typingMeanwhile lets the owner begin a text while the AI checks where its
// click goes.
type typingMeanwhile struct {
	*fakePlatform
	begin func()
}

func (p *typingMeanwhile) WindowAt(x, y int) (Window, error) {
	p.begin()
	return p.fakePlatform.WindowAt(x, y)
}

func TestAnAIClickWaitsForATextTheOwnerJustBegan(t *testing.T) {
	m, f, _ := fixture(t)
	snap(t, m, map[string]any{})
	held, release := holdSend(t, f, 2)
	m.p = &typingMeanwhile{fakePlatform: f, begin: sync.OnceFunc(func() {
		m.QueueInput("s1", 1, map[string]any{"kind": "text", "text": "owner"}, false)
		<-held
	})}
	acting := later(func() error {
		_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "click", "x": 10.0, "y": 10.0})
		return err
	})
	<-held
	select {
	case err := <-acting:
		t.Fatalf("the AI clicked while the owner's text was still going in: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	release()
	if err := <-acting; err != nil {
		t.Fatal(err)
	}
	if got := sentSteps(f); len(got) <= 5 || typed(got[:5]) != "owner" {
		t.Fatalf("sent %+v", got)
	}
}

// typingAtFocus lets the owner begin a text while the AI's action begins, or
// while the app it opens starts, and tells when a window comes forward.
type typingAtFocus struct {
	*launchPlatform
	atLock, atLaunch, atFocus func()
}

func (p *typingAtFocus) Locked() bool { p.atLock(); return false }

func (p *typingAtFocus) Launch(app App) error {
	p.atLaunch()
	return p.launchPlatform.Launch(app)
}

func (p *typingAtFocus) Focus(w Window) error {
	p.atFocus()
	return p.launchPlatform.Focus(w)
}

// Another window in front would take the rest of the text.
func TestNoWindowComesForwardInTheMiddleOfTheOwnersText(t *testing.T) {
	for name, action := range map[string]map[string]any{
		"a window from a snapshot":           {"snapshot_id": "d1", "action": "focus_window", "ref": "w1"},
		"an app that opened behind a window": {"action": "open", "target": "Photos"},
	} {
		t.Run(name, func(t *testing.T) {
			m, l := launchFixture(t)
			l.windows = append(l.windows, Window{Handle: 9, Title: "Library", App: "Photos", PID: 9, Bounds: Rect{0, 0, 900, 600}})
			l.slow = true
			snap(t, m, map[string]any{})
			held, release := holdSend(t, l.fakePlatform, 2)
			var begun atomic.Bool
			begin := func() {
				if begun.CompareAndSwap(false, true) { // sending the text asks for the lock too
					m.QueueInput("s1", 1, map[string]any{"kind": "text", "text": "owner"}, false)
					<-held
				}
			}
			atFront := make(chan string, 1)
			p := &typingAtFocus{launchPlatform: l, atLock: begin, atLaunch: func() {}, atFocus: func() { atFront <- typed(sentSteps(l.fakePlatform)) }}
			if action["action"] == "open" {
				p.atLock, p.atLaunch = p.atLaunch, p.atLock
			}
			m.p = p
			acting := later(func() error { _, err := act(m, action); return err })
			<-held
			select {
			case text := <-atFront:
				t.Fatalf("the window came forward after %q", text)
			case <-time.After(openWait + 100*time.Millisecond):
			}
			release()
			if text := <-atFront; text != "owner" {
				t.Fatalf("the window came forward after %q", text)
			}
			if err := <-acting; err != nil {
				t.Fatal(err)
			}
		})
	}
}

// refusesKey is a computer that does not take the release of one key, as after
// a change of the keyboard layout.
type refusesKey struct {
	*fakePlatform
	key string
}

func (p *refusesKey) Send(steps []Step, abort func() bool) (int, error) {
	for i, step := range steps {
		if step.Kind == StepKeyUp && step.Key == p.key {
			return i, errors.New("this keyboard layout has no such key")
		}
		if _, err := p.fakePlatform.Send([]Step{step}, abort); err != nil {
			return i, err
		}
	}
	return len(steps), nil
}

func TestAKeyThatCannotBeReleasedDoesNotKeepTheOthersDown(t *testing.T) {
	for range 20 { // the order of the release is random
		m, f, _ := fixture(t)
		m.p = &refusesKey{fakePlatform: f, key: "a"}
		for i, name := range []string{"a", "shift", "ctrl"} {
			m.RemoteInput("s1", int64(i+1), key(name, true))
		}
		<-m.EndAllInput()
		up := map[string]bool{}
		for _, step := range sentSteps(f) {
			if step.Kind == StepKeyUp {
				up[step.Key] = true
			}
		}
		if !up["shift"] || !up["ctrl"] {
			t.Fatalf("released only %v", up)
		}
	}
}
