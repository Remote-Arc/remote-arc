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
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/systempower"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/secrets"
)

// fakePower records what the owner asked for, and the password it was given.
type fakePower struct {
	offer    systempower.Offer
	done     []string
	password string
}

func (f *fakePower) Offer() systempower.Offer { return f.offer }

func (f *fakePower) Restart(_ context.Context, password string) error {
	f.done, f.password = append(f.done, "restart"), password
	return nil
}

func (f *fakePower) ShutDown(_ context.Context, password string) error {
	f.done, f.password = append(f.done, "shutdown"), password
	return nil
}

func (f *fakePower) SetUp(_ context.Context, password string) error {
	f.done, f.password = append(f.done, "set up"), password
	return nil
}

// switchBackground is background recovery that turns on when asked, or
// fails to.
type switchBackground struct {
	on      bool
	enabled int
	fail    error
}

func (b *switchBackground) Status(context.Context) service.Status {
	return service.Status{Supported: true, Enabled: b.on, Active: b.on}
}

func (b *switchBackground) Enable(ctx context.Context) (service.Status, error) {
	b.enabled++
	if b.fail != nil {
		return service.Status{}, b.fail
	}
	b.on = true
	return b.Status(ctx), nil
}

func (b *switchBackground) Disable(context.Context) error { b.on = false; return nil }

func usePower(t *testing.T, offer systempower.Offer) *fakePower {
	t.Helper()
	f := &fakePower{offer: offer}
	saved := powerControl
	powerControl = f
	t.Cleanup(func() { powerControl = saved })
	return f
}

// sealFor encrypts value to the key a prepare action returned, as the
// owner's browser does.
func sealFor(t *testing.T, handle string, prepared any, value string) map[string]any {
	t.Helper()
	raw, _ := base64.RawURLEncoding.DecodeString(prepared.(map[string]any)["public_key"].(string))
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
	return map[string]any{"handle": handle, "epk": enc(eph.PublicKey().Bytes()), "iv": enc(iv), "ciphertext": enc(gcm.Seal(nil, iv, []byte(value), []byte(handle)))}
}

// The owner restarts and shuts down with a password sealed for that one
// action: the key is made for it, the password reaches only the power
// controller, and a password sealed for one cannot do the other.
func TestOwnerRestartsAndShutsDownWithAPasswordSealedForIt(t *testing.T) {
	a := secretAgent(t, "managed")
	f := usePower(t, systempower.Offer{Restart: true, ShutDown: true})
	ctx := context.Background()
	for _, kind := range []string{"restart", "shutdown"} {
		handle := "sec_" + strings.Repeat(map[string]string{"restart": "k", "shutdown": "m"}[kind], 24)
		prepared, err := a.desktopPower(ctx, f.offer, "prepare_"+kind, map[string]any{"handle": handle})
		if err != nil {
			t.Fatal(err)
		}
		args := sealFor(t, handle, prepared, "pw for "+kind)
		out, err := a.desktopPower(ctx, f.offer, kind, args)
		if err != nil {
			t.Fatal(err)
		}
		if got := out.(map[string]any); got["action"] != kind || got["in_seconds"] != 60 {
			t.Fatalf("got %#v", got)
		}
		if f.done[len(f.done)-1] != kind || f.password != "pw for "+kind {
			t.Fatalf("got %v %q", f.done, f.password)
		}
		if _, err := a.desktopPower(ctx, f.offer, kind, args); err == nil {
			t.Fatal("a sealed password is used once")
		}
	}
	// Sealed for restarting, it cannot shut down; and no command can read it.
	const handle = "sec_nnnnnnnnnnnnnnnnnnnnnnnn"
	prepared, err := a.desktopPower(ctx, f.offer, "prepare_restart", map[string]any{"handle": handle})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.desktopPower(ctx, f.offer, "shutdown", sealFor(t, handle, prepared, "pw")); err == nil || !strings.HasPrefix(err.Error(), "SECRET_RESERVED") {
		t.Fatalf("got %v", err)
	}
	if len(f.done) != 2 {
		t.Fatalf("nothing more may have run: %v", f.done)
	}
	const other = "sec_pppppppppppppppppppppppp"
	if _, err := a.desktopPower(ctx, f.offer, "prepare_shutdown", map[string]any{"handle": other}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Core.Secrets.Take(other); err == nil || !strings.HasPrefix(err.Error(), "SECRET_RESERVED") {
		t.Fatalf("start_process cannot read it, got %v", err)
	}
}

// What is not offered is refused before any key is made, and an AI's call,
// without the owner's mark, never reaches the power controller.
func TestPowerIsTheOwnersAndOnlyWhatIsOffered(t *testing.T) {
	a := secretAgent(t, "managed")
	f := usePower(t, systempower.Offer{ShutDown: true})
	ctx := context.Background()
	const handle = "sec_qqqqqqqqqqqqqqqqqqqqqqqq"
	if _, err := a.desktopPower(ctx, f.offer, "prepare_restart", map[string]any{"handle": handle}); err == nil || !strings.HasPrefix(err.Error(), systempower.ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
	if _, err := a.Core.Secrets.PrepareFor(handle, systempower.RestartUse); err != nil {
		t.Fatalf("the refused call must not have made a key: %v", err)
	}
	if _, err := a.desktopPower(ctx, f.offer, "prepare_shutdown", map[string]any{"handle": "correct horse"}); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_INVALID_REQUEST") {
		t.Fatalf("got %v", err)
	}
	for _, action := range []string{"prepare_restart", "restart", "prepare_shutdown", "shutdown"} {
		_, err := a.desktopCall(ctx, "desktop_unlock", map[string]any{"action": action, "handle": "sec_rrrrrrrrrrrrrrrrrrrrrrrr"}, protocol.Policy{DesktopControlEnabled: true, AllowPowerCommands: true}, 0)
		if err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNLOCK_OWNER_ONLY") {
			t.Fatalf("%s: an AI's call must be refused, got %v", action, err)
		}
	}
	if len(f.done) != 0 {
		t.Fatalf("nothing may have run: %v", f.done)
	}
	if !isPowerAction("prepare_shutdown") || isPowerAction("prepare") || isPowerAction("unlock") {
		t.Fatal("isPowerAction")
	}
}

