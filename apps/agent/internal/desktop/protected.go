package desktop

// Protected windows: password managers, the system's credential and security
// prompts, and lock screens. Who sees what:
//
//   - No AI ever sees them or sends them input: every desktop_snapshot and
//     desktop_act, for every caller, paints them over and refuses them.
//   - The computer's owner sees their own screen in full in Live Desktop,
//     protected windows included, and their mouse and keyboard reach them.
//     A person is needed exactly there: an install waits for an
//     administrator password only the owner can give, and a black box they
//     cannot answer helps nobody. The Relay opens Live Desktop only for the
//     owner, signed in to the Dashboard or the RemoteArc apps; an AI's
//     connection and someone the computer is shared with cannot.
//
// Every mask an AI gets is labelled with what it hides, in the picture and
// in the result beside it, so the AI can tell the person what is there.

import (
	"image"
	"image/color"
	"strings"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

// What a protected window is. Keep in step with DESKTOP_MASKED_KINDS in
// packages/protocol/src/desktop-view.ts.
const (
	KindSecurityPrompt  = "system_security_prompt"
	KindPasswordManager = "password_manager"
	KindLockScreen      = "lock_screen"
	KindSecurityApp     = "security_app"
)

// blockedApps are the protected apps by window owner (the lower-case
// executable on Windows and Linux, the owner name on macOS) and what each is.
// No AI sees them or sends them input; the owner sees and uses them all.
var blockedApps = map[string]string{
	"1password.exe":          KindPasswordManager,
	"bitwarden.exe":          KindPasswordManager,
	"keepass.exe":            KindPasswordManager,
	"keepassxc.exe":          KindPasswordManager,
	"dashlane.exe":           KindPasswordManager,
	"enpass.exe":             KindPasswordManager,
	"roboform.exe":           KindPasswordManager,
	"nordpass.exe":           KindPasswordManager,
	"lastpass.exe":           KindPasswordManager,
	"proton pass.exe":        KindPasswordManager,
	"credentialuibroker.exe": KindSecurityPrompt,
	"consent.exe":            KindSecurityPrompt,
	"lockapp.exe":            KindLockScreen,
	"logonui.exe":            KindLockScreen,
	"sechealthui.exe":        KindSecurityApp,
	// Linux: password managers, keyring and polkit prompts, screen lockers.
	"keepassxc":                           KindPasswordManager,
	"1password":                           KindPasswordManager,
	"bitwarden":                           KindPasswordManager,
	"enpass":                              KindPasswordManager,
	"gcr-prompter":                        KindSecurityPrompt,
	"seahorse":                            KindPasswordManager,
	"pinentry":                            KindSecurityPrompt,
	"pinentry-gnome3":                     KindSecurityPrompt,
	"pinentry-gtk-2":                      KindSecurityPrompt,
	"pinentry-qt":                         KindSecurityPrompt,
	"polkit-gnome-authentication-agent-1": KindSecurityPrompt,
	"polkit-kde-authentication-agent-1":   KindSecurityPrompt,
	"polkit-mate-authentication-agent-1":  KindSecurityPrompt,
	"lxqt-policykit-agent":                KindSecurityPrompt,
	"xfce-polkit":                         KindSecurityPrompt,
	"i3lock":                              KindLockScreen,
	"xsecurelock":                         KindLockScreen,
	"xscreensaver":                        KindLockScreen,
	"light-locker":                        KindLockScreen,
	// macOS: window owner names. The system's password, Touch ID and login
	// prompts, the screen saver, and password managers.
	"securityagent":     KindSecurityPrompt,
	"coreautha":         KindSecurityPrompt,
	"loginwindow":       KindLockScreen,
	"screensaverengine": KindLockScreen,
	"keychain access":   KindPasswordManager,
	"passwords":         KindPasswordManager,
	"1password 7":       KindPasswordManager,
	"dashlane":          KindPasswordManager,
	"lastpass":          KindPasswordManager,
	"nordpass":          KindPasswordManager,
	"proton pass":       KindPasswordManager,
	"roboform":          KindPasswordManager,
}

// protected reports whether app is a protected app.
func protected(app string) bool { return blockedApps[app] != "" }

// audience is who a picture or input is for.
type audience int

const (
	// forAI: desktop_snapshot and desktop_act, for every AI and every caller
	// that is not the owner in their own Live Desktop. Everything protected
	// is masked and refused.
	forAI audience = iota
	// forOwner: the owner's own Live Desktop, which the Relay opens only for
	// the computer's owner, signed in to the Dashboard or the RemoteArc apps
	// (never an AI's connection, never someone it is shared with). Nothing
	// is masked.
	forOwner
)

// masks reports whether app's windows are painted over for who: every
// protected app for an AI, nothing for the owner.
func masks(app string, who audience) bool { return who == forAI && protected(app) }

// maskedWindow is one protected window painted over in a picture.
type maskedWindow struct {
	kind, app string
	bounds    Rect // physical pixels, clipped to the display
	handle    uintptr
}

// maskLabel says in the picture what a mask hides.
func maskLabel(kind string) string {
	switch kind {
	case KindSecurityPrompt:
		return "System password prompt - answer it at the computer or in Live Desktop"
	case KindPasswordManager:
		return "Password manager - hidden by RemoteArc"
	case KindLockScreen:
		return "Lock screen - hidden by RemoteArc"
	}
	return "Protected window - hidden by RemoteArc"
}

var (
	maskFill = color.RGBA{40, 40, 46, 255}
	maskInk  = color.RGBA{214, 214, 222, 255}
)

// maskWindows paints over every visible window in windows that is masked for
// who, labels each with what it hides, and returns them, once per window.
func maskWindows(img *image.RGBA, display Rect, windows []Window, who audience) []maskedWindow {
	out := []maskedWindow{}
	seen := map[uintptr]bool{}
	fill := image.NewUniform(maskFill)
	for _, w := range windows {
		if !masks(w.App, who) || w.Minimized {
			continue
		}
		r := w.Bounds.intersect(display)
		if r.empty() {
			continue
		}
		area := image.Rect(r.X-display.X, r.Y-display.Y, r.X-display.X+r.W, r.Y-display.Y+r.H).Add(img.Bounds().Min)
		draw.Draw(img, area, fill, image.Point{}, draw.Src)
		drawLabel(img, area, maskLabel(blockedApps[w.App]))
		if w.Handle != 0 && seen[w.Handle] {
			continue
		}
		seen[w.Handle] = true
		out = append(out, maskedWindow{kind: blockedApps[w.App], app: w.App, bounds: r, handle: w.Handle})
	}
	return out
}

// drawLabel writes text centred in area, on as many lines as it needs, or
// nothing when area is too small for one line.
func drawLabel(img *image.RGBA, area image.Rectangle, text string) {
	face := basicfont.Face7x13
	const lineHeight, charWidth, pad = 15, 7, 8
	perLine := (area.Dx() - 2*pad) / charWidth
	if perLine < 8 || area.Dy() < lineHeight+2*pad {
		return
	}
	lines := wrap(text, perLine)
	if max := (area.Dy() - 2*pad) / lineHeight; len(lines) > max {
		lines = lines[:max]
	}
	d := font.Drawer{Dst: img, Src: image.NewUniform(maskInk), Face: face}
	top := area.Min.Y + (area.Dy()-len(lines)*lineHeight)/2
	for i, line := range lines {
		x := area.Min.X + (area.Dx()-len(line)*charWidth)/2
		d.Dot = fixed.P(x, top+i*lineHeight+11)
		d.DrawString(line)
	}
}

// wrap breaks text into lines of at most width characters, at spaces.
func wrap(text string, width int) []string {
	lines := []string{}
	line := ""
	for _, word := range strings.Fields(text) {
		for len(word) > width {
			if line != "" {
				lines, line = append(lines, line), ""
			}
			lines, word = append(lines, word[:width]), word[width:]
		}
		switch {
		case line == "":
			line = word
		case len(line)+1+len(word) <= width:
			line += " " + word
		default:
			lines, line = append(lines, line), word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return lines
}

// securityPromptHelp is what an AI is told when the system shows a security
// prompt it cannot see or answer.
func securityPromptHelp(app string) string {
	return "This computer is showing a system password prompt (" + app + "), probably an install or a setting asking for an administrator password. You cannot see or answer it, and must not try. Tell the person: \"Your computer is showing a password prompt from " + app + ". Enter your password or cancel it at the computer, or in Live Desktop.\" RemoteArc also tells the owner. Take a new desktop_snapshot once they have answered it."
}

// appBlockedError is the DESKTOP_APP_BLOCKED refusal for an AI's input to a
// protected window: what it is, and what to tell the person.
func appBlockedError(app, what string) error {
	if blockedApps[app] == KindSecurityPrompt {
		return fail(ErrAppBlocked, KindSecurityPrompt+": "+securityPromptHelp(app))
	}
	return fail(ErrAppBlocked, app+" is protected ("+blockedApps[app]+"): Remote Arc never "+what+" password managers or system security prompts. Ask the user to do this step.")
}

// securityPrompt is the app of a system security prompt open on any display,
// or "".
func securityPrompt(windows []Window) string {
	for _, w := range windows {
		if blockedApps[w.App] == KindSecurityPrompt && !w.Minimized {
			return w.App
		}
	}
	return ""
}

// maskedJSON lists what a snapshot's masks hide, in screenshot pixels.
func (s *snapshot) maskedJSON(masked []maskedWindow) []map[string]any {
	out := []map[string]any{}
	for _, w := range masked {
		entry := map[string]any{"kind": w.kind, "app": w.app}
		if r := s.toImage(w.bounds); !r.empty() {
			entry["rect"] = rectJSON(r)
		}
		out = append(out, entry)
	}
	return out
}

// maskedLive lists what a live frame's masks hide, as fractions (0 to 1) of
// the display, for the owner's view to label them.
func maskedLive(display Rect, masked []maskedWindow) []map[string]any {
	out := []map[string]any{}
	if display.empty() {
		return out
	}
	frac := func(v, total int) float64 { return float64(int(float64(v)/float64(total)*10000+0.5)) / 10000 }
	for _, w := range masked {
		r := w.bounds.intersect(display)
		if r.empty() {
			continue
		}
		out = append(out, map[string]any{
			"kind": w.kind,
			"app":  w.app,
			"x":    frac(r.X-display.X, display.W),
			"y":    frac(r.Y-display.Y, display.H),
			"w":    frac(r.W, display.W),
			"h":    frac(r.H, display.H),
		})
	}
	return out
}
