package service

import (
	"path/filepath"
	"testing"
)

// The real question to a real Mac. A service that was never installed has no switch, which
// must read as not known: neither on nor off, and never the end of the Agent.
func TestAServiceMacOSDoesNotKnowHasNoSwitch(t *testing.T) {
	startup := nativeStartup(filepath.Join(t.TempDir(), "app.remotearc.never-installed.plist"))
	if startup == nil {
		t.Skip("this macOS is older than the question (13)")
	}
	for range 3 {
		if off := startup.Off(); off != nil {
			t.Fatalf("a service nobody installed is said to be off: %v", *off)
		}
	}
	if withAppService("remoteArcHasNoSuchMessage", nil) {
		t.Fatal("a message the class does not know was sent")
	}
}
