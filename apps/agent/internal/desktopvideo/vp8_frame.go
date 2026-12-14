package desktopvideo

import "runtime"

// vp8Frames is the state of a VP8 stream between frames: the picture the
// viewer has (ref), what each macroblock last was, and the source it came
// from, so a frame only codes the macroblocks that changed.
type vp8Frames struct {
	width, height int
	cols, rows    int
	workers       int // goroutines coding a frame
	parts         int // token partitions: 1, 2, 4 or 8

	ref, cur vp8Planes
	prevSrc  []byte // the last source frame, NV12
	scroll   scrollFinder
	started  bool

	state  []uint8 // this frame: mbSkip, mbChanged, mbMoved or mbRefine
	movedQ []uint8 // this frame: the quality a moved macroblock brings along
	modes  []mbMode
	coeffs []mbCoeffs
	nz     []uint32 // which of a macroblock's 25 blocks has a non-zero level
	coded  []bool   // coded this frame, so cur differs from ref there
	recode []bool   // coded last frame: copied into cur before this one

	// q is the quantizer index of each segment: 0 for what is changing, 1
	// for refining what has stopped changing.
	q       [2]int
	quant   [2]vp8Quant
	quality []uint8 // the quantizer index each macroblock was last coded with
	refined int     // where the search for macroblocks to refine goes on

	lastCoded int // macroblocks the last frame coded with coefficients
}

// What a frame does with a macroblock.
const (
	mbSkip    = iota // the same as before
	mbChanged        // coded with segment 0
	mbRefine         // unchanged, coded again with segment 1's finer quantizer
	mbMoved          // the previous source moved by the scroll, coded as the move alone
)

func newVP8Frames(width, height int) *vp8Frames {
	cols, rows := (width+15)/16, (height+15)/16
	n := cols * rows
	f := &vp8Frames{
		width: width, height: height, cols: cols, rows: rows,
		ref: newVP8Planes(cols, rows), cur: newVP8Planes(cols, rows),
		prevSrc: make([]byte, width*height*3/2),
		scroll:  newScrollFinder(cols, height),
		state:   make([]uint8, n), movedQ: make([]uint8, n),
		modes: make([]mbMode, n), coeffs: make([]mbCoeffs, n), nz: make([]uint32, n),
		coded: make([]bool, n), recode: make([]bool, n), quality: make([]uint8, n),
	}
	f.setWorkers(runtime.GOMAXPROCS(0))
	return f
}

// setWorkers sets how many goroutines code a frame, and as many token
// partitions as VP8 allows, so they write tokens side by side too.
func (f *vp8Frames) setWorkers(n int) {
	f.workers = min(max(n, 1), 8)
	f.parts = 1
	for f.parts*2 <= f.workers && f.parts*2 <= f.rows {
		f.parts *= 2
	}
}

// interGoodEnough is a residual small enough that intra prediction is not
// tried. Costs are measured on every other row, 192 pixels, so this is about
// five levels a pixel: what a page scrolled by part of a pixel, or a colour
// at half a pixel's offset, leaves. Such residuals cost few bits, and trying
// intra on each would take a third of a scrolling frame's time.
const interGoodEnough = 1024

