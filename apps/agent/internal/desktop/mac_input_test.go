package desktop

import (
	"reflect"
	"testing"
	"time"
	"unicode/utf16"
)

// fakeMacPoster records what macRun posts. Mouse events move its pointer
// after lag reads of it, as a Mac's pointer follows a posted event a moment
// later; with stuck, it never moves.
type fakeMacPoster struct {
	t      *testing.T
	events []macEvent
	slept  []time.Duration
	at     [2]int
	stuck  bool
	lag    int
	reads  int
	// noReads fails the test if the pointer is read at all.
	noReads bool
	// onPost runs after each event, numbered from 1.
	onPost  func(n int)
	pending *[2]int
	wait    int
}

func (f *fakeMacPoster) post(e macEvent) error {
	f.events = append(f.events, e)
	if e.Type != cgKeyDown && e.Type != cgKeyUp && e.Type != cgScrollWheel && !f.stuck {
		f.pending, f.wait = &[2]int{e.X, e.Y}, f.lag
		f.arrive()
	}
	if f.onPost != nil {
		f.onPost(len(f.events))
	}
	return nil
}

func (f *fakeMacPoster) arrive() {
	if f.pending != nil && f.wait <= 0 {
		f.at, f.pending = *f.pending, nil
	}
}

func (f *fakeMacPoster) pointer() (int, int, bool) {
	if f.noReads {
		f.t.Errorf("the pointer was read")
	}
	f.reads++
	f.wait--
	f.arrive()
	return f.at[0], f.at[1], true
}

func (f *fakeMacPoster) sleep(d time.Duration) { f.slept = append(f.slept, d) }

const cmd = 0x00100000 // kCGEventFlagMaskCommand, "win"

func TestMacInputPostsTheEventsInputJSPosts(t *testing.T) {
	for _, tc := range []struct {
		name  string
		op    macOp
		want  []macEvent
		slept []time.Duration
	}{
		{"move", macOp{Op: "move", X: 10, Y: 0},
			[]macEvent{{Type: cgMouseMoved, X: 10, Y: 0}}, nil},
		{"left drag", macOp{Op: "move", X: 10, Y: 20, Button: "left"},
			[]macEvent{{Type: cgLeftMouseDragged, X: 10, Y: 20}}, nil},
		{"right drag", macOp{Op: "move", X: 10, Y: 20, Button: "right"},
			[]macEvent{{Type: cgRightMouseDragged, X: 10, Y: 20, Button: 1}}, nil},
		{"middle drag", macOp{Op: "move", X: 10, Y: 20, Button: "middle"},
			[]macEvent{{Type: cgOtherMouseDragged, X: 10, Y: 20, Button: 2}}, nil},
		{"left down", macOp{Op: "down", X: 3, Y: 4, Button: "left", Clicks: 2, Flags: cmd},
			[]macEvent{{Type: cgLeftMouseDown, X: 3, Y: 4, Clicks: 2, Flags: cmd}}, []time.Duration{macInputWait}},
		{"left up", macOp{Op: "up", X: 3, Y: 4, Button: "left", Clicks: 1},
			[]macEvent{{Type: cgLeftMouseUp, X: 3, Y: 4, Clicks: 1}}, []time.Duration{macInputWait}},
		{"right down", macOp{Op: "down", X: 3, Y: 4, Button: "right", Clicks: 1},
			[]macEvent{{Type: cgRightMouseDown, X: 3, Y: 4, Button: 1, Clicks: 1}}, []time.Duration{macInputWait}},
		{"right up", macOp{Op: "up", X: 3, Y: 4, Button: "right", Clicks: 1},
			[]macEvent{{Type: cgRightMouseUp, X: 3, Y: 4, Button: 1, Clicks: 1}}, []time.Duration{macInputWait}},
		{"middle down", macOp{Op: "down", X: 3, Y: 4, Button: "middle", Clicks: 1},
			[]macEvent{{Type: cgOtherMouseDown, X: 3, Y: 4, Button: 2, Clicks: 1}}, []time.Duration{macInputWait}},
		{"middle up", macOp{Op: "up", X: 3, Y: 4, Button: "middle", Clicks: 1},
			[]macEvent{{Type: cgOtherMouseUp, X: 3, Y: 4, Button: 2, Clicks: 1}}, []time.Duration{macInputWait}},
		// Positive wheel1 scrolls up and positive wheel2 scrolls left.
		{"wheel", macOp{Op: "wheel", X: 9, Y: 9, DX: 2, DY: -3},
			[]macEvent{{Type: cgScrollWheel, Wheel1: -3, Wheel2: -2}}, []time.Duration{macInputWait}},
		{"key", macOp{Op: "key", Code: 13, Flags: cmd},
			[]macEvent{{Type: cgKeyDown, Key: 13, Flags: cmd}, {Type: cgKeyUp, Key: 13, Flags: cmd}}, []time.Duration{macInputWait}},
		{"pause", macOp{Op: "pause", MS: 30}, nil, []time.Duration{30 * time.Millisecond}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeMacPoster{t: t, noReads: true}
			result, err := macRun(f, []macOp{tc.op}, nil, false)
			if err != nil || result.Done != 1 || result.Moved {
				t.Fatalf("result %+v %v", result, err)
			}
			if !reflect.DeepEqual(f.events, tc.want) || !reflect.DeepEqual(f.slept, tc.slept) {
				t.Fatalf("posted %+v slept %v\nwant %+v slept %v", f.events, f.slept, tc.want, tc.slept)
			}
		})
	}
	f := &fakeMacPoster{t: t}
	if _, err := macRun(f, []macOp{{Op: "text", Text: "hi\nthere"}}, nil, true); err == nil || len(f.events) != 0 {
		t.Fatalf("text with a line break is pasted by input.js, never typed here: %v %+v", err, f.events)
	}
	if _, err := macRun(f, []macOp{{Op: "down", Button: "fourth"}}, nil, true); err == nil || len(f.events) != 0 {
		t.Fatalf("an unknown button is refused: %v", err)
	}
	if macPostable([]macOp{{Op: "move"}, {Op: "text", Text: "a"}}, false) || !macPostable([]macOp{{Op: "move"}, {Op: "key"}}, false) {
		t.Fatal("an AI's text, or text with an input method in the way, goes to input.js")
	}
	if !macPostable([]macOp{{Op: "key"}, {Op: "text", Text: "a"}}, true) || macPostable([]macOp{{Op: "text", Text: "a\tb"}}, true) {
		t.Fatal("the owner's text is typed in-process, unless it holds a tab or line break")
	}
}

