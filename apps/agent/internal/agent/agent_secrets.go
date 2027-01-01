package agent

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/browserrunner"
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
			return nil, errors.New("DESKTOP_UNSUPPORTED: this computer cannot be unlocked from RemoteArc. Ask the owner to unlock it at the computer.")
		}
	case use == browserrunner.SignInUse:
		if a.Browser == nil {
			return nil, errors.New("SIGN_IN_UNAVAILABLE: browser tasks are not on for this computer.")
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
		// A sign-in card's value goes only into its task's form on its site.
		account := false
		if use == browserrunner.SignInUse {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			var e error
			account, e = a.Browser.PrepareSignIn(ctx, handle, protocol.OptionalString(args, "session_id"), protocol.OptionalString(args, "site"), protocol.OptionalString(args, "part"))
			cancel()
			if e != nil {
				return nil, e
			}
		}
		key, e := a.Core.Secrets.PrepareFor(handle, use)
		if e != nil {
			browserrunner.DropSignIn(handle)
			return nil, e
		}
		out := map[string]any{"handle": handle, "public_key": key}
		if use == browserrunner.SignInUse {
			// Whether the card asks for the account as well as the password,
			// and who the site belongs to.
			out["account"] = account
			if owner := browserrunner.SiteOwner(protocol.OptionalString(args, "site")); owner != "" {
				out["owner"] = owner
			}
		}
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
	if use == browserrunner.SignInUse {
		go a.signIn(a.Browser, handle)
	}
	return map[string]any{"handle": handle, "delivered": true}, nil
}

// signIn hands a sign-in card's value to its task, which types it into the
// site's form and tells the Relay how the sign-in went.
func (a *Agent) signIn(browser *browserrunner.Manager, handle string) {
	value, _ := a.Core.Secrets.TakeFor(handle, browserrunner.SignInUse)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_ = browser.SignIn(ctx, handle, value)
	value = ""
}

// takeUnlockSecret hands out, once, the password the owner entered for an
// AI's unlock: a secret prepared for desktop_unlock, never any other.
func (a *Agent) takeUnlockSecret(handle string) (string, error) {
	if !secrets.ValidHandle(handle) {
		return "", errors.New("DESKTOP_INVALID_REQUEST: secret must be a handle from request_secret with use=unlock, never a password.")
	}
	if !a.desktopUnlockReady() {
		return "", errors.New("DESKTOP_UNSUPPORTED: this computer cannot be unlocked from RemoteArc. Ask the owner to unlock it at the computer.")
	}
	return a.Core.Secrets.TakeFor(handle, desktop.UnlockUse)
}
