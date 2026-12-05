package desktopvideo

import "image"

// toNV12 writes img as NV12, the 4:2:0 picture Windows's encoder takes: a
// full-size luma plane, then one plane of interleaved Cb and Cr samples, one
// pair for each 2×2 block. It uses BT.601 limited range, what a decoder
// assumes when the stream does not say. img's sides must be even, and dst
// must hold width×height×3/2 bytes.
func toNV12(dst []byte, img *image.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	chroma := dst[w*h:]
	for y := 0; y < h; y += 2 {
		top := img.Pix[y*img.Stride:]
		bottom := img.Pix[(y+1)*img.Stride:]
		for x := 0; x < w; x += 2 {
			var r, g, b int
			for _, p := range [4][]byte{top[4*x:], top[4*x+4:], bottom[4*x:], bottom[4*x+4:]} {
				r, g, b = r+int(p[0]), g+int(p[1]), b+int(p[2])
			}
			dst[y*w+x] = luma(top[4*x:])
			dst[y*w+x+1] = luma(top[4*x+4:])
			dst[(y+1)*w+x] = luma(bottom[4*x:])
			dst[(y+1)*w+x+1] = luma(bottom[4*x+4:])
			// The block's average colour; the sums are four times it.
			chroma[y/2*w+x] = uint8((-38*r-74*g+112*b+512)>>10 + 128)
			chroma[y/2*w+x+1] = uint8((112*r-94*g-18*b+512)>>10 + 128)
		}
	}
}

func luma(p []byte) uint8 {
	return uint8((66*int(p[0])+129*int(p[1])+25*int(p[2])+128)>>8 + 16)
}
