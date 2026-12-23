package service

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/macapp"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/release"
)

// Runs reports whether executable is the program the background service of this
// release starts, and not another copy of it, such as the desktop app's or the
// one a Mac runs before its owner signs in.
func (c *Controller) Runs(executable string) bool {
	reg, err := c.read()
	if err != nil || reg.Engine != "go" || reg.Version != c.Version {
		return false
	}
	installed, err := os.Stat(reg.Binary)
	if err != nil {
		return false
	}
	running, err := os.Stat(executable)
	return err == nil && os.SameFile(installed, running)
}

// Before is the newest stable release older than this one whose program is still
// here (update_prune.go keeps it), leaving out those skip names.
func (c *Controller) Before(skip func(version string) bool) (Registration, error) {
	root := filepath.Join(c.dir(), "bin")
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Registration{}, err
	}
	var before Registration
	for _, entry := range entries {
		version, found := strings.CutPrefix(entry.Name(), "go-")
		if !found || !entry.IsDir() || strings.Contains(version, "-") || !release.Older(version, c.Version) ||
			before.Version != "" && !release.Older(before.Version, version) || skip(version) {
			continue
		}
		if program := c.program(filepath.Join(root, entry.Name())); program != "" {
			before = Registration{Engine: "go", Binary: program, Version: version}
		}
	}
	if before.Version == "" {
		return before, errors.New("No earlier release is kept on this computer.")
	}
	return before, nil
}

// program is the Agent in a release's folder: on a Mac the signed app when that
// release was installed as one.
func (c *Controller) program(dir string) string {
	names := []string{"remotelink"}
	switch c.Platform {
	case "windows":
		names = []string{"remotelink.exe"}
	case "darwin":
		names = []string{filepath.Join(macapp.Bundle, "Contents", "MacOS", "remotelink"), "remotelink"}
	}
	for _, name := range names {
		path := filepath.Join(dir, name)
		if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

// EnableRelease installs reg, a release that is already on this computer, as
// the background service in place of this one.
func (c *Controller) EnableRelease(ctx context.Context, reg Registration) (Status, error) {
	other := *c
	other.Version, other.Executable, other.FetchApp = reg.Version, reg.Binary, nil
	return other.Enable(ctx)
}