// A double click from desktop_act, through the same operations input.js got.
func TestMacInputPostsAnAIDoubleClick(t *testing.T) {
	f := &fakeMacPoster{t: t}
	result, err := macRun(f, opsOf(t, clickSteps(40, 50, "left", 2)), nil, true)
	if err != nil || result != (macResult{Done: 7, Placed: true, X: 40, Y: 50}) {
		t.Fatalf("result %+v %v", result, err)
	}
	want := []macEvent{
		{Type: cgMouseMoved, X: 40, Y: 50},
		{Type: cgLeftMouseDown, X: 40, Y: 50, Clicks: 1}, {Type: cgLeftMouseUp, X: 40, Y: 50, Clicks: 1},
		{Type: cgLeftMouseDown, X: 40, Y: 50, Clicks: 2}, {Type: cgLeftMouseUp, X: 40, Y: 50, Clicks: 2},
	}
	if !reflect.DeepEqual(f.events, want) {
		t.Fatalf("posted %+v", f.events)
	}
}

func TestMacAIInputStopsWhenThePersonTakesThePointer(t *testing.T) {
	f := &fakeMacPoster{t: t}
	// The person moves the mouse as the AI's drag presses the button.
	f.onPost = func(n int) {
		if n == 2 {
			f.stuck, f.at = true, [2]int{300, 300}
		}
	}
	ops := opsOf(t, dragSteps(0, 0, 100, 0))
	result, err := macRun(f, ops, nil, true)
	if err != nil || !result.Moved || result.Done != 3 {
		t.Fatalf("the drag stops after the press: %+v %v", result, err)
	}
	last := f.events[len(f.events)-1]
	if len(f.events) != 3 || !reflect.DeepEqual(last, macEvent{Type: cgLeftMouseUp, X: 300, Y: 300}) {
		t.Fatalf("the held button is let go where the person has the pointer: %+v", f.events)
	}
	// A pointer moved since the batch before stops the next one at once.
	f = &fakeMacPoster{t: t, at: [2]int{9, 9}}
	if result, _ := macRun(f, []macOp{{Op: "down", Button: "left", Clicks: 1}}, &[2]int{40, 50}, true); !result.Moved || len(f.events) != 0 {
		t.Fatalf("nothing is posted after the person moved the pointer: %+v %+v", result, f.events)
	}
}

