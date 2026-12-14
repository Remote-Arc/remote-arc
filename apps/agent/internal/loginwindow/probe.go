//go:build darwin && loginwindowprobe

package loginwindow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/user"
	"strconv"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/mackeys"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/screensharing"
)

// A probe build (go build -tags loginwindowprobe) is for checking a real Mac
// while this helper is developed: it installs an app signed ad hoc, lists
// the login window's accessibility elements (names and roles, never a
// field's value) and presses a navigation key. Release builds have none of it.

const allowUnsigned = true

const (
	opAX       = "probe_ax"
	opKey      = "probe_key"
	opPassword = "probe_password"
)

// probeKeys are the keys a probe may press: they move around the login
// window and type nothing.
var probeKeys = map[int]bool{
	mackeys.KeyReturn: true, mackeys.KeyTab: true, mackeys.KeyEscape: true,
	123: true, 124: true, 125: true, 126: true, // arrows
}

var extraOps = func(_ context.Context, b backend, req Request) (Response, bool) {
	switch req.Op {
	case opAX:
		if !b.AtLoginWindow() {
			return refuse(ErrNotAtLoginWindow, "someone is signed in at the screen"), true
		}
		nodes, trusted, err := dumpLoginWindow()
		body, _ := json.Marshal(map[string]any{"trusted": trusted, "nodes": nodes, "error": fmt.Sprint(err)})
		return Response{OK: true, Message: string(body)}, true
	case opPassword:
		// Types the owner's password into the field that has focus, without
		// choosing an account: only after a picture showed the owner's field.
		if req.Password == "" || !b.AtLoginWindow() {
			return refuse(ErrNotAtLoginWindow, "no password, or someone is signed in"), true
		}
		if err := enterPassword(req.Password); err != nil {
			return refuse(ErrSignInFailed, err.Error()), true
		}
		return Response{OK: true}, true
	case opKey:
		code, err := strconv.Atoi(req.Password)
		if err != nil || !probeKeys[code] {
			return refuse(ErrBadRequest, "not a navigation key"), true
		}
		if !b.AtLoginWindow() {
			return refuse(ErrNotAtLoginWindow, "someone is signed in at the screen"), true
		}
		if err := mackeys.Load(); err != nil {
			return refuse(ErrSignInFailed, err.Error()), true
		}
		if err := mackeys.Key(uint16(code), 0, nil); err != nil {
			return refuse(ErrSignInFailed, err.Error()), true
		}
		return Response{OK: true}, true
	}
	return Response{}, false
}

var probeCommand = func(ctx context.Context, c *Client, args []string, out io.Writer) (bool, error) {
	if len(args) < 2 || args[0] != "probe" {
		return false, nil
	}
	switch args[1] {
	case "ax":
		resp, err := c.call(ctx, Request{Op: opAX}, c.Timeout)
		if err != nil {
			return true, err
		}
		_, err = fmt.Fprintln(out, resp.Message)
		return true, err
	case "localax":
		// Reads the login window from this (signed-in) session.
		useFocusedApp = false
		nodes, trusted, dumpErr := dumpLoginWindow()
		body, _ := json.Marshal(map[string]any{"trusted": trusted, "nodes": nodes, "error": fmt.Sprint(dumpErr)})
		_, err := fmt.Fprintln(out, string(body))
		return true, err
	case "password":
		password, err := readPassword(os.Stdin)
		if err != nil {
			return true, err
		}
		// This account's own lock screen: the Agent's own unlock, which
		// types nothing unless that lock screen is what shows.
		wasLocked, err := desktop.New().Unlock(ctx, password)
		if wasLocked || err == nil {
			if err == nil && wasLocked {
				_, _ = fmt.Fprintln(out, "Unlocked this account's screen.")
			}
			return true, err
		}
		// Otherwise the login window, from this session: only SecurityAgent
		// and root's loginwindow are searched.
		if !(macBackend{}).AtLoginWindow() {
			return true, errors.New("someone is signed in at the screen")
		}
		useFocusedApp = false
		return true, enterPassword(password)
	case "vnc":
		// Types the password and Return at the login window through this
		// Mac's Screen Sharing, signed in as this account.
		password, err := readPassword(os.Stdin)
		if err != nil {
			return true, err
		}
		if !(macBackend{}).AtLoginWindow() {
			return true, errors.New("someone is signed in at the screen")
		}
		account, err := user.Current()
		if err != nil {
			return true, err
		}
		if len(args) < 3 || args[2] != "clear" {
			return true, screensharing.SignIn(ctx, screensharing.Addr, account.Username, password)
		}
		// "vnc clear" first empties a field an earlier try may have filled.
		if !screensharing.CanType(password) {
			return true, screensharing.ErrUnsupported
		}
		session, err := screensharing.Dial(ctx, screensharing.Addr, account.Username, password)
		if err != nil {
			return true, err
		}
		defer session.Close()
		if err := session.Erase(64); err != nil {
			return true, err
		}
		if err := session.Type(password); err != nil {
			return true, err
		}
		return true, session.Press(screensharing.KeyReturn)
	case "key":
		if len(args) != 3 {
			return true, errors.New("give a key code")
		}
		_, err := c.call(ctx, Request{Op: opKey, Password: args[2]}, c.Timeout)
		return true, err
	}
	return true, fmt.Errorf("unknown probe %q", args[1])
}
