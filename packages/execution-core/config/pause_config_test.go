package config

import (
	"errors"
	"os"
	"testing"
)

func TestPauseFlagCanBeClearedDespitePreservedUnknownFields(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	enabled := true
	cfg := Config{DeviceID: "d", DeviceToken: "secret", Origin: "https://example.com", BackgroundEnabled: &enabled}
	if e := Save(cfg); e != nil {
		t.Fatal(e)
	}
	cfg.ExecutionPaused = true
	if e := Save(cfg); e != nil {
		t.Fatal(e)
	}
	loaded, e := Load()
	if e != nil || !loaded.ExecutionPaused {
		t.Fatal("pause must persist")
	}
	loaded.ExecutionPaused = false
	if e := Save(loaded); e != nil {
		t.Fatal(e)
	}
	fresh, e := Load()
	if e != nil || fresh.ExecutionPaused {
		t.Fatal("resuming must delete stale pause key from the unknown-field snapshot")
	}
	if fresh.BackgroundEnabled == nil || !*fresh.BackgroundEnabled {
		t.Fatal("resume must not disable recovery")
	}
}

// The next owner of this computer never paused the AI.
func TestForgettingThePairingForgetsThatTheAIWasPaused(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	if e := Reset(); e != nil {
		t.Fatalf("nothing to forget: %v", e)
	}
	if e := DurableWrite(AIPausePath(), []byte("x"), 0o600); e != nil {
		t.Fatal(e)
	}
	if e := Reset(); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Lstat(AIPausePath()); !errors.Is(e, os.ErrNotExist) {
		t.Fatalf("still there: %v", e)
	}
}