func TestMacAIMovesWaitForThePointerToArrive(t *testing.T) {
	f := &fakeMacPoster{t: t, lag: 3}
	result, err := macRun(f, []macOp{{Op: "move", X: 5, Y: 5}, {Op: "down", X: 5, Y: 5, Button: "left", Clicks: 1}}, nil, true)
	if err != nil || result.Moved || result.Done != 2 {
		t.Fatalf("the AI's own move is not taken for the person's: %+v %v", result, err)
	}
	if !reflect.DeepEqual(f.slept, []time.Duration{macSettleEvery, macSettleEvery, macInputWait}) {
		t.Fatalf("it waited until the pointer arrived, then went on: %v", f.slept)
	}
	// A pointer that never arrives is waited for at most macSettlePolls times.
	f = &fakeMacPoster{t: t, stuck: true}
	if _, err := macRun(f, []macOp{{Op: "move", X: 5, Y: 5}}, nil, true); err != nil || len(f.slept) != macSettlePolls {
		t.Fatalf("waited %d times: %v", len(f.slept), err)
	}
}

func TestMacOwnerInputNeverWaitsForThePointer(t *testing.T) {
	// The pointer does not follow, as when it is slow to; the owner's press
	// still lands where they pressed, with no reading and no waiting.
	f := &fakeMacPoster{t: t, stuck: true, noReads: true}
	ops := []macOp{{Op: "move", X: 700, Y: 0}, {Op: "down", X: 700, Y: 0, Button: "left", Clicks: 1}}
	result, err := macRun(f, ops, &[2]int{1, 1}, false)
	if err != nil || result.Moved || result.Done != 2 || len(f.events) != 2 {
		t.Fatalf("every event is posted: %+v %+v %v", result, f.events, err)
	}
	if !reflect.DeepEqual(f.slept, []time.Duration{macInputWait}) {
		t.Fatalf("only input.js's wait after the press: %v", f.slept)
	}
}

// ownerOps turns the owner's events, one at a time, into operations.
func ownerOps(t *testing.T, st *macInputState, at time.Time, events ...[]Step) []macOp {
	t.Helper()
	ops := []macOp{}
	for _, steps := range events {
		batches, err := st.ownerBatches(steps, at)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range batches {
			ops = append(ops, b.ops...)
		}
	}
	return ops
}

