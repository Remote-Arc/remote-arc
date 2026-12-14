package screensharing

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
)

// What an own session sends, and what the viewer sends after choosing it,
// as Apple's own viewer does.

// Encodings.
const (
	encRaw         = 0
	encDesktopSize = -223
	// encSessionEncryption switches to an encrypted session: u32 version 1,
	// then the session key and IV, each wrapped with the sign-in key. The
	// Mac sends it unasked in the first update and encrypts what follows;
	// the viewer acknowledges it at the end of that update and encrypts
	// what it sends from then on (own_records.go).
	encSessionEncryption = 1103
)

var (
	setModeControl = []byte{0x0a, 0, 0, 1}
	setDisplay     = []byte{0x0d, 1, 0, 0, 0, 0, 0, 0}
	setEncryption  = []byte{0x12, 0, 0, 1, 0, 1, 0, 1, 0, 0, 0, 1}
	encryptionAck  = []byte{0x12, 0, 0, 2, 0, 1, 0, 0}
	// setPixelFormat: 32 bits a pixel, depth 24, little-endian true colour,
	// 8 bits each, red at bit 16, green at 8 and blue at 0.
	setPixelFormat = []byte{0, 0, 0, 0, 32, 24, 0, 1, 0, 255, 0, 255, 0, 255, 16, 8, 0, 0, 0, 0}
)

