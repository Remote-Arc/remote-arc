package screensharing

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha1" //nolint:gosec // Apple's session records carry a SHA-1 digest.
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"io"
)

// Apple's session encryption, which a Mac turns on in an own session's
// first update (encSessionEncryption). Each record on the wire is a u16
// ciphertext length, a multiple of 16, followed by AES-128-CBC of
//
//	u16 payload length | payload | zero padding | SHA-1(u32 seq | all before it)
//
// The CBC IV carries over from one record to the next, and each direction
// numbers its own records from 0.
const (
	recordBlock    = aes.BlockSize
	recordHash     = sha1.Size
	recordMaxCT    = 65520 // the largest multiple of 16 a u16 can hold
	recordMaxPlain = recordMaxCT - 2 - recordHash
)

var errRecord = errors.New("Screen Sharing sent a damaged encrypted record")

func recordDigest(seq uint32, b []byte) []byte {
	h := sha1.New() //nolint:gosec // required by the record format
	var s [4]byte
	binary.BigEndian.PutUint32(s[:], seq)
	h.Write(s[:])
	h.Write(b)
	return h.Sum(nil)
}

// unwrapKey decrypts one AES-128 block with the sign-in key: the session
// key and IV arrive wrapped this way.
func unwrapKey(key, in [16]byte) (out [16]byte) {
	b, _ := aes.NewCipher(key[:]) // a 16-byte key is always valid
	b.Decrypt(out[:], in[:])
	return out
}

// recordReader reads the payloads of encrypted records from r.
type recordReader struct {
	r   io.Reader
	b   cipher.Block
	iv  [16]byte
	seq uint32
	buf []byte
}

func newRecordReader(r io.Reader, key, iv [16]byte) *recordReader {
	b, _ := aes.NewCipher(key[:])
	return &recordReader{r: r, b: b, iv: iv}
}

func (s *recordReader) Read(p []byte) (int, error) {
	for len(s.buf) == 0 {
		if err := s.next(); err != nil {
			return 0, err
		}
	}
	n := copy(p, s.buf)
	s.buf = s.buf[n:]
	return n, nil
}

func (s *recordReader) next() error {
	var header [2]byte
	if _, err := io.ReadFull(s.r, header[:]); err != nil {
		return err
	}
	n := int(binary.BigEndian.Uint16(header[:]))
	if n < 2+recordHash || n > recordMaxCT || n%recordBlock != 0 {
		return errRecord
	}
	ct := make([]byte, n)
	if _, err := io.ReadFull(s.r, ct); err != nil {
		return err
	}
	pt := make([]byte, n)
	cipher.NewCBCDecrypter(s.b, s.iv[:]).CryptBlocks(pt, ct)
	copy(s.iv[:], ct[n-recordBlock:])
	length := int(binary.BigEndian.Uint16(pt))
	if length > n-2-recordHash {
		return errRecord
	}
	if subtle.ConstantTimeCompare(recordDigest(s.seq, pt[:n-recordHash]), pt[n-recordHash:]) != 1 {
		return errRecord
	}
	s.seq++
	s.buf = pt[2 : 2+length]
	return nil
}

// recordWriter writes p as encrypted records to w.
type recordWriter struct {
	w   io.Writer
	b   cipher.Block
	iv  [16]byte
	seq uint32
}

func newRecordWriter(w io.Writer, key, iv [16]byte) *recordWriter {
	b, _ := aes.NewCipher(key[:])
	return &recordWriter{w: w, b: b, iv: iv}
}

func (s *recordWriter) Write(p []byte) (int, error) {
	done := 0
	for done < len(p) {
		n := min(len(p)-done, recordMaxPlain)
		if err := s.record(p[done : done+n]); err != nil {
			return done, err
		}
		done += n
	}
	return done, nil
}

func (s *recordWriter) record(payload []byte) error {
	n := (2 + len(payload) + recordHash + recordBlock - 1) &^ (recordBlock - 1)
	out := make([]byte, 2+n)
	pt := out[2:]
	binary.BigEndian.PutUint16(pt, uint16(len(payload)))
	copy(pt[2:], payload)
	copy(pt[n-recordHash:], recordDigest(s.seq, pt[:n-recordHash]))
	cipher.NewCBCEncrypter(s.b, s.iv[:]).CryptBlocks(pt, pt)
	copy(s.iv[:], pt[n-recordBlock:])
	binary.BigEndian.PutUint16(out, uint16(n))
	s.seq++
	_, err := s.w.Write(out)
	return err
}
