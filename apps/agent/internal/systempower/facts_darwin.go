//go:build darwin

package systempower

import (
	"context"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/loginwindow"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/macapp"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// factWait is how long each fact may take to read.
const factWait = 5 * time.Second

// New is this Mac's Controller. Its facts are read the first time they are
// needed and kept for the Agent's life.
func New() Controller {
	account, err := user.Current()
	if err != nil {
		return unsupported{}
	}
	read := sync.OnceValue(func() facts { return readFacts(account) })
	return &mac{sudoer: sudoer{run: runCommand}, user: account.Username, facts: read, beforeLogin: beforeLogin, program: appProgram}
}

// appProgram is this program where it runs from the Remote Arc app, which
// login-window install copies for the helper, or "".
func appProgram() string {
	program, err := os.Executable()
	if err == nil {
		program, err = filepath.EvalSymlinks(program)
	}
	if err != nil || macapp.EnclosingApp(program) == "" {
		return ""
	}
	return program
}

// beforeLogin: this account's Agent starts at the login window after a
// restart (internal/loginwindow before_login.go) while background recovery
// is on.
func beforeLogin() bool {
	c, err := config.Load()
	on := err == nil && c.BackgroundEnabled != nil && *c.BackgroundEnabled
	return on && loginwindow.BeforeLoginInstalled(os.Getuid())
}

func readFacts(account *user.User) facts {
	ctx := context.Background()
	says := func(want string, name string, args ...string) bool {
		out, err := runCommand(ctx, nil, factWait, false, name, args...)
		return err == nil && !out.running && out.code == 0 && strings.TrimSpace(out.output) == want
	}
	f := facts{admin: isAdmin(account)}
	if !f.admin {
		return f
	}
	f.fileVault = says("true", "/usr/bin/fdesetup", "isactive")
	if f.fileVault {
		f.authRestart = says("true", "/usr/bin/fdesetup", "supportsauthrestart")
	} else {
		f.autoLogin = says(account.Username, "/usr/bin/defaults", "read", "/Library/Preferences/com.apple.loginwindow", "autoLoginUser")
	}
	return f
}

// isAdmin: the account is in the admin group, so sudo can be asked.
func isAdmin(account *user.User) bool {
	admin, err := user.LookupGroup("admin")
	if err != nil {
		return false
	}
	groups, err := account.GroupIds()
	return err == nil && slices.Contains(groups, admin.Gid)
}
