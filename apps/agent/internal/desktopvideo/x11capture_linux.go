//go:build linux

package desktopvideo

import (
	"bytes"
	"errors"
	"image"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/damage"
	"github.com/jezek/xgb/shm"
	"github.com/jezek/xgb/xproto"
	"golang.org/x/sys/unix"
)

// x11Capture reads one display of an X11 screen. The MIT-SHM extension has
// the X server write the pixels straight into memory it shares with the
// Agent, and the DAMAGE extension says which part of the screen changed, so
// a still screen costs nothing and a small change is read and converted
// alone. Once a second the whole display is read anyway and compared, so a
// change the X server did not report still reaches the viewers.
type x11Capture struct {
	conn          *xgb.Conn
	root          xproto.Window
	bounds        image.Rectangle // the display, in screen pixels
	width, height int             // the pictures, scaled to at most maxWidth
	shmID         int             // -1 once removed
	seg           shm.Seg
	attached      bool
	mem           []byte // the shared memory: a BGRX picture of the display
	damage        damage.Damage
	// dirty is what changed since the last picture, in the display's own
	// pixels; whole is set when the next picture reads all of it.
	dirty image.Rectangle
	whole bool
	// current is the display as NV12, as of the last picture; a full look
	// goes into check to be compared with it.
	current, check []byte
	checkedAt      time.Time
	acquired       time.Time
}

// x11CheckEvery is how often a still screen is read whole and compared.
const x11CheckEvery = time.Second