func TestMacOwnerEventsKeepTheButtonModifiersAndClickCount(t *testing.T) {
	var st macInputState
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	move := func(x, y int) Step { return Step{Kind: StepMove, X: x, Y: y} }
	down, up := Step{Kind: StepButtonDown, Button: "left"}, Step{Kind: StepButtonUp, Button: "left"}
	// A drag from Live Desktop: press, moves, release, each its own event.
	ops := ownerOps(t, &st, now, []Step{move(10, 10), down}, []Step{move(20, 10)}, []Step{move(30, 10), up}, []Step{move(40, 10)})
	want := []macOp{
		{Op: "move", X: 10, Y: 10}, {Op: "down", X: 10, Y: 10, Button: "left", Clicks: 1},
		{Op: "move", X: 20, Y: 10, Button: "left"},
		{Op: "move", X: 30, Y: 10, Button: "left"}, {Op: "up", X: 30, Y: 10, Button: "left", Clicks: 1},
		{Op: "move", X: 40, Y: 10},
	}
	if !reflect.DeepEqual(ops, want) {
		t.Fatalf("the moves between press and release drag:\n%+v", ops)
	}
	// Command-W, one key a message: the W carries Command; the next key does not.
	ops = ownerOps(t, &st, now,
		[]Step{{Kind: StepKeyDown, Key: "win"}}, []Step{{Kind: StepKeyDown, Key: "w"}},
		[]Step{{Kind: StepKeyUp, Key: "w"}}, []Step{{Kind: StepKeyUp, Key: "win"}},
		[]Step{{Kind: StepKeyDown, Key: "w"}})
	want = []macOp{
		{Op: "press", Code: 55, Flags: cmd}, {Op: "key", Code: 13, Flags: cmd},
		{Op: "release", Code: 55}, {Op: "key", Code: 13},
	}
	if !reflect.DeepEqual(ops, want) {
		t.Fatalf("a held modifier reaches the next key, and is released as a key: %+v", ops)
	}
	// The owner's Command repeating while held is pressed once.
	ops = ownerOps(t, &st, now, []Step{{Kind: StepKeyDown, Key: "win"}}, []Step{{Kind: StepKeyDown, Key: "win"}}, []Step{{Kind: StepKeyUp, Key: "win"}})
	if !reflect.DeepEqual(ops, []macOp{{Op: "press", Code: 55, Flags: cmd}, {Op: "release", Code: 55}}) {
		t.Fatalf("a repeating modifier: %+v", ops)
	}
	// Two clicks at one point within macDoubleClick are a double click.
	click := func(at time.Time) []macOp {
		return ownerOps(t, &st, at, []Step{move(50, 50), down}, []Step{move(50, 50), up})
	}
	counts := func(ops []macOp) []int {
		out := []int{}
		for _, op := range ops {
			if op.Op == "down" || op.Op == "up" {
				out = append(out, op.Clicks)
			}
		}
		return out
	}
	got := counts(append(append(click(now), click(now.Add(macDoubleClick))...), click(now.Add(2*macDoubleClick+time.Millisecond))...))
	if !reflect.DeepEqual(got, []int{1, 1, 2, 2, 1, 1}) {
		t.Fatalf("clicks within the double-click time count up, a later one starts again: %v", got)
	}
	// A viewer leaving lets go of a held button where the owner left the pointer.
	ownerOps(t, &st, now, []Step{move(60, 70), down})
	ops = ownerOps(t, &st, now, []Step{up})
	if !reflect.DeepEqual(ops, []macOp{{Op: "up", X: 60, Y: 70, Button: "left", Clicks: 1}}) {
		t.Fatalf("released at the owner's pointer: %+v", ops)
	}
	// An event that cannot be sent changes nothing.
	before := st
	if _, err := st.ownerBatches([]Step{{Kind: StepKeyDown, Key: "shift"}, {Kind: StepKeyDown, Key: "hyper"}}, now); err == nil || st != before {
		t.Fatalf("a refused event leaves the state as it was: %+v %v", st, err)
	}
	// An AI's action starts from nothing, whatever the owner holds.
	ownerOps(t, &st, now, []Step{{Kind: StepKeyDown, Key: "win"}}, []Step{move(1, 1), down})
	if ops := opsOf(t, []Step{move(5, 5), {Kind: StepKeyDown, Key: "w"}}); !reflect.DeepEqual(ops, []macOp{{Op: "move", X: 5, Y: 5}, {Op: "key", Code: 13}}) {
		t.Fatalf("the AI's input is its own: %+v", ops)
	}
}

// The owner's typing from Live Desktop, typed as Unicode key events: no
// clipboard, no script, and nothing held may make it a shortcut.
func TestMacOwnerTextIsTypedAsUnicodeKeyEvents(t *testing.T) {
	f := &fakeMacPoster{t: t, noReads: true}
	result, err := macRun(f, []macOp{{Op: "text", Text: "héllo 你好"}}, nil, false)
	if err != nil || result.Done != 1 {
		t.Fatalf("result %+v %v", result, err)
	}
	text := []uint16{'h', 0xe9, 'l', 'l', 'o', ' ', 0x4f60, 0x597d}
	want := []macEvent{{Type: cgKeyDown, Text: text}, {Type: cgKeyUp, Text: text}}
	if !reflect.DeepEqual(f.events, want) || !reflect.DeepEqual(f.slept, []time.Duration{macInputWait}) {
		t.Fatalf("posted %+v slept %v", f.events, f.slept)
	}
	// More than one event's worth goes in pieces, never splitting an emoji.
	long := "0123456789012345678😀!"
	chunks := macTextChunks(long)
	if len(chunks) != 2 || len(chunks[0]) != 19 || len(chunks[1]) != 3 || utf16Decode(chunks[0])+utf16Decode(chunks[1]) != long {
		t.Fatalf("chunks %v", chunks)
	}
	if got := macTextChunks("01234567890123456789x"); len(got) != 2 || len(got[0]) != macTextChunk {
		t.Fatalf("twenty units fit one event: %v", got)
	}
	for _, text := range []string{"", "a\nb", "a\tb", "\x7f", "\u0085"} {
		if macTypeable(text) {
			t.Fatalf("%q is not typed", text)
		}
	}
}

