package vault

import (
	"bytes"
	"encoding/base64"
	"os"
	"testing"
)

func forgetCachedKey() {
	keyMu.Lock()
	keyPath, cachedKey = "", nil
	keyMu.Unlock()
}

func TestSecretKeyIsMadeOnceAndKept(t *testing.T) {
	useTestStore(t)
	t.Cleanup(forgetCachedKey)
	first, e := SecretKey()
	if e != nil {
		t.Fatal(e)
	}
	b, _ := os.ReadFile(secretKeyPath())
	if bytes.Contains(b, []byte(base64.RawURLEncoding.EncodeToString(first.Bytes()))) || bytes.Contains(b, first.Bytes()) {
		t.Fatal("the private key is stored as written, not sealed")
	}
	if fi, e := os.Stat(secretKeyPath()); e == nil && fi.Mode().Perm()&0077 != 0 && os.PathSeparator == '/' {
		t.Fatalf("key file readable by others: %v", fi.Mode())
	}
	// A restart reads the same key back, so values remembered with it still open.
	forgetCachedKey()
	again, e := SecretKey()
	if e != nil || !again.Equal(first) {
		t.Fatalf("the key changed across a restart: %v", e)
	}
	// Another home (another user on this computer) has its own key.
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	other, e := SecretKey()
	if e != nil || other.Equal(first) {
		t.Fatalf("each home has its own key: %v", e)
	}
}

func TestSecretKeyThatCannotBeReadIsNeverReplaced(t *testing.T) {
	useTestStore(t)
	t.Cleanup(forgetCachedKey)
	if _, e := SecretKey(); e != nil {
		t.Fatal(e)
	}
	for name, damage := range map[string]func([]byte) []byte{
		"not JSON": func([]byte) []byte { return []byte("{") },
		"another key's public half": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"public_key": "B`), []byte(`"public_key": "C`), 1)
		},
		"sealed elsewhere": func(b []byte) []byte {
			return bytes.Replace(b, []byte(`"sealed": "`), []byte(`"sealed": "elsewhere:`), 1)
		},
	} {
		forgetCachedKey()
		good, _ := os.ReadFile(secretKeyPath())
		bad := damage(good)
		if bytes.Equal(bad, good) {
			t.Fatalf("%s: the damage did not apply", name)
		}
		os.WriteFile(secretKeyPath(), bad, 0600)
		if _, e := SecretKey(); e == nil {
			t.Fatalf("%s: an unreadable key must be an error", name)
		}
		if now, _ := os.ReadFile(secretKeyPath()); !bytes.Equal(now, bad) {
			t.Fatalf("%s: an unreadable key was replaced", name)
		}
		os.WriteFile(secretKeyPath(), good, 0600)
	}
}
