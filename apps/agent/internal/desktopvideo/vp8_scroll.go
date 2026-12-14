package desktopvideo

import (
	"bytes"
	"encoding/binary"
	"math/bits"
)

// Finding a scroll: when a page scrolls, the rows of a changed macroblock
// were on the screen before, a few rows away. Every 16-pixel row of each
// column of macroblocks has a hash; a changed macroblock's rows are looked
// up among the previous picture's rows of the same column, and the shift
// most of them agree on becomes the frame's scroll vector, which each
// changed macroblock then tries (vp8_frame.go).

// maxScroll is the furthest a scroll is looked for, in pixels: within the
// reach of a VP8 vector.
const maxScroll = 240

type scrollFinder struct {
	height int
	old    []uint64 // the previous source's row hashes, column by column
	fresh  []uint64 // this frame's, for changed macroblocks only
	votes  []int32
}

func newScrollFinder(cols, height int) scrollFinder {
	return scrollFinder{
		height: height,
		old:    make([]uint64, cols*height),
		fresh:  make([]uint64, cols*height),
		votes:  make([]int32, 2*maxScroll+1),
	}
}

// rowHash is a hash of up to 16 bytes of one row.
func rowHash(b []byte) uint64 {
	var a, c uint64
	if len(b) == 16 {
		a, c = binary.LittleEndian.Uint64(b), binary.LittleEndian.Uint64(b[8:])
	} else {
		var pad [16]byte
		copy(pad[:], b)
		a, c = binary.LittleEndian.Uint64(pad[:]), binary.LittleEndian.Uint64(pad[8:])
		a ^= uint64(len(b))
	}
	h := a*0x9e3779b97f4a7c15 ^ bits.RotateLeft64(c*0xc2b2ae3d27d4eb4f, 31)
	return h ^ h>>29
}

// hashMB hashes the rows of macroblock (r, c) of src into fresh.
func (s *scrollFinder) hashMB(src nv12Picture, r, c int) {
	x0, x1 := c*16, min(c*16+16, src.width)
	col := s.fresh[c*s.height:]
	for y := r * 16; y < min(r*16+16, src.height); y++ {
		col[y] = rowHash(src.data[y*src.width+x0 : y*src.width+x1])
	}
}

// keepMB makes macroblock (r, c)'s fresh hashes the previous ones.
func (s *scrollFinder) keepMB(r, c int) {
	o := c*s.height + r*16
	n := min(16, s.height-r*16)
	copy(s.old[o:o+n], s.fresh[o:o+n])
}

// find is the scroll, in pixels, that most changed macroblocks agree on:
// each new row y was row y+d before. It is 0 when there is none.
func (s *scrollFinder) find(state []uint8, cols int) int {
	changed := 0
	for _, st := range state {
		if st == mbChanged {
			changed++
		}
	}
	if changed < 4 {
		return 0
	}
	clear(s.votes)
	step, samples := max(1, changed/256), 0
	for i, n := 0, 0; i < len(state); i++ {
		if state[i] != mbChanged {
			continue
		}
		if n++; n%step != 0 {
			continue
		}
		r, c := i/cols, i%cols
		fresh, old := s.fresh[c*s.height:(c+1)*s.height], s.old[c*s.height:(c+1)*s.height]
		// A pair of different rows, so a plain background does not match
		// everywhere.
		for y := r * 16; y < min(r*16+15, s.height-1); y++ {
			a, b := fresh[y], fresh[y+1]
			if a == b {
				continue
			}
			samples++
			for d := max(-maxScroll, -y); d <= min(maxScroll, s.height-2-y); d++ {
				if d != 0 && old[y+d] == a && old[y+d+1] == b {
					s.votes[d+maxScroll]++
				}
			}
			break
		}
	}
	best := 0
	for d, v := range s.votes {
		if v > s.votes[best] {
			best = d
		}
	}
	if v := int(s.votes[best]); v < 4 || v*4 < samples {
		return 0
	}
	return best - maxScroll
}

// movedMB reports whether changed macroblock (r, c) of src is the previous
// source moved by v and nothing else. The viewer's picture already shows it
// there, so it is coded as the move alone. Luma is compared, and chroma when
// it moved by whole chroma pixels; otherwise the decoder's half-pixel filter
// stands in for it until the picture is sharpened (movedQuality).
func (f *vp8Frames) movedMB(src nv12Picture, r, c int, v motion) bool {
	w, h := src.width, src.height
	d := int(v.row) >> 3
	x0, y0 := c*16, r*16
	if v.col != 0 || x0+16 > w || y0+16 > h || y0+d < 0 || y0+d+16 > h || !f.canMove(r, c, v) {
		return false
	}
	for y := y0; y < y0+16; y++ {
		if !bytes.Equal(src.data[y*w+x0:y*w+x0+16], f.prevSrc[(y+d)*w+x0:(y+d)*w+x0+16]) {
			return false
		}
	}
	if d%2 != 0 {
		return true
	}
	base := w * h
	for y := y0 / 2; y < y0/2+8; y++ {
		o, p := base+y*w+x0, base+(y+d/2)*w+x0
		if !bytes.Equal(src.data[o:o+16], f.prevSrc[p:p+16]) {
			return false
		}
	}
	return true
}

// movedQuality is the quantizer index a macroblock moved by v keeps: the
// coarsest of the ones it came from, and no finer than segment 0's when its
// chroma came through the half-pixel filter.
func (f *vp8Frames) movedQuality(r, c int, v motion) uint8 {
	d := int(v.row) >> 3
	top, bottom := (r*16+d)/16, (r*16+d+15)/16
	q := max(f.quality[top*f.cols+c], f.quality[bottom*f.cols+c])
	if d%2 != 0 {
		q = max(q, uint8(f.q[0]))
	}
	return q
}