func openX11Capture(bounds image.Rectangle, maxWidth int) (*x11Capture, error) {
	conn, err := xgb.NewConn()
	if err != nil {
		return nil, ErrUnsupported
	}
	c := &x11Capture{conn: conn, bounds: bounds, shmID: -1}
	if err := c.open(maxWidth); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *x11Capture) open(maxWidth int) error {
	if shm.Init(c.conn) != nil || damage.Init(c.conn) != nil {
		return ErrUnsupported
	}
	// DAMAGE takes no other request before the version is agreed.
	if _, err := damage.QueryVersion(c.conn, 1, 1).Reply(); err != nil {
		return ErrUnsupported
	}
	setup := xproto.Setup(c.conn)
	screen := setup.DefaultScreen(c.conn)
	c.root = screen.Root
	if !bgrxScreen(setup, screen) {
		return ErrUnsupported
	}
	whole := image.Rect(0, 0, int(screen.WidthInPixels), int(screen.HeightInPixels))
	if c.bounds.Empty() || !c.bounds.In(whole) {
		return ErrNoDisplay
	}
	c.width, c.height = fitSize(c.bounds.Dx(), c.bounds.Dy(), min(maxWidth, maxSide), maxSide)
	if c.width < minSide || c.height < minSide {
		return errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	if err := c.share(); err != nil {
		return err
	}
	id, err := damage.NewDamageId(c.conn)
	if err != nil || damage.CreateChecked(c.conn, id, xproto.Drawable(c.root), damage.ReportLevelBoundingBox).Check() != nil {
		return ErrUnsupported
	}
	c.damage = id
	c.current = make([]byte, c.width*c.height*3/2)
	c.check = make([]byte, len(c.current))
	c.whole = true
	return nil
}

// bgrxScreen reports whether the screen's pixels are 32 bits each, blue in
// the low byte: what a 24- or 32-bit X server sends on a little-endian
// computer.
func bgrxScreen(setup *xproto.SetupInfo, screen *xproto.ScreenInfo) bool {
	if setup.ImageByteOrder != xproto.ImageOrderLSBFirst || (screen.RootDepth != 24 && screen.RootDepth != 32) {
		return false
	}
	bits := false
	for _, f := range setup.PixmapFormats {
		if f.Depth == screen.RootDepth {
			bits = f.BitsPerPixel == 32
		}
	}
	for _, d := range screen.AllowedDepths {
		for _, v := range d.Visuals {
			if v.VisualId == screen.RootVisual {
				return bits && v.RedMask == 0xff0000 && v.GreenMask == 0xff00 && v.BlueMask == 0xff
			}
		}
	}
	return false
}

// share makes the memory the X server writes pictures into. An X server on
// another computer cannot share it, and the stream is refused.
func (c *x11Capture) share() error {
	id, err := unix.SysvShmGet(unix.IPC_PRIVATE, c.bounds.Dx()*c.bounds.Dy()*4, unix.IPC_CREAT|0o600)
	if err != nil {
		return ErrUnsupported
	}
	c.shmID = id
	if c.mem, err = unix.SysvShmAttach(id, 0, 0); err != nil {
		return ErrUnsupported
	}
	seg, err := shm.NewSegId(c.conn)
	if err != nil || shm.AttachChecked(c.conn, seg, uint32(id), false).Check() != nil {
		return ErrUnsupported
	}
	c.seg, c.attached = seg, true
	// Both have it now; the system frees it once both let go.
	_, _ = unix.SysvShmCtl(id, unix.IPC_RMID, nil)
	c.shmID = -1
	return nil
}

// grab puts the display's newest picture in nv12 and returns when it was
// read (HostTime's clock), or 0 when nothing changed.
func (c *x11Capture) grab(nv12 []byte) (uint64, error) {
	c.events()
	check := !c.whole && c.dirty.Empty() && time.Since(c.checkedAt) >= x11CheckEvery
	if !c.whole && c.dirty.Empty() && !check {
		return 0, nil
	}
	// A change from here on is the next picture's.
	damage.Subtract(c.conn, c.damage, 0, 0)
	display := image.Rect(0, 0, c.bounds.Dx(), c.bounds.Dy())
	// out is the part of the picture to make again, in whole 2×2 blocks as
	// NV12 keeps colour, and read the part of the display it shows.
	out := image.Rect(0, 0, c.width, c.height)
	if !c.whole && !check {
		if c.scaled() {
			out = scaledChange(c.dirty, c.width, c.height, display.Dx(), display.Dy())
		} else {
			out = image.Rect(c.dirty.Min.X&^1, c.dirty.Min.Y&^1, (c.dirty.Max.X+1)&^1, (c.dirty.Max.Y+1)&^1).Intersect(display)
		}
	}
	read := out
	if c.scaled() {
		read = scaledSource(out, c.width, c.height, display.Dx(), display.Dy())
	}
	at := HostTime()
	reply, err := shm.GetImage(c.conn, xproto.Drawable(c.root), int16(c.bounds.Min.X+read.Min.X), int16(c.bounds.Min.Y+read.Min.Y),
		uint16(read.Dx()), uint16(read.Dy()), 0xffffffff, xproto.ImageFormatZPixmap, c.seg, 0).Reply()
	if err != nil {
		return 0, err
	}
	if int(reply.Size) < read.Dx()*read.Dy()*4 {
		return 0, ErrUnsupported
	}
	c.acquired = time.Now()
	c.dirty, c.whole = image.Rectangle{}, false
	if read == display {
		c.checkedAt = c.acquired
	}
	dst := c.current
	if check {
		dst = c.check
	}
	if c.scaled() {
		scaleBGRXToNV12(dst, c.width, c.height, c.mem, 4*read.Dx(), display.Dx(), display.Dy(), out)
	} else {
		bgrxToNV12(dst, c.width, c.height, c.mem, 4*read.Dx(), out)
	}
	if check {
		if bytes.Equal(c.check, c.current) {
			return 0, nil
		}
		c.current, c.check = c.check, c.current
	}
	copy(nv12, c.current)
	return at, nil
}

// events adds what the X server reported changing to dirty.
func (c *x11Capture) events() {
	display := image.Rect(0, 0, c.bounds.Dx(), c.bounds.Dy())
	for {
		ev, err := c.conn.PollForEvent()
		if ev == nil && err == nil {
			return
		}
		if n, ok := ev.(damage.NotifyEvent); ok && n.Damage == c.damage {
			a := image.Rect(int(n.Area.X), int(n.Area.Y), int(n.Area.X)+int(n.Area.Width), int(n.Area.Y)+int(n.Area.Height))
			if a = a.Sub(c.bounds.Min).Intersect(display); !a.Empty() {
				c.dirty = c.dirty.Union(a)
			}
		}
	}
}

// scaled reports whether pictures are smaller than the display.
func (c *x11Capture) scaled() bool { return c.width != c.bounds.Dx() || c.height != c.bounds.Dy() }

func (c *x11Capture) close() {
	if c.damage != 0 {
		damage.Destroy(c.conn, c.damage)
	}
	if c.attached {
		// Checked, so the X server has let go before the memory goes.
		_ = shm.DetachChecked(c.conn, c.seg).Check()
	}
	c.conn.Close()
	if c.mem != nil {
		_ = unix.SysvShmDetach(c.mem)
	}
	if c.shmID >= 0 {
		_, _ = unix.SysvShmCtl(c.shmID, unix.IPC_RMID, nil)
	}
}
