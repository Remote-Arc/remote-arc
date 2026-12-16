package desktop

import (
	"errors"
	"strings"
	"testing"
)

// keyboardLister is a platform that lists the window keys go to quickly,
// as a Mac does in-process (KeyboardWindows), apart from its slower Windows.
type keyboardLister struct {
	*fakePlatform
	listed []Window
	err    error
}

func (k *keyboardLister) KeyboardWindows() ([]Window, error) { return k.listed, k.err }

// Every key and text checks which app it goes to. Where the platform can
// say quickly, that answer is used, never the slower window list, and a
// protected app in front still refuses the typing; where it cannot, the
// window list answers as before.
func TestTypingChecksTheAppInFrontTheFastWayWhereThereIsOne(t *testing.T) {
	m, f, _ := fixture(t)
	drainControl(m)
	editor, vault := f.windows[0], f.windows[1]
	editor.Foreground, vault.Foreground = false, true
	k := &keyboardLister{fakePlatform: f, listed: []Window{editor, vault}}
	m.p = k
	f.windowsErr = errors.New("the slow window list was read")
	m.RemoteInput("s1", 1, map[string]any{"kind": "text", "text": "secret"})
	m.RemoteInput("s1", 2, map[string]any{"kind": "key", "key": "enter", "down": true})
	if len(sentSteps(f)) != 0 {
		t.Fatalf("no typing into the protected app in front: %+v", sentSteps(f))
	}
	refused := drainControl(m)
	if len(refused) != 2 || !strings.HasPrefix(refused[0]["error"].(string), ErrAppBlocked) {
		t.Fatalf("refused as protected, from the fast answer: %v", refused)
	}

	editor.Foreground, vault.Foreground = true, false
	k.listed = []Window{editor, vault}
	m.RemoteInput("s1", 3, map[string]any{"kind": "text", "text": "hi"})
	if len(sentSteps(f)) != 2 || len(drainControl(m)) != 0 {
		t.Fatalf("typed without the slow window list: %+v", sentSteps(f))
	}

	// No fast answer: the window list decides, as before.
	k.err, f.windowsErr = errors.New("no Accessibility permission"), nil
	f.windows[0].Foreground, f.windows[1].Foreground = false, true
	m.RemoteInput("s1", 4, map[string]any{"kind": "text", "text": "x"})
	if len(sentSteps(f)) != 2 {
		t.Fatalf("the window list still protects: %+v", sentSteps(f))
	}
	f.windows[0].Foreground, f.windows[1].Foreground = true, false
	m.RemoteInput("s1", 5, map[string]any{"kind": "text", "text": "y"})
	if len(sentSteps(f)) != 3 {
		t.Fatalf("and lets typing through: %+v", sentSteps(f))
	}
}
