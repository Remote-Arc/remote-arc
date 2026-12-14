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
			chroma[y/2*w+x], chroma[y/2*w+x+1] = chromaRGB(r, g, b)
		}
	}
}

func luma(p []byte) uint8 { return lumaRGB(int(p[0]), int(p[1]), int(p[2])) }
