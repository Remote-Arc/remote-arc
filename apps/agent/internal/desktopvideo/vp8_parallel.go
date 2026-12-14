package desktopvideo

import (
	"runtime"
	"sync"
	"sync/atomic"
)

// A frame is coded by several goroutines. Steps that touch each macroblock
// alone go row by row in any order (eachRow). Coding needs the macroblocks
// above and to the left already rebuilt, for intra prediction, so each row
// follows the one above it a macroblock behind (wavefront) where it codes.

// eachRow runs do for every macroblock row, on f.workers goroutines.
func (f *vp8Frames) eachRow(do func(r int)) {
	if f.workers == 1 {
		for r := 0; r < f.rows; r++ {
			do(r)
		}
		return
	}
	var next atomic.Int32
	var wg sync.WaitGroup
	for w := 0; w < f.workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for r := int(next.Add(1)) - 1; r < f.rows; r = int(next.Add(1)) - 1 {
				do(r)
			}
		}()
	}
	wg.Wait()
}

// wavefront runs do for every macroblock in order along each row. A
// macroblock that reads its neighbours (reads reports which) waits until
// (r-1, c) is done as well; the others go ahead, so rows that have little to
// code do not wait for the rows above them.
func (f *vp8Frames) wavefront(reads func(r, c int) bool, do func(r, c int)) {
	if f.workers == 1 {
		for r := 0; r < f.rows; r++ {
			for c := 0; c < f.cols; c++ {
				do(r, c)
			}
		}
		return
	}
	done := make([]rowProgress, f.rows)
	f.eachRow(func(r int) {
		for c := 0; c < f.cols; c++ {
			for r > 0 && reads(r, c) && int(done[r-1].n.Load()) <= c {
				runtime.Gosched()
			}
			do(r, c)
			done[r].n.Store(int32(c + 1))
		}
	})
}

// rowProgress is how many macroblocks of a row are done, alone in its
// cache line: rows next to each other would otherwise share one, and every
// store would take it away from the processors coding the other rows.
type rowProgress struct {
	n atomic.Int32
	_ [60]byte
}

// writePartitions writes the token partitions side by side: row r goes in
// partition r % f.parts, as the decoder reads them.
func (f *vp8Frames) writePartitions() [][]byte {
	parts := make([][]byte, f.parts)
	var wg sync.WaitGroup
	for p := range parts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			parts[p] = f.writePartition(p)
		}()
	}
	wg.Wait()
	return parts
}

func (f *vp8Frames) writePartition(p int) []byte {
	w := newBoolWriter(make([]byte, 0, 4096))
	for r := p; r < f.rows; r += f.parts {
		for c := 0; c < f.cols; c++ {
			i := r*f.cols + c
			if f.modes[i].skip {
				continue
			}
			above, left := f.tokenContexts(r, c)
			writeTokens(&w, &vp8DefaultCoefProbs, &f.coeffs[i], &above, &left)
		}
	}
	return w.finish()
}

// tokenContexts are whether the blocks next to macroblock (r, c)'s, above
// and to the left, had non-zero levels: what the decoder carries from one
// macroblock to the next. A skipped macroblock has none.
func (f *vp8Frames) tokenContexts(r, c int) (above, left tokenContext) {
	bit := func(nz uint32, b int) bool { return nz>>b&1 != 0 }
	if r > 0 {
		nz := f.nz[(r-1)*f.cols+c]
		above = tokenContext{bit(nz, 12), bit(nz, 13), bit(nz, 14), bit(nz, 15), bit(nz, 18), bit(nz, 19), bit(nz, 22), bit(nz, 23), bit(nz, 24)}
	}
	if c > 0 {
		nz := f.nz[r*f.cols+c-1]
		left = tokenContext{bit(nz, 3), bit(nz, 7), bit(nz, 11), bit(nz, 15), bit(nz, 17), bit(nz, 19), bit(nz, 21), bit(nz, 23), bit(nz, 24)}
	}
	return above, left
}
