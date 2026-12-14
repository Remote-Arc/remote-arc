package desktopvideo

import "bytes"

// The picture a VP8 frame is made from: an NV12 frame of the screen, read
// one macroblock at a time, with the right and bottom edges repeated where
// the picture is not a whole number of macroblocks.

// mbPixels is one macroblock: 16x16 luma, 8x8 of each chroma plane.
type mbPixels struct {
	y    [256]byte
	u, v [64]byte
}

// nv12Picture is an NV12 frame: width*height luma, then interleaved
// chroma at half the size.
type nv12Picture struct {
	data          []byte
	width, height int
}

func (p nv12Picture) load(r, c int, mb *mbPixels) {
	w, h := p.width, p.height
	x0, y0 := c*16, r*16
	luma, chroma := p.data[:w*h], p.data[w*h:]
	if x0+16 <= w && y0+16 <= h {
		for y := 0; y < 16; y++ {
			copy(mb.y[y*16:y*16+16], luma[(y0+y)*w+x0:])
		}
		for y := 0; y < 8; y++ {
			row := chroma[(y0/2+y)*w+x0 : (y0/2+y)*w+x0+16]
			u, v := mb.u[y*8:y*8+8], mb.v[y*8:y*8+8]
			for x := 0; x < 8; x++ {
				u[x], v[x] = row[2*x], row[2*x+1]
			}
		}
		return
	}
	for y := 0; y < 16; y++ {
		row := luma[min(y0+y, h-1)*w:]
		dst := mb.y[y*16 : y*16+16]
		if x0+16 <= w {
			copy(dst, row[x0:x0+16])
			continue
		}
		for x := range dst {
			dst[x] = row[min(x0+x, w-1)]
		}
	}
	cw, ch := w/2, h/2
	for y := 0; y < 8; y++ {
		row := chroma[min(y0/2+y, ch-1)*w:]
		for x := 0; x < 8; x++ {
			sx := min(x0/2+x, cw-1) * 2
			mb.u[y*8+x], mb.v[y*8+x] = row[sx], row[sx+1]
		}
	}
}

// sameMB reports whether macroblock (r, c) is the same in both pictures.
func (p nv12Picture) sameMB(prev []byte, r, c int) bool {
	w, h := p.width, p.height
	x0, x1 := c*16, min(c*16+16, w)
	for y := r * 16; y < min(r*16+16, h); y++ {
		if !bytes.Equal(p.data[y*w+x0:y*w+x1], prev[y*w+x0:y*w+x1]) {
			return false
		}
	}
	base := w * h
	for y := r * 8; y < min(r*8+8, h/2); y++ {
		o := base + y*w
		if !bytes.Equal(p.data[o+x0:o+x1], prev[o+x0:o+x1]) {
			return false
		}
	}
	return true
}

// keepMB copies macroblock (r, c) of the picture into prev.
func (p nv12Picture) keepMB(prev []byte, r, c int) {
	w, h := p.width, p.height
	x0, x1 := c*16, min(c*16+16, w)
	for y := r * 16; y < min(r*16+16, h); y++ {
		copy(prev[y*w+x0:y*w+x1], p.data[y*w+x0:y*w+x1])
	}
	base := w * h
	for y := r * 8; y < min(r*8+8, h/2); y++ {
		o := base + y*w
		copy(prev[o+x0:o+x1], p.data[o+x0:o+x1])
	}
}

// vp8Planes is a picture as the decoder holds it: whole macroblocks.
type vp8Planes struct {
	y, u, v []byte
	stride  int // luma; chroma is half
}

func newVP8Planes(cols, rows int) vp8Planes {
	return vp8Planes{
		y:      make([]byte, cols*16*rows*16),
		u:      make([]byte, cols*8*rows*8),
		v:      make([]byte, cols*8*rows*8),
		stride: cols * 16,
	}
}

// copyMB copies macroblock (r, c) from src.
func (p *vp8Planes) copyMB(src *vp8Planes, r, c int) {
	s, cs := p.stride, p.stride/2
	for y := 0; y < 16; y++ {
		o := (r*16+y)*s + c*16
		copy(p.y[o:o+16], src.y[o:o+16])
	}
	for y := 0; y < 8; y++ {
		o := (r*8+y)*cs + c*8
		copy(p.u[o:o+8], src.u[o:o+8])
		copy(p.v[o:o+8], src.v[o:o+8])
	}
}

// writeMB writes mb as macroblock (r, c).
func (p *vp8Planes) writeMB(r, c int, mb *mbPixels) {
	s, cs := p.stride, p.stride/2
	for y := 0; y < 16; y++ {
		o := (r*16+y)*s + c*16
		copy(p.y[o:o+16], mb.y[y*16:y*16+16])
	}
	for y := 0; y < 8; y++ {
		o := (r*8+y)*cs + c*8
		copy(p.u[o:o+8], mb.u[y*8:y*8+8])
		copy(p.v[o:o+8], mb.v[y*8:y*8+8])
	}
}

// readMB reads the macroblock whose top-left pixel is (x, y) in luma
// pixels; x and y are even, so chroma starts at whole pixels too.
func (p *vp8Planes) readMB(x, y int, mb *mbPixels) {
	s, cs := p.stride, p.stride/2
	for i := 0; i < 16; i++ {
		copy(mb.y[i*16:i*16+16], p.y[(y+i)*s+x:])
	}
	for i := 0; i < 8; i++ {
		o := (y/2+i)*cs + x/2
		copy(mb.u[i*8:i*8+8], p.u[o:])
		copy(mb.v[i*8:i*8+8], p.v[o:])
	}
}
