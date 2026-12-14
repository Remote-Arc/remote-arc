// Package screensharing types at the macOS login window through the Mac's
// own Screen Sharing (screensharingd, an RFB server on port 5900).
//
// Since macOS 26.6.2 the login window holds secure event input, and the
// window server drops key events that other programs post, even from root.
// Screen Sharing is the one sender it still accepts. The Agent connects to
// it on the loopback address, signs in with the owner's macOS account and
// password (Apple's RFB security type 30), and sends key events.
package screensharing

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5" //nolint:gosec // Apple's RFB type 30 derives its AES key with MD5.
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"strings"
	"time"
)

// Addr is this Mac's Screen Sharing.
const Addr = "127.0.0.1:5900"

// appleAuth is RFB security type 30: Diffie-Hellman, then the account name
// and password encrypted with AES-128.
const appleAuth = 30

// Keys (X11 keysyms).
const (
	KeyReturn    = 0xff0d
	keyBackSpace = 0xff08
	keyShift     = 0xffe1
	// fieldBytes is the room for the account name and for the password.
	fieldBytes = 64
	keyPause   = 15 * time.Millisecond
)

var (
	// ErrNoAccountSignIn: Screen Sharing is off, or does not offer signing
	// in with a macOS account.
	ErrNoAccountSignIn = errors.New("Screen Sharing on this Mac does not offer signing in with a macOS account")
	// ErrRejected: Screen Sharing refused the account name or password.
	ErrRejected = errors.New("Screen Sharing refused the account name or password")
	// ErrUnsupported: the text has a character this package cannot type.
	ErrUnsupported = errors.New("the text has a character that cannot be typed at the login window")
)

// shifted are the US keyboard's characters that need Shift.
const shifted = `~!@#$%^&*()_+{}|:"<>?`

// Session is a signed-in Screen Sharing connection.
type Session struct {
	conn net.Conn
}

// CanType reports whether every character of text can be typed.
func CanType(text string) bool {
	for _, r := range text {
		if r < 0x20 || r > 0x7e {
			return false
		}
	}
	return true
}

// Dial connects to Screen Sharing at addr and signs in as account.
func Dial(ctx context.Context, addr, account, password string) (*Session, error) {
	if account == "" || len(account) >= fieldBytes || password == "" || len(password) >= fieldBytes {
		return nil, errors.New("the account name and password must each be 1 to 63 bytes")
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoAccountSignIn, err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	}
	if err := handshake(conn, account, password); err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	// Nothing the server sends is needed; read it so it never blocks.
	go func() { _, _ = io.Copy(io.Discard, conn) }()
	return &Session{conn: conn}, nil
}

func handshake(conn net.Conn, account, password string) error {
	version := make([]byte, 12)
	if _, err := io.ReadFull(conn, version); err != nil {
		return err
	}
	if !bytes.HasPrefix(version, []byte("RFB ")) {
		return fmt.Errorf("%w: not an RFB server", ErrNoAccountSignIn)
	}
	if _, err := conn.Write([]byte("RFB 003.008\n")); err != nil {
		return err
	}
	count, err := readU8(conn)
	if err != nil {
		return err
	}
	if count == 0 {
		return fmt.Errorf("%w: %s", ErrNoAccountSignIn, readReason(conn))
	}
	types := make([]byte, count)
	if _, err := io.ReadFull(conn, types); err != nil {
		return err
	}
	if !bytes.Contains(types, []byte{appleAuth}) {
		return ErrNoAccountSignIn
	}
	if _, err := conn.Write([]byte{appleAuth}); err != nil {
		return err
	}
	if _, err := appleSignIn(conn, account, password); err != nil {
		return err
	}
	result, err := readU32(conn)
	if err != nil {
		return err
	}
	if result != 0 {
		return fmt.Errorf("%w: %s", ErrRejected, readReason(conn))
	}
	// ClientInit: share the screen with other viewers.
	if _, err := conn.Write([]byte{1}); err != nil {
		return err
	}
	// ServerInit: size, pixel format, then the desktop's name.
	header := make([]byte, 2+2+16+4)
	if _, err := io.ReadFull(conn, header); err != nil {
		return err
	}
	nameLength := binary.BigEndian.Uint32(header[20:])
	if nameLength > 4096 {
		return errors.New("Screen Sharing sent a malformed greeting")
	}
	if _, err := io.CopyN(io.Discard, conn, int64(nameLength)); err != nil {
		return err
	}
	// SetEncodings (raw only), as every viewer sends.
	_, err = conn.Write([]byte{2, 0, 0, 1, 0, 0, 0, 0})
	return err
}