func utf16Decode(units []uint16) string { return string(utf16.Decode(units)) }

// Text is typed only while keys go straight to the app: a Chinese input
// method would take the typed letters into its own composition.
func TestMacTextIsTypedOnlyWithNoInputMethodSelected(t *testing.T) {
	for _, tc := range []struct {
		kinds []string
		plain bool
	}{
		{[]string{"Keyboard Layout"}, true},
		{[]string{"Keyboard Layout", "Non Keyboard Input Method"}, true},
		{[]string{"Keyboard Input Method", "Input Mode"}, false}, // Pinyin
		{[]string{"Keyboard Layout", "Input Mode"}, false},
		{[]string{"Non Keyboard Input Method"}, false},
		{[]string{"Something New"}, false},
		{nil, false},
	} {
		if got := macPlainKeyboard(tc.kinds); got != tc.plain {
			t.Errorf("%v: %v, want %v", tc.kinds, got, tc.plain)
		}
	}
	// A Mac with only a keyboard layout enabled keeps no selected list (as
	// on a Mac mini with macOS 27): keys go straight whichever is selected.
	usOnly := []string{"Keyboard Layout", "Non Keyboard Input Method"}
	withPinyin := []string{"Keyboard Layout", "Keyboard Input Method", "Input Mode"}
	for _, tc := range []struct {
		enabled, selected []string
		straight          bool
	}{
		{usOnly, nil, true},
		{withPinyin, nil, false},
		{withPinyin, []string{"Keyboard Layout"}, true},
		{withPinyin, []string{"Keyboard Input Method", "Input Mode"}, false},
		{nil, nil, false},
		{nil, []string{"Keyboard Layout"}, true},
	} {
		if got := macKeysGoStraightFrom(tc.enabled, tc.selected); got != tc.straight {
			t.Errorf("enabled %v, selected %v: %v, want %v", tc.enabled, tc.selected, got, tc.straight)
		}
	}
}

func TestMacScreenSaverCountsAsLocked(t *testing.T) {
	if macScreenSaverShown([]macWindow{{Owner: "Finder"}}) || !macScreenSaverShown([]macWindow{{Owner: "Finder"}, {Owner: "screensaverengine"}}) {
		t.Fatal("only the screen saver's window counts")
	}
}

// Keys go to the front window: the first ordinary window, or a protected
// app's window floating above it, where an AI's batch refuses to type.
func TestMacKeysGoToTheFrontWindow(t *testing.T) {
	menuBar := macWindow{Owner: "Window Server", Layer: 25, Width: 1440, Height: 24, Alpha: 1}
	dock := macWindow{Owner: "Dock", Layer: 20, Width: 1440, Height: 80, Alpha: 1}
	safari := macWindow{Owner: "Safari", Layer: 0, Width: 800, Height: 600, Alpha: 1}
	finder := macWindow{Owner: "Finder", Layer: 0, Width: 600, Height: 400, Alpha: 1}
	prompt := macWindow{Owner: "SecurityAgent", Layer: 1000, Width: 400, Height: 200, Alpha: 1}
	front := func(raw ...macWindow) string {
		for _, w := range macKeyboardWindows(raw) {
			if w.Foreground {
				return w.App
			}
		}
		return ""
	}
	if got := front(menuBar, dock, safari, finder); got != "safari" {
		t.Fatalf("the first ordinary window has the keys, not the menu bar or Dock: %q", got)
	}
	if got := front(menuBar, prompt, safari, finder); got != "securityagent" {
		t.Fatalf("a password prompt over the windows has the keys: %q", got)
	}
	if got := front(menuBar, dock); got != "" {
		t.Fatalf("no window, no front: %q", got)
	}
}

