package desktop

import (
	"image"

	"golang.org/x/image/draw"
)

// pointImage returns a screenshot with one pixel per point, so masks and
// coordinates line up. A screenshot already that size is copied. A Retina
// screenshot, exactly twice the size, has each 2×2 block averaged: the same
// as approximate bilinear scaling at exactly half size, and many times faster
// than the bilinear filter, which also blends in the neighbouring pixels. Any
// other size is scaled with that filter. The copy and the averaging matter
// for Live Desktop: filtering a full display took longer than the rest of the
// capture.
func pointImage(shot image.Image, width, height int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, width, height))
	b := shot.Bounds()
	switch {
	case b.Dx() == width && b.Dy() == height:
		draw.Draw(out, out.Bounds(), shot, b.Min, draw.Src)
	case b.Dx() == 2*width && b.Dy() == 2*height:
		full := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(full, full.Bounds(), shot, b.Min, draw.Src)
		halve(out, full)
	default:
		draw.BiLinear.Scale(out, out.Bounds(), shot, b, draw.Src, nil)
	}
	return out
}

// halve writes the average of each 2×2 block of src, twice out's size, to out.
func halve(out, src *image.RGBA) {
	w, h := out.Rect.Dx(), out.Rect.Dy()
	for y := 0; y < h; y++ {
		top := src.Pix[2*y*src.Stride:]
		bottom := src.Pix[(2*y+1)*src.Stride:]
		row := out.Pix[y*out.Stride:]
		for x := 0; x < w; x++ {
			i := 8 * x
			for c := 0; c < 4; c++ {
				sum := int(top[i+c]) + int(top[i+4+c]) + int(bottom[i+c]) + int(bottom[i+4+c])
				row[4*x+c] = uint8((sum + 2) / 4)
			}
		}
	}
}