// A computer that stays offline after a restart is set up from Live Desktop
// with a password sealed for that alone: the computer's part gets it, then
// background recovery is turned on unless it already is, and the hello is
// sent again with the new offer. A password sealed for restarting cannot
// set it up, a computer that does not offer it is never asked, and an AI's
// call never reaches it.
func TestOwnerSetsUpTheComputerToComeBackWithAPasswordSealedForIt(t *testing.T) {
	a := secretAgent(t, "managed")
	background := &switchBackground{}
	a.Background = background
	f := usePower(t, systempower.Offer{Restart: true, StaysOffline: true, SetUp: true})
	ctx := context.Background()
	setUp := func(handle, password string) (any, error) {
		t.Helper()
		prepared, err := a.desktopPower(ctx, f.offer, "prepare_restart_setup", map[string]any{"handle": handle})
		if err != nil {
			t.Fatal(err)
		}
		return a.desktopPower(ctx, f.offer, "restart_setup", sealFor(t, handle, prepared, password))
	}
	out, err := setUp("sec_ssssssssssssssssssssssss", "pw to set up")
	if err != nil {
		t.Fatal(err)
	}
	if got := out.(map[string]any); got["action"] != "restart_setup" || got["set_up"] != true {
		t.Fatalf("got %#v", got)
	}
	if len(f.done) != 1 || f.done[0] != "set up" || f.password != "pw to set up" {
		t.Fatalf("got %v %q", f.done, f.password)
	}
	if cfg := a.cfg(); background.enabled != 1 || cfg.BackgroundEnabled == nil || !*cfg.BackgroundEnabled {
		t.Fatalf("background recovery turned on: %d times, setting %v", background.enabled, cfg.BackgroundEnabled)
	}
	if !setsUp(desktop.UnlockUse, map[string]any{"action": "restart_setup"}) || setsUp(desktop.UnlockUse, map[string]any{"action": "prepare_restart_setup"}) || setsUp("desktop_act", map[string]any{"action": "restart_setup"}) {
		t.Fatal("only a set-up sends the hello again")
	}
	if _, err := setUp("sec_tttttttttttttttttttttttt", "pw"); err != nil || background.enabled != 1 {
		t.Fatalf("recovery that is on is left as it is: %v, %d", err, background.enabled)
	}

	// Recovery that will not turn on fails the set-up, saying what is done.
	background.on, background.fail = false, errors.New("launchctl refused")
	if _, err := setUp("sec_uuuuuuuuuuuuuuuuuuuuuuuu", "pw"); err == nil || !strings.HasPrefix(err.Error(), systempower.ErrFailed) || !strings.Contains(err.Error(), "background recovery") {
		t.Fatalf("got %v", err)
	}

	// Sealed for restarting, it cannot set up.
	const handle = "sec_vvvvvvvvvvvvvvvvvvvvvvvv"
	prepared, err := a.desktopPower(ctx, f.offer, "prepare_restart", map[string]any{"handle": handle})
	if err != nil {
		t.Fatal(err)
	}
	done := len(f.done)
	if _, err := a.desktopPower(ctx, f.offer, "restart_setup", sealFor(t, handle, prepared, "pw")); err == nil || !strings.HasPrefix(err.Error(), "SECRET_RESERVED") || len(f.done) != done {
		t.Fatalf("got %v", err)
	}
	// Not offered: refused before any key is made.
	plain := systempower.Offer{Restart: true, StaysOffline: true}
	const unoffered = "sec_wwwwwwwwwwwwwwwwwwwwwwww"
	if _, err := a.desktopPower(ctx, plain, "prepare_restart_setup", map[string]any{"handle": unoffered}); err == nil || !strings.HasPrefix(err.Error(), systempower.ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
	if _, err := a.Core.Secrets.PrepareFor(unoffered, systempower.SetUpUse); err != nil {
		t.Fatalf("the refused call must not have made a key: %v", err)
	}
	for _, action := range []string{"prepare_restart_setup", "restart_setup"} {
		_, err := a.desktopCall(ctx, "desktop_unlock", map[string]any{"action": action, "handle": "sec_xxxxxxxxxxxxxxxxxxxxxxxx"}, protocol.Policy{DesktopControlEnabled: true, AllowPowerCommands: true}, 0)
		if err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNLOCK_OWNER_ONLY") {
			t.Fatalf("%s: an AI's call must be refused, got %v", action, err)
		}
	}
	if len(f.done) != done {
		t.Fatalf("nothing more may have run: %v", f.done)
	}
}
