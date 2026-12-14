package desktop

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func never() bool { return false }

// ownTestPlatform is the owner's own screen over a fake session, on base.
func ownTestPlatform(base platform, w, h int) (*ownPlatform, *fakeOwn) {
	s := newFakeOwn(w, h)
	return &ownPlatform{base: base, s: s, st: &ownState{}}, s
}

func sameEvents(t *testing.T, got, want []string) {
	t.Helper()
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("sent\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestOwnScreenKeysAreTheKeysTheyName(t *testing.T) {
	p, s := ownTestPlatform(&fakePlatform{}, 40, 30)
	var steps []Step
	for _, key := range []string{"a", "7", "f1", "f12", "enter", "win", "delete"} {
		steps = append(steps, Step{Kind: StepKeyDown, Key: key}, Step{Kind: StepKeyUp, Key: key})
	}
	if n, err := p.Send(steps, never); err != nil || n != len(steps) {
		t.Fatalf("sent %d of %d: %v", n, len(steps), err)
	}
	var want []string
	for _, sym := range []string{"0x61", "0x37", "0xffbe", "0xffc9", "0xff0d", "0xffeb", "0xffff"} {
		want = append(want, "key "+sym+" true", "key "+sym+" false")
	}
	sameEvents(t, s.log(), want)

	// A key with no keysym is refused by its name, and nothing is sent.
	for _, key := range []string{"f13", "f0", "printscreen", "ab"} {
		if _, err := p.Send([]Step{{Kind: StepKeyDown, Key: key}}, never); err == nil || !strings.Contains(err.Error(), `"`+key+`"`) {
			t.Fatalf("key %q: %v", key, err)
		}
	}
	if len(s.log()) != len(want) {
		t.Fatalf("a refused key was sent: %v", s.log()[len(want):])
	}
}

func TestOwnScreenTypesEveryCharacterAKeyboardCan(t *testing.T) {
	p, s := ownTestPlatform(&fakePlatform{}, 40, 30)
	steps := []Step{{Kind: StepChar, Char: 'A'}, {Kind: StepChar, Char: 0xe9}, {Kind: StepChar, Char: 0x4e2d}}
	if _, err := p.Send(steps, never); err != nil {
		t.Fatal(err)
	}
	// ASCII as a US keyboard types it; é by its Latin-1 keysym; 中 by its
	// Unicode keysym, each pressed and released.
	sameEvents(t, s.log(), []string{
		"type",
		"key 0xe9 true", "key 0xe9 false",
		"key 0x1004e2d true", "key 0x1004e2d false",
	})
	if s.typed != "A" {
		t.Fatalf("typed %q", s.typed)
	}
	// Half of a surrogate pair is no character, and nothing is sent for it.
	if _, err := p.Send([]Step{{Kind: StepChar, Char: 0xd83d}}, never); err == nil {
		t.Fatal("typed half of a surrogate pair")
	}
	if len(s.log()) != 5 {
		t.Fatalf("sent for a surrogate: %v", s.log()[5:])
	}
}

func TestOwnScreenWheelSendsOneNotchAtATimeWithTheButtonsHeld(t *testing.T) {
	p, s := ownTestPlatform(&fakePlatform{}, 40, 30)
	steps := []Step{
		{Kind: StepMove, X: 10, Y: 5},
		{Kind: StepButtonDown, Button: "left"},
		{Kind: StepWheel, DY: 2},
		{Kind: StepWheel, DY: -1, DX: 1},
		{Kind: StepWheel, DX: -1},
		{Kind: StepPause, Pause: time.Millisecond},
		{Kind: StepButtonUp, Button: "left"},
	}
	if _, err := p.Send(steps, never); err != nil {
		t.Fatal(err)
	}
	// The wheel is a button pressed and released once per notch: up 8,
	// down 16, left 32 and right 64, here with the left button (1) held.
	sameEvents(t, s.log(), []string{
		"pointer 10,5 0", "pointer 10,5 1",
		"pointer 10,5 9", "pointer 10,5 1", "pointer 10,5 9", "pointer 10,5 1",
		"pointer 10,5 17", "pointer 10,5 1", "pointer 10,5 65", "pointer 10,5 1",
		"pointer 10,5 33", "pointer 10,5 1",
		"pointer 10,5 0",
	})
	// A person taking over stops the rest.
	calls := 0
	n, err := p.Send([]Step{{Kind: StepMove, X: 1, Y: 1}, {Kind: StepMove, X: 2, Y: 2}}, func() bool {
		calls++
		return calls > 1
	})
	if err != nil || n != 1 {
		t.Fatalf("sent %d after the stop: %v", n, err)
	}
}

// windowAtFails is a platform that cannot say which window is at a point,
// as an Agent before its account signed in cannot.
type windowAtFails struct{ *fakePlatform }

func (windowAtFails) WindowAt(int, int) (Window, error) {
	return Window{}, errors.New("no window server")
}

func TestOwnScreenAnswersReadsFromItsOwnSessionAlone(t *testing.T) {
	base := &fakePlatform{windowsErr: errors.New("no window server")}
	p, _ := ownTestPlatform(windowAtFails{base}, 40, 30)
	if p.Ready() != nil || p.Start() != nil {
		t.Fatal("not ready")
	}
	displays, err := p.Displays()
	if err != nil || len(displays) != 1 || displays[0].Bounds != (Rect{W: 40, H: 30}) || !displays[0].Primary {
		t.Fatalf("displays %+v, %v", displays, err)
	}
	// The picture comes only from the session's own frames: nothing is
	// captured from the screen in front of the other person.
	if _, err := p.Capture(Rect{W: 40, H: 30}); !errors.Is(err, errOwnUnsupported) {
		t.Fatalf("capture: %v", err)
	}
	if err := p.Focus(Window{}); !errors.Is(err, errOwnUnsupported) {
		t.Fatalf("focus: %v", err)
	}
	// Before this account signed in, no window can be listed: none is, and
	// that is no error.
	if windows, err := p.Windows(); windows != nil || err != nil {
		t.Fatalf("windows %v, %v", windows, err)
	}
	if w, err := p.WindowAt(1, 1); w != (Window{}) || err != nil {
		t.Fatalf("window at %v, %v", w, err)
	}
	if elements, more, err := p.Elements(Window{}, 10); elements != nil || more || err != nil {
		t.Fatal("elements listed")
	}
	if p.Locked() || !p.LastUserInput().IsZero() {
		t.Fatal("the own screen read as locked or used")
	}
	if _, _, err := p.Cursor(); !errors.Is(err, errNoPointer) {
		t.Fatalf("cursor before any move: %v", err)
	}
	if _, err := p.Send([]Step{{Kind: StepMove, X: 7, Y: 3}}, never); err != nil {
		t.Fatal(err)
	}
	if x, y, err := p.Cursor(); x != 7 || y != 3 || err != nil {
		t.Fatalf("cursor %d,%d %v", x, y, err)
	}

	// Where this Agent can list windows, they are listed for masking.
	listed := &fakePlatform{windows: []Window{{Title: "Notes", Bounds: Rect{W: 10, H: 10}}}}
	p, _ = ownTestPlatform(listed, 40, 30)
	if windows, _ := p.Windows(); len(windows) != 1 || windows[0].Title != "Notes" {
		t.Fatalf("windows %v", windows)
	}
	if w, _ := p.WindowAt(1, 1); w.Title != "Notes" {
		t.Fatalf("window at %v", w)
	}

	// A session with no picture yet has no display to act on.
	p, _ = ownTestPlatform(listed, 0, 0)
	if _, err := p.Displays(); err == nil {
		t.Fatal("a display before any picture")
	}
}
