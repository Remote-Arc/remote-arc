package systempower

import (
	"context"
	"strings"
)

// windowsFacts are what decide a Windows computer's offer, read once.
type windowsFacts struct {
	// autoSignIn: Windows signs this user in by itself at startup
	// (AutoAdminLogon for this account), and atSignIn: the Agent starts when
	// they sign in.
	autoSignIn, atSignIn bool
	// shutdown is shutdown.exe's path.
	shutdown string
}

// windowsPower restarts and shuts down with shutdown.exe, which needs no
// password for the signed-in user.
type windowsPower struct {
	run   runFunc
	facts func() windowsFacts
}

// windowsNotice is what a person at the computer reads in Windows's notice.
const windowsNotice = "Remote Arc: the owner asked from Live Desktop. Save your work."

func (w *windowsPower) Offer() Offer {
	f := w.facts()
	restart := f.shutdown != "" && f.atSignIn
	return Offer{
		Restart:      restart,
		ShutDown:     f.shutdown != "",
		NoPassword:   true,
		StaysOffline: restart && !f.autoSignIn,
	}
}

func (w *windowsPower) Restart(ctx context.Context, _ string) error {
	if !w.Offer().Restart {
		return fail(ErrUnsupported, "this computer cannot restart from Remote Arc.")
	}
	return w.shutdown(ctx, "/r")
}

func (w *windowsPower) ShutDown(ctx context.Context, _ string) error {
	if !w.Offer().ShutDown {
		return fail(ErrUnsupported, "this computer cannot shut down from Remote Arc.")
	}
	return w.shutdown(ctx, "/s")
}

// shutdown asks Windows to restart (/r) or shut down (/s) after Delay. With a
// time-out above 0 Windows closes open apps (/f is implied) and tells the
// person at the computer first.
func (w *windowsPower) shutdown(ctx context.Context, how string) error {
	seconds := "60"
	out, err := w.run(ctx, nil, actWait, false, w.facts().shutdown, how, "/t", seconds, "/d", "p:0:0", "/c", windowsNotice)
	switch {
	case err != nil:
		return fail(ErrFailed, "Windows could not be asked.")
	case out.running:
		return fail(ErrFailed, "Windows did not answer.")
	case out.code == 0:
		return nil
	}
	return fail(ErrFailed, "Windows refused: "+said(out.output, ""))
}

// sameAccount: a Winlogon DefaultUserName names this account, whose name
// Windows gives as DOMAIN\name.
func sameAccount(defaultUser, current string) bool {
	if defaultUser == "" {
		return false
	}
	_, name, found := strings.Cut(current, `\`)
	if !found {
		name = current
	}
	_, defaultName, found := strings.Cut(defaultUser, `\`)
	if !found {
		defaultName = defaultUser
	}
	return strings.EqualFold(defaultName, name)
}
