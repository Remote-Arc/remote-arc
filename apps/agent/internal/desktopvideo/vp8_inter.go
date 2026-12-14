package desktopvideo

// Inter prediction from the previous picture (RFC 6386 section 18). Luma
// vectors are whole pixels, so luma is copied. Chroma moves half as far, so
// an odd vector lands between chroma pixels and is filtered with the
// decoder's six-tap filter, exactly as libvpx does it.

var vp8SubPelFilters = [8][6]int32{
	{0, 0, 128, 0, 0, 0},
	{0, -6, 123, 12, -1, 0},
	{2, -11, 108, 36, -8, 1},
	{0, -9, 93, 50, -6, 0},
	{3, -16, 77, 77, -16, 3},
	{0, -6, 50, 93, -9, 0},
	{1, -8, 36, 108, -11, 2},
	{0, -1, 12, 123, -6, 0},
}

// chromaMV is the decoder's chroma vector for a macroblock's vector v, in
// eighths of a chroma pixel.
func chromaMV(v motion) (row, col int) {
	half := func(x int) int {
		if x < 0 {
			return (x - 1) / 2
		}
		return (x + 1) / 2
	}
	return half(int(v.row)), half(int(v.col))
}

// canMove reports whether macroblock (r, c) moved by v reads only pixels of
// the picture, the six-tap filter's reach included, so no decoder has to
// make up what lies beyond its edges.
func (f *vp8Frames) canMove(r, c int, v motion) bool {
	if v.row&7 != 0 || v.col&7 != 0 {
		return false // whole luma pixels only
	}
	x, y := c*16+int(v.col)>>3, r*16+int(v.row)>>3
	if x < 0 || y < 0 || x+16 > f.cols*16 || y+16 > f.rows*16 {
		return false
	}
	cr, cc := chromaMV(v)
	cx, cy := c*8+cc>>3, r*8+cr>>3
	if cr&7 != 0 && (cy < 2 || cy+11 > f.rows*8) {
		return false
	}
	return cc&7 == 0 || (cx >= 2 && cx+11 <= f.cols*8)
}

// interPredict builds the prediction of macroblock (r, c) moved by v, which
// canMove allowed.
func (p *vp8Planes) interPredict(r, c int, v motion, pred *mbPixels) {
	s, cs := p.stride, p.stride/2
	x, y := c*16+int(v.col)>>3, r*16+int(v.row)>>3
	for i := 0; i < 16; i++ {
		copy(pred.y[i*16:i*16+16], p.y[(y+i)*s+x:])
	}
	cr, cc := chromaMV(v)
	cx, cy := c*8+cc>>3, r*8+cr>>3
	if cr&7 == 0 && cc&7 == 0 {
		for i := 0; i < 8; i++ {
			o := (cy+i)*cs + cx
			copy(pred.u[i*8:i*8+8], p.u[o:])
			copy(pred.v[i*8:i*8+8], p.v[o:])
		}
		return
	}
	sixtap8x8(p.u, cs, cx, cy, cc&7, cr&7, pred.u[:])
	sixtap8x8(p.v, cs, cx, cy, cc&7, cr&7, pred.v[:])
}

// sixtap8x8 is libvpx's vp8_sixtap_predict8x8: a horizontal pass over the
// rows the vertical one needs, each result rounded and clamped, then the
// vertical pass. A zero offset's filter passes pixels through unchanged.
func sixtap8x8(plane []byte, stride, x, y, fx, fy int, dst []byte) {
	if fx == 0 {
		// Vertical only, as a scroll is: the horizontal pass changes nothing.
		vf := &vp8SubPelFilters[fy]
		for j := 0; j < 8; j++ {
			r0 := plane[(y+j-2)*stride+x:]
			r1, r2 := plane[(y+j-1)*stride+x:], plane[(y+j)*stride+x:]
			r3, r4 := plane[(y+j+1)*stride+x:], plane[(y+j+2)*stride+x:]
			r5 := plane[(y+j+3)*stride+x:]
			out := dst[j*8 : j*8+8]
			for i := range out {
				sum := 64 + vf[0]*int32(r0[i]) + vf[1]*int32(r1[i]) + vf[2]*int32(r2[i]) +
					vf[3]*int32(r3[i]) + vf[4]*int32(r4[i]) + vf[5]*int32(r5[i])
				out[i] = clamp255(sum >> 7)
			}
		}
		return
	}
	var mid [13][8]int32
	j0, j1 := 0, 13
	if fy == 0 {
		j0, j1 = 2, 10
	}
	hf := &vp8SubPelFilters[fx]
	for j := j0; j < j1; j++ {
		row := plane[(y+j-2)*stride:]
		for i := 0; i < 8; i++ {
			if fx == 0 {
				mid[j][i] = int32(row[x+i])
				continue
			}
			sum := int32(64)
			for k, tap := range hf {
				sum += tap * int32(row[x+i+k-2])
			}
			mid[j][i] = int32(clamp255(sum >> 7))
		}
	}
	vf := &vp8SubPelFilters[fy]
	for j := 0; j < 8; j++ {
		for i := 0; i < 8; i++ {
			if fy == 0 {
				dst[j*8+i] = byte(mid[j+2][i])
				continue
			}
			sum := int32(64)
			for k, tap := range vf {
				sum += tap * mid[j+k][i]
			}
			dst[j*8+i] = clamp255(sum >> 7)
		}
	}
}

// mbSAD is about how far a prediction is from the source, over all three
// planes, on every other row as edges.cost measures it.
func mbSAD(src, pred *mbPixels) int {
	return halfSAD(src.y[:], pred.y[:], 16) + halfSAD(src.u[:], pred.u[:], 8) + halfSAD(src.v[:], pred.v[:], 8)
}
