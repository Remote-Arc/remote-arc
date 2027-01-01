package browserrunner

import (
	"fmt"
	"strings"
	"testing"
)

// A sign-in in a window the page opened: the card fills the window's form,
// the window closes itself, and the task is back on its page, signed in.
func TestE2ESignInCardInAWindowThatCloses(t *testing.T) {
	h, site := windowHarness(t)
	vaultForTest(t)
	h.openPage(site + "/popup-home")
	if _, e := h.clickNamed("Sign in with Example", nil); e != nil {
		t.Fatal(e)
	}
	in := h.snapshotSoon(func(snap map[string]any) bool {
		return snap["title"] == "plogin" && snap["session_state"] == StateNeedsUser
	})
	if in["title"] != "plogin" || in["session_state"] != StateNeedsUser {
		t.Fatalf("the task did not stop for the window's sign-in: title=%v state=%v", in["title"], in["session_state"])
	}
	if _, e := h.m.PrepareSignIn(h.ctx, handleA, "win", site, signInPassword); e != nil {
		t.Fatal(e)
	}
	_ = h.m.SignIn(h.ctx, handleA, `{"username":"sam@example.test","password":"right-pass"}`)
	if got := signInResults(h.m)[handleA]; got != SignInDone {
		t.Fatalf("result %q", got)
	}
	back := h.snapshotSoon(func(snap map[string]any) bool { return strings.Contains(fmt.Sprint(snap["text"]), "Signed in as sam") })
	if !strings.Contains(fmt.Sprint(back["text"]), "Signed in as sam") || back["title"] != "popup-home" {
		t.Fatalf("not back on the page, signed in: title=%v text=%v", back["title"], back["text"])
	}
}
