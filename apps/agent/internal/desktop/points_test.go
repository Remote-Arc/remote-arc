package desktop

import (
	"image"
	"image/color"
	"testing"

	"golang.org/x/image/draw"
)

// noise returns an opaque image with a different colour at every pixel, so a
// misplaced row or column changes the result.
func noise(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x*37 + y*11), uint8(x*5 + y*53), uint8(x ^ y*7), 255})
		}
	}
	return img
}

func scaled(scaler draw.Scaler, src image.Image, w, h int) *image.RGBA {
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	scaler.Scale(out, out.Bounds(), src, src.Bounds(), draw.Src, nil)
	return out
}

func bilinear(src image.Image, w, h int) *image.RGBA { return scaled(draw.BiLinear, src, w, h) }

func maxDiff(t *testing.T, a, b *image.RGBA) int {
	t.Helper()
	if a.Rect != b.Rect {
		t.Fatalf("bounds %v and %v differ", a.Rect, b.Rect)
	}
	worst := 0
	for y := 0; y < a.Rect.Dy(); y++ {
		for i := 0; i < 4*a.Rect.Dx(); i++ {
			d := int(a.Pix[y*a.Stride+i]) - int(b.Pix[y*b.Stride+i])
			if d < 0 {
				d = -d
			}
			if d > worst {
				worst = d
			}
		}
	}
	return worst
}

func TestPointImageCopiesAScreenshotAlreadyInPoints(t *testing.T) {
	src := noise(33, 21)
	got := pointImage(src, 33, 21)
	for y := 0; y < 21; y++ {
		for x := 0; x < 33; x++ {
			want := color.RGBAModel.Convert(src.At(x, y)).(color.RGBA)
			if got.RGBAAt(x, y) != want {
				t.Fatalf("pixel %d,%d = %v, want the source's %v", x, y, got.RGBAAt(x, y), want)
			}
		}
	}
}

func TestPointImageReadsFromTheScreenshotBounds(t *testing.T) {
	// A screenshot whose bounds do not start at 0,0 is read from its own
	// corner, at the same size and at twice the size.
	full := noise(80, 50)
	same := pointImage(full.SubImage(image.Rect(7, 5, 47, 35)), 40, 30)
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			if got, want := same.RGBAAt(x, y), color.RGBAModel.Convert(full.At(7+x, 5+y)).(color.RGBA); got != want {
				t.Fatalf("pixel %d,%d is %v, want the crop's %v", x, y, got, want)
			}
		}
	}
	retina := full.SubImage(image.Rect(10, 6, 70, 46))
	if d := maxDiff(t, pointImage(retina, 30, 20), scaled(draw.ApproxBiLinear, retina, 30, 20)); d > 1 {
		t.Fatalf("a cropped Retina screenshot differs from approximate bilinear scaling by %d", d)
	}
}

func TestPointImageAveragesARetinaScreenshot(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	block := []color.NRGBA{{10, 20, 30, 255}, {11, 21, 31, 255}, {12, 22, 32, 255}, {14, 24, 34, 255}}
	src.SetNRGBA(0, 0, block[0])
	src.SetNRGBA(1, 0, block[1])
	src.SetNRGBA(0, 1, block[2])
	src.SetNRGBA(1, 1, block[3])
	for _, p := range []image.Point{{2, 0}, {3, 0}, {2, 1}, {3, 1}} {
		src.SetNRGBA(p.X, p.Y, color.NRGBA{200, 100, 0, 255})
	}
	got := pointImage(src, 2, 1)
	if want := (color.RGBA{12, 22, 32, 255}); got.RGBAAt(0, 0) != want {
		t.Fatalf("the first block averages to %v, want %v", got.RGBAAt(0, 0), want)
	}
	if want := (color.RGBA{200, 100, 0, 255}); got.RGBAAt(1, 0) != want {
		t.Fatalf("the second block averages to %v, want %v", got.RGBAAt(1, 0), want)
	}
	// On a whole picture it matches approximate bilinear scaling, which
	// samples between each pair of pixels at exactly half size, to within
	// rounding.
	big := noise(128, 72)
	if d := maxDiff(t, pointImage(big, 64, 36), scaled(draw.ApproxBiLinear, big, 64, 36)); d > 1 {
		t.Fatalf("a Retina screenshot differs from approximate bilinear scaling by %d", d)
	}
}

func TestPointImageScalesOtherSizesBilinearly(t *testing.T) {
	src := noise(90, 60)
	for _, size := range []image.Point{{60, 40}, {45, 31}, {120, 80}} {
		if d := maxDiff(t, pointImage(src, size.X, size.Y), bilinear(src, size.X, size.Y)); d != 0 {
			t.Fatalf("at %v the picture differs from bilinear scaling by %d", size, d)
		}
	}
}

// The averaging is what keeps a Retina display's frame fast enough for Live
// Desktop; compare it with bilinear scaling of the same screenshot.
func BenchmarkPointImageRetina(b *testing.B) {
	src := noise(2*1440, 2*900)
	b.Run("average", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			pointImage(src, 1440, 900)
		}
	})
	b.Run("bilinear", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			bilinear(src, 1440, 900)
		}
	})
}
