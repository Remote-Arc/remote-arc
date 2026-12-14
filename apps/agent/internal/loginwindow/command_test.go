//go:build !windows

package loginwindow

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// `remotelink login-window` with no command prints its usage; a command
// that lacks what it needs, or that does not exist, says so before it asks
// the helper anything.
func TestCommandExplainsItselfBeforeAskingTheHelper(t *testing.T) {
	ctx := context.Background()
	var out bytes.Buffer
	if err := Command(ctx, nil, strings.NewReader(""), &out); err != nil || out.String() != Usage {
		t.Fatalf("got %q, %v", out.String(), err)
	}
	if err := Command(ctx, []string{"frame"}, strings.NewReader(""), &out); err == nil || err.Error() != "give the file to save the picture to" {
		t.Fatalf("got %v", err)
	}
	if err := Command(ctx, []string{"sign-in"}, strings.NewReader("\n"), &out); err == nil || err.Error() != "no password on standard input" {
		t.Fatalf("got %v", err)
	}
	err := Command(ctx, []string{"dance"}, strings.NewReader(""), &out)
	if err == nil || !strings.HasPrefix(err.Error(), `unknown login-window command "dance"`) || !strings.Contains(err.Error(), Usage) {
		t.Fatalf("got %v", err)
	}
}
