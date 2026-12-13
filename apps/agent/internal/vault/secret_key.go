package vault

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// This computer's long-term key for remembered secrets. When the user
// chooses to remember a value an AI asked for, their browser or phone
// encrypts it to this key's public half; the Relay keeps only that
// ciphertext, and only this computer can open it. The private half is
// protected like a saved sign-in: the login Keychain on macOS, DPAPI on
// Windows, a file only this user can read elsewhere.

// secretKeyName names the protected key. It is not a valid entry name, so
// it never meets a saved sign-in in the Keychain.
const secretKeyName = "~remembered-secrets-key"

type secretKeyFile struct {
	Version   int    `json:"version"`
	PublicKey string `json:"public_key"`
	Sealed    string `json:"sealed"`
	Created   string `json:"created_at"`
}

var (
	keyMu     sync.Mutex
	keyPath   string
	cachedKey *ecdh.PrivateKey
)

func secretKeyPath() string { return filepath.Join(config.Dir(), "secret-key.json") }

// SecretKey returns this computer's key for remembered secrets, making it
// the first time. A key that was made but cannot be read now (a locked
// Keychain, a damaged file) is an error, never a reason to make a new one:
// values remembered with it come back once it can be read again.
func SecretKey() (*ecdh.PrivateKey, error) {
	keyMu.Lock()
	defer keyMu.Unlock()
	path := secretKeyPath()
	if cachedKey != nil && keyPath == path {
		return cachedKey, nil
	}
	b, e := os.ReadFile(path)
	var key *ecdh.PrivateKey
	switch {
	case errors.Is(e, os.ErrNotExist):
		key, e = makeSecretKey(path)
	case e == nil:
		key, e = readSecretKey(b)
	}
	if e != nil {
		return nil, e
	}
	keyPath, cachedKey = path, key
	return key, nil
}

func makeSecretKey(path string) (*ecdh.PrivateKey, error) {
	key, e := ecdh.P256().GenerateKey(rand.Reader)
	if e != nil {
		return nil, e
	}
	// Kept as text: the Keychain stores a password, not arbitrary bytes.
	secret := []byte(base64.RawURLEncoding.EncodeToString(key.Bytes()))
	sealed := fileSeal(secret)
	if !fileStore() {
		if sealed, e = seal(secretKeyName, secret); e != nil {
			return nil, fmt.Errorf("could not protect the key for remembered secrets: %w", e)
		}
	}
	b, e := json.MarshalIndent(secretKeyFile{
		Version:   1,
		PublicKey: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()),
		Sealed:    sealed,
		Created:   time.Now().UTC().Format(time.RFC3339),
	}, "", "  ")
	if e != nil {
		return nil, e
	}
	if e := config.DurableWrite(path, b, 0600); e != nil {
		return nil, e
	}
	return key, nil
}

func readSecretKey(b []byte) (*ecdh.PrivateKey, error) {
	var f secretKeyFile
	if e := json.Unmarshal(b, &f); e != nil || f.Version != 1 || f.Sealed == "" {
		return nil, errors.New("the key for remembered secrets is unreadable")
	}
	var raw []byte
	var e error
	if strings.HasPrefix(f.Sealed, "file:") {
		raw, e = fileOpen(f.Sealed)
	} else {
		raw, e = open(secretKeyName, f.Sealed)
	}
	if e != nil {
		return nil, fmt.Errorf("could not read the key for remembered secrets: %w", e)
	}
	if raw, e = base64.RawURLEncoding.DecodeString(string(raw)); e != nil {
		return nil, errors.New("the key for remembered secrets is unreadable")
	}
	key, e := ecdh.P256().NewPrivateKey(raw)
	if e != nil || base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()) != f.PublicKey {
		return nil, errors.New("the key for remembered secrets is unreadable")
	}
	return key, nil
}
