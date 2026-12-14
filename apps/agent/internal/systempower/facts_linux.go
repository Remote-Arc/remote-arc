//go:build linux

package systempower

import (
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"sync"
)

// agentUnit is the Agent's systemd user unit (internal/service).
const agentUnit = "remotearc-agent.service"

// New is this computer's Controller. Its facts are read the first time they
// are needed and kept for the Agent's life.
func New() Controller {
	account, err := user.Current()
	if err != nil {
		return unsupported{}
	}
	read := sync.OnceValue(func() linuxFacts {
		return readLinuxFacts(linuxSystem{root: "/", name: account.Username, home: account.HomeDir, admin: func() bool { return inGroup(account, adminGroups) }})
	})
	return &linuxPower{sudoer: sudoer{run: runCommand, truePath: found("/", "/usr/bin/true", "/bin/true")}, facts: read}
}

// linuxSystem is the computer readLinuxFacts looks at: its files under root
// ("/", or a folder in tests), and this user.
type linuxSystem struct {
	root, name, home string
	admin            func() bool
}

func readLinuxFacts(s linuxSystem) linuxFacts {
	f := linuxFacts{admin: s.admin(), shutdown: found(s.root, "/usr/sbin/shutdown", "/sbin/shutdown")}
	if !f.admin || f.shutdown == "" {
		return f
	}
	// Enabled, the unit is linked into default.target, which the user's
	// systemd starts at boot when logind keeps a linger file for them, or
	// when they sign in.
	enabled := found(s.root, filepath.Join(s.home, ".config", "systemd", "user", "default.target.wants", agentUnit)) != ""
	lingers := found(s.root, filepath.Join("/var/lib/systemd/linger", s.name)) != ""
	f.atSignIn = enabled
	f.comesBack = enabled && (lingers || slices.Contains(autoLoginUsers(s.root), s.name))
	return f
}

// autoLoginUsers are the accounts the installed display managers sign in by
// themselves.
func autoLoginUsers(root string) []string {
	var users []string
	read := func(manager string, patterns ...string) {
		for _, pattern := range patterns {
			paths, _ := filepath.Glob(filepath.Join(root, pattern))
			for _, path := range paths {
				if b, err := os.ReadFile(path); err == nil {
					if name := autoLoginUser(manager, string(b)); name != "" {
						users = append(users, name)
					}
				}
			}
		}
	}
	read("gdm", "/etc/gdm3/custom.conf", "/etc/gdm/custom.conf", "/etc/gdm3/daemon.conf")
	read("lightdm", "/etc/lightdm/lightdm.conf", "/etc/lightdm/lightdm.conf.d/*.conf", "/usr/share/lightdm/lightdm.conf.d/*.conf")
	read("sddm", "/etc/sddm.conf", "/etc/sddm.conf.d/*.conf")
	return users
}

// inGroup: the account is in one of groups.
func inGroup(account *user.User, groups []string) bool {
	ids, err := account.GroupIds()
	if err != nil {
		return false
	}
	for _, name := range groups {
		if g, err := user.LookupGroup(name); err == nil && slices.Contains(ids, g.Gid) {
			return true
		}
	}
	return false
}

// found is the first of paths that is a file under root, or empty.
func found(root string, paths ...string) string {
	for _, path := range paths {
		if info, err := os.Stat(filepath.Join(root, path)); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}
