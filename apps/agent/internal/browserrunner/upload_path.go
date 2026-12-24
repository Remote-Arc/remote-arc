package browserrunner

import (
	"errors"
	"os"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// enforceUpload is policy.EnforceWritten; tests replace it.
var enforceUpload = policy.EnforceWritten

// uploadFile returns the file to hand the site. Enforce resolves links, so
// the caller's own spelling is uploaded, for the file name the site shows,
// once it is proven to be the same file. That spelling comes from the same
// expansion the policy checked: a second one could read another place.
func uploadFile(raw string, p protocol.Policy) (string, error) {
	original, target, e := enforceUpload(raw, p, true)
	if e != nil {
		return "", e
	}
	if a, e1 := os.Stat(original); e1 == nil {
		if b, e2 := os.Stat(target); e2 != nil || !os.SameFile(a, b) {
			return "", errors.New("Upload path could not be verified against the Trusted Location.")
		}
	}
	return original, nil
}
