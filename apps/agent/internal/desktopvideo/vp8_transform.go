package desktopvideo

// VP8's 4x4 transforms (RFC 6386 section 14). The inverse ones are exactly
// the decoder's, 16-bit steps included, so the encoder's own picture is the
// one a viewer sees; the forward ones only have to be close to their
// inverse.

const (
	idctC1 = 20091 // cos(pi/8)*sqrt(2) - 1, in 1/65536
	idctS1 = 35468 // sin(pi/8)*sqrt(2), in 1/65536
)

// fdct4x4 transforms a 4x4 block of differences, row by row.
func fdct4x4(in *[16]int16, out *[16]int16) {
	var t [16]int32
	for i := 0; i < 4; i++ {
		r := in[i*4 : i*4+4]
		a := (int32(r[0]) + int32(r[3])) * 8
		b := (int32(r[1]) + int32(r[2])) * 8
		c := (int32(r[1]) - int32(r[2])) * 8
		d := (int32(r[0]) - int32(r[3])) * 8
		t[i*4] = a + b
		t[i*4+2] = a - b
		t[i*4+1] = (c*2217 + d*5352 + 14500) >> 12
		t[i*4+3] = (d*2217 - c*5352 + 7500) >> 12
	}
	for i := 0; i < 4; i++ {
		a := t[i] + t[12+i]
		b := t[4+i] + t[8+i]
		c := t[4+i] - t[8+i]
		d := t[i] - t[12+i]
		out[i] = int16((a + b + 7) >> 4)
		out[8+i] = int16((a - b + 7) >> 4)
		e := (c*2217 + d*5352 + 12000) >> 16
		if d != 0 {
			e++
		}
		out[4+i] = int16(e)
		out[12+i] = int16((d*2217 - c*5352 + 51000) >> 16)
	}
}

// idctAdd adds the inverse transform of coeffs to the 4x4 prediction at
// pred and writes the clamped result to dst; both have the given strides.
func idctAdd(coeffs *[16]int16, pred []byte, predStride int, dst []byte, dstStride int) {
	var t [16]int16
	for i := 0; i < 4; i++ {
		i0, i4, i8, i12 := int32(coeffs[i]), int32(coeffs[4+i]), int32(coeffs[8+i]), int32(coeffs[12+i])
		a := i0 + i8
		b := i0 - i8
		c := (i4 * idctS1 >> 16) - (i12 + (i12 * idctC1 >> 16))
		d := (i4 + (i4 * idctC1 >> 16)) + (i12 * idctS1 >> 16)
		t[i] = int16(a + d)
		t[12+i] = int16(a - d)
		t[4+i] = int16(b + c)
		t[8+i] = int16(b - c)
	}
	for r := 0; r < 4; r++ {
		i0, i1, i2, i3 := int32(t[r*4]), int32(t[r*4+1]), int32(t[r*4+2]), int32(t[r*4+3])
		a := i0 + i2
		b := i0 - i2
		c := (i1 * idctS1 >> 16) - (i3 + (i3 * idctC1 >> 16))
		d := (i1 + (i1 * idctC1 >> 16)) + (i3 * idctS1 >> 16)
		row := [4]int32{(a + d + 4) >> 3, (b + c + 4) >> 3, (b - c + 4) >> 3, (a - d + 4) >> 3}
		p := pred[r*predStride : r*predStride+4]
		o := dst[r*dstStride : r*dstStride+4]
		for c := 0; c < 4; c++ {
			o[c] = clamp255(int32(int16(row[c])) + int32(p[c]))
		}
	}
}

