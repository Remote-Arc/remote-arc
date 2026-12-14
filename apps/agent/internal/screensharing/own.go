package screensharing

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"net"
	"sync"
	"time"
)

// An own session is what the Mac's Screen Sharing calls "log in as
// yourself": while another account is at the screen, it opens a separate
// session of the signed-in account on a display of its own, without
// touching the screen itself. Its picture and input go over the same
// connection. The Agent uses it as Live Desktop's last resort on a Mac that
// several people share (internal/desktop/own_session.go). OpenOwn asks only
// for that, never to share the screen: another person's session is never
// requested or shown.

var (
	// ErrNoOwnSession: Screen Sharing did not offer this account a session
	// of its own (it is off, it is not Apple's, or nobody else is at the
	// screen). Nothing was shown.
	ErrNoOwnSession = errors.New("Screen Sharing on this Mac did not offer this account a session of its own")
	// ErrOwnRefused: the Mac refused to open the session it offered.
	ErrOwnRefused = errors.New("Screen Sharing did not open this account's own session")
	// ErrNotReady: the session cannot take input until its first picture.
	ErrNotReady = errors.New("the session is not ready for input yet")
)

const (
	// appleVersion is the protocol version only Apple's Screen Sharing speaks.
	appleVersion = "RFB 003.889\n"
	// clientName is how the Mac names this viewer.
	clientName = "Remote Arc"
	// maxSide bounds a screen's width and height.
	maxSide = 16384
	// maxGreeting bounds the server's name, session offer and reply.
	maxGreeting = 4096
)

// Own is a signed-in connection to its account's own session.
type Own struct {
	conn net.Conn
	key  [16]byte
	r    *bufio.Reader // read only by the reading goroutine

	wmu sync.Mutex
	w   io.Writer

	mu      sync.Mutex
	fb      *image.RGBA
	updates uint64
	err     error

	first, secure, done chan struct{}
}

// OpenOwn signs in to Screen Sharing at addr as account and opens that
// account's own session. It returns once the Mac opened it; Wait says when
// its picture and input are ready. It fails with ErrNoOwnSession, and
// shows nothing, unless the Mac offers this account a session of its own.
func OpenOwn(ctx context.Context, addr, account, password string) (*Own, error) {
	if account == "" || len(account) >= fieldBytes || password == "" || len(password) >= fieldBytes {
		return nil, errors.New("the account name and password must each be 1 to 63 bytes")
	}
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNoOwnSession, err)
	}
	return openOwn(ctx, conn, account, password)
}

func openOwn(ctx context.Context, conn net.Conn, account, password string) (*Own, error) {
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	} else {
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	}
	o := &Own{
		conn: conn, r: bufio.NewReaderSize(conn, 1<<16), w: conn,
		first: make(chan struct{}), secure: make(chan struct{}), done: make(chan struct{}),
	}
	w, h, err := o.handshake(account, password)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	go o.run(w, h)
	return o, nil
}

// readWriter reads through the buffer and writes to the connection.
type readWriter struct {
	io.Reader
	io.Writer
}

func (o *Own) handshake(account, password string) (int, int, error) {
	version := make([]byte, len(appleVersion))
	if _, err := io.ReadFull(o.r, version); err != nil {
		return 0, 0, err
	}
	if string(version) != appleVersion {
		return 0, 0, fmt.Errorf("%w: not Apple's Screen Sharing", ErrNoOwnSession)
	}
	if _, err := o.conn.Write([]byte(appleVersion)); err != nil {
		return 0, 0, err
	}
	count, err := readU8(o.r)
	if err != nil {
		return 0, 0, err
	}
	if count == 0 {
		return 0, 0, fmt.Errorf("%w: %s", ErrNoAccountSignIn, readReason(o.r))
	}
	types := make([]byte, count)
	if _, err := io.ReadFull(o.r, types); err != nil {
		return 0, 0, err
	}
	if !containsByte(types, appleAuth) {
		return 0, 0, ErrNoAccountSignIn
	}
	if _, err := o.conn.Write([]byte{appleAuth}); err != nil {
		return 0, 0, err
	}
	if o.key, err = appleSignIn(readWriter{o.r, o.conn}, account, password); err != nil {
		return 0, 0, err
	}
	result, err := readU32(o.r)
	if err != nil {
		return 0, 0, err
	}
	if result != 0 {
		return 0, 0, fmt.Errorf("%w: %s", ErrRejected, readReason(o.r))
	}
	// ClientInit with Apple's flags: share, and offer a choice of session.
	if _, err := o.conn.Write([]byte{0xc1}); err != nil {
		return 0, 0, err
	}
	w, h, name, err := o.serverInit()
	if err != nil {
		return 0, 0, err
	}
	// Apple's flags follow two zero bytes at the start of the name; 0x04
	// says a choice of session follows.
	if len(name) < 6 || name[0] != 0 || name[1] != 0 || binary.BigEndian.Uint32(name[2:6])&0x04 == 0 {
		return 0, 0, ErrNoOwnSession
	}
	offer, err := o.greeting(11)
	if err != nil {
		return 0, 0, err
	}
	// Bit 0x04 offers a session of this account's own; 0x08 says there is
	// none to offer. Anything else would share the screen: stop.
	if binary.BigEndian.Uint32(offer[2:6])&0x0c != 0x04 {
		return 0, 0, ErrNoOwnSession
	}
	if _, err := o.conn.Write(ownSessionChoice(o.key, account, password)); err != nil {
		return 0, 0, err
	}
	reply, err := o.greeting(3)
	if err != nil {
		return 0, 0, err
	}
	if reply[2] != 0 {
		return 0, 0, fmt.Errorf("%w (status %d)", ErrOwnRefused, reply[2])
	}
	for _, m := range [][]byte{viewerInfo(), setModeControl, setDisplay, setEncryption, setPixelFormat,
		setEncodings(encRaw, encDesktopSize), updateRequest(false, w, h)} {
		if _, err := o.conn.Write(m); err != nil {
			return 0, 0, err
		}
	}
	return w, h, nil
}

