package agent

import (
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/vault"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/secrets"
)

// secretTools are what the Relay calls when the user is asked for a secret;
// the AI never calls them and only holds the handle.
var secretTools = []string{"secret_prepare", "secret_deliver", "secret_restore"}

// secretKey is this computer's long-term key for remembered secrets.
var secretKey func() (*ecdh.PrivateKey, error) = vault.SecretKey

// secretsReady: a one-time secret is only useful where start_process can
// take it, so the tools follow terminal mode.
func (a *Agent) secretsReady() bool {
	if a.Core == nil || a.Core.Secrets == nil {
		return false
	}
	for _, t := range a.Core.ListTools() {
		if t.Name == "start_process" {
			return true
		}
	}
	return false
}

// callSecret prepares a request, takes the value the user typed for it, or
// opens the value they remembered on this computer once they allowed it.
// A secret for unlocking (use desktop_unlock, request_secret with
// use=unlock) is reserved: only desktop_act action=unlock can take it, and
// only while this user's own screen is locked. A value remembered for
// unlocking opens only into such a request, and an ordinary one never does
// (secrets.RememberedInfoFor).
func (a *Agent) callSecret(tool string, args map[string]any) (any, error) {
	use := protocol.OptionalString(args, "use")
	switch {
	case use == desktop.UnlockUse:
		if !a.desktopUnlockReady() {
			return nil, errors.New("DESKTOP_UNSUPPORTED: this computer cannot be unlocked from Remote Arc. Ask the owner to unlock it at the computer.")
		}
	case use != "":
		return nil, errors.New("SECRET_UNSUPPORTED: this Agent does not know the secret use " + use + ".")
	case !a.secretsReady():
		return nil, errors.New("One-time secrets need terminal mode on this device, where start_process can use them.")
	}
	handle, e := protocol.String(args, "handle")
	if e != nil {
		return nil, e
	}
	epk, iv, ciphertext := protocol.OptionalString(args, "epk"), protocol.OptionalString(args, "iv"), protocol.OptionalString(args, "ciphertext")
	switch tool {
	case "secret_prepare":
		// Refused before the owner types anything when there is nothing
		// this computer can unlock.
		if use == desktop.UnlockUse {
			if e := a.Desktop.CanUnlock(); e != nil {
				return nil, e
			}
		}
		key, e := a.Core.Secrets.PrepareFor(handle, use)
		if e != nil {
			return nil, e
		}
		out := map[string]any{"handle": handle, "public_key": key}
		// What a value the user chooses to remember is sealed to. Without
		// it (a locked Keychain, no login session) they type it each time.
		if long, e := secretKey(); e == nil {
			out["vault_key"] = base64.RawURLEncoding.EncodeToString(long.PublicKey().Bytes())
		}
		return out, nil
	case "secret_restore":
		long, e := secretKey()
		if e != nil {
			// Not SECRET_UNREADABLE: the remembered value is kept for when the key can be read.
			return nil, fmt.Errorf("SECRET_KEY_UNAVAILABLE: this computer cannot read its key for remembered secrets now (%v). Ask the user to enter the value instead.", e)
		}
		if e := a.Core.Secrets.Restore(handle, long, protocol.OptionalString(args, "id"), epk, iv, ciphertext); e != nil {
			return nil, e
		}
	default:
		if e := a.Core.Secrets.Deliver(handle, epk, iv, ciphertext); e != nil {
			return nil, e
		}
	}
	return map[string]any{"handle": handle, "delivered": true}, nil
}

// takeUnlockSecret hands out, once, the password the owner entered for an
// AI's unlock: a secret prepared for desktop_unlock, never any other.
func (a *Agent) takeUnlockSecret(handle string) (string, error) {
	if !secrets.ValidHandle(handle) {
		return "", errors.New("DESKTOP_INVALID_REQUEST: secret must be a handle from request_secret with use=unlock, never a password.")
	}
	if !a.desktopUnlockReady() {
		return "", errors.New("DESKTOP_UNSUPPORTED: this computer cannot be unlocked from Remote Arc. Ask the owner to unlock it at the computer.")
	}
	return a.Core.Secrets.TakeFor(handle, desktop.UnlockUse)
}
