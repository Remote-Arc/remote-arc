package systempower

import "context"

// facts are what decide a Mac's offer, read once.
type facts struct {
	// admin: this user is an administrator, so sudo can be asked.
	admin bool
	// fileVault: FileVault is on, and authRestart: this Mac can restart
	// past it.
	fileVault, authRestart bool
	// autoLogin: without FileVault, macOS signs this user in at startup.
	autoLogin bool
}

// mac restarts and shuts down with sudo, fdesetup and shutdown. user is this
// account's short name, which fdesetup needs with the password.
type mac struct {
	sudoer
	user  string
	facts func() facts
	// beforeLogin: after a restart this account's Agent starts at the login
	// window, which FileVault always stops at: the before-login service and
	// the login window helper serve it, and background recovery is on. Read
	// at each offer, so installing them or turning recovery off counts at the
	// next connection.
	beforeLogin func() bool
	// program is the Agent's program inside the Remote Arc app, which can
	// install the login window helper, or "" where it runs from elsewhere.
	program func() string
}

// Offer: Restart with an administrator, past FileVault only where fdesetup
// can; it stays offline unless this account's Agent starts at the login
// window, or the Mac (without FileVault) signs this account in by itself.
// Where it stays offline and the Agent runs from the Remote Arc app, it can
// be set up to come back (SetUp).
func (m *mac) Offer() Offer {
	f := m.facts()
	restart := f.admin && (!f.fileVault || f.authRestart)
	offline := restart && !(m.beforeLogin() || !f.fileVault && f.autoLogin)
	return Offer{
		Restart:      restart,
		ShutDown:     f.admin,
		StaysOffline: offline,
		SetUp:        offline && m.appProgram() != "",
	}
}

func (m *mac) appProgram() string {
	if m.program == nil {
		return ""
	}
	return m.program()
}

// SetUp installs the login window helper and the before-login service for
// this account, as `sudo remotelink login-window install` does from a
// terminal (internal/loginwindow), with the owner's password on sudo's input
// alone. After a restart the Mac then comes back to Remote Arc at its login
// window, once background recovery is on too, which is the Agent's own
// setting (agent/desktop_power.go).
func (m *mac) SetUp(ctx context.Context, password string) error {
	if !m.Offer().SetUp {
		return fail(ErrUnsupported, "this Mac cannot be set up from Remote Arc to come back after a restart.")
	}
	return m.sudoFor(ctx, password, nil, setUpWait, false, m.appProgram(), "login-window", "install")
}

func (m *mac) Restart(ctx context.Context, password string) error {
	if !m.Offer().Restart {
		return fail(ErrUnsupported, "this Mac cannot restart from Remote Arc.")
	}
	if m.facts().fileVault {
		return m.sudo(ctx, password, plist(m.user, password), "/usr/bin/fdesetup", "authrestart", "-inputplist", "-delayminutes", "1")
	}
	return m.sudo(ctx, password, nil, "/sbin/shutdown", "-r", "+1")
}

func (m *mac) ShutDown(ctx context.Context, password string) error {
	if !m.Offer().ShutDown {
		return fail(ErrUnsupported, "this Mac cannot shut down from Remote Arc.")
	}
	return m.sudo(ctx, password, nil, "/sbin/shutdown", "-h", "+1")
}
