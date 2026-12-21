package desktop

import (
	"fmt"
	"time"
	"unicode/utf16"
)

// Input on a Mac is posted from the Agent's own process through CoreGraphics
// (mac_input_darwin.go), with the same events, fields and waits as
// mac_scripts/input.js, which started an osascript process for every batch
// (100 to 160 ms each, so the pointer fell far behind a mouse moved from
// Live Desktop). The owner's typing from Live Desktop is typed as Unicode
// key events too, unless an input method such as Chinese Pinyin is the Mac's
// input source, which would take those events for its own composition: then,
// as for an AI's text, input.js pastes it (100 to 160 ms to start, and 250 ms
// before the clipboard is put back), and everything goes back to it where the
// functions cannot be loaded. This file holds what does not need macOS, so
// it is tested on every platform.

// CoreGraphics event types and fields (CGEventTypes.h).
const (
	cgLeftMouseDown     = 1
	cgLeftMouseUp       = 2
	cgRightMouseDown    = 3
	cgRightMouseUp      = 4
	cgMouseMoved        = 5
	cgLeftMouseDragged  = 6
	cgRightMouseDragged = 7
	cgKeyDown           = 10
	cgKeyUp             = 11
	cgScrollWheel       = 22
	cgOtherMouseDown    = 25
	cgOtherMouseUp      = 26
	cgOtherMouseDragged = 27
	cgClickState        = 1 // kCGMouseEventClickState
)

var (
	macDownEvents = map[string]uint32{"left": cgLeftMouseDown, "right": cgRightMouseDown, "middle": cgOtherMouseDown}
	macUpEvents   = map[string]uint32{"left": cgLeftMouseUp, "right": cgRightMouseUp, "middle": cgOtherMouseUp}
	macDragEvents = map[string]uint32{"left": cgLeftMouseDragged, "right": cgRightMouseDragged, "middle": cgOtherMouseDragged}
	// macButtonNumbers are CGMouseButton values.
	macButtonNumbers = map[string]uint32{"left": 0, "right": 1, "middle": 2}
)

// macEvent is one CoreGraphics event to post.
type macEvent struct {
	Type   uint32
	X, Y   int    // mouse events, in points
	Button uint32 // mouse events (macButtonNumbers)
	Clicks int64  // set as kCGMouseEventClickState when above 0
	// Flags are set as the event's flags, 0 included: an event made with no
	// source would otherwise take the modifiers macOS holds at the time.
	Flags int64
	Key   uint16 // key events
	// Text is what a key event types, as UTF-16, in place of its key; such
	// an event never carries modifiers.
	Text []uint16
	// Wheel1 and Wheel2 are scroll lines: positive Wheel1 scrolls up and
	// positive Wheel2 scrolls left.
	Wheel1, Wheel2 int32
}

// macPoster posts events and reads the pointer: CoreGraphics on a Mac, a
// fake in tests.
type macPoster interface {
	post(e macEvent) error
	// pointer is where the pointer is, in whole points; ok is false when it
	// cannot be read.
	pointer() (x, y int, ok bool)
	sleep(d time.Duration)
}

// macResult is what a batch did, as input.js prints it: how many operations
// were done, whether it stopped because the person moved the pointer, and
// where it left the pointer.
type macResult struct {
	Done   int
	Moved  bool
	Placed bool
	X, Y   int
}

const (
	// macInputWait follows each press, release, scroll and key, as in input.js.
	macInputWait = 8 * time.Millisecond
	// A posted move reaches the pointer shortly after; an AI's move waits
	// for it, checking every macSettleEvery for up to macSettlePolls times
	// (input.js waited up to 100 ms in steps of 10).
	macSettleEvery = 2 * time.Millisecond
	macSettlePolls = 50
)

// macPostable reports whether a batch can be posted in-process. Text is
// pasted through the clipboard by input.js unless typing is set (the
// owner's input, with no input method in the way) and it has no line break,
// tab or other control character, which only keys can type.
func macPostable(ops []macOp, typing bool) bool {
	for _, op := range ops {
		if op.Op == "text" && (!typing || !macTypeable(op.Text)) {
			return false
		}
	}
	return true
}

// macHasText reports whether any batch has text in it.
func macHasText(batches []macBatch) bool {
	for _, batch := range batches {
		for _, op := range batch.ops {
			if op.Op == "text" {
				return true
			}
		}
	}
	return false
}

// macTypeable reports whether text can be typed as Unicode key events.
func macTypeable(text string) bool {
	if text == "" {
		return false
	}
	for _, r := range text {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return false
		}
	}
	return true
}

// macTextChunk is the most UTF-16 units one key event types
// (CGEventKeyboardSetUnicodeString takes up to 20).
const macTextChunk = 20

// macTextChunks splits text into key events' strings, never between the two
// halves of a character outside the Basic Multilingual Plane (an emoji).
func macTextChunks(text string) [][]uint16 {
	units := utf16.Encode([]rune(text))
	chunks := [][]uint16{}
	for len(units) > 0 {
		n := min(macTextChunk, len(units))
		if n < len(units) && utf16.IsSurrogate(rune(units[n-1])) && units[n-1] < 0xdc00 {
			n--
		}
		chunks = append(chunks, units[:n])
		units = units[n:]
	}
	return chunks
}

