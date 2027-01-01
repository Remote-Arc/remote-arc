package agent

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/browserrunner"
	"slices"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/systempower"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/vault"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/secrets"
)

func secretAgent(t *testing.T, mode string) *Agent {
	t.Helper()
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	// CI Macs have no unlocked login Keychain for the remembered-secrets key.
	t.Setenv("REMOTEARC_VAULT_STORE", "file")
	cfg := config.Config{DeviceID: "fixture", DeviceToken: "token", Origin: "https://example.invalid", Mode: mode}
	if e := config.Save(cfg); e != nil {
		t.Fatal(e)
	}
	a := New(cfg, "test", false, nil)
	t.Cleanup(func() { a.Browser.Close(); a.Core.Close() })
	return a
}

// The Relay prepares a key on the device, the user's browser encrypts to it,
// and the Relay forwards only ciphertext; start_process then takes the value.
func TestSecretPrepareDeliverThroughDispatch(t *testing.T) {
	a := secretAgent(t, "managed")
	hello := a.hello(context.Background())
	if !slices.Contains(hello["tools"].([]string), "secret_deliver") || !slices.Contains(hello["capabilities"].([]string), "one_time_secret_v1") {
		t.Fatal("a terminal-mode Agent advertises one-time secrets")
	}
	const handle = "sec_eeeeeeeeeeeeeeeeeeeeeeee"
	out, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: map[string]any{"handle": handle}})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(out.(map[string]any)["public_key"].(string))
	pub, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	eph, _ := ecdh.P256().GenerateKey(rand.Reader)
	shared, _ := eph.ECDH(pub)
	key, _ := hkdf.Key(sha256.New, shared, nil, secrets.Info(handle), 32)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	iv := make([]byte, 12)
	rand.Read(iv)
	enc := base64.RawURLEncoding.EncodeToString
	args := map[string]any{"handle": handle, "epk": enc(eph.PublicKey().Bytes()), "iv": enc(iv), "ciphertext": enc(gcm.Seal(nil, iv, []byte("api-key-value"), []byte(handle)))}
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_deliver", Arguments: args}); err != nil {
		t.Fatal(err)
	}
	if v, err := a.Core.Secrets.Take(handle); err != nil || v != "api-key-value" {
		t.Fatalf("got %q %v", v, err)
	}
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: map[string]any{}}); err == nil {
		t.Fatal("handle is required")
	}
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_deliver", Arguments: map[string]any{"handle": handle}}); err == nil {
		t.Fatal("an unknown or used request cannot be delivered")
	}
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: map[string]any{"handle": "bad"}}); err == nil {
		t.Fatal("handles are checked")
	}
}

func TestSecretsFollowTerminalMode(t *testing.T) {
	a := secretAgent(t, "safe")
	if slices.Contains(a.hello(context.Background())["tools"].([]string), "secret_prepare") {
		t.Fatal("a mode without start_process does not advertise one-time secrets")
	}
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: map[string]any{"handle": "sec_ffffffffffffffffffffffff"}}); err == nil || !strings.Contains(err.Error(), "terminal mode") {
		t.Fatalf("got %v", err)
	}
}

