package desktopvideo

// Intra prediction of a 16x16 luma or 8x8 chroma block from the pixels
// already rebuilt above and to its left (RFC 6386 section 12.2). The
// encoder only picks a mode whose edges are inside the picture, so the
// specification's stand-in edge values (127 and 129) are never needed;
// DC uses whichever edges there are, as the decoder does.

// edges is what a block's prediction reads: the row above, the column to
// the left and the pixel above-left, with which of them exist.
type edges struct {
	above   [16]byte
	left    [16]byte
	corner  byte
	hasUp   bool
	hasLeft bool
}

// readEdges takes a block's edges from a plane of the picture being built.
func readEdges(plane []byte, stride, x, y, size int) edges {
	var e edges
	e.hasUp, e.hasLeft = y > 0, x > 0
	if e.hasUp {
		copy(e.above[:size], plane[(y-1)*stride+x:])
	}
	if e.hasLeft {
		for i := 0; i < size; i++ {
			e.left[i] = plane[(y+i)*stride+x-1]
		}
	}
	if e.hasUp && e.hasLeft {
		e.corner = plane[(y-1)*stride+x-1]
	}
	return e
}

// usable reports whether a mode reads only edges this block has.
func (e *edges) usable(mode int) bool {
	switch mode {
	case predV:
		return e.hasUp
	case predH:
		return e.hasLeft
	case predTM:
		return e.hasUp && e.hasLeft
	}
	return true
}

// predict fills dst (size by size, stride size) with mode's prediction.
func (e *edges) predict(mode, size int, dst []byte) {
	switch mode {
	case predV:
		for y := 0; y < size; y++ {
			copy(dst[y*size:y*size+size], e.above[:size])
		}
	case predH:
		for y := 0; y < size; y++ {
			row := dst[y*size : y*size+size]
			for x := range row {
				row[x] = e.left[y]
			}
		}
	case predTM:
		for y := 0; y < size; y++ {
			base := int32(e.left[y]) - int32(e.corner)
			row := dst[y*size : y*size+size]
			for x := range row {
				row[x] = clamp255(base + int32(e.above[x]))
			}
		}
	default:
		v := e.dc(size)
		for i := 0; i < size*size; i++ {
			dst[i] = v
		}
	}
}

// dc is the DC prediction: the average of the edges that exist, or 128.
func (e *edges) dc(size int) byte {
	shift := 3
	if size == 16 {
		shift = 4
	}
	sum := 0
	switch {
	case e.hasUp && e.hasLeft:
		for i := 0; i < size; i++ {
			sum += int(e.above[i]) + int(e.left[i])
		}
		return byte((sum + size) >> (shift + 1))
	case e.hasUp:
		for i := 0; i < size; i++ {
			sum += int(e.above[i])
		}
	case e.hasLeft:
		for i := 0; i < size; i++ {
			sum += int(e.left[i])
		}
	default:
		return 128
	}
	return byte((sum + size/2) >> shift)
}

// cost is about how far mode's prediction is from src, a size by size
// block: the sum of absolute differences over every other row, enough to
// choose a mode by. DC, V and H are measured without building the
// prediction; tmp holds TM's.
func (e *edges) cost(mode, size int, src, tmp []byte) int {
	s := 0
	switch mode {
	case predV:
		above := e.above[:size]
		for y := 0; y < size; y += 2 {
			for x, v := range src[y*size : y*size+size] {
				s += absDiff(v, above[x])
			}
		}
	case predH:
		for y := 0; y < size; y += 2 {
			l := e.left[y]
			for _, v := range src[y*size : y*size+size] {
				s += absDiff(v, l)
			}
		}
	case predTM:
		e.predict(predTM, size, tmp)
		return halfSAD(src, tmp, size)
	default:
		d := e.dc(size)
		for y := 0; y < size; y += 2 {
			for _, v := range src[y*size : y*size+size] {
				s += absDiff(v, d)
			}
		}
	}
	return s
}

func absDiff(a, b byte) int {
	d := int(a) - int(b)
	m := d >> 63
	return (d ^ m) - m
}

// halfSAD is the sum of absolute differences over every other row of two
// size-wide blocks.
func halfSAD(a, b []byte, size int) int {
	s := 0
	for y := 0; y < len(a); y += 2 * size {
		ra, rb := a[y:y+size], b[y:y+size]
		for x, v := range ra {
			s += absDiff(v, rb[x])
		}
	}
	return s
}

// sad is the sum of absolute differences of two blocks of n bytes.
func sad(a, b []byte) int {
	s := 0
	for i := range a {
		d := int(a[i]) - int(b[i])
		if d < 0 {
			d = -d
		}
		s += d
	}
	return s
}