// appleSignIn answers RFB security type 30 and returns the key it agreed,
// which an own session uses again (own.go).
func appleSignIn(conn io.ReadWriter, account, password string) ([16]byte, error) {
	var none [16]byte
	params := make([]byte, 4)
	if _, err := io.ReadFull(conn, params); err != nil {
		return none, err
	}
	generator := binary.BigEndian.Uint16(params)
	keyLength := int(binary.BigEndian.Uint16(params[2:]))
	if keyLength < 16 || keyLength > 1024 {
		return none, errors.New("Screen Sharing sent an unusable key size")
	}
	keys := make([]byte, 2*keyLength)
	if _, err := io.ReadFull(conn, keys); err != nil {
		return none, err
	}
	prime := new(big.Int).SetBytes(keys[:keyLength])
	serverPublic := new(big.Int).SetBytes(keys[keyLength:])
	if prime.Sign() <= 0 || serverPublic.Sign() <= 0 {
		return none, errors.New("Screen Sharing sent an unusable key")
	}
	private, err := rand.Int(rand.Reader, prime)
	if err != nil {
		return none, err
	}
	public := new(big.Int).Exp(big.NewInt(int64(generator)), private, prime)
	shared := new(big.Int).Exp(serverPublic, private, prime)
	key := md5.Sum(shared.FillBytes(make([]byte, keyLength))) //nolint:gosec // required by type 30
	credentials := make([]byte, 2*fieldBytes)
	if _, err := rand.Read(credentials); err != nil {
		return none, err
	}
	copy(credentials, account+"\x00")
	copy(credentials[fieldBytes:], password+"\x00")
	answer := make([]byte, 2*fieldBytes+keyLength)
	encryptBlocks(key, answer, credentials)
	clear(credentials)
	public.FillBytes(answer[2*fieldBytes:])
	_, err = conn.Write(answer)
	return key, err
}

// encryptBlocks encrypts src into dst with AES-128 one block at a time
// (ECB), as Apple's sign-in does with account names and passwords.
func encryptBlocks(key [16]byte, dst, src []byte) {
	block, _ := aes.NewCipher(key[:]) // a 16-byte key is always valid
	for i := 0; i+aes.BlockSize <= len(src); i += aes.BlockSize {
		block.Encrypt(dst[i:], src[i:])
	}
}

// Type types text, holding Shift for the characters that need it.
func (s *Session) Type(text string) error { return typeText(s.key, text) }

// typeText types text with key, which presses or releases one keysym,
// holding Shift for the characters that need it on a US keyboard.
func typeText(key func(keysym uint32, down bool) error, text string) error {
	if !CanType(text) {
		return ErrUnsupported
	}
	for _, r := range text {
		shift := r >= 'A' && r <= 'Z' || strings.ContainsRune(shifted, r)
		if shift {
			if err := key(keyShift, true); err != nil {
				return err
			}
		}
		if err := key(uint32(r), true); err != nil {
			return err
		}
		if err := key(uint32(r), false); err != nil {
			return err
		}
		if shift {
			if err := key(keyShift, false); err != nil {
				return err
			}
		}
	}
	return nil
}

// Erase presses Delete n times, emptying a field of up to n characters.
func (s *Session) Erase(n int) error {
	for range n {
		if err := s.Press(keyBackSpace); err != nil {
			return err
		}
	}
	return nil
}

// Press presses and releases one key (an X11 keysym).
func (s *Session) Press(keysym uint32) error {
	if err := s.key(keysym, true); err != nil {
		return err
	}
	return s.key(keysym, false)
}

func (s *Session) key(keysym uint32, down bool) error {
	message := []byte{4, 0, 0, 0, 0, 0, 0, 0}
	if down {
		message[1] = 1
	}
	binary.BigEndian.PutUint32(message[4:], keysym)
	if _, err := s.conn.Write(message); err != nil {
		return err
	}
	time.Sleep(keyPause)
	return nil
}

// Close waits briefly so the last keys are handled, then disconnects.
func (s *Session) Close() error {
	time.Sleep(500 * time.Millisecond)
	return s.conn.Close()
}

// SignIn types password and Return into the login window's focused field
// through Screen Sharing, signed in as account with that same password.
// The caller must know the owner's own password field has the focus.
func SignIn(ctx context.Context, addr, account, password string) error {
	if !CanType(password) {
		return ErrUnsupported
	}
	session, err := Dial(ctx, addr, account, password)
	if err != nil {
		return err
	}
	defer session.Close()
	if err := session.Type(password); err != nil {
		return err
	}
	return session.Press(KeyReturn)
}

func readU8(r io.Reader) (byte, error) {
	var b [1]byte
	_, err := io.ReadFull(r, b[:])
	return b[0], err
}

func readU32(r io.Reader) (uint32, error) {
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint32(b[:]), nil
}

// readReason reads an RFB failure reason, best effort.
func readReason(r io.Reader) string {
	length, err := readU32(r)
	if err != nil || length > 1024 {
		return "no reason given"
	}
	reason := make([]byte, length)
	if _, err := io.ReadFull(r, reason); err != nil {
		return "no reason given"
	}
	return string(reason)
}
