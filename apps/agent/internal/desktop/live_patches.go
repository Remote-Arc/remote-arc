package desktop

// Changed regions. With a Relay that paces numbered frames, every frame
// carries a number (seq). While every viewer can draw them, a frame after a
// whole one carries only the regions that changed, as small JPEGs drawn over
// the frame it names (base); a viewer that missed that frame asks for a
// whole one instead of drawing a wrong picture. Protected windows are masked
// on the whole capture before this, so no region ever shows one.

import (
	"encoding/base64"
	"hash/maphash"
	"image"
	"time"
)

const (
	// liveTile is the side of the squares compared between frames, in frame
	// pixels. It is a multiple of 16, so a region's JPEG blocks line up with
	// the whole frame's.
	liveTile = 64
	// liveMaxPatches is the most regions in one frame; more sends a whole frame.
	liveMaxPatches = 24
	// livePatchShare: when more of the frame than this changed, a whole frame
	// is about as large and replaces what the viewer stacked.
	livePatchShare = 0.5
	// liveKeyEvery is the longest time between whole frames while regions are
	// sent, also for a screen that does not change. It stays under the 15
	// seconds after which a viewer says its picture is no longer current.
	liveKeyEvery = 10 * time.Second
	// liveKeyArea sends a whole frame once the regions since the last one add
	// up to this many frames, which bounds what a viewer keeps stacked.
	liveKeyArea = 3.0
)

// livePatchState is what the Relay asked for and what the viewers last got.
type livePatchState struct {
	// paced: the Relay numbers and paces frames; it sent LiveWatch this session.
	paced bool
	// allowed: every viewer draws changed regions.
	allowed bool
	// wantKey: the next frame is whole.
	wantKey bool
	seq     int64
	// The last frame sent: its geometry and the hash of each tile.
	geometry liveGeometry
	tiles    []uint64
	keyAt    time.Time
	// area is the regions sent since the last whole frame, in frames.
	area float64
}

type liveGeometry struct {
	display                Rect
	width, height, quality int
}

// livePicture encodes a masked frame at its final size: the whole frame, or
// only its changed regions. It returns nil and true when nothing visible
// changed since the last frame, and false when encoding failed.
func (m *Manager) livePicture(img *image.RGBA, display Rect, quality int) (map[string]any, bool) {
	width, height := img.Bounds().Dx(), img.Bounds().Dy()
	m.live.mu.Lock()
	st := m.live.patch
	m.live.mu.Unlock()
	if !st.paced {
		data, ok := encodeLiveJPEG(img, quality)
		return map[string]any{"data": data}, ok
	}
	geometry := liveGeometry{display, width, height, quality}
	tiles := tileHashes(img)
	now := m.now()
	key := !st.allowed || st.wantKey || st.geometry != geometry || len(st.tiles) != len(tiles) ||
		now.Sub(st.keyAt) >= liveKeyEvery || st.area >= liveKeyArea
	var patches []map[string]any
	area := 0.0
	if !key {
		rects := changedRects(st.tiles, tiles, width, height)
		if len(rects) == 0 {
			return nil, true
		}
		for _, r := range rects {
			area += float64(r.Dx()*r.Dy()) / float64(width*height)
		}
		ok := false
		if len(rects) <= liveMaxPatches && area <= livePatchShare {
			patches, ok = encodePatches(img, rects, quality)
		}
		key = !ok
	}
	msg := map[string]any{}
	if key {
		data, ok := encodeLiveJPEG(img, quality)
		if !ok {
			return nil, false
		}
		msg["data"] = data
	} else {
		msg["patches"] = patches
	}
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	p := &m.live.patch
	p.seq++
	msg["seq"] = p.seq
	if key {
		p.keyAt, p.area, p.wantKey = now, 0, false
	} else {
		msg["base"] = p.seq - 1
		p.area += area
	}
	p.geometry, p.tiles = geometry, tiles
	return msg, true
}

// encodePatches encodes each region at the frame's quality, or reports false
// when together they would not fit one message.
func encodePatches(img *image.RGBA, rects []image.Rectangle, quality int) ([]map[string]any, bool) {
	out := make([]map[string]any, 0, len(rects))
	total := 0
	for _, r := range rects {
		data, err := jpegBytes(img.SubImage(r), quality)
		if err != nil {
			return nil, false
		}
		if total += len(data); total > liveMaxFrameBytes {
			return nil, false
		}
		out = append(out, map[string]any{
			"x": r.Min.X, "y": r.Min.Y, "w": r.Dx(), "h": r.Dy(),
			"data": base64.StdEncoding.EncodeToString(data),
		})
	}
	return out, true
}

// tileHashes hashes each liveTile square of the frame, row by row.
func tileHashes(img *image.RGBA) []uint64 {
	b := img.Bounds()
	cols, rows := tileCount(b.Dx()), tileCount(b.Dy())
	out := make([]uint64, cols*rows)
	var h maphash.Hash
	h.SetSeed(liveHashSeed)
	for ty := range rows {
		y0, y1 := b.Min.Y+ty*liveTile, min(b.Min.Y+(ty+1)*liveTile, b.Max.Y)
		for tx := range cols {
			x0, x1 := b.Min.X+tx*liveTile, min(b.Min.X+(tx+1)*liveTile, b.Max.X)
			h.Reset()
			for y := y0; y < y1; y++ {
				at := img.PixOffset(x0, y)
				_, _ = h.Write(img.Pix[at : at+(x1-x0)*4])
			}
			out[ty*cols+tx] = h.Sum64()
		}
	}
	return out
}

func tileCount(pixels int) int { return (pixels + liveTile - 1) / liveTile }

// changedRects joins the changed tiles into rectangles in frame pixels: runs
// of changed tiles along a row, extended down while the next row has the
// same run.
func changedRects(prev, next []uint64, width, height int) []image.Rectangle {
	cols := tileCount(width)
	type span struct{ from, to int }
	var rects []image.Rectangle
	open := map[span]int{}
	for ty := range tileCount(height) {
		still := map[span]int{}
		for tx := 0; tx < cols; {
			if prev[ty*cols+tx] == next[ty*cols+tx] {
				tx++
				continue
			}
			s := span{from: tx}
			for tx < cols && prev[ty*cols+tx] != next[ty*cols+tx] {
				tx++
			}
			s.to = tx
			y1 := min((ty+1)*liveTile, height)
			if i, ok := open[s]; ok {
				rects[i].Max.Y = y1
				still[s] = i
				continue
			}
			rects = append(rects, image.Rect(s.from*liveTile, ty*liveTile, min(s.to*liveTile, width), y1))
			still[s] = len(rects) - 1
		}
		open = still
	}
	return rects
}
