//go:build darwin

package loginwindow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/macapp"
)

// install copies the signed Agent app this command runs from to Home, which
// only root can change, and installs the LaunchAgent that starts it at the
// login window, adding the account that ran sudo to the accounts it serves
// (each account that shares the Mac runs it for itself). Run it again after
// an Agent update to bring the helper up to date.
func install(ctx context.Context, out io.Writer) error {
	if os.Geteuid() != 0 {
		return errors.New("run it with sudo: sudo remotelink login-window install")
	}
	owner, err := strconv.Atoi(os.Getenv("SUDO_UID"))
	if err != nil || owner < 500 {
		return errors.New("run it with sudo from the account it is for, so the helper serves that account")
	}
	cfg := installedConfig().With(owner)
	if len(cfg.Owners()) > maxOwners {
		return fmt.Errorf("the login window helper serves at most %d accounts", maxOwners)
	}
	app, err := runningApp()
	if err != nil {
		return err
	}
	program, err := os.Executable()
	if err == nil {
		program, err = filepath.EvalSymlinks(program)
	}
	if err != nil {
		return err
	}
	if !allowUnsigned {
		if err := macapp.VerifySignature(ctx, app); err != nil {
			return fmt.Errorf("the Remote Arc app is not signed by Remote Arc: %v", err)
		}
	}
	for _, dir := range []string{filepath.Dir(Home), Home, filepath.Dir(LogPath)} {
		if err := rootDir(dir); err != nil {
			return err
		}
	}
	target := filepath.Join(Home, macapp.Bundle)
	staging := target + ".new"
	if err := os.RemoveAll(staging); err != nil {
		return err
	}
	// ditto copies the bundle byte for byte, so its signature stays valid.
	for _, step := range [][]string{
		{"/usr/bin/ditto", app, staging},
		{"/usr/sbin/chown", "-R", "root:wheel", staging},
		{"/bin/chmod", "-R", "go-w", staging},
	} {
		if output, err := exec.CommandContext(ctx, step[0], step[1:]...).CombinedOutput(); err != nil {
			return fmt.Errorf("%s failed: %v %s", filepath.Base(step[0]), err, clip(string(output)))
		}
	}
	if err := os.RemoveAll(target); err != nil {
		return err
	}
	if err := os.Rename(staging, target); err != nil {
		return err
	}
	if err := rootFile(ConfigPath, cfg.JSON()); err != nil {
		return err
	}
	helper := filepath.Join(target, "Contents", "MacOS", filepath.Base(program))
	if err := rootFile(PlistPath, []byte(Plist(helper))); err != nil {
		return err
	}
	restartRunning(out, cfg.Owners())
	if err := installBeforeLogin(ctx, helper, owner); err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Installed the login window helper for this account (%d). It starts the next time the login window shows, and after a restart this account's Agent starts before anyone signs in while background recovery is on.\n", owner)
	return err
}

// installBeforeLogin installs and starts the before-login LaunchDaemon for
// the owner (before_login.go). Started now, it waits while the owner is
// signed in.
func installBeforeLogin(ctx context.Context, program string, owner int) error {
	account, err := user.LookupId(strconv.Itoa(owner))
	if err != nil {
		return fmt.Errorf("could not find the account %d: %v", owner, err)
	}
	path := BeforeLoginPlistPath(owner)
	if err := rootFile(path, []byte(BeforeLoginPlist(program, account.Username, account.HomeDir, owner))); err != nil {
		return err
	}
	_ = exec.CommandContext(ctx, "/bin/launchctl", "bootout", "system/"+BeforeLoginLabel(owner)).Run()
	if output, err := exec.CommandContext(ctx, "/bin/launchctl", "bootstrap", "system", path).CombinedOutput(); err != nil {
		return fmt.Errorf("launchctl bootstrap failed: %v %s", err, clip(string(output)))
	}
	return nil
}

// installedConfig is the accounts the helper serves now, or none.
func installedConfig() Config {
	data, err := os.ReadFile(ConfigPath)
	if err != nil {
		return Config{}
	}
	cfg, err := ParseConfig(data)
	if err != nil {
		return Config{}
	}
	return cfg
}

// uninstall takes the account that ran sudo away from the accounts the
// helper serves, with its before-login service. Once it serves nobody, or
// with --all, it removes the LaunchAgent, every account's before-login
// service and the helper's copy of the app; a helper running at the login
// window now stops when someone signs in.
func uninstall(args []string, out io.Writer) error {
	all := len(args) == 1 && args[0] == "--all"
	if len(args) > 0 && !all {
		return errors.New("uninstall takes only --all, which removes it for every account")
	}
	if os.Geteuid() != 0 {
		return errors.New("run it with sudo: sudo remotelink login-window uninstall")
	}
	if !all {
		owner, err := strconv.Atoi(os.Getenv("SUDO_UID"))
		if err != nil || owner < 500 {
			return errors.New("run it with sudo from the account to remove, or add --all to remove it for every account")
		}
		if err := removeBeforeLogin(BeforeLoginPlistPath(owner)); err != nil {
			return err
		}
		cfg := installedConfig()
		if rest := cfg.Without(owner); len(rest.Owners()) > 0 {
			if err := rootFile(ConfigPath, rest.JSON()); err != nil {
				return err
			}
			restartRunning(out, cfg.Owners())
			_, err := fmt.Fprintf(out, "The login window helper no longer serves this account (%d). Other accounts on this Mac still use it.\n", owner)
			return err
		}
	}
	if err := os.Remove(PlistPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	daemons, _ := filepath.Glob("/Library/LaunchDaemons/" + beforeLoginPrefix + "*.plist")
	for _, path := range daemons {
		if err := removeBeforeLogin(path); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(Home); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, "Removed the login window helper.")
	return err
}

// removeBeforeLogin stops and removes the before-login LaunchDaemon at path.
func removeBeforeLogin(path string) error {
	label := strings.TrimSuffix(filepath.Base(path), ".plist")
	_ = exec.Command("/bin/launchctl", "bootout", "system/"+label).Run()
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// rootDir makes dir a folder root owns and alone can write.
func rootDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	if err := os.Chown(dir, 0, 0); err != nil {
		return err
	}
	return os.Chmod(dir, 0o755)
}

// rootFile writes a file root owns and others can only read.
func rootFile(path string, data []byte) error {
	staging := path + ".new"
	if err := os.WriteFile(staging, data, 0o644); err != nil {
		return err
	}
	if err := os.Chown(staging, 0, 0); err != nil {
		return err
	}
	if err := os.Chmod(staging, 0o644); err != nil {
		return err
	}
	return os.Rename(staging, path)
}
