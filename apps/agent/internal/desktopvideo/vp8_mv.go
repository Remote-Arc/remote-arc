package desktopvideo

// Inter macroblock modes and motion vectors (RFC 6386 sections 16 to 18).
// A vector is in the decoder's units: eighths of a pixel, always even. The
// encoder only uses whole even pixels, so chroma needs no filtering, and a
// vector always keeps its block inside the picture.

type motion struct{ row, col int16 }

// mbMode is what the encoder chose for a macroblock.
type mbMode struct {
	inter  bool
	mv     motion // inter only
	ymode  uint8  // intra only
	uvmode uint8  // intra only
	skip   bool   // no non-zero coefficient
	seg    uint8  // segment: which quantizer
}

const (
	cntIntra = iota // the weight of zero vectors, despite the name
	cntNearest
	cntNear
	cntSplit
)

// nearMVs finds the vectors of the neighbours above, left and above-left,
// with their weights, as the decoder does before reading an inter mode.
func nearMVs(modes []mbMode, cols, r, c int) (cnt [4]int, near [4]motion, n int) {
	consider := func(m *mbMode, weight int, isAbove bool) {
		if !m.inter {
			return
		}
		if m.mv == (motion{}) {
			cnt[cntIntra] += weight
			return
		}
		if isAbove || m.mv != near[n] {
			n++
			near[n] = m.mv
		}
		cnt[n] += weight
	}
	if r > 0 {
		consider(&modes[(r-1)*cols+c], 2, true)
	}
	if c > 0 {
		consider(&modes[r*cols+c-1], 2, false)
	}
	if r > 0 && c > 0 {
		consider(&modes[(r-1)*cols+c-1], 1, false)
	}
	return cnt, near, n
}

// clampMV keeps a near vector within a block of the picture's edges, as
// the decoder does for NEARESTMV, NEARMV and the base of NEWMV.
func clampMV(v motion, cols, rows, r, c int) motion {
	left, right := -(c*16)<<3-128, ((cols-1-c)*16)<<3+128
	top, bottom := -(r*16)<<3-128, ((rows-1-r)*16)<<3+128
	v.col = int16(min(max(int(v.col), left), right))
	v.row = int16(min(max(int(v.row), top), bottom))
	return v
}

// writeInterMode writes an inter macroblock's mode and vector, choosing
// whichever of ZEROMV, NEARESTMV, NEARMV and NEWMV gives its vector.
func writeInterMode(w *boolWriter, modes []mbMode, cols, rows, r, c int, mv motion, mvProbs *[2][mvProbs]uint8) {
	cnt, near, n := nearMVs(modes, cols, r, c)
	if mv == (motion{}) {
		w.put(vp8ModeContexts[cnt[cntIntra]][0], false)
		return
	}
	w.put(vp8ModeContexts[cnt[cntIntra]][0], true)
	if cnt[cntSplit] > 0 && near[n] == near[cntNearest] {
		cnt[cntNearest]++
	}
	if cnt[cntNear] > cnt[cntNearest] {
		cnt[cntNearest], cnt[cntNear] = cnt[cntNear], cnt[cntNearest]
		near[cntNearest], near[cntNear] = near[cntNear], near[cntNearest]
	}
	if mv == clampMV(near[cntNearest], cols, rows, r, c) {
		w.put(vp8ModeContexts[cnt[cntNearest]][1], false)
		return
	}
	w.put(vp8ModeContexts[cnt[cntNearest]][1], true)
	if mv == clampMV(near[cntNear], cols, rows, r, c) {
		w.put(vp8ModeContexts[cnt[cntNear]][2], false)
		return
	}
	w.put(vp8ModeContexts[cnt[cntNear]][2], true)
	best := near[cntIntra]
	if cnt[cntNearest] >= cnt[cntIntra] {
		best = near[cntNearest]
	}
	best = clampMV(best, cols, rows, r, c)
	// No neighbour uses SPLITMV, so its context is always 0.
	w.put(vp8ModeContexts[0][3], false)
	writeMVComponent(w, int(mv.row-best.row)/2, &mvProbs[0])
	writeMVComponent(w, int(mv.col-best.col)/2, &mvProbs[1])
}

// writeMVComponent writes one component in quarter pixels.
func writeMVComponent(w *boolWriter, v int, p *[mvProbs]uint8) {
	a := v
	if a < 0 {
		a = -a
	}
	if a < 8 {
		w.put(p[mvIsShort], false)
		hi, mid, lo := a>>2 != 0, a>>1&1 != 0, a&1 != 0
		w.put(p[mvShort], hi)
		if !hi {
			w.put(p[mvShort+1], mid)
			if !mid {
				w.put(p[mvShort+2], lo)
			} else {
				w.put(p[mvShort+3], lo)
			}
		} else {
			w.put(p[mvShort+4], mid)
			if !mid {
				w.put(p[mvShort+5], lo)
			} else {
				w.put(p[mvShort+6], lo)
			}
		}
	} else {
		w.put(p[mvIsShort], true)
		for i := 0; i < 3; i++ {
			w.put(p[mvLong+i], a>>i&1 != 0)
		}
		for i := 9; i > 3; i-- {
			w.put(p[mvLong+i], a>>i&1 != 0)
		}
		if a&0xfff0 != 0 {
			w.put(p[mvLong+3], a>>3&1 != 0)
		}
	}
	if a != 0 {
		w.put(p[mvSign], v < 0)
	}
}