// choose picks the cheapest prediction of a changed macroblock by how far
// it is from the source, preferring the previous picture when close, and
// leaves that prediction in pred.
func (f *vp8Frames) choose(r, c int, src *mbPixels, key bool, scroll motion, pred *mbPixels) mbMode {
	var tmp mbPixels
	best, bestCost := mbMode{}, int(^uint(0)>>1)
	if !key {
		// In a scroll most changed macroblocks are exactly where the scroll
		// moved them from, so that is tried first.
		moves := scroll != (motion{}) && f.canMove(r, c, scroll)
		if moves {
			f.ref.interPredict(r, c, scroll, pred)
			if *pred == *src {
				return mbMode{inter: true, mv: scroll}
			}
			best, bestCost = mbMode{inter: true, mv: scroll}, mbSAD(src, pred)+8
		}
		f.ref.interPredict(r, c, motion{}, &tmp)
		if cost := mbSAD(src, &tmp); cost <= bestCost {
			best, bestCost = mbMode{inter: true}, cost
			*pred = tmp
		}
		if bestCost <= interGoodEnough {
			return best
		}
	}
	ly := readEdges(f.cur.y, f.cur.stride, c*16, r*16, 16)
	lu := readEdges(f.cur.u, f.cur.stride/2, c*8, r*8, 8)
	lv := readEdges(f.cur.v, f.cur.stride/2, c*8, r*8, 8)
	uvMode, uvCost := predDC, int(^uint(0)>>1)
	for mode := predDC; mode <= predTM; mode++ {
		if !lu.usable(mode) {
			continue
		}
		if cost := lu.cost(mode, 8, src.u[:], tmp.u[:]) + lv.cost(mode, 8, src.v[:], tmp.v[:]); cost < uvCost {
			uvMode, uvCost = mode, cost
		}
	}
	// Intra costs more bits to say, so it has to be clearly better.
	penalty := 0
	if !key {
		penalty = 128
	}
	intra := false
	for mode := predDC; mode <= predTM; mode++ {
		if !ly.usable(mode) {
			continue
		}
		if cost := ly.cost(mode, 16, src.y[:], tmp.y[:]) + uvCost + penalty; cost < bestCost {
			best, bestCost, intra = mbMode{ymode: uint8(mode), uvmode: uint8(uvMode)}, cost, true
		}
	}
	if intra {
		ly.predict(int(best.ymode), 16, pred.y[:])
		lu.predict(int(best.uvmode), 8, pred.u[:])
		lv.predict(int(best.uvmode), 8, pred.v[:])
	}
	return best
}

// code transforms and quantizes macroblock (r, c), predicted by mode m as
// pred, and writes what the decoder will rebuild into cur.
func (f *vp8Frames) code(r, c int, m *mbMode, src, pred *mbPixels) {
	i := r*f.cols + c
	q := &f.quant[m.seg]
	co := &f.coeffs[i]
	if *src == *pred {
		// Nothing to add: the decoder shows the prediction as it is.
		*co = mbCoeffs{}
		f.nz[i], m.skip = 0, true
		f.cur.writeMB(r, c, pred)
		return
	}
	var blk, out, dcs [16]int16
	var nz uint32
	// Blocks this flat or flatter have only a DC coefficient (flatMost).
	yFlat, uvFlat := flatMost(q.y1AC), flatMost(q.uvAC)
	for b := 0; b < 16; b++ {
		co[b] = [16]int16{}
		sum, abs := residual(&blk, src.y[:], pred.y[:], 16, (b&3)*4, (b>>2)*4)
		if abs <= yFlat {
			dcs[b] = fdctDC(sum)
			continue
		}
		fdct4x4(&blk, &out)
		dcs[b] = out[0]
		if quantizeBlock(&out, &co[b], 1, q.y1AC, q.y1AC) {
			nz |= 1 << b
		}
	}
	co[24] = [16]int16{}
	fwalsh4x4(&dcs, &out)
	if quantizeBlock(&out, &co[24], 0, q.y2DC, q.y2AC) {
		nz |= 1 << 24
	}
	for b := 0; b < 8; b++ {
		plane, pp := src.u[:], pred.u[:]
		if b >= 4 {
			plane, pp = src.v[:], pred.v[:]
		}
		co[16+b] = [16]int16{}
		sum, abs := residual(&blk, plane, pp, 8, (b&1)*4, (b&3)>>1*4)
		if abs <= uvFlat {
			if l := quantize(fdctDC(sum), q.uvDC, true); l != 0 {
				co[16+b][0] = l
				nz |= 1 << (16 + b)
			}
			continue
		}
		fdct4x4(&blk, &out)
		if quantizeBlock(&out, &co[16+b], 0, q.uvDC, q.uvAC) {
			nz |= 1 << (16 + b)
		}
	}
	f.nz[i], m.skip = nz, nz == 0
	f.rebuild(r, c, co, pred, q, nz)
}