// macKeysGoStraightFrom decides from the kinds of the Mac's enabled and
// selected input sources (com.apple.HIToolbox's AppleEnabledInputSources
// and AppleSelectedInputSources) whether keys go straight to the app. With
// no input method enabled at all, they do, whichever source is selected: a
// Mac that has only ever used one layout keeps no selected list. With one
// enabled, the selected sources decide, and without them it counts as an
// input method.
func macKeysGoStraightFrom(enabled, selected []string) bool {
	if macPlainKeyboard(enabled) {
		return true
	}
	return macPlainKeyboard(selected)
}

// macPlainKeyboard reports from input sources' kinds whether keys go
// straight to the app: there is a keyboard layout and no input method.
// Anything else, an unknown kind included, counts as an input method.
func macPlainKeyboard(kinds []string) bool {
	layout := false
	for _, kind := range kinds {
		switch kind {
		case "Keyboard Layout":
			layout = true
		case "Non Keyboard Input Method": // the emoji viewer, press and hold
		default:
			return false
		}
	}
	return layout
}

func macNear(ax, ay, bx, by int) bool {
	return ax-bx >= -1 && ax-bx <= 1 && ay-by >= -1 && ay-by <= 1
}

// macRun posts one batch of operations as input.js does. placed is where
// the batch before left the pointer, or nil. With check, for an AI's input,
// the pointer is compared before each operation with where this action put
// it: if the person moved it, the batch stops and lets go of any button it
// held, so the AI never clicks where it did not mean to. Each AI move also
// waits for the pointer to arrive, so it is not taken for the person moving
// it. The owner's own input needs neither, so it never waits for the
// pointer: its button and key events carry their own position.
func macRun(p macPoster, ops []macOp, placed *[2]int, check bool) (macResult, error) {
	result := macResult{}
	held := map[string]bool{}
	for _, op := range ops {
		if check && placed != nil {
			if x, y, ok := p.pointer(); ok && !macNear(x, y, placed[0], placed[1]) {
				for _, b := range []string{"left", "right", "middle"} {
					if !held[b] {
						continue
					}
					if x, y, ok = p.pointer(); !ok {
						x, y = placed[0], placed[1]
					}
					if err := p.post(macEvent{Type: macUpEvents[b], X: x, Y: y, Button: macButtonNumbers[b]}); err != nil {
						return result, err
					}
				}
				result.Moved = true
				return result, nil
			}
		}
		if err := macRunOp(p, op, held); err != nil {
			return result, err
		}
		if op.Op == "move" {
			placed = &[2]int{op.X, op.Y}
			if check {
				macSettle(p, op.X, op.Y)
			}
		}
		result.Done++
	}
	if placed != nil {
		result.Placed, result.X, result.Y = true, placed[0], placed[1]
	}
	return result, nil
}

// macSettle waits until the pointer is at x, y, for at most
// macSettlePolls checks.
func macSettle(p macPoster, x, y int) {
	for range macSettlePolls {
		if at, bt, ok := p.pointer(); !ok || macNear(at, bt, x, y) {
			return
		}
		p.sleep(macSettleEvery)
	}
}

// macRunOp posts one operation and records the buttons it holds.
func macRunOp(p macPoster, op macOp, held map[string]bool) error {
	button := op.Button
	if button == "" {
		button = "left"
	}
	number, ok := macButtonNumbers[button]
	if !ok {
		return fmt.Errorf("unknown mouse button %q", op.Button)
	}
	mouse := func(kind uint32) error {
		return p.post(macEvent{Type: kind, X: op.X, Y: op.Y, Button: number, Clicks: int64(op.Clicks), Flags: op.Flags})
	}
	switch op.Op {
	case "move":
		kind := uint32(cgMouseMoved)
		if op.Button != "" {
			kind = macDragEvents[button]
		}
		return mouse(kind)
	case "down":
		if err := mouse(macDownEvents[button]); err != nil {
			return err
		}
		held[button] = true
	case "up":
		if err := mouse(macUpEvents[button]); err != nil {
			return err
		}
		delete(held, button)
	case "wheel":
		if err := p.post(macEvent{Type: cgScrollWheel, Wheel1: int32(op.DY), Wheel2: int32(-op.DX), Flags: op.Flags}); err != nil {
			return err
		}
	case "key":
		for _, kind := range []uint32{cgKeyDown, cgKeyUp} {
			if err := p.post(macEvent{Type: kind, Key: uint16(op.Code), Flags: op.Flags}); err != nil {
				return err
			}
		}
	case "press", "release":
		kind := uint32(cgKeyDown)
		if op.Op == "release" {
			kind = cgKeyUp
		}
		if err := p.post(macEvent{Type: kind, Key: uint16(op.Code), Flags: op.Flags}); err != nil {
			return err
		}
	case "text":
		if !macTypeable(op.Text) {
			return fmt.Errorf("text with a line break or tab is pasted, not typed")
		}
		for _, chunk := range macTextChunks(op.Text) {
			for _, kind := range []uint32{cgKeyDown, cgKeyUp} {
				if err := p.post(macEvent{Type: kind, Text: chunk}); err != nil {
					return err
				}
			}
		}
	case "pause":
		p.sleep(time.Duration(op.MS) * time.Millisecond)
		return nil
	default:
		return fmt.Errorf("operation %q cannot be posted from the Agent", op.Op)
	}
	p.sleep(macInputWait)
	return nil
}
