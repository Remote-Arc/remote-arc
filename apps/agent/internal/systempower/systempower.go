// Package systempower restarts and shuts down this computer for its owner,
// from Live Desktop's Restart computer and Shut down computer
// (docs/live-computer.md).
//
// The Agent starts only once its user has signed in, so a restart can leave
// the computer at its sign-in screen with the Agent offline. Restart is
// offered all the same, and the offer says so (StaysOffline) unless the
// computer comes back to Remote Arc by itself:
//   - A Mac with FileVault on restarts with fdesetup authrestart, which lets
//     it start up past the FileVault unlock screen once, to its login window.
//     It comes back where this user's Agent starts there: the before-login
//     service and the login window helper serve them, and background
//     recovery is on (internal/loginwindow). Without FileVault, a Mac also
//     comes back when it signs this user in by itself.
//   - A Linux computer is offered Restart when the Agent's systemd user unit
//     is enabled. It comes back when the unit starts without anyone at the
//     screen: lingering is on, or the display manager signs this user in by
//     itself.
//   - A Windows computer is offered Restart when the Agent starts at sign-in.
//     It comes back when Windows signs this user in by itself.
//
// Shutting down turns the computer off; nothing here can turn it back on.
//
// On a Mac and on Linux both need an administrator's password for sudo. The
// owner's login password reaches this package sealed, as Unlock's does, and
// is written only to sudo's (and fdesetup's) standard input: never to an
// argument, the environment, a file or a log. sudo is given it once, so a
// wrong password is one attempt. Windows needs no password to shut down or
// restart for the signed-in user, and its Agent cannot check one (a Microsoft
// account's password is checked only by Windows itself), so there the owner
// only confirms. No AI reaches this package.
package systempower

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"strings"
	"time"
)

// RestartUse, ShutdownUse and SetUpUse reserve a one-time secret for one of
// them: no command, and not another of them, can read it.
const (
	RestartUse  = "desktop_restart"
	ShutdownUse = "desktop_shutdown"
	SetUpUse    = "desktop_restart_setup"
)

const (
	// ErrUnsupported: this computer cannot do it from Remote Arc.
	ErrUnsupported = "DESKTOP_POWER_UNSUPPORTED"
	// ErrPassword: the computer did not accept the password. It is not tried
	// again.
	ErrPassword = "POWER_PASSWORD_REJECTED"
	// ErrFailed: the password was accepted, or none was needed, and the
	// computer refused.
	ErrFailed = "DESKTOP_POWER_FAILED"
)

// Delay is how long after the owner asks the computer restarts or shuts
// down, so the Agent answers first and the owner sees that it will.
const Delay = time.Minute

// checkWait is how long sudo may take to check the password; actWait, how
// long fdesetup or shutdown may take to accept; setUpWait, how long setting
// a Mac up may take, which copies the app. Variables so tests can shorten
// them.
var (
	checkWait = 15 * time.Second
	actWait   = 20 * time.Second
	setUpWait = 3 * time.Minute
)

// Offer is what the owner can do to this computer from Live Desktop, and
// whether doing it needs their password (NoPassword: confirming is enough).
// StaysOffline, only with Restart: after restarting, the computer waits at
// its sign-in screen and its Agent stays offline until someone signs in at
// the computer. SetUp, only with StaysOffline: the owner can set the
// computer up from Live Desktop, with their password, to come back by
// itself after a restart (SetUpper).
type Offer struct {
	Restart      bool
	ShutDown     bool
	NoPassword   bool
	StaysOffline bool
	SetUp        bool
}

// SetUpper sets this computer up to come back to Remote Arc by itself after
// a restart. A Mac does (mac.SetUp).
type SetUpper interface {
	SetUp(ctx context.Context, password string) error
}

// Controller restarts and shuts down this computer.
type Controller interface {
	Offer() Offer
	// Restart checks the password, where one is needed, and asks the
	// computer to restart after Delay.
	Restart(ctx context.Context, password string) error
	// ShutDown checks the password, where one is needed, and asks the
	// computer to shut down after Delay.
	ShutDown(ctx context.Context, password string) error
}

// result is how a command ended: its exit code and output, or running when
// it was still going after its wait.
type result struct {
	code    int
	output  string
	running bool
}

// runFunc runs a program with stdin as its whole input. keep leaves it
// running after wait instead of stopping it.
type runFunc func(ctx context.Context, stdin []byte, wait time.Duration, keep bool, name string, args ...string) (result, error)

