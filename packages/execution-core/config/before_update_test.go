package config

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// An old release's file, in its own order and with a key this one does not know.
const oldConfig = `{"origin":"https://example.test","deviceToken":"private","deviceId":"dev","deviceName":"Desk","mode":"managed","backgroundEnabled":true,"laterDropped":{"a":1}}`

func saved(t *testing.T, content string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	path := filepath.Join(home, ".remotearc", "config.json")
	put(t, path, content)
	return path
}

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func content(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func keep(t *testing.T) {
	t.Helper()
	if err := KeepBeforeUpdate(); err != nil {
		t.Fatal(err)
	}
}

func restore(t *testing.T) func() error {
	t.Helper()
	undo, err := RestoreBeforeUpdate()
	if err != nil {
		t.Fatal(err)
	}
	return undo
}

func TestAnUpdateTakenBackLeavesTheConfigurationByteForByte(t *testing.T) {
	path := saved(t, oldConfig)
	keep(t)
	if info, err := os.Stat(beforeUpdatePath()); err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("the kept credential must be the user's alone: %v %v", info.Mode(), err)
	}
	// The new release writes a shape of its own, and turned recovery off to stop.
	newer := `{"deviceId":"dev","deviceToken":"private","deviceName":"Desk","mode":"managed","origin":"https://example.test","backgroundEnabled":false,"format":2}`
	put(t, path, newer)
	keep(t) // a restart of the new release must not keep its own shape
	undo := restore(t)
	if got := content(t, path); got != oldConfig {
		t.Fatalf("not as it was: %s", got)
	}
	if err := undo(); err != nil || content(t, path) != newer {
		t.Fatalf("undo: %v", err)
	}
}

func TestAPauseSinceTheUpdateStays(t *testing.T) {
	path := saved(t, oldConfig)
	keep(t)
	put(t, path, strings.Replace(oldConfig, `"laterDropped":{"a":1}`, `"executionPaused":true,"format":2`, 1))
	restore(t)
	c, err := Load()
	if err != nil || !c.ExecutionPaused || c.DeviceToken != "private" || string(c.Extra["laterDropped"]) == "" || c.Extra["format"] != nil {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestAPauseThatEndedSinceTheUpdateDoesNotComeBack(t *testing.T) {
	path := saved(t, strings.Replace(oldConfig, `"laterDropped":{"a":1}`, `"executionPaused":true`, 1))
	keep(t)
	put(t, path, oldConfig)
	restore(t)
	if c, err := Load(); err != nil || c.ExecutionPaused {
		t.Fatalf("%+v %v", c, err)
	}
}

func TestAPairingMadeSinceTheUpdateIsNotReplaced(t *testing.T) {
	path := saved(t, oldConfig)
	keep(t)
	put(t, path, strings.Replace(oldConfig, `"private"`, `"fresh"`, 1))
	restore(t)
	if c, err := Load(); err != nil || c.DeviceToken != "fresh" {
		t.Fatalf("%+v %v", c, err)
	}
	keep(t)
	if !strings.Contains(content(t, beforeUpdatePath()), "fresh") {
		t.Fatal("the next update keeps the pairing of then")
	}
}

func TestWithNothingKeptRecoveryIsStillTurnedOn(t *testing.T) {
	path := saved(t, strings.Replace(oldConfig, "true", "false", 1))
	restore(t)
	if c, err := Load(); err != nil || c.BackgroundEnabled == nil || !*c.BackgroundEnabled || c.DeviceToken != "private" {
		t.Fatalf("%+v %v", c, err)
	}
	put(t, path, "{")
	if _, err := RestoreBeforeUpdate(); err == nil || content(t, path) != "{" {
		t.Fatal("a file nobody can read must be left alone")
	}
}

func TestForgettingAndResetRemoveTheKeptCredential(t *testing.T) {
	saved(t, oldConfig)
	for _, remove := range []func() error{ForgetBeforeUpdate, Reset} {
		keep(t)
		if err := remove(); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(beforeUpdatePath()); !os.IsNotExist(err) {
			t.Fatal("a copy of the credential is left")
		}
	}
	if err := ForgetBeforeUpdate(); err != nil {
		t.Fatal("nothing to forget is no failure:", err)
	}
	if err := KeepBeforeUpdate(); err != nil {
		t.Fatal("no configuration, nothing to keep:", err)
	}
	if _, err := RestoreBeforeUpdate(); err == nil {
		t.Fatal("restored without a configuration")
	}
}
