package desktopvideo

import "image"

// maskBGRA is the colour Live Desktop paints protected windows with
// (desktop.maskBlocked's 40,40,46), in BGRA byte order.
var maskBGRA = [4]byte{46, 40, 40, 255}

// paintMask fills each rectangle, clipped to bounds (which start at 0,0),
// with the 4-byte pixel px in a 32-bit picture whose rows are stride bytes.
func paintMask(pix []byte, stride int, bounds image.Rectangle, rects []image.Rectangle, px [4]byte) {
	for _, r := range rects {
		r = r.Intersect(bounds)
		for y := r.Min.Y; y < r.Max.Y; y++ {
			row := pix[y*stride+4*r.Min.X : y*stride+4*r.Max.X]
			for x := 0; x < len(row); x += 4 {
				copy(row[x:x+4], px[:])
			}
		}
	}
}

// maskNV12 is maskBGRA as toNV12 writes it: luma, then Cb and Cr.
var maskNV12 = func() [3]byte {
	r, g, b := int(maskBGRA[2]), int(maskBGRA[1]), int(maskBGRA[0])
	return [3]byte{
		luma([]byte{byte(r), byte(g), byte(b)}),
		uint8((-38*r-74*g+112*b+128)>>8 + 128),
		uint8((112*r-94*g-18*b+128)>>8 + 128),
	}
}()

// paintNV12 fills each rectangle, widened to whole 2×2 blocks so brightness
// and colour cover the same pixels, and clipped to the picture, with px
// (luma, Cb, Cr) in a packed width×height NV12 picture.
func paintNV12(pix []byte, width, height int, rects []image.Rectangle, px [3]byte) {
	bounds := image.Rect(0, 0, width, height)
	chroma := pix[width*height:]
	for _, r := range rects {
		r = image.Rect(r.Min.X&^1, r.Min.Y&^1, (r.Max.X+1)&^1, (r.Max.Y+1)&^1).Intersect(bounds)
		if r.Empty() {
			continue
		}
		for y := r.Min.Y; y < r.Max.Y; y++ {
			row := pix[y*width+r.Min.X : y*width+r.Max.X]
			for i := range row {
				row[i] = px[0]
			}
		}
		for y := r.Min.Y / 2; y < r.Max.Y/2; y++ {
			row := chroma[y*width+r.Min.X : y*width+r.Max.X]
			for i := 0; i < len(row); i += 2 {
				row[i], row[i+1] = px[1], px[2]
			}
		}
	}
}
