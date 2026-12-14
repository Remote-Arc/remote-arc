package desktopvideo

import (
	"encoding/binary"
	"image"
	"runtime"
	"sync"
)

// X11 gives a 24-bit screen as 32-bit pixels in blue, green, red order with
// one unused byte (BGRX). These turn such a picture into NV12 with toNV12's
// colours, on every processor when there is much to do.

// bandMin is the fewest 2×2 blocks worth a goroutine of their own.
const bandMin = 64 * 1024

// bgrxToNV12 converts the rectangle r of a BGRX picture into the same place
// of a width by height NV12 picture. src holds r's pixels from its top-left
// corner, rows stride bytes apart. r's corners are even, so it covers whole
// 2×2 blocks.
func bgrxToNV12(dst []byte, width, height int, src []byte, stride int, r image.Rectangle) {
	luma, chroma := dst[:width*height], dst[width*height:]
	w := r.Dx()
	inBands(w/2, r.Dy()/2, func(by0, by1 int) {
		for y := 2 * by0; y < 2*by1; y += 2 {
			top, bottom := src[y*stride:y*stride+4*w], src[(y+1)*stride:(y+1)*stride+4*w]
			row := (r.Min.Y+y)*width + r.Min.X
			lt, lb := luma[row:row+w], luma[row+width:row+width+w]
			c := chroma[(r.Min.Y+y)/2*width+r.Min.X:][:w]
			x := 0
			for ; x+3 < len(lt) && x+3 < len(lb) && x+3 < len(c); x += 4 {
				tr, tg, tb := bgrxLanes(top[4*x:])
				br, bg, bb := bgrxLanes(bottom[4*x:])
				putLanes(lt[x:x+4], lumaLanes(tr, tg, tb))
				putLanes(lb[x:x+4], lumaLanes(br, bg, bb))
				putChroma(c[x:x+4], blockSums(tr+br), blockSums(tg+bg), blockSums(tb+bb))
			}
			if x+1 < len(lt) {
				p, q := top[4*x:4*x+8], bottom[4*x:4*x+8]
				lt[x] = lumaRGB(int(p[2]), int(p[1]), int(p[0]))
				lt[x+1] = lumaRGB(int(p[6]), int(p[5]), int(p[4]))
				lb[x] = lumaRGB(int(q[2]), int(q[1]), int(q[0]))
				lb[x+1] = lumaRGB(int(q[6]), int(q[5]), int(q[4]))
				red := int(p[2]) + int(p[6]) + int(q[2]) + int(q[6])
				green := int(p[1]) + int(p[5]) + int(q[1]) + int(q[5])
				blue := int(p[0]) + int(p[4]) + int(q[0]) + int(q[4])
				c[x], c[x+1] = chromaRGB(red, green, blue)
			}
		}
	})
}

// The fast path works on four pixels at once, each in a 16-bit lane of one
// 64-bit number, with lumaRGB's and chromaRGB's arithmetic exactly: no lane
// grows past 16 bits (or 32 for colour), so none carries into the next.

// byteLanes picks the low byte of each 32-bit half.
const byteLanes = 0x000000ff000000ff

// bgrxLanes reads four BGRX pixels and returns their red, green and blue,
// one 16-bit lane each: lane 0 is the first pixel, 1 the third, 2 the
// second and 3 the fourth.
func bgrxLanes(px []byte) (r, g, b uint64) {
	a, c := binary.LittleEndian.Uint64(px), binary.LittleEndian.Uint64(px[8:])
	r = a>>16&byteLanes | c&(byteLanes<<16)
	g = a>>8&byteLanes | c<<8&(byteLanes<<16)
	b = a&byteLanes | c<<16&(byteLanes<<16)
	return r, g, b
}

// lumaLanes is lumaRGB of each lane: at most 66+129+25 = 220 times 255 plus
// 128 before the shift, which fits 16 bits.
func lumaLanes(r, g, b uint64) uint64 {
	return (66*r+129*g+25*b+0x0080008000800080)>>8&0x00ff00ff00ff00ff + 0x0010001000100010
}

// putLanes writes the four lanes' low bytes in pixel order.
func putLanes(out []byte, v uint64) {
	out[0], out[1], out[2], out[3] = byte(v), byte(v>>32), byte(v>>16), byte(v>>48)
}

// blockSums adds the lanes of two side-by-side 2×2 blocks (lanes 0 and 2,
// and 1 and 3, from the top and bottom rows added already) into one 32-bit
// lane each, the first block's low.
func blockSums(v uint64) uint64 {
	v += v >> 32
	return v&0xffff | v&0xffff0000<<16
}

// putChroma writes chromaRGB of two blocks from their sums. chromaRGB's
// negative terms become 1020 less each sum (the most four pixels add up
// to), and the constant that takes back moves into the rounding, so every
// lane stays positive and below 2^32 with the same result:
// (x+512)>>10 + 128 = (x + 112*1020 + 17344)>>10 when x is the sum with
// the negative terms.
func putChroma(out []byte, r, g, b uint64) {
	const most, round = 1020 | 1020<<32, 17344 | 17344<<32
	cb := (112*b + 38*(most-r) + 74*(most-g) + round) >> 10 & byteLanes
	cr := (112*r + 94*(most-g) + 18*(most-b) + round) >> 10 & byteLanes
	out[0], out[1], out[2], out[3] = byte(cb), byte(cr), byte(cb>>32), byte(cr>>32)
}

