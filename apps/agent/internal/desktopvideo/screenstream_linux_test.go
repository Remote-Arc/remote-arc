//go:build linux

package desktopvideo

import (
	"bufio"
	"image"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

// x11Display starts an X server for this test alone where Xvfb is
// installed, as other tests draw on a shared display at the same time, and
// connects to it; without Xvfb it uses DISPLAY as it is. Where there is no
// display at all it skips, unless REMOTEARC_DESKTOP_STREAM_TEST=1 says this
// computer must stream.
func x11Display(t *testing.T) (*xgb.Conn, image.Rectangle) {
	t.Helper()
	startXvfb(t)
	return x11Connect(t)
}

// startXvfb starts an X server for this test alone and points DISPLAY at
// it, or returns nil where Xvfb is not installed.
func startXvfb(t *testing.T) *exec.Cmd {
	t.Helper()
	xvfb, err := exec.LookPath("Xvfb")
	if err != nil {
		return nil
	}
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	server := exec.Command(xvfb, "-displayfd", "3", "-screen", "0", "1920x1080x24", "-nolisten", "tcp")
	server.ExtraFiles = []*os.File{write}
	server.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	write.Close()
	t.Cleanup(func() { server.Process.Kill(); server.Wait() })
	number, err := bufio.NewReader(read).ReadString('\n')
	read.Close()
	if err != nil {
		t.Fatalf("Xvfb did not report its display: %v", err)
	}
	t.Setenv("DISPLAY", ":"+strings.TrimSpace(number))
	return server
}

// x11Connect connects to DISPLAY, or skips where there is none.
func x11Connect(t *testing.T) (*xgb.Conn, image.Rectangle) {
	t.Helper()
	conn, err := xgb.NewConn()
	if err != nil {
		if os.Getenv("REMOTEARC_DESKTOP_STREAM_TEST") == "1" {
			t.Fatalf("no X display: %v", err)
		}
		t.Skipf("no X display: %v", err)
	}
	t.Cleanup(conn.Close)
	screen := xproto.Setup(conn).DefaultScreen(conn)
	return conn, image.Rect(0, 0, int(screen.WidthInPixels), int(screen.HeightInPixels))
}

// showWindow maps a window of one colour (0xRRGGBB) over everything at r
// and waits until the X server has drawn it.
func showWindow(t *testing.T, conn *xgb.Conn, r image.Rectangle, rgb uint32) xproto.Window {
	t.Helper()
	id, err := xproto.NewWindowId(conn)
	if err != nil {
		t.Fatal(err)
	}
	root := xproto.Setup(conn).DefaultScreen(conn).Root
	err = xproto.CreateWindowChecked(conn, 0, id, root, int16(r.Min.X), int16(r.Min.Y), uint16(r.Dx()), uint16(r.Dy()), 0,
		xproto.WindowClassInputOutput, 0, xproto.CwBackPixel|xproto.CwOverrideRedirect, []uint32{rgb, 1}).Check()
	if err != nil {
		t.Fatal(err)
	}
	if err := xproto.MapWindowChecked(conn, id).Check(); err != nil {
		t.Fatal(err)
	}
	return id
}

func moveWindow(t *testing.T, conn *xgb.Conn, w xproto.Window, x, y int) {
	t.Helper()
	if err := xproto.ConfigureWindowChecked(conn, w, xproto.ConfigWindowX|xproto.ConfigWindowY, []uint32{uint32(x), uint32(y)}).Check(); err != nil {
		t.Fatal(err)
	}
}

func startX11Stream(t *testing.T, bounds image.Rectangle, maxWidth int) *ScreenStream {
	t.Helper()
	stream, err := StartScreenStream(bounds, maxWidth, 60)
	if err != nil {
		t.Fatalf("the display %v did not stream: %v", bounds, err)
	}
	t.Cleanup(stream.Stop)
	return stream
}

// nextFrame waits for the next frame, which must come within a second.
func nextFrame(t *testing.T, stream *ScreenStream) *nv12Surface {
	t.Helper()
	frame := stream.Next(time.Second)
	if frame == nil {
		t.Fatal("no frame within a second")
	}
	t.Cleanup(frame.Release)
	return frame.(*nv12Surface)
}

// pixel is the luma, Cb and Cr of the 2×2 block at x, y.
func pixel(f *nv12Surface, x, y int) [3]byte {
	x, y = x&^1, y&^1
	c := f.width*f.height + y/2*f.width + x
	return [3]byte{f.nv12[y*f.width+x], f.nv12[c], f.nv12[c+1]}
}

func colour(r, g, b int) [3]byte {
	cb, cr := chromaRGB(4*r, 4*g, 4*b)
	return [3]byte{lumaRGB(r, g, b), cb, cr}
}

// The whole screen streams at its shape scaled to the width asked for; the
// first frame comes at once, says when it was read, and the encoder takes
// its NV12 picture as a key frame of that size.
func TestScreenStreamFramesEncodeAsNV12(t *testing.T) {
	_, bounds := x11Display(t)
	asked := HostTime()
	stream := startX11Stream(t, bounds, 1280)
	w, h := stream.Size()
	if w != min(1280, bounds.Dx()&^1) || h < minSide || h&1 != 0 {
		t.Fatalf("a %v display streams at %dx%d, want at most 1280 wide and even", bounds, w, h)
	}
	frame := nextFrame(t, stream)
	if at, now := frame.At(), HostTime(); at < asked || at > now {
		t.Fatalf("the frame was read at %d, outside %d to %d", at, asked, now)
	}
	enc, err := New(Config{Width: w, Height: h, FPS: 60, Bitrate: 4_000_000})
	if err != nil {
		t.Fatal(err)
	}
	defer enc.Close()
	surfaces := enc.(SurfaceEncoder)
	first, err := surfaces.EncodeSurface(frame, false)
	if err != nil || !first.Key {
		t.Fatalf("the first frame is a key frame: key=%v err=%v", first.Key, err)
	}
	if gw, gh := keyFrameSize(t, first.Data); gw != w || gh != h {
		t.Fatalf("the key frame describes %dx%d, want %dx%d", gw, gh, w, h)
	}
	if _, err := surfaces.EncodeSurface(&nv12Surface{nv12: make([]byte, 64*64*3/2), width: 64, height: 64}, false); err == nil {
		t.Fatal("a frame of another size is refused")
	}
}

// A frame comes when something on the screen changes, shows the change and
// keeps the rest; a still screen sends nothing.
func TestScreenStreamShowsWhatChanges(t *testing.T) {
	conn, bounds := x11Display(t)
	stream := startX11Stream(t, bounds, maxSide)
	if w, h := stream.Size(); w != bounds.Dx() || h != bounds.Dy() {
		t.Fatalf("the display streams at %dx%d, want its own %v", w, h, bounds)
	}
	before := nextFrame(t, stream)
	outside := pixel(before, 20, 20)

	box := image.Rect(100, 80, 300, 200)
	win := showWindow(t, conn, box, 0xd02040)
	shown := nextFrame(t, stream)
	if got, want := pixel(shown, 150, 120), colour(0xd0, 0x20, 0x40); got != want {
		t.Fatalf("the new window's colour %v, want %v", got, want)
	}
	if got := pixel(shown, 20, 20); got != outside {
		t.Fatalf("outside the window the screen keeps %v, got %v", outside, got)
	}
	if still := stream.Next(300 * time.Millisecond); still != nil {
		still.Release()
		t.Fatal("a still screen sends no frame")
	}

	moveWindow(t, conn, win, 600, 400)
	moved := nextFrame(t, stream)
	// The X server reports a move in two parts, where the window is and where it was. A
	// frame can come between them, and the next one has both.
	if pixel(moved, 150, 120) != pixel(before, 150, 120) {
		moved = nextFrame(t, stream)
	}
	if got := pixel(moved, 150, 120); got != pixel(before, 150, 120) {
		t.Fatalf("where the window was the screen is back to %v, got %v", pixel(before, 150, 120), got)
	}
	if got, want := pixel(moved, 650, 450), colour(0xd0, 0x20, 0x40); got != want {
		t.Fatalf("the moved window's colour %v, want %v", got, want)
	}
}

// A display wider than asked is shrunk; a window still shows where it is.
func TestScreenStreamScalesALargeDisplayDown(t *testing.T) {
	conn, bounds := x11Display(t)
	stream := startX11Stream(t, bounds, bounds.Dx()/2)
	w, h := stream.Size()
	if w != bounds.Dx()/2&^1 {
		t.Fatalf("streams %d wide, want %d", w, bounds.Dx()/2&^1)
	}
	nextFrame(t, stream)
	showWindow(t, conn, image.Rect(200, 200, 400, 360), 0x30c060)
	frame := nextFrame(t, stream)
	x, y := 300*w/bounds.Dx(), 280*h/bounds.Dy()
	if got, want := pixel(frame, x, y), colour(0x30, 0xc0, 0x60); got != want {
		t.Fatalf("the window's colour at %d,%d of the smaller picture is %v, want %v", x, y, got, want)
	}
}

// The X server goes away while the display streams: the capture can no
// longer read it. The stream says it has ended, and Next returns at once
// instead of waiting, so Live Desktop stops the video and captures instead
// of showing the last picture as if the screen were still.
func TestScreenStreamEndsWhenTheDisplayCannotBeRead(t *testing.T) {
	server := startXvfb(t)
	if server == nil {
		t.Skip("needs Xvfb: this test stops the X server")
	}
	_, bounds := x11Connect(t)
	stream := startX11Stream(t, bounds, 1920)
	nextFrame(t, stream)
	if stream.Ended() {
		t.Fatal("a stream that reads its display has not ended")
	}
	if err := server.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !stream.Ended() {
		if time.Now().After(deadline) {
			t.Fatal("the stream did not end after its X server went away")
		}
		if frame := stream.Next(100 * time.Millisecond); frame != nil {
			frame.Release()
		}
	}
	start := time.Now()
	if frame := stream.Next(time.Second); frame != nil {
		frame.Release()
		if frame = stream.Next(time.Second); frame != nil {
			t.Fatal("no frame comes after the stream ended")
		}
	}
	if waited := time.Since(start); waited > 100*time.Millisecond {
		t.Fatalf("Next waited %v on a stream that ended", waited)
	}
}
