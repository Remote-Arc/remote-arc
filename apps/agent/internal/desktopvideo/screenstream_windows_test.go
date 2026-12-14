package desktopvideo

import (
	"errors"
	"image"
	"os"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var procGetMonitorInfoW = user32dll.NewProc("GetMonitorInfoW")

// primaryBounds is the primary display in physical pixels.
func primaryBounds(t *testing.T) image.Rectangle {
	t.Helper()
	got := make(chan image.Rectangle, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		procSetThreadDpiAwarenessContext.Call(dpiPerMonitorAwareV2)
		monitor, _, _ := procMonitorFromPoint.Call(0, 1) // MONITOR_DEFAULTTOPRIMARY
		info := struct {
			size          uint32
			monitor, work winRect
			flags         uint32
		}{size: 40}
		if ok, _, _ := procGetMonitorInfoW.Call(monitor, uintptr(unsafe.Pointer(&info))); ok == 0 {
			got <- image.Rectangle{}
			return
		}
		r := info.monitor
		got <- image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
	}()
	bounds := <-got
	if bounds.Empty() {
		t.Fatal("could not read the primary display")
	}
	return bounds
}

// startStream starts a stream, or skips where Windows cannot duplicate the
// desktop (a service session, a display-only virtual adapter) unless
// REMOTEARC_DESKTOP_STREAM_TEST=1 says this computer must.
func startStream(t *testing.T, bounds image.Rectangle, maxWidth int) *ScreenStream {
	t.Helper()
	stream, err := StartScreenStream(bounds, maxWidth, 60)
	if errors.Is(err, ErrUnsupported) && os.Getenv("REMOTEARC_DESKTOP_STREAM_TEST") != "1" {
		t.Skipf("this session cannot duplicate the desktop: %v", err)
	}
	if err != nil {
		t.Fatalf("the display %v did not stream: %v", bounds, err)
	}
	return stream
}

// The primary display streams at its shape scaled to the width asked for,
// on the graphics card; each frame says when it was presented, can be
// painted, and Media Foundation encodes its NV12 picture into a key frame of
// that size.
func TestScreenStreamFramesEncodeAsNV12(t *testing.T) {
	bounds := primaryBounds(t)
	asked := HostTime()
	stream := startStream(t, bounds, 1280)
	defer stream.Stop()
	w, h := stream.Size()
	if w != min(1280, bounds.Dx()&^1) || h < minSide || h&1 != 0 {
		t.Fatalf("a %v display streams at %dx%d, want at most 1280 wide and even", bounds, w, h)
	}
	// The first image comes at once, however still the screen is.
	frame := stream.Next(3 * time.Second)
	if frame == nil {
		t.Fatal("no frame within 3 s of the start")
	}
	defer frame.Release()
	if fw, fh := frame.Size(); fw != w || fh != h {
		t.Fatalf("frame %dx%d, want %dx%d", fw, fh, w, h)
	}
	// In nanoseconds on HostTime's clock, from after the stream was asked for.
	if at, now := frame.(*nv12Surface).At(), HostTime(); at < asked || at > now {
		t.Fatalf("the frame is presented at %d ns, asked at %d, now %d", at, asked, now)
	}
	if err := frame.Paint([]image.Rectangle{image.Rect(10, 10, 200, 120)}); err != nil {
		t.Fatalf("paint: %v", err)
	}
	nv12 := frame.(*nv12Surface).nv12
	if nv12[50*w+100] != maskNV12[0] || nv12[w*h+30*w+100] != maskNV12[1] {
		t.Fatal("the painted rectangle has the mask colour")
	}
	enc, err := New(Config{Width: w, Height: h, FPS: 60, Bitrate: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	surfaces, ok := enc.(SurfaceEncoder)
	if !ok {
		t.Fatal("the Windows encoder does not take surfaces")
	}
	// REMOTEARC_HARDWARE_ENCODER_TEST=1 says this computer's graphics card
	// has an H.264 encoder Windows lists.
	hardware := enc.(*mfEncoder).hardware
	if !hardware && os.Getenv("REMOTEARC_HARDWARE_ENCODER_TEST") == "1" {
		t.Fatal("the graphics card's encoder was not used")
	}
	start := time.Now()
	out, err := surfaces.EncodeSurface(frame, true)
	if err != nil || !out.Key {
		t.Fatalf("key=%v err=%v", out.Key, err)
	}
	t.Logf("encoded a %dx%d frame in %v (%d bytes, hardware %v)", w, h, time.Since(start), len(out.Data), hardware)
	if gw, gh, ok := spsSize(paramsBeforeIDR(t, out.Data)); !ok || gw != w || gh != h {
		t.Fatalf("the SPS describes %dx%d (ok=%v)", gw, gh, ok)
	}
	if _, err := surfaces.EncodeSurface(fakeSurface{w, h}, false); err == nil {
		t.Fatal("a surface that is not a stream's frame is refused")
	}
}

type fakeSurface struct{ w, h int }

func (f fakeSurface) Size() (int, int)                    { return f.w, f.h }
func (f fakeSurface) Paint(rects []image.Rectangle) error { return nil }
func (f fakeSurface) Release()                            {}

var (
	gdi32dll                   = windows.NewLazySystemDLL("gdi32.dll")
	procGetDC                  = user32dll.NewProc("GetDC")
	procReleaseDC              = user32dll.NewProc("ReleaseDC")
	procCreateCompatibleDC     = gdi32dll.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32dll.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32dll.NewProc("SelectObject")
	procBitBlt                 = gdi32dll.NewProc("BitBlt")
	procGetDIBits              = gdi32dll.NewProc("GetDIBits")
	procDeleteObject           = gdi32dll.NewProc("DeleteObject")
	procDeleteDC               = gdi32dll.NewProc("DeleteDC")
)

// screenshot is the display with these bounds through GDI, the Agent's
// screenshot path, as RGBA.
func screenshot(t *testing.T, r image.Rectangle) *image.RGBA {
	t.Helper()
	got := make(chan *image.RGBA, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		procSetThreadDpiAwarenessContext.Call(dpiPerMonitorAwareV2)
		screen, _, _ := procGetDC.Call(0)
		defer procReleaseDC.Call(0, screen)
		memory, _, _ := procCreateCompatibleDC.Call(screen)
		defer procDeleteDC.Call(memory)
		bitmap, _, _ := procCreateCompatibleBitmap.Call(screen, uintptr(r.Dx()), uintptr(r.Dy()))
		defer procDeleteObject.Call(bitmap)
		old, _, _ := procSelectObject.Call(memory, bitmap)
		ok, _, _ := procBitBlt.Call(memory, 0, 0, uintptr(r.Dx()), uintptr(r.Dy()), screen, uintptr(int32(r.Min.X)), uintptr(int32(r.Min.Y)), 0x00CC0020|0x40000000)
		procSelectObject.Call(memory, old)
		info := struct {
			size                 uint32
			width, height        int32
			planes, bits         uint16
			compression, imgSize uint32
			xppm, yppm           int32
			used, important      uint32
		}{size: 40, width: int32(r.Dx()), height: -int32(r.Dy()), planes: 1, bits: 32}
		img := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		lines, _, _ := procGetDIBits.Call(memory, bitmap, 0, uintptr(r.Dy()), uintptr(unsafe.Pointer(&img.Pix[0])), uintptr(unsafe.Pointer(&info)), 0)
		if ok == 0 || int(lines) != r.Dy() {
			got <- nil
			return
		}
		for i := 0; i < len(img.Pix); i += 4 {
			img.Pix[i], img.Pix[i+2], img.Pix[i+3] = img.Pix[i+2], img.Pix[i], 255
		}
		got <- img
	}()
	img := <-got
	if img == nil {
		t.Fatal("GDI could not copy the screen")
	}
	return img
}

// A streamed frame at the display's own size is what a screenshot shows:
// the graphics card's NV12 has the brightness and the colour toNV12 makes
// of the same pixels, block by block, so the planes are where the encoder
// reads them and the colours are the studio-range BT.601 it expects.
func TestScreenStreamShowsWhatTheScreenShows(t *testing.T) {
	bounds := primaryBounds(t)
	if bounds.Dx() > maxSide || bounds.Dy() > maxSide || bounds.Dx()&1 != 0 || bounds.Dy()&1 != 0 {
		t.Skipf("a %v display streams scaled", bounds)
	}
	stream := startStream(t, bounds, bounds.Dx())
	defer stream.Stop()
	frame := stream.Next(3 * time.Second)
	if frame == nil {
		t.Fatal("no frame within 3 s of the start")
	}
	defer frame.Release()
	shot := screenshot(t, bounds)
	w, h := bounds.Dx(), bounds.Dy()
	want := make([]byte, w*h*3/2)
	toNV12(want, shot)
	got := frame.(*nv12Surface).nv12
	// 16×16 blocks: a few may differ where the screen changed in between.
	const block = 16
	differ, blocks := 0, 0
	for by := 0; by+block <= h; by += block {
		for bx := 0; bx+block <= w; bx += block {
			var gy, wy, gc, wc int
			for y := by; y < by+block; y++ {
				for x := bx; x < bx+block; x++ {
					gy, wy = gy+int(got[y*w+x]), wy+int(want[y*w+x])
				}
			}
			for y := by / 2; y < (by+block)/2; y++ {
				for x := bx; x < bx+block; x++ {
					gc, wc = gc+int(got[w*h+y*w+x]), wc+int(want[w*h+y*w+x])
				}
			}
			blocks++
			if abs(gy-wy) > 4*block*block || abs(gc-wc) > 4*block*block/2 {
				differ++
			}
		}
	}
	t.Logf("%d of %d blocks differ", differ, blocks)
	if differ*20 > blocks {
		t.Fatalf("%d of %d blocks differ from the screenshot by more than 4 levels", differ, blocks)
	}
}

func abs(v int) int { return max(v, -v) }

// Where the graphics card has no encoder, or one that fails, the software
// encoder still encodes key and delta frames of a stream's pictures.
func TestSoftwareEncoderEncodesWithoutTheGraphicsCard(t *testing.T) {
	tryHardware = false
	defer func() { tryHardware = true }()
	enc, err := New(Config{Width: 640, Height: 360, FPS: 60, Bitrate: 2_000_000})
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	if enc.(*mfEncoder).hardware {
		t.Fatal("the software encoder was asked for")
	}
	stream := &ScreenStream{width: 640, height: 360, free: make(chan []byte, 1)}
	for i, key := range []bool{true, false, false} {
		frame := &nv12Surface{stream: stream, nv12: make([]byte, 640*360*3/2), width: 640, height: 360}
		for j := range frame.nv12 {
			frame.nv12[j] = byte(16 + (j+i*7)%200)
		}
		out, err := enc.(SurfaceEncoder).EncodeSurface(frame, key)
		if err != nil || len(out.Data) == 0 || out.Key != key {
			t.Fatalf("frame %d: key=%v (want %v), %d bytes, %v", i, out.Key, key, len(out.Data), err)
		}
	}
}