// desktop_unlock, which carries a password with the call, is the owner's
// alone: a call without the Relay's ownerUnlock mark (every AI's call) is
// refused before any key is made. An AI unlocks only with desktop_act and a
// secret the owner entered for it (TestUnlockSecretsAreReserved).
func TestDesktopUnlockIsTheOwnersAlone(t *testing.T) {
	a := plainDesktopAgent(t)
	const handle = "sec_ffffffffffffffffffffffff"
	args := map[string]any{"handle": handle, "action": "prepare"}
	_, err := a.desktopCall(context.Background(), "desktop_unlock", args, protocol.Policy{DesktopControlEnabled: true}, 0)
	if err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNLOCK_OWNER_ONLY") {
		t.Fatalf("an AI's call must be refused, got %v", err)
	}
	if _, err := a.Core.Secrets.Prepare(handle); err != nil {
		t.Fatalf("the refused call must not have prepared a key: %v", err)
	}
	// Locking from Live Desktop goes the same way; an AI locks with desktop_act.
	if _, err := a.desktopCall(context.Background(), "desktop_unlock", map[string]any{"action": "lock"}, protocol.Policy{DesktopControlEnabled: true}, 0); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNLOCK_OWNER_ONLY") {
		t.Fatalf("an AI's lock through the owner's tool must be refused, got %v", err)
	}
	// The owner's call still needs a computer that can type into its lock
	// screen, which this one, with a screen to see, is not. The route is also
	// listed where the computer offers Restart or Shut down
	// (TestHelloOffersPowerWhereTheComputerDoes), so here it offers neither,
	// whatever this test host would.
	usePower(t, systempower.Offer{})
	if slices.Contains(a.hello(context.Background())["tools"].([]string), "desktop_unlock") {
		t.Fatal("desktop_unlock is listed only where the screen can be unlocked")
	}
	_, err = a.desktopCall(context.Background(), "desktop_unlock", map[string]any{"handle": "sec_gggggggggggggggggggggggg", "action": "prepare"}, protocol.Policy{OwnerUnlock: true}, 0)
	if err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNSUPPORTED") {
		t.Fatalf("got %v", err)
	}
}

// A secret for unlocking (request_secret use=unlock) is prepared only where
// this user's lock screen can be unlocked, and an AI's unlock takes only such
// a secret: never one entered for a command, never a password.
func TestUnlockSecretsAreReserved(t *testing.T) {
	a := secretAgent(t, "managed")
	const handle = "sec_iiiiiiiiiiiiiiiiiiiiiiii"
	unlock := map[string]any{"handle": handle, "use": "desktop_unlock"}
	if !a.Desktop.Unlockable() {
		_, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: unlock})
		if err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNSUPPORTED") {
			t.Fatalf("got %v", err)
		}
	}
	other := map[string]any{"handle": handle, "use": "anything"}
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: other}); err == nil || !strings.HasPrefix(err.Error(), "SECRET_UNSUPPORTED") {
		t.Fatalf("got %v", err)
	}
	// A secret entered for a command is never typed into the lock screen.
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: map[string]any{"handle": handle}}); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{handle, "correct horse"} {
		if _, err := a.takeUnlockSecret(value); err == nil {
			t.Fatalf("%q must not unlock", value)
		}
	}
	if _, err := a.takeUnlockSecret("correct horse"); !strings.HasPrefix(err.Error(), "DESKTOP_INVALID_REQUEST") {
		t.Fatalf("a password is refused as such, got %v", err)
	}
	if _, err := a.Core.Secrets.PrepareFor(handle, desktop.UnlockUse); err == nil {
		t.Fatal("the command's secret is still waiting, untouched")
	}
	// Reserved for unlocking, start_process cannot read it.
	const reserved = "sec_jjjjjjjjjjjjjjjjjjjjjjjj"
	if _, err := a.Core.Secrets.PrepareFor(reserved, desktop.UnlockUse); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Core.Secrets.Take(reserved); err == nil || !strings.HasPrefix(err.Error(), "SECRET_RESERVED") {
		t.Fatalf("got %v", err)
	}
}

// A sign-in card's value is kept for its task's form alone: no card opens
// for a task that is not here, a command cannot read one, and an ordinary
// secret never reaches a sign-in form.
func TestSignInSecretsAreReserved(t *testing.T) {
	a := secretAgent(t, "managed")
	const handle = "sec_kkkkkkkkkkkkkkkkkkkkkkkk"
	card := map[string]any{"handle": handle, "use": browserrunner.SignInUse, "session_id": "nobody", "site": "https://mail.example.com", "part": "password"}
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: card}); err == nil || !strings.HasPrefix(err.Error(), "SIGN_IN_UNAVAILABLE") {
		t.Fatalf("got %v", err)
	}
	if !slices.Contains(a.hello(context.Background())["capabilities"].([]string), "browser_sign_in_card_v1") {
		t.Fatal("the Agent does not say it fills sign-in cards")
	}
	if _, err := a.Core.Secrets.PrepareFor(handle, browserrunner.SignInUse); err != nil {
		t.Fatalf("a refused card left its handle prepared: %v", err)
	}
	if _, err := a.Core.Secrets.Take(handle); err == nil || !strings.HasPrefix(err.Error(), "SECRET_RESERVED") {
		t.Fatalf("a command read a sign-in: %v", err)
	}
	const ordinary = "sec_llllllllllllllllllllllll"
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: map[string]any{"handle": ordinary}}); err != nil {
		t.Fatal(err)
	}
	if err := a.Browser.SignIn(context.Background(), ordinary, `{"username":"a","password":"b"}`); err == nil || !strings.HasPrefix(err.Error(), "SECRET_NOT_FOUND") {
		t.Fatalf("an ordinary secret reached a sign-in form: %v", err)
	}
	if _, err := a.Core.Secrets.TakeFor(ordinary, browserrunner.SignInUse); err == nil || !strings.HasPrefix(err.Error(), "SECRET_RESERVED") {
		t.Fatalf("got %v", err)
	}
}

