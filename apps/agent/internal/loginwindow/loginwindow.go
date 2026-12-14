// Package loginwindow lets the owner see and sign in at a Mac's login window
// from Live Desktop, which the Agent cannot do itself: it runs in the owner's
// own session, and while the login window is on the screen that session is
// in the background, with no screen to capture or type into.
//
// A small helper does it instead. `sudo remotelink login-window install`
// copies the signed Agent app to a folder only root can change and installs
// a LaunchAgent that macOS starts as root inside the login window's own
// session (LimitLoadToSessionType LoginWindow), the way remote desktop
// products reach the login screen. It serves each account it was installed
// for (several people can share a Mac): for each, it listens on a Unix
// socket only that account may connect to, and offers it two things, each
// only while the login window is on the screen (nobody is signed in at it):
//
//   - a picture of the main display, which the owner's Agent sends to Live
//     Desktop like any other frame;
//   - signing in as that account: it selects that account and types the
//     password its owner sealed for that one unlock (desktop_unlock), which
//     their Agent opened and hands over the socket.
//
// An account's socket signs in only as that account, never as anyone else;
// the helper never types anything but that password and never captures a
// signed-in session: another person's session is never shown, as before.
// See docs/live-computer.md.
package loginwindow

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
)

// Where the helper lives. Every path is in a folder only root can change.
const (
	Label      = "app.remotearc.loginwindow"
	Home       = "/Library/Application Support/RemoteArc/LoginWindow"
	ConfigPath = Home + "/config.json"
	PlistPath  = "/Library/LaunchAgents/" + Label + ".plist"
	RunDir     = "/var/run/remotearc"
	LogPath    = "/Library/Logs/RemoteArc/login-window.log"
	// Protocol is the helper's protocol version, in hello. An Agent uses a
	// helper of the same version; an older one is installed again.
	Protocol = 1
)

// Operations on the socket.
const (
	OpHello  = "hello"
	OpFrame  = "frame"
	OpSignIn = "sign_in"
	OpUpdate = "update"
)

// Why the helper did not do what it was asked.
const (
	ErrNotAtLoginWindow = "NOT_AT_LOGIN_WINDOW"
	ErrCaptureFailed    = "CAPTURE_FAILED"
	ErrSignInFailed     = "SIGN_IN_FAILED"
	ErrBadRequest       = "BAD_REQUEST"
	ErrUpdateFailed     = "UPDATE_FAILED"
)

// maxMessage bounds one message: a 6K display's picture fits.
const maxMessage = 64 << 20

// Request is one operation. Password is set only for OpSignIn, App only
// for OpUpdate.
type Request struct {
	Op       string `json:"op"`
	Password string `json:"password,omitempty"`
	App      string `json:"app,omitempty"`
}

// Response answers one Request. PNG is the picture for OpFrame.
type Response struct {
	OK       bool   `json:"ok"`
	Code     string `json:"code,omitempty"`
	Message  string `json:"message,omitempty"`
	Protocol int    `json:"protocol,omitempty"`
	PNG      []byte `json:"png,omitempty"`
}

// Error is a helper's refusal, with its code.
type Error struct{ Code, Message string }

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// SocketFor is the socket the helper listens on for the account uid. Only
// that account may connect to it.
func SocketFor(uid int) string {
	return RunDir + "/login-window-" + strconv.Itoa(uid) + ".sock"
}

// maxOwners bounds the accounts one helper serves, and so its sockets.
const maxOwners = 32

// Config is written at install: the accounts the helper serves. Each
// install adds the account it ran for; uninstall takes it away.
type Config struct {
	OwnerUIDs []int `json:"owner_uids"`
}

// Owners are the ordinary accounts the helper serves, each once, in order.
func (c Config) Owners() []int {
	var owners []int
	for _, uid := range c.OwnerUIDs {
		if uid >= 500 && !slices.Contains(owners, uid) {
			owners = append(owners, uid)
		}
	}
	slices.Sort(owners)
	return owners
}

// Serves says whether the helper serves the account uid.
func (c Config) Serves(uid int) bool { return uid >= 500 && slices.Contains(c.Owners(), uid) }

// With is the Config that also serves uid; Without, the one that no longer
// does.
func (c Config) With(uid int) Config {
	return Config{OwnerUIDs: append(c.Owners(), uid)}.normal()
}

func (c Config) Without(uid int) Config {
	return Config{OwnerUIDs: slices.DeleteFunc(c.Owners(), func(owner int) bool { return owner == uid })}
}

func (c Config) normal() Config { return Config{OwnerUIDs: c.Owners()} }

// JSON is the Config's file.
func (c Config) JSON() []byte {
	data, _ := json.Marshal(c.normal())
	return append(data, '\n')
}

// ParseConfig reads a Config, refusing root, system accounts and a list
// with no ordinary account or more than maxOwners.
func ParseConfig(data []byte) (Config, error) {
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return c, fmt.Errorf("the login window helper's settings are unreadable: %v", err)
	}
	if slices.ContainsFunc(c.OwnerUIDs, func(uid int) bool { return uid < 500 }) {
		return c, errors.New("the login window helper's settings name an account that is not an ordinary one")
	}
	switch owners := c.Owners(); {
	case len(owners) == 0:
		return c, errors.New("the login window helper's settings name no ordinary account")
	case len(owners) > maxOwners:
		return c, fmt.Errorf("the login window helper serves at most %d accounts", maxOwners)
	}
	return c.normal(), nil
}

// write sends one length-prefixed JSON message.
func write(w io.Writer, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(body) > maxMessage {
		return errors.New("message too large")
	}
	var size [4]byte
	binary.BigEndian.PutUint32(size[:], uint32(len(body)))
	if _, err := w.Write(size[:]); err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}

// read reads one length-prefixed JSON message into v.
func read(r io.Reader, v any) error {
	var size [4]byte
	if _, err := io.ReadFull(r, size[:]); err != nil {
		return err
	}
	n := binary.BigEndian.Uint32(size[:])
	if n > maxMessage {
		return errors.New("message too large")
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return err
	}
	defer clear(body) // a sign-in request carries the password
	return json.Unmarshal(body, v)
}

// Plist is the LaunchAgent macOS starts as root in each login window session.
func Plist(program string) string {
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>` + Label + `</string>
  <key>LimitLoadToSessionType</key>
  <array>
    <string>LoginWindow</string>
  </array>
  <key>ProgramArguments</key>
  <array>
    <string>` + escapeXML(program) + `</string>
    <string>login-window</string>
    <string>serve</string>
  </array>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <true/>
  <key>ThrottleInterval</key>
  <integer>5</integer>
  <key>StandardErrorPath</key>
  <string>` + LogPath + `</string>
</dict>
</plist>
`
}

func escapeXML(s string) string {
	out := []byte{}
	for _, r := range []byte(s) {
		switch r {
		case '&':
			out = append(out, "&amp;"...)
		case '<':
			out = append(out, "&lt;"...)
		case '>':
			out = append(out, "&gt;"...)
		default:
			out = append(out, r)
		}
	}
	return string(out)
}

// ConfigJSON is the Config file for the accounts owners.
func ConfigJSON(owners ...int) []byte { return Config{OwnerUIDs: owners}.JSON() }
