package browserrunner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// The file handed to the site is the spelling the policy checked, not a
// second expansion of the caller's text, which could read another place.
func TestUploadUsesThePathThePolicyChecked(t *testing.T) {
	dir := t.TempDir()
	checked := filepath.Join(dir, "resume.pdf")
	other := filepath.Join(dir, "other.pdf")
	for _, f := range []string{checked, other} {
		if err := os.WriteFile(f, []byte(f), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	target := checked
	old := enforceUpload
	defer func() { enforceUpload = old }()
	enforceUpload = func(value string, p protocol.Policy, workspace bool) (string, string, error) {
		calls++
		return checked, target, nil
	}
	// "resume.pdf" alone would expand to the current folder.
	got, err := uploadFile("resume.pdf", protocol.Policy{})
	if err != nil || got != checked || calls != 1 {
		t.Fatalf("uploadFile = %q, %v after %d checks; want %q after one", got, err, calls, checked)
	}
	// A checked file that is not the one at that spelling is still refused.
	target = other
	if _, err := uploadFile("resume.pdf", protocol.Policy{}); err == nil || !strings.Contains(err.Error(), "could not be verified") {
		t.Fatalf("a different file was accepted: %v", err)
	}
}
