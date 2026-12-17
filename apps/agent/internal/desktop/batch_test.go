package desktop

import (
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func typed(steps []Step) string {
	units := []uint16{}
	for _, s := range steps {
		if s.Kind == StepChar {
			units = append(units, s.Char)
		}
	}
	return string(utf16.Decode(units))
}

func TestBatchOpensAnAppAndTypesIntoIt(t *testing.T) {
	m, l := launchFixture(t)
	out, err := act(m, map[string]any{"actions": []any{
		map[string]any{"action": "open", "target": "Photos"},
		map[string]any{"action": "type", "text": "beach"},
		map[string]any{"action": "key", "keys": "enter"},
	}})
	if err != nil || out["done"] != true || out["completed"] != 3 {
		t.Fatalf("batch: %v %v", out, err)
	}
	if got := typed(l.sent); got != "beach" {
		t.Fatalf("typed %q into the app the batch opened", got)
	}
	if results, _ := out["results"].([]map[string]any); len(results) != 3 || results[0]["app"] != "Photos" {
		t.Fatalf("each action's result is returned: %v", out["results"])
	}
}

func TestBatchKeysNeedAWindowTheAISawOrOpened(t *testing.T) {
	m, l := launchFixture(t)
	// Without a snapshot, a batch cannot start by typing.
	_, err := act(m, map[string]any{"actions": []any{map[string]any{"action": "type", "text": "hi"}}})
	wantCode(t, err, ErrInvalidRequest)
	if len(l.sent) != 0 {
		t.Fatal("nothing typed")
	}
	// An app still not in front stops the batch before its keys.
	l.slow = true
	out, err := act(m, map[string]any{"actions": []any{
		map[string]any{"action": "open", "target": "Photos"},
		map[string]any{"action": "type", "text": "beach"},
	}})
	if err != nil || out["done"] != false || out["completed"] != 1 || out["snapshot"] == nil {
		t.Fatalf("stopped after open: %v %v", out, err)
	}
	if len(l.sent) != 0 {
		t.Fatalf("keys went to the window that was in front: %q", typed(l.sent))
	}
}

func TestBatchStopsWhenThePersonActsOrAnActionIsRefused(t *testing.T) {
	m, l := launchFixture(t)
	snap(t, m, map[string]any{})
	l.interrupt = 0
	l.onSend = func(i int) { l.lastUser = l.now().Add(time.Second) }
	out, err := act(m, map[string]any{"snapshot_id": "d1", "actions": []any{
		map[string]any{"action": "type", "text": "one"},
		map[string]any{"action": "type", "text": "two"},
	}})
	if err != nil || out["done"] != false || out["completed"] != 1 {
		t.Fatalf("the person used the computer: %v %v", out, err)
	}
	if stopped, _ := out["stopped"].(map[string]any); !strings.HasPrefix(stopped["error"].(string), ErrScreenChanged) {
		t.Fatalf("says why: %v", out["stopped"])
	}
	if got := typed(l.sent); got != "one" {
		t.Fatalf("typed %q", got)
	}

	// A click after the batch brought up another window is refused: the
	// snapshot's coordinates are for the old one.
	m, l = launchFixture(t)
	snap(t, m, map[string]any{})
	out, err = act(m, map[string]any{"snapshot_id": "d1", "actions": []any{
		map[string]any{"action": "open", "target": "Photos"},
		map[string]any{"action": "click", "x": 10.0, "y": 10.0},
	}})
	if err != nil || out["done"] != false || out["completed"] != 1 {
		t.Fatalf("click after the screen changed: %v %v", out, err)
	}
	if len(l.sent) != 0 {
		t.Fatal("nothing clicked")
	}
	// The first action's refusal is the call's error.
	_, err = act(m, map[string]any{"actions": []any{map[string]any{"action": "open", "target": "1Password"}}})
	wantCode(t, err, ErrAppBlocked)
}

func TestBatchArguments(t *testing.T) {
	m, _ := launchFixture(t)
	many := []any{}
	for i := 0; i <= maxBatch; i++ {
		many = append(many, map[string]any{"action": "wait", "ms": 100.0})
	}
	for name, actions := range map[string]any{
		"empty":     []any{},
		"too many":  many,
		"unknown":   []any{map[string]any{"action": "lock"}},
		"not a map": []any{"open"},
		"not list":  "open Photos",
	} {
		_, err := act(m, map[string]any{"actions": actions})
		if err == nil || !strings.HasPrefix(err.Error(), ErrInvalidRequest+":") {
			t.Fatalf("%s: want %s, got %v", name, ErrInvalidRequest, err)
		}
	}
	// A wait that runs out stops what assumed it.
	out, err := act(m, map[string]any{"actions": []any{
		map[string]any{"action": "wait_for", "title": "Save As", "ms": 100.0},
		map[string]any{"action": "key", "keys": "enter"},
	}})
	if err != nil || out["done"] != false || out["completed"] != 1 {
		t.Fatalf("wait_for ran out: %v %v", out, err)
	}
}
