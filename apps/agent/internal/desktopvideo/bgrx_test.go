package desktopvideo

import (
	"bytes"
	"image"
	"testing"
)

// bgrx is img as X11 gives a 24-bit screen: blue, green, red and a spare
// byte for each pixel, rows stride bytes apart.
func bgrx(img *image.RGBA, stride int) []byte {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := make([]byte, stride*h)
	for y := range h {
		for x := range w {
			p := img.Pix[y*img.Stride+4*x:]
			copy(out[y*stride+4*x:], []byte{p[2], p[1], p[0], 0x5a})
		}
	}
	return out
}

func TestBGRXToNV12MatchesTheRGBAConversion(t *testing.T) {
	// Large enough to be split between goroutines.
	const w, h = 1280, 720
	img := screen(w, h, 3)
	want := make([]byte, w*h*3/2)
	toNV12(want, img)
	got := make([]byte, w*h*3/2)
	bgrxToNV12(got, w, h, bgrx(img, 4*w+16), 4*w+16, image.Rect(0, 0, w, h))
	if !bytes.Equal(got, want) {
		t.Fatal("a whole BGRX picture converts as its RGBA does")
	}
}

func TestBGRXToNV12WritesOnlyItsRectangle(t *testing.T) {
	const w, h = 64, 48
	before, after := screen(w, h, 0), screen(w, h, 0)
	for i := 0; i < len(after.Pix); i += 4 {
		after.Pix[i], after.Pix[i+2] = 255-after.Pix[i], uint8(i)
	}
	got := make([]byte, w*h*3/2)
	toNV12(got, before)
	r := image.Rect(38, 8, 58, 30) // even corners
	part := after.SubImage(r).(*image.RGBA)
	sub := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	for y := range r.Dy() {
		copy(sub.Pix[y*sub.Stride:], part.Pix[y*part.Stride:y*part.Stride+4*r.Dx()])
	}
	bgrxToNV12(got, w, h, bgrx(sub, 4*r.Dx()), 4*r.Dx(), r)

	want := image.NewRGBA(before.Rect)
	copy(want.Pix, before.Pix)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		copy(want.Pix[y*want.Stride+4*r.Min.X:], after.Pix[y*after.Stride+4*r.Min.X:y*after.Stride+4*r.Max.X])
	}
	wantNV12 := make([]byte, w*h*3/2)
	toNV12(wantNV12, want)
	if !bytes.Equal(got, wantNV12) {
		t.Fatal("the rectangle takes the new picture and the rest keeps the old one")
	}
}

func TestScaleBGRXToNV12AveragesThePixelsEachCovers(t *testing.T) {
	const w, h = 1024, 640 // big enough for several goroutines
	img := screen(2*w, 2*h, 5)
	half := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			for c := range 3 {
				sum := 0
				for _, d := range [4][2]int{{0, 0}, {1, 0}, {0, 1}, {1, 1}} {
					sum += int(img.Pix[(2*y+d[1])*img.Stride+4*(2*x+d[0])+c])
				}
				half.Pix[y*half.Stride+4*x+c] = uint8((sum + 2) / 4)
			}
		}
	}
	want := make([]byte, w*h*3/2)
	toNV12(want, half)
	got := make([]byte, w*h*3/2)
	scaleBGRXToNV12(got, w, h, bgrx(img, 8*w), 8*w, 2*w, 2*h, image.Rect(0, 0, w, h))
	if !bytes.Equal(got, want) {
		t.Fatal("half the size, each pixel is the average of the four it covers")
	}

	// Not a whole factor: a plain picture stays plain, to its edges.
	plain := image.NewRGBA(image.Rect(0, 0, 1366, 770))
	for i := 0; i < len(plain.Pix); i += 4 {
		copy(plain.Pix[i:], []byte{200, 30, 90, 255})
	}
	odd := make([]byte, 640*360*3/2)
	scaleBGRXToNV12(odd, 640, 360, bgrx(plain, 4*1366), 4*1366, 1366, 770, image.Rect(0, 0, 640, 360))
	y := lumaRGB(200, 30, 90)
	cb, cr := chromaRGB(800, 120, 360)
	for i, v := range odd {
		if want := map[bool]uint8{true: y, false: [2]uint8{cb, cr}[i%2]}[i < 640*360]; v != want {
			t.Fatalf("byte %d of a plain picture shrunk by 1366/640 is %d, want %d", i, v, want)
		}
	}
	same := make([]byte, 2*w*2*h*3/2)
	scaleBGRXToNV12(same, 2*w, 2*h, bgrx(img, 8*w), 8*w, 2*w, 2*h, image.Rect(0, 0, 2*w, 2*h))
	full := make([]byte, 2*w*2*h*3/2)
	toNV12(full, img)
	if !bytes.Equal(same, full) {
		t.Fatal("at its own size the picture is unchanged")
	}
}

// A change to part of a large picture makes again only the part of the
// small one that shows it, and the result is as if all of it were made again.
func TestScaleBGRXToNV12RedoesOnlyWhatAChangeCovers(t *testing.T) {
	const srcW, srcH, w, h = 1366, 770, 640, 360
	before, after := screen(srcW, srcH, 0), screen(srcW, srcH, 0)
	change := image.Rect(301, 77, 517, 203)
	for y := change.Min.Y; y < change.Max.Y; y++ {
		for x := change.Min.X; x < change.Max.X; x++ {
			copy(after.Pix[y*after.Stride+4*x:], []byte{byte(x * y), 255, byte(y), 255})
		}
	}
	full := image.Rect(0, 0, w, h)
	want := make([]byte, w*h*3/2)
	scaleBGRXToNV12(want, w, h, bgrx(after, 4*srcW), 4*srcW, srcW, srcH, full)

	got := make([]byte, w*h*3/2)
	scaleBGRXToNV12(got, w, h, bgrx(before, 4*srcW), 4*srcW, srcW, srcH, full)
	out := scaledChange(change, w, h, srcW, srcH)
	if out.Min.X&1 != 0 || out.Min.Y&1 != 0 || out.Dx()&1 != 0 || out.Dy()&1 != 0 || out.Dx() >= w/2 {
		t.Fatalf("the change covers whole blocks of a small part of the picture: %v", out)
	}
	read := scaledSource(out, w, h, srcW, srcH)
	part := image.NewRGBA(image.Rect(0, 0, read.Dx(), read.Dy()))
	for y := range read.Dy() {
		copy(part.Pix[y*part.Stride:], after.Pix[(read.Min.Y+y)*after.Stride+4*read.Min.X:(read.Min.Y+y)*after.Stride+4*read.Max.X])
	}
	scaleBGRXToNV12(got, w, h, bgrx(part, 4*read.Dx()), 4*read.Dx(), srcW, srcH, out)
	if !bytes.Equal(got, want) {
		t.Fatal("the part made again matches the whole picture made again")
	}
}
