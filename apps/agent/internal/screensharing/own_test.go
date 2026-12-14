package screensharing

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5" //nolint:gosec // the server side of RFB type 30
	"crypto/rand"
	"encoding/binary"
	"errors"
	"image/color"
	"io"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

var be = binary.BigEndian

// fakeMac plays Apple's Screen Sharing for an own session.
type fakeMac struct {
	t     *testing.T
	c     net.Conn
	r     io.Reader // c until session encryption is on
	w     io.Writer
	key   [16]byte
	offer uint32 // the session choice's flags
	name  uint32 // Apple's flags in the server name
}

func (m *fakeMac) send(b []byte) {
	if _, err := m.w.Write(b); err != nil {
		m.t.Errorf("fake Mac write: %v", err)
	}
}

func (m *fakeMac) recv(n int) []byte {
	b := make([]byte, n)
	if _, err := io.ReadFull(m.r, b); err != nil {
		m.t.Errorf("fake Mac read %d bytes: %v", n, err)
	}
	return b
}

func ecb(key [16]byte, buf []byte, decrypt bool) []byte {
	block, _ := aes.NewCipher(key[:])
	out := make([]byte, len(buf))
	for i := 0; i+16 <= len(buf); i += 16 {
		if decrypt {
			block.Decrypt(out[i:], buf[i:])
		} else {
			block.Encrypt(out[i:], buf[i:])
		}
	}
	return out
}

func field(b []byte) string { s, _, _ := strings.Cut(string(b), "\x00"); return s }

const fakeKeyLength = 128

// greet runs the handshake to the session choice: it returns false when
// the sign-in was refused (accept false) and the client stops there.
func (m *fakeMac) greet(account, password string, accept bool) bool {
	m.r, m.w = m.c, m.c
	m.send([]byte(appleVersion))
	if got := m.recv(12); string(got) != appleVersion {
		m.t.Errorf("client version %q", got)
	}
	m.send([]byte{4, 30, 33, 36, 35})
	if got := m.recv(1); got[0] != appleAuth {
		m.t.Errorf("client chose security type %d", got[0])
	}
	prime, _ := rand.Prime(rand.Reader, fakeKeyLength*8)
	private, _ := rand.Int(rand.Reader, prime)
	public := new(big.Int).Exp(big.NewInt(2), private, prime)
	params := be.AppendUint16([]byte{0, 2}, fakeKeyLength)
	m.send(append(append(params, prime.FillBytes(make([]byte, fakeKeyLength))...), public.FillBytes(make([]byte, fakeKeyLength))...))
	answer := m.recv(2*fieldBytes + fakeKeyLength)
	clientPublic := new(big.Int).SetBytes(answer[2*fieldBytes:])
	m.key = md5.Sum(new(big.Int).Exp(clientPublic, private, prime).FillBytes(make([]byte, fakeKeyLength))) //nolint:gosec
	credentials := ecb(m.key, answer[:2*fieldBytes], true)
	if field(credentials[:fieldBytes]) != account || field(credentials[fieldBytes:]) != password {
		m.t.Errorf("sign-in did not carry the account and password")
	}
	if !accept {
		reason := "Authentication failed"
		m.send(append(be.AppendUint32(be.AppendUint32(nil, 1), uint32(len(reason))), reason...))
		return false
	}
	m.send([]byte{0, 0, 0, 0})
	if got := m.recv(1); got[0] != 0xc1 {
		m.t.Errorf("ClientInit %#x", got[0])
	}
	init := be.AppendUint16(be.AppendUint16(nil, 4), 2)
	init = append(init, make([]byte, 16)...)
	name := make([]byte, 22)
	be.PutUint32(name[2:], m.name)
	name = append(name, "Mac"...)
	m.send(append(be.AppendUint32(init, uint32(len(name))), name...))
	if m.name&0x04 == 0 {
		return true
	}
	offer := make([]byte, 74)
	be.PutUint16(offer, 1)
	be.PutUint32(offer[2:], m.offer)
	copy(offer[10:], "someone else")
	m.send(append(be.AppendUint16(nil, uint16(len(offer))), offer...))
	return true
}

// encryptedRecords turns on session encryption on the fake Mac's side.
func (m *fakeMac) encryptedRecords(key, iv [16]byte) {
	m.r = newRecordReader(m.c, key, iv)
	m.w = newRecordWriter(m.c, key, iv)
}