// scaleBGRXToNV12 shrinks a srcW by srcH BGRX picture into the rectangle r
// of a width by height NV12 picture: each pixel is the average of the source
// pixels it covers. src holds scaledSource(r)'s pixels from its top-left
// corner, rows stride bytes apart. r's corners are even.
func scaleBGRXToNV12(dst []byte, width, height int, src []byte, stride, srcW, srcH int, r image.Rectangle) {
	from := scaledSource(r, width, height, srcW, srcH).Min
	cols := make([]int, r.Dx()+1)
	for i := range cols {
		cols[i] = (r.Min.X+i)*srcW/width - from.X
	}
	row := func(y int) int { return y*srcH/height - from.Y }
	luma, chroma := dst[:width*height], dst[width*height:]
	inBands(r.Dx()/2, r.Dy()/2, func(by0, by1 int) {
		rows := [2][]int{make([]int, 3*r.Dx()), make([]int, 3*r.Dx())}
		for y := r.Min.Y + 2*by0; y < r.Min.Y+2*by1; y += 2 {
			for i := range rows {
				averageRow(rows[i], src, stride, cols, row(y+i), max(row(y+i+1), row(y+i)+1))
			}
			lt, lb := luma[y*width+r.Min.X:], luma[(y+1)*width+r.Min.X:]
			c := chroma[y/2*width+r.Min.X:]
			for x := 0; x < r.Dx(); x += 2 {
				p, q := rows[0][3*x:3*x+6], rows[1][3*x:3*x+6]
				lt[x], lt[x+1] = lumaRGB(p[0], p[1], p[2]), lumaRGB(p[3], p[4], p[5])
				lb[x], lb[x+1] = lumaRGB(q[0], q[1], q[2]), lumaRGB(q[3], q[4], q[5])
				c[x], c[x+1] = chromaRGB(p[0]+p[3]+q[0]+q[3], p[1]+p[4]+q[1]+q[4], p[2]+p[5]+q[2]+q[5])
			}
		}
	})
}

// scaledSource is the part of a srcW by srcH picture that the rectangle r
// of its width by height scaled picture covers.
func scaledSource(r image.Rectangle, width, height, srcW, srcH int) image.Rectangle {
	return image.Rect(r.Min.X*srcW/width, r.Min.Y*srcH/height, r.Max.X*srcW/width, r.Max.Y*srcH/height)
}

// scaledChange is the rectangle of whole 2×2 blocks of a width by height
// scaled picture whose pixels cover any of the rectangle r of its srcW by
// srcH source.
func scaledChange(r image.Rectangle, width, height, srcW, srcH int) image.Rectangle {
	x0, y0 := r.Min.X*width/srcW, r.Min.Y*height/srcH
	x1, y1 := (r.Max.X*width+srcW-1)/srcW, (r.Max.Y*height+srcH-1)/srcH
	return image.Rect(x0&^1, y0&^1, (x1+1)&^1, (y1+1)&^1).Intersect(image.Rect(0, 0, width, height))
}

// averageRow sets out to the red, green and blue of each scaled pixel of the
// source rows y0 to y1: the rounded average of the pixels it covers.
func averageRow(out []int, src []byte, stride int, cols []int, y0, y1 int) {
	for x := 0; x+1 < len(cols); x++ {
		x0, x1 := cols[x], max(cols[x+1], cols[x]+1)
		var r, g, b int
		for y := y0; y < y1; y++ {
			row := src[y*stride+4*x0 : y*stride+4*x1]
			for i := 0; i < len(row); i += 4 {
				b, g, r = b+int(row[i]), g+int(row[i+1]), r+int(row[i+2])
			}
		}
		n := (x1 - x0) * (y1 - y0)
		out[3*x], out[3*x+1], out[3*x+2] = (r+n/2)/n, (g+n/2)/n, (b+n/2)/n
	}
}

// lumaRGB is one pixel's luma, BT.601 limited range.
func lumaRGB(r, g, b int) uint8 { return uint8((66*r+129*g+25*b+128)>>8 + 16) }

// chromaRGB is Cb and Cr of a 2×2 block from the sums of its four pixels,
// which are four times its average colour.
func chromaRGB(r, g, b int) (uint8, uint8) {
	return uint8((-38*r-74*g+112*b+512)>>10 + 128), uint8((112*r-94*g-18*b+512)>>10 + 128)
}

// inBands runs work over rows of 2×2 blocks, split between the processors
// when there are enough blocks.
func inBands(blocksWide, blocksHigh int, work func(by0, by1 int)) {
	bands := min(runtime.GOMAXPROCS(0), blocksWide*blocksHigh/bandMin, blocksHigh)
	if bands <= 1 {
		work(0, blocksHigh)
		return
	}
	var wg sync.WaitGroup
	for i := range bands {
		wg.Add(1)
		go func() {
			defer wg.Done()
			work(i*blocksHigh/bands, (i+1)*blocksHigh/bands)
		}()
	}
	wg.Wait()
}
