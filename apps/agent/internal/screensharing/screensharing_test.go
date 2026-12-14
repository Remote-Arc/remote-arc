package screensharing

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/md5" //nolint:gosec // the server side of RFB type 30
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"net"
	"testing"
	"time"
)

type keyEvent struct {
	down bool
	sym  uint32
}

// fakeServer plays screensharingd: it offers the given security types,
// checks the account and password sent with type 30, and records keys.
type fakeServer struct {
	types    []byte
	account  string
	password string

	gotAccount, gotPassword string
	keys                    []keyEvent
	done                    chan struct{}
}

func (f *fakeServer) serve(t *testing.T, conn net.Conn) {
	defer close(f.done)
	defer conn.Close()
	_, _ = conn.Write([]byte("RFB 003.889\n"))
	version := make([]byte, 12)
	if _, err := io.ReadFull(conn, version); err != nil {
		return
	}
	_, _ = conn.Write(append([]byte{byte(len(f.types))}, f.types...))
	choice := make([]byte, 1)
	if _, err := io.ReadFull(conn, choice); err != nil || choice[0] != appleAuth {
		return
	}
	prime, _ := rand.Prime(rand.Reader, 512)
	keyLength := 64
	private, _ := rand.Int(rand.Reader, prime)
	public := new(big.Int).Exp(big.NewInt(2), private, prime)
	params := make([]byte, 4+2*keyLength)
	binary.BigEndian.PutUint16(params, 2)
	binary.BigEndian.PutUint16(params[2:], uint16(keyLength))
	prime.FillBytes(params[4 : 4+keyLength])
	public.FillBytes(params[4+keyLength:])
	_, _ = conn.Write(params)
	answer := make([]byte, 128+keyLength)
	if _, err := io.ReadFull(conn, answer); err != nil {
		return
	}
	clientPublic := new(big.Int).SetBytes(answer[128:])
	shared := new(big.Int).Exp(clientPublic, private, prime)
	key := md5.Sum(shared.FillBytes(make([]byte, keyLength))) //nolint:gosec // type 30
	block, _ := aes.NewCipher(key[:])
	plain := make([]byte, 128)
	for i := 0; i < 128; i += aes.BlockSize {
		block.Decrypt(plain[i:], answer[i:])
	}
	f.gotAccount = string(plain[:bytes.IndexByte(plain[:64], 0)])
	f.gotPassword = string(plain[64 : 64+bytes.IndexByte(plain[64:], 0)])
	if f.gotAccount != f.account || f.gotPassword != f.password {
		reason := "Authentication failed"
		message := make([]byte, 8+len(reason))
		binary.BigEndian.PutUint32(message, 1)
		binary.BigEndian.PutUint32(message[4:], uint32(len(reason)))
		copy(message[8:], reason)
		_, _ = conn.Write(message)
		return
	}
	_, _ = conn.Write([]byte{0, 0, 0, 0})
	if _, err := io.ReadFull(conn, choice); err != nil { // ClientInit
		return
	}
	name := "Mac mini"
	greeting := make([]byte, 24+len(name))
	binary.BigEndian.PutUint16(greeting, 1920)
	binary.BigEndian.PutUint16(greeting[2:], 1080)
	binary.BigEndian.PutUint32(greeting[20:], uint32(len(name)))
	copy(greeting[24:], name)
	_, _ = conn.Write(greeting)
	for {
		kind := make([]byte, 1)
		if _, err := io.ReadFull(conn, kind); err != nil {
			return
		}
		switch kind[0] {
		case 2: // SetEncodings
			head := make([]byte, 3)
			if _, err := io.ReadFull(conn, head); err != nil {
				return
			}
			if _, err := io.CopyN(io.Discard, conn, 4*int64(binary.BigEndian.Uint16(head[1:]))); err != nil {
				return
			}
		case 4: // KeyEvent
			body := make([]byte, 7)
			if _, err := io.ReadFull(conn, body); err != nil {
				return
			}
			f.keys = append(f.keys, keyEvent{down: body[0] == 1, sym: binary.BigEndian.Uint32(body[3:])})
		default:
			t.Errorf("unexpected client message %d", kind[0])
			return
		}
	}
}

func startFake(t *testing.T, f *fakeServer) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	f.done = make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			close(f.done)
			return
		}
		f.serve(t, conn)
	}()
	return listener.Addr().String()
}

func wait(t *testing.T, f *fakeServer) {
	t.Helper()
	select {
	case <-f.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the fake Screen Sharing did not finish")
	}
}

func TestSignInTypesThePasswordAndReturnAfterSigningInWithIt(t *testing.T) {
	f := &fakeServer{types: []byte{33, 30, 36}, account: "owner", password: "aB!9 z"}
	addr := startFake(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := SignIn(ctx, addr, "owner", "aB!9 z"); err != nil {
		t.Fatalf("SignIn: %v", err)
	}
	wait(t, f)
	press := func(sym uint32) []keyEvent { return []keyEvent{{true, sym}, {false, sym}} }
	shift := func(sym uint32) []keyEvent {
		return append(append([]keyEvent{{true, keyShift}}, press(sym)...), keyEvent{false, keyShift})
	}
	want := []keyEvent{}
	want = append(want, press('a')...)
	want = append(want, shift('B')...)
	want = append(want, shift('!')...)
	want = append(want, press('9')...)
	want = append(want, press(' ')...)
	want = append(want, press('z')...)
	want = append(want, press(KeyReturn)...)
	if len(f.keys) != len(want) {
		t.Fatalf("keys = %v, want %v", f.keys, want)
	}
	for i := range want {
		if f.keys[i] != want[i] {
			t.Fatalf("key %d = %v, want %v (all: %v)", i, f.keys[i], want[i], f.keys)
		}
	}
}

func TestSignInTypesNothingWhenScreenSharingRefusesThePassword(t *testing.T) {
	f := &fakeServer{types: []byte{30}, account: "owner", password: "right"}
	addr := startFake(t, f)
	err := SignIn(context.Background(), addr, "owner", "wrong")
	if !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want ErrRejected", err)
	}
	wait(t, f)
	if f.gotPassword != "wrong" || len(f.keys) != 0 {
		t.Fatalf("password %q, keys %v: want the attempt seen and no keys", f.gotPassword, f.keys)
	}
}

func TestSignInNeedsAccountSignIn(t *testing.T) {
	f := &fakeServer{types: []byte{2}}
	addr := startFake(t, f)
	err := SignIn(context.Background(), addr, "owner", "secret")
	if !errors.Is(err, ErrNoAccountSignIn) {
		t.Fatalf("err = %v, want ErrNoAccountSignIn", err)
	}
	wait(t, f)
	if len(f.keys) != 0 {
		t.Fatalf("typed %v without signing in", f.keys)
	}
}

func TestSignInRefusesUntypableTextBeforeConnecting(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan struct{}, 1)
	go func() {
		if conn, err := listener.Accept(); err == nil {
			accepted <- struct{}{}
			conn.Close()
		}
	}()
	for _, password := range []string{"pässword", "tab\there", "line\n"} {
		if err := SignIn(context.Background(), listener.Addr().String(), "owner", password); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("%q: err = %v, want ErrUnsupported", password, err)
		}
	}
	select {
	case <-accepted:
		t.Fatal("connected before refusing the text")
	case <-time.After(100 * time.Millisecond):
	}
}
