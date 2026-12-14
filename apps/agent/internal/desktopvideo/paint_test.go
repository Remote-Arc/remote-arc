package desktopvideo

import (
	"image"
	"testing"
)

// Protected windows are painted over in the frame's own memory: exactly the
// rectangles, clipped to the picture, and nothing else.
func TestPaintMaskCoversOnlyTheRectanglesInsideThePicture(t *testing.T) {
	const w, h, stride = 8, 6, 40 // rows padded past 4*w, as pixel buffers are
	pix := make([]byte, stride*h)
	for i := range pix {
		pix[i] = 0x7f
	}
	paintMask(pix, stride, image.Rect(0, 0, w, h), []image.Rectangle{
		image.Rect(1, 1, 3, 2),   // inside
		image.Rect(6, 4, 20, 20), // runs past the right and bottom edges
		image.Rect(-5, -5, -1, -1),
	}, maskBGRA)
	black := func(x, y int) bool {
		p := pix[y*stride+4*x:]
		return [4]byte(p[:4]) == maskBGRA
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			want := (y == 1 && x >= 1 && x < 3) || (y >= 4 && x >= 6)
			if black(x, y) != want {
				t.Fatalf("pixel %d,%d black=%v, want %v", x, y, black(x, y), want)
			}
		}
	}
	for y := 0; y < h; y++ {
		for i := 4 * w; i < stride; i++ {
			if pix[y*stride+i] != 0x7f {
				t.Fatalf("row %d padding byte %d changed", y, i)
			}
		}
	}
}

// On Windows a frame is NV12: a protected window is painted in whole 2×2
// blocks, brightness and colour alike, in the colour toNV12 gives the mask.
func TestPaintNV12CoversWholeBlocksInsideThePicture(t *testing.T) {
	const w, h = 8, 6
	pix := make([]byte, w*h*3/2)
	for i := range pix {
		pix[i] = 0x7f
	}
	paintNV12(pix, w, h, []image.Rectangle{
		image.Rect(3, 1, 4, 2),   // widens to the block 2,0-4,2
		image.Rect(7, 5, 20, 20), // runs past the edges: the block 6,4-8,6
		image.Rect(-5, -5, -1, -1),
	}, maskNV12)
	inside := func(x, y int) bool {
		return (x >= 2 && x < 4 && y < 2) || (x >= 6 && y >= 4)
	}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			want := byte(0x7f)
			if inside(x, y) {
				want = maskNV12[0]
			}
			if got := pix[y*w+x]; got != want {
				t.Fatalf("luma %d,%d = %d, want %d", x, y, got, want)
			}
		}
	}
	for y := 0; y < h/2; y++ {
		for x := 0; x < w; x += 2 {
			want := [2]byte{0x7f, 0x7f}
			if inside(x, 2*y) {
				want = [2]byte{maskNV12[1], maskNV12[2]}
			}
			if got := [2]byte(pix[w*h+y*w+x:]); got != want {
				t.Fatalf("chroma block %d,%d = %v, want %v", x, y, got, want)
			}
		}
	}

	// The mask's NV12 is what toNV12 makes of the mask colour.
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	paintMask(img.Pix, img.Stride, img.Rect, []image.Rectangle{img.Rect}, [4]byte{maskBGRA[2], maskBGRA[1], maskBGRA[0], 255})
	converted := make([]byte, 6)
	toNV12(converted, img)
	if want := [3]byte{converted[0], converted[4], converted[5]}; want != maskNV12 {
		t.Fatalf("maskNV12 = %v, toNV12 gives %v", maskNV12, want)
	}
}
