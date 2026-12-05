package desktopvideo

import (
	"image"
	"image/color"
	"testing"
)

func TestToNV12(t *testing.T) {
	// Four 2×2 blocks: black, white, pure red, and one mixed block.
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	paint := func(x0, y0 int, c color.RGBA) {
		for y := y0; y < y0+2; y++ {
			for x := x0; x < x0+2; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	paint(0, 0, color.RGBA{0, 0, 0, 255})
	paint(2, 0, color.RGBA{255, 255, 255, 255})
	paint(0, 2, color.RGBA{255, 0, 0, 255})
	paint(2, 2, color.RGBA{0, 0, 255, 255})
	img.SetRGBA(3, 3, color.RGBA{0, 255, 0, 255})
	dst := make([]byte, 4*4*3/2)
	toNV12(dst, img)

	// Limited range: black is 16 and white 235 in luma; grey has no colour.
	want := map[[2]int]uint8{{0, 0}: 16, {1, 1}: 16, {2, 0}: 235, {3, 1}: 235, {0, 2}: 82, {2, 2}: 41, {3, 3}: 144}
	for at, y := range want {
		if got := dst[at[1]*4+at[0]]; got != y {
			t.Errorf("luma at %v = %d, want %d", at, got, y)
		}
	}
	chroma := dst[16:]
	pairs := [][2]uint8{{chroma[0], chroma[1]}, {chroma[2], chroma[3]}, {chroma[4], chroma[5]}, {chroma[6], chroma[7]}}
	if pairs[0] != [2]uint8{128, 128} || pairs[1] != [2]uint8{128, 128} {
		t.Errorf("black and white carry no colour: %v %v", pairs[0], pairs[1])
	}
	if pairs[2] != [2]uint8{90, 240} {
		t.Errorf("red is Cb 90, Cr 240: got %v", pairs[2])
	}
	// Three blue pixels and one green: mostly blue, a little less than pure blue.
	if cb, cr := pairs[3][0], pairs[3][1]; cb < 180 || cb >= 240 || cr >= 128 {
		t.Errorf("a mostly blue block: got Cb %d Cr %d", cb, cr)
	}
}
