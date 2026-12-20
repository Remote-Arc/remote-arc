package desktop

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/jpeg"
	"strings"
	"testing"
)

// The system password prompt over the editor, at physical 600..1000 x
// 300..500 of the fixture's 2732x1536 display.
var passwordPrompt = Window{Handle: 9, Title: "", App: "securityagent", Bounds: Rect{600, 300, 400, 200}, Foreground: true}

func withPrompt(f *fakePlatform) {
	f.windows[0].Foreground = false
	f.windows = append([]Window{passwordPrompt}, f.windows...)
	f.at = passwordPrompt
}

func lum(img image.Image, x, y int) uint8 {
	return color.GrayModel.Convert(img.At(x, y)).(color.Gray).Y
}

func decodeJPEG(t *testing.T, data string) image.Image {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		t.Fatal(err)
	}
	img, err := jpeg.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestEveryProtectedAppSaysWhatItIs(t *testing.T) {
	kinds := map[string]bool{KindSecurityPrompt: true, KindPasswordManager: true, KindLockScreen: true, KindSecurityApp: true}
	for app, kind := range blockedApps {
		if !kinds[kind] || app != strings.ToLower(app) {
			t.Errorf("%q: kind %q", app, kind)
		}
	}
	// An AI sees nothing protected; the owner sees everything.
	for _, app := range []string{"securityagent", "coreautha", "consent.exe", "pinentry", "1password 7", "keychain access", "loginwindow", "sechealthui.exe", "notepad.exe"} {
		if masks(app, forAI) != protected(app) || masks(app, forOwner) {
			t.Errorf("%q: AI masked %v, owner masked %v", app, masks(app, forAI), masks(app, forOwner))
		}
	}
}

// An AI's snapshot masks the prompt, says what it is and where, and what to
// tell the person; nothing of it is read or listed by title.
func TestAISnapshotMasksASecurityPromptAndExplainsIt(t *testing.T) {
	m, f, _ := fixture(t)
	withPrompt(f)
	out := snap(t, m, map[string]any{})
	masked, _ := out["masked"].([]map[string]any)
	if out["masked_windows"] != 2 || len(masked) != 2 {
		t.Fatalf("the prompt and the vault are masked: %v", out["masked"])
	}
	prompt := masked[0]
	if prompt["kind"] != KindSecurityPrompt || prompt["app"] != "securityagent" {
		t.Fatalf("the mask says what it is: %v", prompt)
	}
	// 1366 of 2732 is half: 300..500 x 150..250.
	if r := prompt["rect"].([]int); r[0] != 300 || r[1] != 150 || r[2] != 200 || r[3] != 100 {
		t.Fatalf("in screenshot pixels: %v", r)
	}
	if masked[1]["kind"] != KindPasswordManager {
		t.Fatalf("the vault is a password manager: %v", masked[1])
	}
	notice, _ := out["security_prompt"].(map[string]any)
	if notice["app"] != "securityagent" || !strings.Contains(notice["message"].(string), "Live Desktop") {
		t.Fatalf("the AI is told what to tell the person: %v", notice)
	}
	if fg := out["foreground"].(map[string]any); fg["blocked"] != true || fg["protected"] != KindSecurityPrompt || fg["title"] != nil {
		t.Fatalf("the foreground prompt is named by kind, never by title: %v", fg)
	}
	img := decodeJPEG(t, out["screenshot"].(map[string]any)["data"].(string))
	if lum(img, 305, 155) > 80 {
		t.Fatal("the prompt's pixels are painted over")
	}
	// The label is drawn in light ink inside the mask.
	ink := false
	for x := 300; x < 500 && !ink; x++ {
		for y := 150; y < 250; y++ {
			if lum(img, x, y) > 120 {
				ink = true
				break
			}
		}
	}
	if !ink {
		t.Fatal("the mask is labelled")
	}
}

