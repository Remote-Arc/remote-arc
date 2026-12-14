package systempower

import (
	"bufio"
	"context"
	"strings"
)

// linuxFacts are what decide a Linux computer's offer, read once.
type linuxFacts struct {
	// admin: this user may use sudo (the sudo, wheel or admin group).
	admin bool
	// atSignIn: the Agent's systemd user unit is enabled, so it starts when
	// this user signs in; comesBack: it also starts after a restart without
	// anyone at the screen.
	atSignIn, comesBack bool
	// shutdown is the shutdown program's path, or empty when there is none.
	shutdown string
}

// linuxPower restarts and shuts down with sudo and shutdown.
type linuxPower struct {
	sudoer
	facts func() linuxFacts
}

func (l *linuxPower) Offer() Offer {
	f := l.facts()
	restart := f.admin && f.shutdown != "" && f.atSignIn
	return Offer{
		Restart:      restart,
		ShutDown:     f.admin && f.shutdown != "",
		StaysOffline: restart && !f.comesBack,
	}
}

func (l *linuxPower) Restart(ctx context.Context, password string) error {
	if !l.Offer().Restart {
		return fail(ErrUnsupported, "this computer cannot restart from Remote Arc.")
	}
	return l.sudo(ctx, password, nil, l.facts().shutdown, "-r", "+1")
}

func (l *linuxPower) ShutDown(ctx context.Context, password string) error {
	if !l.Offer().ShutDown {
		return fail(ErrUnsupported, "this computer cannot shut down from Remote Arc.")
	}
	return l.sudo(ctx, password, nil, l.facts().shutdown, "-h", "+1")
}

// adminGroups are the groups whose members may use sudo on common
// distributions.
var adminGroups = []string{"sudo", "wheel", "admin"}

// autoLoginUser is the account a display manager signs in by itself, from
// the text of its configuration: GDM's AutomaticLogin (with
// AutomaticLoginEnable true), LightDM's autologin-user, or SDDM's User in
// [Autologin]. Empty when it signs no one in.
func autoLoginUser(manager, config string) string {
	section, enabled, user := "", false, ""
	scanner := bufio.NewScanner(strings.NewReader(config))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.ToLower(strings.Trim(line, "[]"))
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		switch {
		case manager == "gdm" && section == "daemon" && key == "AutomaticLoginEnable":
			enabled = strings.EqualFold(value, "true") || value == "1"
		case manager == "gdm" && section == "daemon" && key == "AutomaticLogin":
			user = value
		case manager == "lightdm" && strings.HasPrefix(section, "seat") && key == "autologin-user":
			user, enabled = value, true
		case manager == "sddm" && section == "autologin" && key == "User":
			user, enabled = value, true
		}
	}
	if !enabled {
		return ""
	}
	return user
}
