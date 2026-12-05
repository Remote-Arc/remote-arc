package desktopvideo

import (
	"encoding/binary"
	"errors"
	"image"
)

// H.264 NAL unit types used here.
const (
	nalSlice = 1
	nalIDR   = 5
	nalSPS   = 7
	nalPPS   = 8
)

var startCode = []byte{0, 0, 0, 1}

var errBadAVCC = errors.New("DESKTOP_VIDEO_BAD_BITSTREAM")

// annexB turns length-prefixed NAL units (AVCC, as system encoders give them)
// into Annex B with start codes. On a key frame (one with an IDR slice) the
// parameter sets go first, so each key frame can start a stream on its own.
func annexB(avcc []byte, lengthSize int, params [][]byte) (Frame, error) {
	if lengthSize != 1 && lengthSize != 2 && lengthSize != 4 {
		return Frame{}, errBadAVCC
	}
	var units [][]byte
	key := false
	for rest := avcc; len(rest) > 0; {
		if len(rest) < lengthSize {
			return Frame{}, errBadAVCC
		}
		var n int
		switch lengthSize {
		case 1:
			n = int(rest[0])
		case 2:
			n = int(binary.BigEndian.Uint16(rest))
		default:
			n = int(binary.BigEndian.Uint32(rest))
		}
		rest = rest[lengthSize:]
		if n <= 0 || n > len(rest) {
			return Frame{}, errBadAVCC
		}
		unit := rest[:n]
		rest = rest[n:]
		if unit[0]&0x1f == nalIDR {
			key = true
		}
		units = append(units, unit)
	}
	if len(units) == 0 {
		return Frame{}, errBadAVCC
	}
	size := 0
	if key {
		if len(params) == 0 {
			return Frame{}, errBadAVCC
		}
		for _, p := range params {
			size += len(startCode) + len(p)
		}
	}
	for _, u := range units {
		size += len(startCode) + len(u)
	}
	out := make([]byte, 0, size)
	if key {
		for _, p := range params {
			out = append(append(out, startCode...), p...)
		}
	}
	for _, u := range units {
		out = append(append(out, startCode...), u...)
	}
	return Frame{Data: out, Key: key}, nil
}

// nalTypes lists the NAL unit types of an Annex B stream, in order.
func nalTypes(stream []byte) []int {
	var types []int
	for i := 0; i+3 < len(stream); i++ {
		if stream[i] == 0 && stream[i+1] == 0 && stream[i+2] == 1 {
			types = append(types, int(stream[i+3]&0x1f))
			i += 3
		}
	}
	return types
}

// copyBGRA writes img into dst, a BGRA picture with stride bytes a row, as
// system encoders take it. dst must hold img's height rows.
func copyBGRA(dst []byte, stride int, img *image.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for y := 0; y < h; y++ {
		src := img.Pix[y*img.Stride : y*img.Stride+4*w]
		row := dst[y*stride : y*stride+4*w]
		for x := 0; x < 4*w; x += 4 {
			// RGBA in memory is R,G,B,A; BGRA swaps the first and third bytes.
			v := binary.LittleEndian.Uint32(src[x:])
			binary.LittleEndian.PutUint32(row[x:], v&0xff00ff00|(v&0xff)<<16|(v>>16)&0xff)
		}
	}
}

// splitAnnexB splits an Annex B stream into its NAL units, without start
// codes, whether they are three or four bytes long.
func splitAnnexB(stream []byte) [][]byte {
	var units [][]byte
	start := -1
	for i := 0; i+2 < len(stream); i++ {
		if stream[i] != 0 || stream[i+1] != 0 || stream[i+2] != 1 {
			continue
		}
		if start >= 0 {
			units = appendUnit(units, stream[start:i])
		}
		start = i + 3
		i += 2
	}
	if start >= 0 {
		units = appendUnit(units, stream[start:])
	}
	return units
}

// appendUnit adds a unit without the zero bytes that may trail it (the
// first byte of a four-byte start code), if anything is left.
func appendUnit(units [][]byte, unit []byte) [][]byte {
	for len(unit) > 0 && unit[len(unit)-1] == 0 {
		unit = unit[:len(unit)-1]
	}
	if len(unit) == 0 {
		return units
	}
	return append(units, unit)
}
