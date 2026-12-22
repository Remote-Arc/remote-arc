package codexsetup

import (
	"encoding/json"
	"strings"
	"testing"
)

// Setup knows the project by its lower-case path; the server it starts reports
// the project's folder as it is named on disk.
func TestVerificationIgnoresLetterCase(t *testing.T) {
	profile := t.TempDir()
	binding := json.RawMessage(`{"command":"native-go"}`)
	rpc := fixtureRPCProfile(t, profile, verificationReplies(profile, `C:\Work\My Project`, "remote_arc_fixture", binding))
	if err := (&codexProvider{rpc, profile}).verify("remote_arc_fixture", strings.ToLower(`C:\Work\My Project`), binding); err != nil {
		t.Fatal(err)
	}
}