// residual takes a 4x4 block of source minus prediction at (x, y) and
// returns its sum and the sum of its absolute values.
func residual(dst *[16]int16, src, pred []byte, stride, x, y int) (sum, abs int32) {
	for j := 0; j < 4; j++ {
		o := (y+j)*stride + x
		s, p := src[o:o+4], pred[o:o+4]
		for k := 0; k < 4; k++ {
			d := int32(s[k]) - int32(p[k])
			dst[j*4+k] = int16(d)
			sum += d
			abs += (d ^ d>>31) - d>>31
		}
	}
	return sum, abs
}

// rebuild writes the decoder's picture of the macroblock into cur.
func (f *vp8Frames) rebuild(r, c int, co *mbCoeffs, pred *mbPixels, q *vp8Quant, nz uint32) {
	s, cs := f.cur.stride, f.cur.stride/2
	ydst := f.cur.y[r*16*s+c*16:]
	udst := f.cur.u[r*8*cs+c*8:]
	vdst := f.cur.v[r*8*cs+c*8:]
	var dc, dq, blk [16]int16
	if nz&(1<<24) != 0 {
		dq[0] = int16(int32(co[24][0]) * q.y2DC)
		for k := 1; k < 16; k++ {
			dq[k] = int16(int32(co[24][k]) * q.y2AC)
		}
		iwalsh4x4(&dq, &dc)
	}
	for b := 0; b < 16; b++ {
		x, y := (b&3)*4, (b>>2)*4
		blk[0] = dc[b]
		dequantAC(&blk, &co[b], q.y1AC, nz&(1<<b) != 0)
		addBlock(&blk, nz&(1<<b) != 0, pred.y[y*16+x:], 16, ydst[y*s+x:], s)
	}
	for b := 0; b < 8; b++ {
		x, y := (b&1)*4, (b&3)>>1*4
		pp, dst := pred.u[y*8+x:], udst[y*cs+x:]
		if b >= 4 {
			pp, dst = pred.v[y*8+x:], vdst[y*cs+x:]
		}
		has := nz&(1<<(16+b)) != 0
		blk[0] = int16(int32(co[16+b][0]) * q.uvDC)
		dequantAC(&blk, &co[16+b], q.uvAC, has)
		addBlock(&blk, has, pp, 8, dst, cs)
	}
}

// dequantAC sets blk's AC coefficients from levels, or to zero when the
// block has none.
func dequantAC(blk *[16]int16, levels *[16]int16, step int32, has bool) {
	if !has {
		clear(blk[1:])
		return
	}
	for k := 1; k < 16; k++ {
		blk[k] = int16(int32(levels[k]) * step)
	}
}

// addBlock adds the inverse transform of blk to a 4x4 prediction. With no
// AC coefficients the transform is the DC alone, as the decoder's own
// shortcut computes it.
func addBlock(blk *[16]int16, ac bool, pred []byte, predStride int, dst []byte, dstStride int) {
	if ac {
		idctAdd(blk, pred, predStride, dst, dstStride)
		return
	}
	d := int32(int16((int32(blk[0]) + 4) >> 3))
	if d == 0 {
		for j := 0; j < 4; j++ {
			copy(dst[j*dstStride:j*dstStride+4], pred[j*predStride:j*predStride+4])
		}
		return
	}
	for j := 0; j < 4; j++ {
		p := pred[j*predStride : j*predStride+4]
		o := dst[j*dstStride : j*dstStride+4]
		for k := 0; k < 4; k++ {
			o[k] = clamp255(int32(p[k]) + d)
		}
	}
}
