package desktopvideo

import "math/bits"

// Putting a VP8 frame together (RFC 6386 sections 9 and 19): the frame
// tag, the first partition (header and every macroblock's mode) and the
// partition of coefficient tokens. There is no loop filter: screens are
// mostly sharp edges, and the picture the encoder keeps is then exactly
// what the viewer decodes.

// encodeFrame codes src. Changed macroblocks use segment 0's quantizer;
// up to refine macroblocks that stopped changing are coded again with
// segment 1's finer one. It returns the frame and whether it is a key frame.
func (f *vp8Frames) encodeFrame(src nv12Picture, key bool, refine int) ([]byte, bool) {
	key = key || !f.started
	f.quant = [2]vp8Quant{vp8Quantizer(f.q[0]), vp8Quantizer(f.q[1])}
	f.eachRow(func(r int) {
		for c := 0; c < f.cols; c++ {
			i := r*f.cols + c
			if !key && f.recode[i] {
				f.cur.copyMB(&f.ref, r, c)
			}
			f.coded[i], f.state[i] = false, mbSkip
			if key || !src.sameMB(f.prevSrc, r, c) {
				f.state[i] = mbChanged
				f.scroll.hashMB(src, r, c)
			}
		}
	})
	var scroll motion
	if !key {
		scroll.row = int16(f.scroll.find(f.state, f.cols) * 8)
		if scroll != (motion{}) {
			// Before any coding, while prevSrc and quality are last frame's.
			f.eachRow(func(r int) {
				for c := 0; c < f.cols; c++ {
					if i := r*f.cols + c; f.state[i] == mbChanged && f.movedMB(src, r, c, scroll) {
						f.state[i], f.movedQ[i] = mbMoved, f.movedQuality(r, c, scroll)
					}
				}
			})
		}
		f.pickRefine(refine)
	}
	// Only a changed macroblock may be predicted from the pixels around it;
	// the others are predicted from the previous picture.
	changed := func(r, c int) bool { return f.state[r*f.cols+c] == mbChanged }
	f.wavefront(changed, func(r, c int) {
		i := r*f.cols + c
		var px, pred mbPixels
		switch f.state[i] {
		case mbChanged:
			src.load(r, c, &px)
			m := f.choose(r, c, &px, key, scroll, &pred)
			f.code(r, c, &m, &px, &pred)
			f.modes[i], f.coded[i], f.quality[i] = m, true, uint8(f.q[0])
			src.keepMB(f.prevSrc, r, c)
			f.scroll.keepMB(r, c)
		case mbMoved:
			f.ref.interPredict(r, c, scroll, &pred)
			f.cur.writeMB(r, c, &pred)
			f.modes[i], f.nz[i] = mbMode{inter: true, mv: scroll, skip: true}, 0
			f.coded[i], f.quality[i] = true, f.movedQ[i]
			src.keepMB(f.prevSrc, r, c)
			f.scroll.keepMB(r, c)
		case mbRefine:
			src.load(r, c, &px)
			m := mbMode{inter: true, seg: 1}
			f.ref.interPredict(r, c, motion{}, &pred)
			f.code(r, c, &m, &px, &pred)
			f.modes[i], f.coded[i], f.quality[i] = m, true, uint8(f.q[1])
		default:
			f.modes[i], f.nz[i] = mbMode{inter: true, skip: true}, 0
		}
	})
	f.lastCoded = 0
	for _, st := range f.state {
		if st == mbChanged || st == mbRefine {
			f.lastCoded++
		}
	}
	out := f.assemble(key)
	f.ref, f.cur = f.cur, f.ref
	f.recode, f.coded = f.coded, f.recode
	f.started = true
	return out, key
}

// pickRefine marks up to n unchanged macroblocks coarser than segment 1's
// quantizer to be coded again, going on from where the last frame stopped.
func (f *vp8Frames) pickRefine(n int) {
	total := len(f.state)
	for k := 0; k < total && n > 0; k++ {
		i := (f.refined + k) % total
		if f.state[i] == mbSkip && int(f.quality[i]) > f.q[1] {
			f.state[i] = mbRefine
			n--
			f.refined = i + 1
		}
	}
}

