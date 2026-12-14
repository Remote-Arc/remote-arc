package desktopvideo

// Writing a macroblock's quantized coefficients as VP8 tokens (RFC 6386
// section 13), mirroring how the decoder reads them.

// tokenContext is, for each 4x4 column (above) or row (left) of a
// macroblock, whether the neighbouring block had a non-zero coefficient:
// four for Y, two each for U and V, one for Y2.
type tokenContext [9]bool

// mbCoeffs are one macroblock's levels in raster order within each block:
// 16 Y blocks, 4 U, 4 V, then Y2.
type mbCoeffs [25][16]int16

// writeTokens writes the macroblock's tokens and updates the contexts.
func writeTokens(w *boolWriter, probs *[numTypes][numBands][numContexts][numNodes]uint8, c *mbCoeffs, above, left *tokenContext) {
	nz := writeBlock(w, &probs[typeY2], &c[24], 0, ctxOf(above[8], left[8]))
	above[8], left[8] = nz, nz
	for i := 0; i < 16; i++ {
		x, y := i&3, i>>2
		nz := writeBlock(w, &probs[typeYNoDC], &c[i], 1, ctxOf(above[x], left[y]))
		above[x], left[y] = nz, nz
	}
	for i := 16; i < 24; i++ {
		plane := 4
		if i >= 20 {
			plane = 6
		}
		x, y := plane+(i&1), plane+(i&3)>>1
		nz := writeBlock(w, &probs[typeChroma], &c[i], 0, ctxOf(above[x], left[y]))
		above[x], left[y] = nz, nz
	}
}

func ctxOf(a, b bool) int {
	n := 0
	if a {
		n++
	}
	if b {
		n++
	}
	return n
}

// writeBlock writes one block's tokens from scan position first and reports
// whether any was non-zero.
func writeBlock(w *boolWriter, probs *[numBands][numContexts][numNodes]uint8, block *[16]int16, first, ctx int) bool {
	last := -1
	for i := 15; i >= first; i-- {
		if block[vp8Zigzag[i]] != 0 {
			last = i
			break
		}
	}
	p := &probs[vp8Bands[first]][ctx]
	if last < 0 {
		w.put(p[0], false)
		return false
	}
	w.put(p[0], true)
	for i := first; ; {
		v := int(block[vp8Zigzag[i]])
		i++
		if v == 0 {
			w.put(p[1], false)
			p = &probs[vp8Bands[i]][0]
			continue
		}
		w.put(p[1], true)
		a := v
		if a < 0 {
			a = -a
		}
		if a == 1 {
			w.put(p[2], false)
			p = &probs[vp8Bands[i]][1]
		} else {
			w.put(p[2], true)
			writeLevel(w, p, a)
			p = &probs[vp8Bands[i]][2]
		}
		w.putBit(v < 0)
		if i == 16 {
			return true
		}
		if i > last {
			w.put(p[0], false)
			return true
		}
		w.put(p[0], true)
	}
}

// writeLevel writes a magnitude of two or more.
func writeLevel(w *boolWriter, p *[numNodes]uint8, a int) {
	if a <= 4 {
		w.put(p[3], false)
		if a == 2 {
			w.put(p[4], false)
			return
		}
		w.put(p[4], true)
		w.put(p[5], a == 4)
		return
	}
	w.put(p[3], true)
	if a <= 10 {
		w.put(p[6], false)
		if a <= 6 {
			w.put(p[7], false)
			w.put(159, a == 6)
			return
		}
		w.put(p[7], true)
		e := a - 7
		w.put(165, e>>1 != 0)
		w.put(145, e&1 != 0)
		return
	}
	w.put(p[6], true)
	cat, base := 3, 67
	switch {
	case a < 19:
		cat, base = 0, 11
	case a < 35:
		cat, base = 1, 19
	case a < 67:
		cat, base = 2, 35
	}
	w.put(p[8], cat>>1 != 0)
	w.put(p[9+cat>>1], cat&1 != 0)
	extra := a - base
	tab := vp8Cat3456[cat]
	for k, prob := range tab {
		w.put(prob, (extra>>(len(tab)-1-k))&1 != 0)
	}
}