// serverInit reads the screen's size, pixel format and name.
func (o *Own) serverInit() (int, int, []byte, error) {
	header := make([]byte, 2+2+16+4)
	if _, err := io.ReadFull(o.r, header); err != nil {
		return 0, 0, nil, err
	}
	w, h := int(binary.BigEndian.Uint16(header)), int(binary.BigEndian.Uint16(header[2:]))
	length := binary.BigEndian.Uint32(header[20:])
	if w == 0 || h == 0 || w > maxSide || h > maxSide || length > maxGreeting {
		return 0, 0, nil, errors.New("Screen Sharing sent a malformed greeting")
	}
	name := make([]byte, length)
	_, err := io.ReadFull(o.r, name)
	return w, h, name, err
}

// greeting reads one length-prefixed message of the session choice.
func (o *Own) greeting(least int) ([]byte, error) {
	var size [2]byte
	if _, err := io.ReadFull(o.r, size[:]); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(size[:]))
	if n < least || n > maxGreeting {
		return nil, errors.New("Screen Sharing sent a malformed session choice")
	}
	b := make([]byte, n)
	_, err := io.ReadFull(o.r, b)
	return b, err
}

// ownSessionChoice asks for the account's own session: kind 2 at byte 6,
// this viewer's name at 8, and the account and password at 0x48,
// encrypted with the sign-in key.
func ownSessionChoice(key [16]byte, account, password string) []byte {
	body := make([]byte, 200)
	binary.BigEndian.PutUint16(body, 2)
	body[6] = 2
	copy(body[8:71], clientName)
	credentials := make([]byte, 2*fieldBytes)
	copy(credentials[:fieldBytes-1], account)
	copy(credentials[fieldBytes:2*fieldBytes-1], password)
	encryptBlocks(key, body[0x48:], credentials)
	clear(credentials)
	return append(binary.BigEndian.AppendUint16(nil, uint16(len(body))), body...)
}

// Wait returns once the session's first picture came and it takes input,
// or why it never will.
func (o *Own) Wait(ctx context.Context) error {
	for _, ch := range []chan struct{}{o.first, o.secure} {
		select {
		case <-ch:
		case <-o.done:
			return o.Err()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

// Done is closed when the connection ended.
func (o *Own) Done() <-chan struct{} { return o.done }

// Err says why the connection ended, once Done is closed.
func (o *Own) Err() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.err == nil {
		return errors.New("the session's connection ended")
	}
	return o.err
}

// Frame returns a copy of the newest picture and its number, or nil and
// after when no picture is newer than number after.
func (o *Own) Frame(after uint64) (*image.RGBA, uint64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.fb == nil || o.updates <= after {
		return nil, after
	}
	img := image.NewRGBA(o.fb.Rect)
	copy(img.Pix, o.fb.Pix)
	return img, o.updates
}

// Size is the session's screen in pixels.
func (o *Own) Size() (int, int) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.fb == nil {
		return 0, 0
	}
	return o.fb.Rect.Dx(), o.fb.Rect.Dy()
}

// Pointer buttons for Pointer.
const (
	ButtonLeft       = 1
	ButtonMiddle     = 2
	ButtonRight      = 4
	ButtonWheelUp    = 8
	ButtonWheelDown  = 16
	ButtonWheelLeft  = 32
	ButtonWheelRight = 64
)

// Pointer moves the pointer to x, y with buttons held.
func (o *Own) Pointer(x, y int, buttons byte) error {
	b := []byte{5, buttons}
	b = binary.BigEndian.AppendUint16(b, uint16(max(0, min(0xffff, x))))
	return o.input(binary.BigEndian.AppendUint16(b, uint16(max(0, min(0xffff, y)))))
}

// Key presses (down) or releases one key, an X11 keysym.
func (o *Own) Key(keysym uint32, down bool) error {
	b := []byte{4, 0, 0, 0}
	if down {
		b[1] = 1
	}
	return o.input(binary.BigEndian.AppendUint32(b, keysym))
}

// Type types text (CanType) with a short pause after each key, as the
// lock screen needs.
func (o *Own) Type(text string) error {
	return typeText(func(keysym uint32, down bool) error {
		if err := o.Key(keysym, down); err != nil {
			return err
		}
		time.Sleep(keyPause)
		return nil
	}, text)
}

// input sends a key or pointer event. A Mac takes them only once the
// session is encrypted (encSessionEncryption).
func (o *Own) input(message []byte) error {
	select {
	case <-o.secure:
	default:
		return ErrNotReady
	}
	select {
	case <-o.done:
		return o.Err()
	default:
	}
	return o.send(message)
}

func (o *Own) send(message []byte) error {
	o.wmu.Lock()
	defer o.wmu.Unlock()
	_, err := o.w.Write(message)
	return err
}

// Close disconnects. The Mac keeps the session, switched out and locked.
func (o *Own) Close() error {
	err := o.conn.Close()
	<-o.done
	return err
}

func containsByte(b []byte, c byte) bool {
	for _, x := range b {
		if x == c {
			return true
		}
	}
	return false
}