// The owner's Live Desktop masks nothing: the prompt and the vault both show.
func TestOwnersLiveDesktopShowsEverything(t *testing.T) {
	m, f, _ := fixture(t)
	withPrompt(f)
	msg := m.liveFrame()
	if msg["masked_windows"] != nil || msg["masked"] != nil {
		t.Fatalf("nothing is masked for the owner: %v %v", msg["masked_windows"], msg["masked"])
	}
	img := decodeJPEG(t, msg["data"].(string))
	// The prompt (281..468 x 141..234 in the 1280x720 frame) and the vault
	// (609..890 x 0..187) show the screen: the fake paints it white.
	if lum(img, 300, 150) < 200 || lum(img, 750, 20) < 200 {
		t.Fatal("the owner sees the prompt and the vault")
	}
	// A streamed frame masks nothing either.
	rects, streamed := streamMask(forOwner, Rect{0, 0, 2732, 1536}, 1280, 720, f.windows)
	if len(rects) != 0 || len(streamed) != 0 {
		t.Fatalf("the stream masks nothing for the owner: %v %v", rects, streamed)
	}
}

// The owner's mouse and keyboard reach every window from Live Desktop; an
// AI's never reach a protected one, and its refusal says what to tell the
// person.
func TestOnlyTheOwnerReachesProtectedWindows(t *testing.T) {
	m, f, _ := fixture(t)
	drainControl(m)
	withPrompt(f)
	m.RemoteInput("s1", 1, map[string]any{"kind": "click", "x": 0.3, "y": 0.25, "display": 0.0})
	m.RemoteInput("s1", 2, map[string]any{"kind": "text", "text": "x"})
	if !hasButtonAt(f.sent, 819, 384) {
		t.Fatalf("the owner's click reaches the prompt: %+v", f.sent)
	}
	typed := false
	for _, s := range f.sent {
		typed = typed || (s.Kind == StepChar && s.Char == 'x')
	}
	if !typed {
		t.Fatalf("the owner's typing reaches the prompt: %+v", f.sent)
	}
	// A password manager in front takes the owner's input too.
	f.sent = nil
	f.windows = f.windows[1:]
	f.windows[1].Foreground = true
	f.at = f.windows[1]
	m.RemoteInput("s1", 3, map[string]any{"kind": "text", "text": "y"})
	m.RemoteInput("s1", 4, map[string]any{"kind": "click", "x": 0.55, "y": 0.1, "display": 0.0})
	if !hasButtonAt(f.sent, 1502, 153) {
		t.Fatalf("the owner's click reaches the password manager: %+v", f.sent)
	}
	if refused := drainControl(m); len(refused) != 0 {
		t.Fatalf("nothing refused for the owner: %v", refused)
	}

	// An AI: nothing reaches the prompt, and it is told what to say.
	f.sent = nil
	f.windows[1].Foreground = false
	withPrompt(f)
	snap(t, m, map[string]any{})
	_, err := act(m, map[string]any{"snapshot_id": "d1", "action": "click", "x": 350.0, "y": 180.0})
	wantCode(t, err, ErrAppBlocked)
	if !strings.Contains(err.Error(), KindSecurityPrompt) || !strings.Contains(err.Error(), "Live Desktop") {
		t.Fatalf("the refusal says what it is and what to tell the person: %v", err)
	}
	_, err = act(m, map[string]any{"snapshot_id": "d1", "action": "type", "text": "hunter2"})
	wantCode(t, err, ErrAppBlocked)
	if len(f.sent) != 0 {
		t.Fatalf("an AI sends the prompt nothing: %+v", f.sent)
	}
}

func TestWrapBreaksLabelsAtSpaces(t *testing.T) {
	got := wrap("System password prompt - answer it", 12)
	want := []string{"System", "password", "prompt -", "answer it"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
	if got := wrap("abcdefghij", 4); strings.Join(got, "|") != "abcd|efgh|ij" {
		t.Fatalf("a long word is cut: %q", got)
	}
}
