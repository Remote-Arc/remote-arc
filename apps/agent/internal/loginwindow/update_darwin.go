//go:build darwin

package loginwindow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/macapp"
)

// runningApp is the Remote Arc app this program runs from.
func runningApp() (string, error) {
	program, err := os.Executable()
	if err != nil {
		return "", err
	}
	if program, err = filepath.EvalSymlinks(program); err != nil {
		return "", err
	}
	app := macapp.EnclosingApp(program)
	if app == "" {
		return "", errors.New("run it from the Remote Arc app's program, so the helper runs the signed app")
	}
	return app, nil
}

// Update copies app into a folder only root can change, checks there that
// the copy is signed by Remote Arc and no older than the helper's own, and
// only then puts it in place. The owner can ask for this without sudo: a
// copy that passes is one Remote Arc built, so it is no more than an Agent
// update. Probe builds check the signature too.
func (macBackend) Update(ctx context.Context, app string) error {
	if !filepath.IsAbs(app) || filepath.Ext(app) != ".app" {
		return errors.New("give the full path of a Remote Arc app")
	}
	if info, err := os.Lstat(app); err != nil || !info.IsDir() {
		return errors.New("that is not an app folder")
	}
	program, err := os.Executable()
	if err != nil {
		return err
	}
	target := filepath.Join(Home, macapp.Bundle)
	staging := target + ".update"
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	for _, step := range [][]string{
		{"/usr/bin/ditto", app, staging},
		{"/usr/sbin/chown", "-R", "root:wheel", staging},
		{"/bin/chmod", "-R", "go-w", staging},
	} {
		if output, err := exec.CommandContext(ctx, step[0], step[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s failed: %v %s", filepath.Base(step[0]), err, clip(string(output)))
		}
	}
	if err := macapp.VerifySignature(ctx, staging); err != nil {
		return fmt.Errorf("the app is not signed by Remote Arc: %v", err)
	}
	next, err := bundleVersion(ctx, staging)
	if err != nil {
		return err
	}
	if current, err := bundleVersion(ctx, target); err == nil && olderVersion(next, current) {
		return fmt.Errorf("version %s is older than the helper's %s", next, current)
	}
	if _, err := os.Stat(filepath.Join(staging, "Contents", "MacOS", filepath.Base(program))); err != nil {
		return errors.New("the app has no helper program")
	}
	old := target + ".old"
	if err := os.RemoveAll(old); err != nil {
		return err
	}
	if err := os.Rename(target, old); err != nil {
		return err
	}
	if err := os.Rename(staging, target); err != nil {
		_ = os.Rename(old, target)
		return err
	}
	return os.RemoveAll(old)
}

// bundleVersion is an app's CFBundleShortVersionString.
func bundleVersion(ctx context.Context, app string) (string, error) {
	out, err := exec.CommandContext(ctx, "/usr/libexec/PlistBuddy", "-c", "Print :CFBundleShortVersionString",
		filepath.Join(app, "Contents", "Info.plist")).Output()
	if err != nil {
		return "", fmt.Errorf("could not read the app's version: %v", err)
	}
	return strings.TrimSpace(string(out)), nil
}
