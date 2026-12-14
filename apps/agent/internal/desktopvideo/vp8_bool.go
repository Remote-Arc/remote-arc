package desktopvideo

import "math/bits"

// boolWriter is VP8's boolean entropy coder (RFC 6386 section 7): each
// bit is written with the probability, out of 256, that it is 0.
type boolWriter struct {
	buf   []byte
	low   uint32
	rng   uint32
	count int
}

func newBoolWriter(buf []byte) boolWriter {
	return boolWriter{buf: buf[:0], rng: 255, count: -24}
}

func (w *boolWriter) put(prob uint8, bit bool) {
	split := 1 + (((w.rng - 1) * uint32(prob)) >> 8)
	if bit {
		w.low += split
		w.rng -= split
	} else {
		w.rng = split
	}
	shift := bits.LeadingZeros8(uint8(w.rng))
	w.rng <<= shift
	w.count += shift
	if w.count >= 0 {
		offset := shift - w.count
		if (w.low<<(offset-1))&0x80000000 != 0 {
			w.carry()
		}
		w.buf = append(w.buf, byte(w.low>>(24-offset)))
		w.low = (w.low << offset) & 0xffffff
		shift = w.count
		w.count -= 8
	}
	w.low <<= shift
}

// carry adds the one that overflowed into the bytes already written.
func (w *boolWriter) carry() {
	i := len(w.buf) - 1
	for i >= 0 && w.buf[i] == 0xff {
		w.buf[i] = 0
		i--
	}
	if i >= 0 {
		w.buf[i]++
	}
}

func (w *boolWriter) putBit(bit bool) { w.put(128, bit) }

// putLiteral writes the n low bits of v, the highest first.
func (w *boolWriter) putLiteral(v uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		w.put(128, v>>uint(i)&1 != 0)
	}
}

// putSigned writes a magnitude in n bits, then its sign.
func (w *boolWriter) putSigned(v int, n int) {
	if v < 0 {
		w.putLiteral(uint32(-v), n)
		w.putBit(true)
		return
	}
	w.putLiteral(uint32(v), n)
	w.putBit(false)
}

// finish writes out what the coder still holds and returns the bytes.
func (w *boolWriter) finish() []byte {
	for i := 0; i < 32; i++ {
		w.put(128, false)
	}
	return w.buf
}

// probOf turns counts of zeros and ones into the probability of a zero, as
// a frame header carries it (1 to 255).
func probOf(zeros, ones int) uint8 {
	if zeros+ones == 0 {
		return 128
	}
	p := (zeros*256 + (zeros+ones)/2) / (zeros + ones)
	return uint8(min(max(p, 1), 255))
}