// assemble writes the frame from the modes and levels chosen.
func (f *vp8Frames) assemble(key bool) []byte {
	var skips, intras, fine int
	for i := range f.modes {
		m := &f.modes[i]
		if m.skip {
			skips++
		}
		if !m.inter {
			intras++
		}
		if m.seg == 1 {
			fine++
		}
	}
	n := len(f.modes)
	probSkip := probOf(n-skips, skips)
	probIntra := probOf(intras, n-intras)
	probSeg := probOf(n-fine, fine)

	w := newBoolWriter(make([]byte, 0, 1024+n/2))
	f.writeHeader(&w, key, probSkip, probIntra, probSeg)
	mvProbs := vp8MVProbs
	for r := 0; r < f.rows; r++ {
		for c := 0; c < f.cols; c++ {
			m := &f.modes[r*f.cols+c]
			w.put(255, false)
			w.put(probSeg, m.seg == 1)
			w.put(probSkip, m.skip)
			switch {
			case key:
				writeKeyModes(&w, m)
			case !m.inter:
				w.put(probIntra, false)
				writeIntraModes(&w, m)
			default:
				w.put(probIntra, true)
				w.put(255, false) // the last frame, never golden or altref
				writeInterMode(&w, f.modes, f.cols, f.rows, r, c, m.mv, &mvProbs)
			}
		}
	}
	first := w.finish()
	parts := f.writePartitions()

	size := 10 + len(first) + 3*len(parts)
	for _, p := range parts {
		size += len(p)
	}
	out := make([]byte, 0, size)
	tag := uint32(len(first))<<5 | 1<<4
	if !key {
		tag |= 1
	}
	out = append(out, byte(tag), byte(tag>>8), byte(tag>>16))
	if key {
		out = append(out, 0x9d, 0x01, 0x2a, byte(f.width), byte(f.width>>8), byte(f.height), byte(f.height>>8))
	}
	out = append(out, first...)
	// Every partition's size but the last, three bytes each.
	for _, p := range parts[:len(parts)-1] {
		out = append(out, byte(len(p)), byte(len(p)>>8), byte(len(p)>>16))
	}
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func (f *vp8Frames) writeHeader(w *boolWriter, key bool, probSkip, probIntra, probSeg uint8) {
	if key {
		w.putBit(false) // colour space: YUV
		w.putBit(false) // the decoder clamps
	}
	// Segmentation: a quantizer for each segment, and a map every frame.
	w.putBit(true)
	w.putBit(true)
	w.putBit(true)
	w.putBit(true) // absolute values
	for s := 0; s < 4; s++ {
		w.putBit(true)
		w.putSigned(f.q[min(s, 1)], 7)
	}
	for s := 0; s < 4; s++ {
		w.putBit(false) // no loop filter level
	}
	w.putBit(false) // the first map probability stays 255: segment 0 or 1
	w.putBit(true)
	w.putLiteral(uint32(probSeg), 8)
	w.putBit(false)

	w.putBit(false)                                            // filter type
	w.putLiteral(0, 6)                                         // filter level 0: no loop filter
	w.putLiteral(0, 3)                                         // sharpness
	w.putBit(false)                                            // no filter deltas
	w.putLiteral(uint32(bits.TrailingZeros(uint(f.parts))), 2) // token partitions
	w.putLiteral(uint32(f.q[0]), 7)
	for i := 0; i < 5; i++ {
		w.putBit(false) // no quantizer deltas
	}
	if !key {
		w.putBit(false)    // golden frame not refreshed
		w.putBit(false)    // altref not refreshed
		w.putLiteral(0, 2) // nothing copied to golden
		w.putLiteral(0, 2) // nor to altref
		w.putBit(false)    // sign biases
		w.putBit(false)
	}
	w.putBit(false) // probabilities are not kept: none change
	if !key {
		w.putBit(true) // this frame becomes the last frame
	}
	for t := range vp8CoefUpdateProbs {
		for b := range vp8CoefUpdateProbs[t] {
			for c := range vp8CoefUpdateProbs[t][b] {
				for _, p := range vp8CoefUpdateProbs[t][b][c] {
					w.put(p, false)
				}
			}
		}
	}
	w.putBit(true) // macroblocks say when they have no coefficients
	w.putLiteral(uint32(probSkip), 8)
	if key {
		return
	}
	w.putLiteral(uint32(probIntra), 8)
	w.putLiteral(255, 8) // the last frame
	w.putLiteral(128, 8) // golden or altref: never asked
	w.putBit(false)      // luma mode probabilities stay
	w.putBit(false)      // chroma mode probabilities stay
	for i := range vp8MVUpdateProbs {
		for _, p := range vp8MVUpdateProbs[i] {
			w.put(p, false)
		}
	}
}

// writeKeyModes writes a key frame macroblock's luma and chroma modes.
func writeKeyModes(w *boolWriter, m *mbMode) {
	p := &vp8KeyYModeProbs
	w.put(p[0], true) // not B_PRED
	switch m.ymode {
	case predDC, predV:
		w.put(p[1], false)
		w.put(p[2], m.ymode == predV)
	default:
		w.put(p[1], true)
		w.put(p[3], m.ymode == predTM)
	}
	writeUVMode(w, &vp8KeyUVModeProbs, m.uvmode)
}

// writeIntraModes writes an intra macroblock's modes in an inter frame.
func writeIntraModes(w *boolWriter, m *mbMode) {
	p := &vp8YModeProbs
	if m.ymode == predDC {
		w.put(p[0], false)
	} else {
		w.put(p[0], true)
		if m.ymode == predTM {
			w.put(p[1], true)
			w.put(p[3], false) // TM, not B_PRED
		} else {
			w.put(p[1], false)
			w.put(p[2], m.ymode == predH)
		}
	}
	writeUVMode(w, &vp8UVModeProbs, m.uvmode)
}

func writeUVMode(w *boolWriter, p *[3]uint8, mode uint8) {
	if mode == predDC {
		w.put(p[0], false)
		return
	}
	w.put(p[0], true)
	if mode == predV {
		w.put(p[1], false)
		return
	}
	w.put(p[1], true)
	w.put(p[2], mode == predTM)
}