// sudoer runs a command as root with the owner's password. sudoPath and
// truePath default to /usr/bin/sudo and /usr/bin/true.
type sudoer struct {
	run                runFunc
	sudoPath, truePath string
}

func (s sudoer) paths() (string, string) {
	sudo, truth := s.sudoPath, s.truePath
	if sudo == "" {
		sudo = "/usr/bin/sudo"
	}
	if truth == "" {
		truth = "/usr/bin/true"
	}
	return sudo, truth
}

// sudo runs command as root with the password, which it first checks once,
// and leaves it running after actWait, holding a restart or shutdown for its
// delay. The command's own input, if any, follows the password line.
func (s sudoer) sudo(ctx context.Context, password string, input []byte, command ...string) error {
	return s.sudoFor(ctx, password, input, actWait, true, command...)
}

// sudoFor is sudo with the command's wait, and keep: whether it may go on
// running after it, or must have finished.
func (s sudoer) sudoFor(ctx context.Context, password string, input []byte, wait time.Duration, keep bool, command ...string) error {
	if password == "" || strings.ContainsAny(password, "\r\n\x00") {
		return fail(ErrPassword, "the password cannot be empty or span lines.")
	}
	// sudo reads the password from the first line of its input, one byte at
	// a time, and leaves the rest for the command. An account that needs no
	// password for sudo gets no such line.
	line := []byte(password + "\n")
	sudo, truth := s.paths()
	free, err := s.run(ctx, nil, checkWait, false, sudo, "-n", "-k", truth)
	if err != nil {
		return fail(ErrFailed, "sudo could not run.")
	}
	if free.code == 0 && !free.running {
		line = nil
	} else if err := s.checkPassword(ctx, line, password); err != nil {
		return err
	}
	args := append([]string{"-S", "-k", "-p", ""}, command...)
	out, err := s.run(ctx, append(line, input...), wait, keep, sudo, args...)
	if err != nil {
		return fail(ErrFailed, "the computer could not be asked.")
	}
	// Still running: the command holds the restart or shutdown for its delay.
	if keep && out.running || !out.running && out.code == 0 {
		return nil
	}
	if out.running {
		return fail(ErrFailed, "the computer did not finish in time.")
	}
	return fail(ErrFailed, "the computer refused: "+said(out.output, password))
}

// checkPassword gives sudo the password once and then the end of its input,
// so a wrong password is one attempt and is never tried again.
func (s sudoer) checkPassword(ctx context.Context, line []byte, password string) error {
	sudo, truth := s.paths()
	checked, err := s.run(ctx, line, checkWait, false, sudo, "-S", "-k", "-p", "", truth)
	switch {
	case err != nil:
		return fail(ErrFailed, "sudo could not run.")
	case checked.running:
		return fail(ErrFailed, "sudo did not answer.")
	case checked.code == 0:
		return nil
	case strings.Contains(checked.output, "incorrect password") || strings.Contains(checked.output, "try again"):
		return fail(ErrPassword, "the computer did not accept the password.")
	}
	return fail(ErrFailed, "sudo refused: "+said(checked.output, password))
}

// plist is fdesetup's input: this account's short name and password.
func plist(user, password string) []byte {
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<plist version="1.0"><dict><key>Username</key><string>`)
	_ = xml.EscapeText(&b, []byte(user))
	b.WriteString(`</string><key>Password</key><string>`)
	_ = xml.EscapeText(&b, []byte(password))
	b.WriteString("</string></dict></plist>\n")
	return b.Bytes()
}

// said is a command's last line of output, for the owner and the log, with
// the password taken out should a program ever repeat it.
func said(output, password string) string {
	lines := strings.Split(strings.TrimSpace(output), "\n")
	last := strings.TrimSpace(lines[len(lines)-1])
	if password != "" {
		last = strings.ReplaceAll(last, password, "…")
	}
	if last == "" {
		return "no reason given."
	}
	if len(last) > 200 {
		last = last[:200]
	}
	return last
}

func fail(code, message string) error { return errors.New(code + ": " + message) }

// unsupported is the Controller of a computer that offers neither.
type unsupported struct{}

func (unsupported) Offer() Offer { return Offer{} }

func (unsupported) Restart(context.Context, string) error {
	return fail(ErrUnsupported, "this computer cannot restart from Remote Arc.")
}

func (unsupported) ShutDown(context.Context, string) error {
	return fail(ErrUnsupported, "this computer cannot shut down from Remote Arc.")
}
