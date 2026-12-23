package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// The configuration as the release before an update left it, byte for byte. An
// update that has to be taken back leaves nothing behind that the release before
// it cannot read. It holds the device's credential, like config.json, and goes
// as soon as the new release has connected.
func beforeUpdatePath() string { return filepath.Join(Dir(), "config-before-update.json") }

func samePairing(a, b []byte) bool {
	var x, y Config
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil &&
		x.DeviceID == y.DeviceID && x.DeviceToken == y.DeviceToken
}

// KeepBeforeUpdate keeps the saved configuration. One already kept for this
// pairing stays: a release that never connected may have written since.
func KeepBeforeUpdate() error {
	now, err := readConfigFile(filepath.Join(Dir(), "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if kept, err := readConfigFile(beforeUpdatePath()); err == nil && samePairing(kept, now) {
		return nil
	}
	return DurableWrite(beforeUpdatePath(), now, 0600)
}

// RestoreBeforeUpdate puts the kept configuration back for the background Agent
// of the release before, with recovery on. Only what is not the same any more
// is changed in it: a pause must not end because an update was taken back. A
// pairing made since then is kept as it is. undo puts back what was there.
func RestoreBeforeUpdate() (undo func() error, err error) {
	path := filepath.Join(Dir(), "config.json")
	now, err := readConfigFile(path)
	if err != nil {
		return nil, err
	}
	next := now
	if kept, err := readConfigFile(beforeUpdatePath()); err == nil && samePairing(kept, now) {
		next = kept
	}
	if next, err = withSettings(next, now); err != nil {
		return nil, err
	}
	return func() error { return DurableWrite(path, now, 0600) }, DurableWrite(path, next, 0600)
}

// withSettings gives saved the settings of now, and turns recovery on. It
// returns saved itself when nothing differs.
func withSettings(saved, now []byte) ([]byte, error) {
	var old, current Config
	fields := map[string]json.RawMessage{}
	if err := errors.Join(json.Unmarshal(saved, &old), json.Unmarshal(now, &current), json.Unmarshal(saved, &fields)); err != nil {
		return nil, err
	}
	changed := false
	set := func(key string, same bool, value any) {
		if !same {
			changed = true
			fields[key], _ = json.Marshal(value)
		}
	}
	set("backgroundEnabled", old.BackgroundEnabled != nil && *old.BackgroundEnabled, true)
	set("executionPaused", old.ExecutionPaused == current.ExecutionPaused, current.ExecutionPaused)
	set("deviceName", old.DeviceName == current.DeviceName, current.DeviceName)
	set("mode", old.Mode == current.Mode, current.Mode)
	if !changed {
		return saved, nil
	}
	next, err := json.MarshalIndent(fields, "", "  ")
	return append(next, '\n'), err
}

// ForgetBeforeUpdate removes the kept configuration.
func ForgetBeforeUpdate() error {
	if err := os.Remove(beforeUpdatePath()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