// rawRect is a w x h rectangle at 0,0 of one colour in the viewer's format.
func rawRect(w, h int, r, g, b byte) []byte {
	rect := []byte{0, 0, 0, 0}
	rect = be.AppendUint16(be.AppendUint16(rect, uint16(w)), uint16(h))
	rect = be.AppendUint32(rect, encRaw)
	for range w * h {
		rect = append(rect, b, g, r, 0)
	}
	return rect
}

func openPipe(t *testing.T, serve func(m *fakeMac), account, password string, name, offer uint32) (*Own, error, chan struct{}) {
	t.Helper()
	client, server := net.Pipe()
	served := make(chan struct{})
	go func() {
		defer close(served)
		defer server.Close()
		serve(&fakeMac{t: t, c: server, name: name, offer: offer})
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	own, err := openOwn(ctx, client, account, password)
	return own, err, served
}

func TestOwnOpensTheAccountsOwnSessionAndShowsItsEncryptedPicture(t *testing.T) {
	var sessionKey, sessionIV [16]byte
	_, _ = rand.Read(sessionKey[:])
	_, _ = rand.Read(sessionIV[:])
	keys := make(chan [][]byte, 1)
	serve := func(m *fakeMac) {
		if !m.greet("alice", "pa ss", true) {
			return
		}
		choice := m.recv(202)
		if be.Uint16(choice) != 200 || be.Uint16(choice[2:]) != 2 || choice[8] != 2 {
			t.Errorf("not a request for the account's own session: % x", choice[:10])
		}
		if field(choice[10:73]) != clientName {
			t.Errorf("viewer name %q", field(choice[10:73]))
		}
		credentials := ecb(m.key, choice[2+0x48:2+0x48+128], true)
		if field(credentials[:64]) != "alice" || field(credentials[64:]) != "pa ss" {
			t.Errorf("the session choice did not carry the account and password")
		}
		reply := make([]byte, 80)
		m.send(append(be.AppendUint16(nil, 80), reply...))
		for _, n := range []int{66, 4, 8, 12, 20, 12, 10} {
			m.recv(n)
		}
		m.send([]byte{0x14, 0, 0, 4, 0, 1, 0, 3}) // one of Apple's state messages
		// The first update turns on encryption, as a real Mac's does.
		wrapped := ecb(m.key, append(append([]byte{}, sessionKey[:]...), sessionIV[:]...), false)
		update := []byte{0, 0, 0, 2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x04, 0x4f}
		update = append(append(be.AppendUint32(update, 1), wrapped...), rawRect(4, 2, 0xff, 0xff, 0xff)...)
		m.send(update)
		if request := m.recv(26); request[0] != 0x09 || request[16] != 3 {
			t.Errorf("no update request before the pictures: % x", request)
		}
		if ack := m.recv(len(encryptionAck)); !bytes.Equal(ack, encryptionAck) {
			t.Errorf("encryption not acknowledged: % x", ack)
		}
		m.encryptedRecords(sessionKey, sessionIV)
		if warm := m.recv(16); warm[0] != 4 || warm[1] != 1 || be.Uint32(warm[4:]) != keyShift || warm[9] != 0 {
			t.Errorf("no harmless first key: % x", warm)
		}
		m.send(append([]byte{0, 0, 0, 1}, rawRect(4, 2, 0x10, 0x20, 0x30)...))
		if request := m.recv(26); request[0] != 0x09 {
			t.Errorf("no encrypted update request: % x", request)
		}
		keys <- [][]byte{m.recv(8), m.recv(6)}
	}
	own, err, served := openPipe(t, serve, "alice", "pa ss", 0x04, 0x05)
	if err != nil {
		t.Fatal(err)
	}
	defer own.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := own.Wait(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		img, n := own.Frame(0)
		if img != nil && n == 2 {
			if got := img.RGBAAt(3, 1); got != (color.RGBA{0x10, 0x20, 0x30, 0xff}) {
				t.Fatalf("pixel %v, want the encrypted update's colour", got)
			}
			if again, m := own.Frame(n); again != nil || m != n {
				t.Fatal("an unchanged picture came again")
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no encrypted picture (have %d updates)", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := own.Key('a', true); err != nil {
		t.Fatal(err)
	}
	if err := own.Pointer(3, 1, ButtonLeft); err != nil {
		t.Fatal(err)
	}
	got := <-keys
	if want := []byte{4, 1, 0, 0, 0, 0, 0, 'a'}; !bytes.Equal(got[0], want) {
		t.Errorf("key event % x, want % x", got[0], want)
	}
	if want := []byte{5, ButtonLeft, 0, 3, 0, 1}; !bytes.Equal(got[1], want) {
		t.Errorf("pointer event % x, want % x", got[1], want)
	}
	_ = own.Close()
	<-served
}

func TestOwnNeverAsksToShareTheScreen(t *testing.T) {
	for _, c := range []struct {
		name         string
		server, flag uint32
	}{
		{"no choice of session", 0x00, 0},
		{"sharing only", 0x04, 0x01},
		{"no own session", 0x04, 0x0d},
	} {
		t.Run(c.name, func(t *testing.T) {
			var after []byte
			serve := func(m *fakeMac) {
				if !m.greet("alice", "secret", true) {
					return
				}
				after, _ = io.ReadAll(m.c)
			}
			own, err, served := openPipe(t, serve, "alice", "secret", c.server, c.flag)
			if !errors.Is(err, ErrNoOwnSession) || own != nil {
				t.Fatalf("err %v, want ErrNoOwnSession", err)
			}
			<-served
			if len(after) != 0 {
				t.Fatalf("the viewer went on after refusing: % x", after)
			}
		})
	}
}

func TestOwnReportsARefusedPasswordAndStops(t *testing.T) {
	serve := func(m *fakeMac) { m.greet("alice", "wrong", false) }
	own, err, served := openPipe(t, serve, "alice", "wrong", 0x04, 0x05)
	if !errors.Is(err, ErrRejected) || own != nil {
		t.Fatalf("err %v, want ErrRejected", err)
	}
	<-served
}

func TestOwnTakesNoInputBeforeEncryption(t *testing.T) {
	release := make(chan struct{})
	serve := func(m *fakeMac) {
		if !m.greet("alice", "secret", true) {
			return
		}
		m.recv(202)
		m.send(append(be.AppendUint16(nil, 3), 0, 0, 0))
		for _, n := range []int{66, 4, 8, 12, 20, 12, 10} {
			m.recv(n)
		}
		// Anything sent now would be input before encryption.
		go func() {
			if extra, _ := io.ReadAll(m.c); len(extra) > 0 {
				t.Errorf("input went out before encryption: % x", extra)
			}
		}()
		<-release
	}
	own, err, served := openPipe(t, serve, "alice", "secret", 0x04, 0x05)
	if err != nil {
		t.Fatal(err)
	}
	if err := own.Key('a', true); !errors.Is(err, ErrNotReady) {
		t.Fatalf("key before encryption: %v, want ErrNotReady", err)
	}
	if err := own.Pointer(1, 1, 0); !errors.Is(err, ErrNotReady) {
		t.Fatalf("pointer before encryption: %v, want ErrNotReady", err)
	}
	close(release)
	_ = own.Close()
	<-served
}

func TestOwnEndsOnPixelsOutsideTheScreen(t *testing.T) {
	serve := func(m *fakeMac) {
		if !m.greet("alice", "secret", true) {
			return
		}
		m.recv(202)
		m.send(append(be.AppendUint16(nil, 3), 0, 0, 0))
		for _, n := range []int{66, 4, 8, 12, 20, 12, 10} {
			m.recv(n)
		}
		m.send(append([]byte{0, 0, 0, 1}, rawRect(8, 2, 1, 2, 3)...))
		m.recv(26)
		_, _ = io.Copy(io.Discard, m.c)
	}
	own, err, served := openPipe(t, serve, "alice", "secret", 0x04, 0x05)
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-own.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the connection stayed open")
	}
	if !strings.Contains(own.Err().Error(), "outside its screen") {
		t.Fatalf("err %v", own.Err())
	}
	<-served
}

func TestRecordsRoundTripAndRejectTampering(t *testing.T) {
	var key, iv [16]byte
	_, _ = rand.Read(key[:])
	_, _ = rand.Read(iv[:])
	var wire bytes.Buffer
	w := newRecordWriter(&wire, key, iv)
	big := bytes.Repeat([]byte{7}, recordMaxPlain+5)
	for _, p := range [][]byte{[]byte("one"), big, []byte("three")} {
		if _, err := w.Write(p); err != nil {
			t.Fatal(err)
		}
	}
	sent := append([]byte{}, wire.Bytes()...)
	got, err := io.ReadAll(newRecordReader(bytes.NewReader(sent), key, iv))
	if err != nil {
		t.Fatal(err)
	}
	if want := append(append([]byte("one"), big...), "three"...); !bytes.Equal(got, want) {
		t.Fatalf("round trip lost data: %d bytes, want %d", len(got), len(want))
	}
	sent[len(sent)-1] ^= 1
	if _, err := io.ReadAll(newRecordReader(bytes.NewReader(sent), key, iv)); !errors.Is(err, errRecord) {
		t.Fatalf("tampered record: %v, want errRecord", err)
	}
}