// macHeldAfter replays posted events as macOS tracks the modifiers: a
// modifier's own key down holds it until its key comes up. It fails the
// test on a release with nothing pressed, and returns what is still held
// and the events posted after the last modifier was released.
func macHeldAfter(t *testing.T, events []macEvent) (held map[uint16]bool, after []macEvent) {
	t.Helper()
	held = map[uint16]bool{}
	modifier := map[uint16]bool{}
	for _, code := range macModifierKeys {
		modifier[uint16(code)] = true
	}
	for i, e := range events {
		if (e.Type == cgKeyDown || e.Type == cgKeyUp) && modifier[e.Key] && len(e.Text) == 0 {
			if e.Type == cgKeyDown {
				held[e.Key] = true
			} else {
				delete(held, e.Key)
			}
			after = events[i+1:]
		}
	}
	return held, after
}

// Command-V, Command-A and the like, then Return, a click and typed text: each
// modifier pressed is released, and nothing after carries a modifier, so
// Return after Command-V is Return and not Command-Return.
func TestMacShortcutsLetGoOfTheirModifiers(t *testing.T) {
	for _, combo := range []string{"cmd+v", "cmd+a", "cmd+shift+s", "ctrl+alt+delete", "shift+tab"} {
		t.Run(combo, func(t *testing.T) {
			keys, err := parseKeys(combo)
			if err != nil {
				t.Fatal(err)
			}
			steps := append(keySteps(keys), keySteps([]string{"enter"})...)
			steps = append(steps, clickSteps(30, 40, "left", 1)...)
			steps = append(steps, Step{Kind: StepWheel, DY: -2}, Step{Kind: StepChar, Char: 'A'}, Step{Kind: StepChar, Char: '_'})
			f := &fakeMacPoster{t: t}
			if _, err := macRun(f, opsOf(t, steps), nil, false); err != nil {
				t.Fatal(err)
			}
			held, after := macHeldAfter(t, f.events)
			if len(held) != 0 {
				t.Fatalf("still held after %s: %v\n%+v", combo, held, f.events)
			}
			if len(after) < 5 {
				t.Fatalf("the modifiers were released only at the end: %+v", f.events)
			}
			for _, e := range after {
				if e.Flags != 0 {
					t.Fatalf("%+v after %s carries a modifier", e, combo)
				}
			}
			var shortcut *macEvent
			for i, e := range f.events {
				if e.Type == cgKeyDown && !macIsModifierKey(e.Key) {
					shortcut = &f.events[i]
					break
				}
			}
			if shortcut == nil || shortcut.Flags == 0 {
				t.Fatalf("the shortcut's own key carries its modifiers: %+v", f.events)
			}
		})
	}
}

// An action stopped with Command down (releaseHeld) releases it on its own,
// starting from nothing, so macOS stops holding it.
func TestMacAStoppedShortcutReleasesItsModifier(t *testing.T) {
	f := &fakeMacPoster{t: t, noReads: true}
	if _, err := macRun(f, opsOf(t, []Step{{Kind: StepKeyDown, Key: "win"}}), nil, false); err != nil {
		t.Fatal(err)
	}
	if held, _ := macHeldAfter(t, f.events); !held[55] {
		t.Fatalf("Command is pressed as its key: %+v", f.events)
	}
	if _, err := macRun(f, opsOf(t, []Step{{Kind: StepKeyUp, Key: "win"}}), nil, false); err != nil {
		t.Fatal(err)
	}
	if held, _ := macHeldAfter(t, f.events); len(held) != 0 || f.events[len(f.events)-1].Flags != 0 {
		t.Fatalf("Command is released with no flags: %+v", f.events)
	}
}

func macIsModifierKey(code uint16) bool {
	for _, c := range macModifierKeys {
		if uint16(c) == code {
			return true
		}
	}
	return false
}
