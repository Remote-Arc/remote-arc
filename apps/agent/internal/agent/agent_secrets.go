package agent

import (
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/vault"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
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
func (a *Agent) callSecret(tool string, args map[string]any) (any, error) {
	if !a.secretsReady() {
		return nil, errors.New("One-time secrets need terminal mode on this device, where start_process can use them.")
	}
	handle, e := protocol.String(args, "handle")
	if e != nil {
		return nil, e
	}
	epk, iv, ciphertext := protocol.OptionalString(args, "epk"), protocol.OptionalString(args, "iv"), protocol.OptionalString(args, "ciphertext")
	switch tool {
	case "secret_prepare":
		key, e := a.Core.Secrets.Prepare(handle)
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
