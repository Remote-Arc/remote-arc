package agent

import (
	"context"
	"errors"
	"strings"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/systempower"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/secrets"
)

// powerControl restarts and shuts down this computer for its owner
// (internal/systempower). Tests replace it.
var powerControl = systempower.New()

// powerOffer is what the owner can do from Live Desktop's Restart computer
// and Shut down computer here, through the owner-only desktop_unlock route.
// Where it takes the owner's password (macOS, Linux), one-time secrets carry
// it; on Windows the owner only confirms.
func (a *Agent) powerOffer() systempower.Offer {
	if !a.desktopReady() {
		return systempower.Offer{}
	}
	offer := powerControl.Offer()
	if !offer.NoPassword && a.Core.Secrets == nil {
		return systempower.Offer{}
	}
	return offer
}

// isPowerAction reports whether a desktop_unlock action restarts, shuts
// down or sets the computer up to come back after a restart: prepare_restart
// and restart, prepare_shutdown and shutdown, prepare_restart_setup and
// restart_setup.
func isPowerAction(action string) bool {
	switch strings.TrimPrefix(action, "prepare_") {
	case "restart", "shutdown", setUpAction:
		return true
	}
	return false
}

// setUpAction sets a computer that stays offline after a restart up to come
// back by itself (systempower.SetUpper).
const setUpAction = "restart_setup"

// desktopPower restarts or shuts down for the owner. Where that takes their
// login password, it is sealed to a key made for one request, as Unlock is:
// prepare_restart and prepare_shutdown make the key, restart and shutdown
// take the password, check it once and ask the computer. Where it does not
// (offer.NoPassword), restart and shutdown come without a handle and there
// is nothing to prepare. The caller has checked policy.OwnerUnlock.
func (a *Agent) desktopPower(ctx context.Context, offer systempower.Offer, action string, args map[string]any) (any, error) {
	kind, prepare := strings.CutPrefix(action, "prepare_")
	use, offered, act := systempower.RestartUse, offer.Restart, powerControl.Restart
	switch kind {
	case "shutdown":
		use, offered, act = systempower.ShutdownUse, offer.ShutDown, powerControl.ShutDown
	case setUpAction:
		use, offered, act = systempower.SetUpUse, offer.SetUp, a.setUpComeBack
	}
	if !offered {
		if kind == setUpAction {
			return nil, errors.New(systempower.ErrUnsupported + ": this computer cannot be set up from Remote Arc to come back after a restart.")
		}
		return nil, errors.New(systempower.ErrUnsupported + ": this computer cannot " + kind + " from Remote Arc. Do it at the computer.")
	}
	if offer.NoPassword {
		if prepare || args["handle"] != nil {
			return nil, errors.New("DESKTOP_INVALID_REQUEST: this computer needs no password to " + kind + "; confirm without one.")
		}
		return a.startPower(ctx, kind, act, "")
	}
	handle, err := protocol.String(args, "handle")
	if err != nil || !secrets.ValidHandle(handle) {
		return nil, errors.New("DESKTOP_INVALID_REQUEST: handle must be a one-time secret handle.")
	}
	if prepare {
		key, err := a.Core.Secrets.PrepareFor(handle, use)
		if err != nil {
			return nil, err
		}
		return map[string]any{"handle": handle, "public_key": key}, nil
	}
	if err := a.Core.Secrets.Deliver(handle, protocol.OptionalString(args, "epk"), protocol.OptionalString(args, "iv"), protocol.OptionalString(args, "ciphertext")); err != nil {
		return nil, err
	}
	password, err := a.Core.Secrets.TakeFor(handle, use)
	if err != nil {
		return nil, err
	}
	return a.startPower(ctx, kind, act, password)
}

// startPower asks the computer to restart or shut down in a minute, or sets
// it up to come back after a restart.
func (a *Agent) startPower(ctx context.Context, kind string, act func(context.Context, string) error, password string) (any, error) {
	if err := act(ctx, password); err != nil {
		a.log("info", "Live Desktop: the owner's "+kind+" did not start")
		return nil, err
	}
	if kind == setUpAction {
		a.log("success", "Live Desktop: the owner set this computer up to come back after a restart")
		return map[string]any{"action": kind, "set_up": true}, nil
	}
	if kind == "shutdown" {
		a.log("warn", "Live Desktop: the owner is shutting this computer down in a minute")
	} else {
		a.log("warn", "Live Desktop: the owner is restarting this computer in a minute")
	}
	return map[string]any{"action": kind, "in_seconds": int(systempower.Delay.Seconds())}, nil
}

// setUpComeBack sets this computer up to come back to Remote Arc by itself
// after a restart: the computer's part with the owner's password (on a Mac,
// the login window helper and the before-login service), then background
// recovery, which that part needs and which this Agent turns on itself.
func (a *Agent) setUpComeBack(ctx context.Context, password string) error {
	setter, ok := powerControl.(systempower.SetUpper)
	if !ok {
		return errors.New(systempower.ErrUnsupported + ": this computer cannot be set up from Remote Arc to come back after a restart.")
	}
	if err := setter.SetUp(ctx, password); err != nil {
		return err
	}
	if a.backgroundOn(ctx) {
		return nil
	}
	if _, err := a.setBackground(ctx, true, false); err != nil {
		return errors.New(systempower.ErrFailed + ": the computer is set up, but background recovery did not turn on. Turn it on in the computer's settings.")
	}
	return nil
}

// setsUp reports whether a call set this computer up to come back after a
// restart, which changes what its hello offers.
func setsUp(tool string, args map[string]any) bool {
	action, _ := args["action"].(string)
	return tool == desktop.UnlockUse && action == setUpAction
}
