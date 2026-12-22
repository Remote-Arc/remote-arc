//go:build !windows

package service

import (
	"context"
	"testing"
	"time"
)

// A command whose child keeps the output open used to hold the caller for as
// long as the child ran.
func TestRunCommandDoesNotWaitForWhatTheCommandLeftRunning(t *testing.T) {
	started := time.Now()
	out, err := RunCommand(context.Background(), "sh", "-c", "echo done; sleep 30 &")
	if err != nil || out != "done" {
		t.Fatalf("RunCommand = %q, %v", out, err)
	}
	if took := time.Since(started); took > 10*time.Second {
		t.Fatalf("returned after %s", took)
	}
}