// viewerInfo describes this viewer as Apple's does.
func viewerInfo() []byte {
	b := binary.BigEndian.AppendUint16([]byte{0x21, 0}, 62)
	b = binary.BigEndian.AppendUint16(b, 1)
	for _, v := range []uint32{2, 6, 1, 0, 15, 0, 0} {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	var commands [32]byte
	commands[0], commands[2], commands[3], commands[4], commands[10] = 0xb0, 0x0c, 0x03, 0x90, 0x40
	return append(b, commands[:]...)
}

func setEncodings(encodings ...int32) []byte {
	b := binary.BigEndian.AppendUint16([]byte{2, 0}, uint16(len(encodings)))
	for _, e := range encodings {
		b = binary.BigEndian.AppendUint32(b, uint32(e))
	}
	return b
}

func updateRequest(incremental bool, w, h int) []byte {
	b := []byte{3, 0, 0, 0, 0, 0}
	if incremental {
		b[1] = 1
	}
	b = binary.BigEndian.AppendUint16(b, uint16(w))
	return binary.BigEndian.AppendUint16(b, uint16(h))
}

// autoUpdate asks the Mac to send the w x h screen's changes unasked.
func autoUpdate(w, h int) []byte {
	b := []byte{0x09, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 0}
	b = binary.BigEndian.AppendUint16(b, uint16(w))
	return binary.BigEndian.AppendUint16(b, uint16(h))
}

// run reads the Mac's messages until the connection ends.
func (o *Own) run(w, h int) {
	err := o.read(w, h)
	if errors.Is(err, io.EOF) {
		err = errors.New("Screen Sharing closed the session's connection")
	}
	o.mu.Lock()
	o.err = err
	o.mu.Unlock()
	_ = o.conn.Close()
	close(o.done)
}

func (o *Own) read(w, h int) error {
	o.mu.Lock()
	o.fb = image.NewRGBA(image.Rect(0, 0, w, h))
	o.mu.Unlock()
	row := make([]byte, 0, w*4)
	for {
		kind, err := readU8(o.r)
		if err != nil {
			return err
		}
		switch kind {
		case 0: // a picture update
			if w, h, row, err = o.update(w, h, row); err != nil {
				return err
			}
		case 1: // colour map: skipped
			b := make([]byte, 5)
			if _, err := io.ReadFull(o.r, b); err != nil {
				return err
			}
			if err := o.skip(int64(binary.BigEndian.Uint16(b[3:])) * 6); err != nil {
				return err
			}
		case 2, 0x04, 0x07: // bell, and Apple's messages without a body
		case 3: // the clipboard: skipped
			b := make([]byte, 7)
			if _, err := io.ReadFull(o.r, b); err != nil {
				return err
			}
			if err := o.skip(int64(binary.BigEndian.Uint32(b[3:]))); err != nil {
				return err
			}
		case 0x14, 0x23, 0x51: // Apple's state messages: skipped
			if kind == 0x14 {
				if err := o.skip(1); err != nil {
					return err
				}
			}
			n, err := readU16(o.r)
			if err != nil {
				return err
			}
			if err := o.skip(int64(n)); err != nil {
				return err
			}
		case 0x20:
			if err := o.skip(4); err != nil {
				return err
			}
			n, err := readU32(o.r)
			if err != nil {
				return err
			}
			if err := o.skip(int64(n)); err != nil {
				return err
			}
		default:
			return fmt.Errorf("Screen Sharing sent an unknown message (%#x)", kind)
		}
	}
}

func (o *Own) skip(n int64) error {
	if n < 0 || n > 64<<20 {
		return errors.New("Screen Sharing sent an oversized message")
	}
	_, err := io.CopyN(io.Discard, o.r, n)
	return err
}

// update reads one picture update into the framebuffer. It asks for the
// next one first, as Apple's viewer does, and turns on session encryption
// at its end when the update carried it.
func (o *Own) update(w, h int, row []byte) (int, int, []byte, error) {
	if err := o.skip(1); err != nil {
		return w, h, row, err
	}
	rects, err := readU16(o.r)
	if err != nil {
		return w, h, row, err
	}
	if err := o.send(append(autoUpdate(w, h), updateRequest(true, w, h)...)); err != nil {
		return w, h, row, err
	}
	var session *[2][16]byte
	for ; rects > 0; rects-- {
		header := make([]byte, 12)
		if _, err := io.ReadFull(o.r, header); err != nil {
			return w, h, row, err
		}
		x, y := int(binary.BigEndian.Uint16(header)), int(binary.BigEndian.Uint16(header[2:]))
		rw, rh := int(binary.BigEndian.Uint16(header[4:])), int(binary.BigEndian.Uint16(header[6:]))
		switch int32(binary.BigEndian.Uint32(header[8:])) {
		case encRaw:
			if x+rw > w || y+rh > h {
				return w, h, row, errors.New("Screen Sharing sent pixels outside its screen")
			}
			if cap(row) < rw*4 {
				row = make([]byte, 0, rw*4)
			}
			if err := o.raw(x, y, rw, rh, row[:rw*4]); err != nil {
				return w, h, row, err
			}
		case encDesktopSize:
			if rw == 0 || rh == 0 || rw > maxSide || rh > maxSide {
				return w, h, row, errors.New("Screen Sharing sent an unusable screen size")
			}
			w, h = rw, rh
			o.mu.Lock()
			o.fb = image.NewRGBA(image.Rect(0, 0, w, h))
			o.mu.Unlock()
		case encSessionEncryption:
			b := make([]byte, 4+32)
			if _, err := io.ReadFull(o.r, b); err != nil {
				return w, h, row, err
			}
			if v := binary.BigEndian.Uint32(b); v != 1 {
				return w, h, row, fmt.Errorf("Screen Sharing asked for session encryption version %d", v)
			}
			session = &[2][16]byte{unwrapKey(o.key, [16]byte(b[4:20])), unwrapKey(o.key, [16]byte(b[20:36]))}
		default:
			return w, h, row, errors.New("Screen Sharing sent a picture in an encoding it was not asked for")
		}
	}
	o.mu.Lock()
	o.updates++
	first := o.updates == 1
	o.mu.Unlock()
	if session != nil {
		if err := o.encrypt(session[0], session[1]); err != nil {
			return w, h, row, err
		}
	}
	if first {
		close(o.first)
	}
	return w, h, row, nil
}

// raw reads a rectangle of pixels into the framebuffer, a row at a time.
func (o *Own) raw(x, y, rw, rh int, row []byte) error {
	for j := range rh {
		if _, err := io.ReadFull(o.r, row); err != nil {
			return err
		}
		o.mu.Lock()
		dst := o.fb.Pix[o.fb.PixOffset(x, y+j):]
		for i := 0; i < len(row); i += 4 {
			dst[i], dst[i+1], dst[i+2], dst[i+3] = row[i+2], row[i+1], row[i], 0xff
		}
		o.mu.Unlock()
	}
	return nil
}

// encrypt acknowledges session encryption and encrypts both directions
// from here on. The Mac drops the first key of a new session, so a Shift
// tap, which types nothing, goes first.
func (o *Own) encrypt(key, iv [16]byte) error {
	o.wmu.Lock()
	defer o.wmu.Unlock()
	if _, err := o.w.Write(encryptionAck); err != nil {
		return err
	}
	o.w = newRecordWriter(o.conn, key, iv)
	o.r = bufio.NewReaderSize(newRecordReader(o.r, key, iv), 1<<16)
	for _, down := range []bool{true, false} {
		b := []byte{4, 0, 0, 0}
		if down {
			b[1] = 1
		}
		if _, err := o.w.Write(binary.BigEndian.AppendUint32(b, keyShift)); err != nil {
			return err
		}
	}
	close(o.secure)
	return nil
}

func readU16(r io.Reader) (uint16, error) {
	var b [2]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, err
	}
	return binary.BigEndian.Uint16(b[:]), nil
}