// fwalsh4x4 transforms the 16 DC values of a macroblock's luma blocks.
func fwalsh4x4(in *[16]int16, out *[16]int16) {
	var t [16]int32
	for i := 0; i < 4; i++ {
		r := in[i*4 : i*4+4]
		a := (int32(r[0]) + int32(r[2])) * 4
		d := (int32(r[1]) + int32(r[3])) * 4
		c := (int32(r[1]) - int32(r[3])) * 4
		b := (int32(r[0]) - int32(r[2])) * 4
		t[i*4] = a + d
		if a != 0 {
			t[i*4]++
		}
		t[i*4+1] = b + c
		t[i*4+2] = b - c
		t[i*4+3] = a - d
	}
	for i := 0; i < 4; i++ {
		a := t[i] + t[8+i]
		d := t[4+i] + t[12+i]
		c := t[4+i] - t[12+i]
		b := t[i] - t[8+i]
		v := [4]int32{a + d, b + c, b - c, a - d}
		for k := range v {
			if v[k] < 0 {
				v[k]++
			}
			out[k*4+i] = int16((v[k] + 3) >> 3)
		}
	}
}

// iwalsh4x4 is the decoder's inverse: it gives each luma block its DC.
func iwalsh4x4(in *[16]int16, dc *[16]int16) {
	var t [16]int16
	for i := 0; i < 4; i++ {
		a := int32(in[i]) + int32(in[12+i])
		b := int32(in[4+i]) + int32(in[8+i])
		c := int32(in[4+i]) - int32(in[8+i])
		d := int32(in[i]) - int32(in[12+i])
		t[i] = int16(a + b)
		t[4+i] = int16(c + d)
		t[8+i] = int16(a - b)
		t[12+i] = int16(d - c)
	}
	for i := 0; i < 4; i++ {
		a := int32(t[i*4]) + int32(t[i*4+3])
		b := int32(t[i*4+1]) + int32(t[i*4+2])
		c := int32(t[i*4+1]) - int32(t[i*4+2])
		d := int32(t[i*4]) - int32(t[i*4+3])
		dc[i*4] = int16((a + b + 3) >> 3)
		dc[i*4+1] = int16((c + d + 3) >> 3)
		dc[i*4+2] = int16((a - b + 3) >> 3)
		dc[i*4+3] = int16((d - c + 3) >> 3)
	}
}

// acZero is the smallest coefficient that quantize does not round to zero
// with an AC step.
func acZero(step int32) int32 { return step - step*3/8 }

// flatMost is the largest sum of a 4x4 residual's absolute values S whose
// AC coefficients all round to zero with acStep. Through fdct4x4's two
// passes no AC coefficient exceeds 0.854*S + 2.34 (the 5352/4096 and
// 5352/65536 weights with their rounding), less than 7S/8 + 4, so
// 7S + 32 < 8*acZero is enough. Such a block needs only its DC, fdctDC.
// A block of zeros always counts, and has no coefficients at all.
func flatMost(acStep int32) int32 { return max((8*acZero(acStep)-33)/7, 0) }

// fdctDC is fdct4x4's DC coefficient from the sum of the residual.
func fdctDC(sum int32) int16 { return int16((8*sum + 7) >> 4) }

// quantizeBlock quantizes a block's coefficients from scan position first
// on into levels, DC with dcStep and the rest with acStep, and reports
// whether any level is not zero.
func quantizeBlock(c, levels *[16]int16, first int, dcStep, acStep int32) bool {
	// Below this a coefficient rounds to zero, as most do.
	acZero := int16(acZero(acStep))
	any := false
	for k := first; k < 16; k++ {
		v := c[k]
		if k == 0 {
			if l := quantize(v, dcStep, true); l != 0 {
				levels[0], any = l, true
			}
			continue
		}
		if v < acZero && v > -acZero {
			continue
		}
		if l := quantize(v, acStep, false); l != 0 {
			levels[k], any = l, true
		}
	}
	return any
}

// quantize turns a coefficient into a level. A little less than half a step
// rounds down, so noise does not cost bits.
func quantize(c int16, step int32, dc bool) int16 {
	v := int32(c)
	neg := v < 0
	if neg {
		v = -v
	}
	bias := step * 3 / 8
	if dc {
		bias = step / 2
	}
	level := (v + bias) / step
	if level > 2047 {
		level = 2047
	}
	if neg {
		return int16(-level)
	}
	return int16(level)
}

func clamp255(v int32) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(v)
}
