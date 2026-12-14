package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"testing"
)

const rememberedID = "rms_abcdefghijklmnopqrstuvwx"

// sealRemembered does what the browser or phone does when the user ticks
// "remember": encrypt to the computer's long-term key, bound to the id.
func sealRemembered(t *testing.T, pub *ecdh.PublicKey, id, value string) (string, string, string) {
	t.Helper()
	return sealRememberedFor(t, pub, id, "", value)
}

// sealRememberedFor is sealRemembered for a value remembered for one use,
// such as the computer's password.
func sealRememberedFor(t *testing.T, pub *ecdh.PublicKey, id, use, value string) (string, string, string) {
	t.Helper()
	eph, _ := ecdh.P256().GenerateKey(rand.Reader)
	shared, _ := eph.ECDH(pub)
	key, _ := hkdf.Key(sha256.New, shared, nil, RememberedInfoFor(id, use), 32)
	block, _ := aes.NewCipher(key)
	gcm, _ := cipher.NewGCM(block)
	iv := make([]byte, 12)
	rand.Read(iv)
	enc := base64.RawURLEncoding.EncodeToString
	return enc(eph.PublicKey().Bytes()), enc(iv), enc(gcm.Seal(nil, iv, []byte(value), []byte(id)))
}

func TestRestoreAnswersAPreparedRequestOnce(t *testing.T) {
	long, _ := ecdh.P256().GenerateKey(rand.Reader)
	epk, iv, ct := sealRemembered(t, long.PublicKey(), rememberedID, "sk-remembered-42")
	s := New()
	if err := s.Restore(handle, long, rememberedID, epk, iv, ct); err == nil || !strings.HasPrefix(err.Error(), "SECRET_NOT_FOUND") {
		t.Fatalf("a request must be prepared first, got %v", err)
	}
	if _, err := s.Prepare(handle); err != nil {
		t.Fatal(err)
	}
	if err := s.Restore(handle, long, rememberedID, epk, iv, ct); err != nil {
		t.Fatal(err)
	}
	if err := s.Restore(handle, long, rememberedID, epk, iv, ct); err == nil {
		t.Fatal("a request is answered once")
	}
	if v, err := s.Take(handle); err != nil || v != "sk-remembered-42" {
		t.Fatalf("got %q %v", v, err)
	}
	// The same remembered blob answers the next request too: it is kept by
	// the Relay, sealed to a key that stays on this computer.
	next := "sec_cccccccccccccccccccccccc"
	s.Prepare(next)
	if err := s.Restore(next, long, rememberedID, epk, iv, ct); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Take(next); v != "sk-remembered-42" {
		t.Fatalf("got %q", v)
	}
}

func TestRestoreRefusesOtherKeysIdsAndOneTimeBlobs(t *testing.T) {
	long, _ := ecdh.P256().GenerateKey(rand.Reader)
	other, _ := ecdh.P256().GenerateKey(rand.Reader)
	s := New()
	cases := map[string]func() (string, *ecdh.PrivateKey, string, string, string){
		"sealed to another computer's key": func() (string, *ecdh.PrivateKey, string, string, string) {
			epk, iv, ct := sealRemembered(t, other.PublicKey(), rememberedID, "v")
			return rememberedID, long, epk, iv, ct
		},
		"moved to another id": func() (string, *ecdh.PrivateKey, string, string, string) {
			epk, iv, ct := sealRemembered(t, long.PublicKey(), "rms_zzzzzzzzzzzzzzzzzzzzzzzz", "v")
			return rememberedID, long, epk, iv, ct
		},
		"a one-time blob for this handle": func() (string, *ecdh.PrivateKey, string, string, string) {
			epk, iv, ct := seal(t, base64.RawURLEncoding.EncodeToString(long.PublicKey().Bytes()), handle, "v")
			return rememberedID, long, epk, iv, ct
		},
	}
	for name, build := range cases {
		s.Prepare(handle)
		id, key, epk, iv, ct := build()
		if err := s.Restore(handle, key, id, epk, iv, ct); err == nil || !strings.HasPrefix(err.Error(), "SECRET_UNREADABLE") {
			t.Fatalf("%s: got %v", name, err)
		}
		if _, err := s.Take(handle); err == nil {
			t.Fatalf("%s: a failed restore leaves nothing to take", name)
		}
	}
	s.Prepare(handle)
	epk, iv, ct := sealRemembered(t, long.PublicKey(), rememberedID, "v")
	if err := s.Restore(handle, nil, rememberedID, epk, iv, ct); err == nil {
		t.Fatal("no key, no restore")
	}
	if err := s.Restore(handle, long, "rms_bad", epk, iv, ct); err == nil {
		t.Fatal("ids are checked")
	}
}

// A password remembered for unlocking opens only into a request prepared for
// unlocking, where no command can read it; an ordinary remembered value
// never opens into one, so it is never tried as the password.
func TestRememberedValuesKeepTheirUse(t *testing.T) {
	long, _ := ecdh.P256().GenerateKey(rand.Reader)
	const unlock = "desktop_unlock"
	if RememberedInfoFor(rememberedID, "") != RememberedInfo(rememberedID) || RememberedInfoFor(rememberedID, unlock) == RememberedInfo(rememberedID) {
		t.Fatal("an ordinary value keeps the info browsers already use; a reserved one gets its own")
	}
	password := func() (string, string, string) {
		return sealRememberedFor(t, long.PublicKey(), rememberedID, unlock, "hunter2")
	}
	ordinary := func() (string, string, string) { return sealRemembered(t, long.PublicKey(), rememberedID, "sk-42") }
	s := New()
	cases := []struct {
		name string
		use  string
		blob func() (string, string, string)
		want string
	}{
		{"a remembered password into an ordinary request", "", password, ""},
		{"an ordinary value into an unlock request", unlock, ordinary, ""},
		{"a remembered password into an unlock request", unlock, password, "hunter2"},
		{"an ordinary value into an ordinary request", "", ordinary, "sk-42"},
	}
	for _, c := range cases {
		if _, err := s.PrepareFor(handle, c.use); err != nil {
			t.Fatal(err)
		}
		epk, iv, ct := c.blob()
		err := s.Restore(handle, long, rememberedID, epk, iv, ct)
		if c.want == "" {
			if err == nil || !strings.HasPrefix(err.Error(), "SECRET_UNREADABLE") {
				t.Fatalf("%s: got %v", c.name, err)
			}
			if _, err := s.TakeFor(handle, c.use); err == nil {
				t.Fatalf("%s: nothing is left to take", c.name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if c.use != "" {
			if _, err := s.Take(handle); err == nil || !strings.HasPrefix(err.Error(), "SECRET_RESERVED") {
				t.Fatalf("%s: a command cannot read it, got %v", c.name, err)
			}
		}
		if v, err := s.TakeFor(handle, c.use); err != nil || v != c.want {
			t.Fatalf("%s: got %q %v", c.name, v, err)
		}
	}
}