// A value the user chose to remember is sealed to this computer's long-term
// key, which secret_prepare reports; secret_restore opens it for one request.
func TestRememberedSecretRestoresThroughDispatch(t *testing.T) {
	a := secretAgent(t, "managed")
	hello := a.hello(context.Background())
	if !slices.Contains(hello["tools"].([]string), "secret_restore") || !slices.Contains(hello["capabilities"].([]string), "remembered_secret_v1") {
		t.Fatal("a terminal-mode Agent advertises remembered secrets")
	}
	prepare := func(handle string) map[string]any {
		t.Helper()
		out, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_prepare", Arguments: map[string]any{"handle": handle}})
		if err != nil {
			t.Fatal(err)
		}
		return out.(map[string]any)
	}
	first := prepare("sec_gggggggggggggggggggggggg")
	again := prepare("sec_hhhhhhhhhhhhhhhhhhhhhhhh")
	if first["vault_key"] == nil || first["vault_key"] != again["vault_key"] || first["vault_key"] == first["public_key"] {
		t.Fatalf("one long-term key, apart from each request's own: %v %v", first, again)
	}
	raw, _ := base64.RawURLEncoding.DecodeString(first["vault_key"].(string))
	pub, err := ecdh.P256().NewPublicKey(raw)
	if err != nil {
		t.Fatal(err)
	}
	const id = "rms_kkkkkkkkkkkkkkkkkkkkkkkk"
	eph, _ := ecdh.P256().GenerateKey(rand.Reader)
	shared, _ := eph.ECDH(pub)
	key, _ := hkdf.Key(sha256.New, shared, nil, secrets.RememberedInfo(id), 32)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	iv := make([]byte, 12)
	rand.Read(iv)
	enc := base64.RawURLEncoding.EncodeToString
	sealed := map[string]any{"id": id, "epk": enc(eph.PublicKey().Bytes()), "iv": enc(iv), "ciphertext": enc(gcm.Seal(nil, iv, []byte("remembered-key"), []byte(id)))}
	for _, handle := range []string{"sec_gggggggggggggggggggggggg", "sec_hhhhhhhhhhhhhhhhhhhhhhhh"} {
		args := map[string]any{"handle": handle}
		for k, v := range sealed {
			args[k] = v
		}
		if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_restore", Arguments: args}); err != nil {
			t.Fatal(err)
		}
		if v, err := a.Core.Secrets.Take(handle); err != nil || v != "remembered-key" {
			t.Fatalf("got %q %v", v, err)
		}
	}
	// A key that cannot be read now is not a reason to forget the value.
	secretKey = func() (*ecdh.PrivateKey, error) { return nil, errors.New("the Keychain is locked") }
	t.Cleanup(func() { secretKey = vault.SecretKey })
	locked := prepare("sec_mmmmmmmmmmmmmmmmmmmmmmmm")
	if _, ok := locked["vault_key"]; ok {
		t.Fatal("no key to report while it cannot be read")
	}
	args := map[string]any{"handle": "sec_mmmmmmmmmmmmmmmmmmmmmmmm"}
	for k, v := range sealed {
		args[k] = v
	}
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "secret_restore", Arguments: args}); err == nil || !strings.HasPrefix(err.Error(), "SECRET_KEY_UNAVAILABLE") {
		t.Fatalf("got %v", err)
	}
}
