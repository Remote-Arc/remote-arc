package desktopvideo

import (
	"errors"
	"image"
	"math"
	"math/bits"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

// ScreenStream is a display as a ScreenCaptureKit stream: macOS sends a frame
// whenever the picture changes, up to the rate asked for, already scaled to
// the size asked for, in an IOSurface VideoToolbox reads as it is. It
// replaces a screenshot per frame, which held Live Desktop to a frame or two
// a second (screencapture took 150 to 240 ms a picture on macOS 27). The
// Agent is built without cgo, so ScreenCaptureKit's Objective-C classes are
// reached through purego's runtime calls.

const (
	scOutputScreen  = 0 // SCStreamOutputTypeScreen
	scFrameComplete = 0 // SCFrameStatusComplete
	numberSInt64    = 4 // kCFNumberSInt64Type
	scQueueDepth    = 5
	scStartTimeout  = 5 * time.Second
	scStopTimeout   = 2 * time.Second
)

// ScreenStream delivers the newest frame of one display; older frames that
// were not taken are given back to macOS at once.
type ScreenStream struct {
	width, height                  int
	stream, filter, config, output objc.ID
	queue                          uintptr

	mu      sync.Mutex
	pending *macSurface
	stopped bool
	ready   chan struct{}
	// ended is closed once no frame can come: macOS stopped the stream by
	// itself, or Stop did.
	ended chan struct{}
	end   sync.Once
	stop  sync.Once
}

// HostTime is the clock a frame's At is on: mach_absolute_time in
// nanoseconds, or 0 when ScreenCaptureKit is not available.
func HostTime() uint64 {
	if loadSC() != nil {
		return 0
	}
	return nanos(sc.hostTime())
}

// nanos turns host ticks (24 MHz on Apple silicon) into nanoseconds.
func nanos(ticks uint64) uint64 {
	hi, lo := bits.Mul64(ticks, sc.tickNumer)
	if hi >= sc.tickDenom {
		return math.MaxUint64
	}
	ns, _ := bits.Div64(hi, lo, sc.tickDenom)
	return ns
}

// StartScreenStream streams the display with these bounds, in points as the
// desktop reports them, at the display's own resolution scaled down to at
// most maxWidth pixels wide, and up to fps frames a second. The mouse
// pointer is left out: Live Desktop draws it.
func StartScreenStream(bounds image.Rectangle, maxWidth, fps int) (*ScreenStream, error) {
	if err := loadSC(); err != nil {
		return nil, err
	}
	if bounds.Empty() || maxWidth < minSide || fps <= 0 {
		return nil, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	content, err := shareableContent()
	if err != nil {
		return nil, err
	}
	defer content.Send(sel("release"))
	display, id := findDisplay(content, bounds)
	if display == 0 {
		return nil, ErrNoDisplay
	}
	width, height := streamSize(id, bounds, maxWidth)
	if width < minSide || height < minSide {
		return nil, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	s := &ScreenStream{width: width, height: height, ready: make(chan struct{}, 1), ended: make(chan struct{})}
	none := objc.ID(objc.GetClass("NSArray")).Send(sel("alloc")).Send(sel("init"))
	s.filter = objc.ID(objc.GetClass("SCContentFilter")).Send(sel("alloc")).Send(sel("initWithDisplay:excludingWindows:"), display, none)
	none.Send(sel("release"))
	s.config = objc.ID(objc.GetClass("SCStreamConfiguration")).Send(sel("alloc")).Send(sel("init"))
	sc.sendSize(s.config, sel("setWidth:"), uintptr(width))
	sc.sendSize(s.config, sel("setHeight:"), uintptr(height))
	sc.sendTime(s.config, sel("setMinimumFrameInterval:"), cmTime{Value: 1, Timescale: int32(fps), Flags: cmTimeValid})
	sc.sendU32(s.config, sel("setPixelFormat:"), pixelBGRA)
	sc.sendInt(s.config, sel("setQueueDepth:"), scQueueDepth)
	sc.sendBool(s.config, sel("setShowsCursor:"), false)
	s.output = objc.ID(sc.output).Send(sel("new"))
	sc.streams.Store(s.output, s)
	label := []byte("app.remotearc.screen\x00")
	s.queue = sc.queueCreate(&label[0], 0)
	s.stream = objc.ID(objc.GetClass("SCStream")).Send(sel("alloc")).Send(sel("initWithFilter:configuration:delegate:"), s.filter, s.config, s.output)
	var refused objc.ID
	if s.filter == 0 || s.stream == 0 || !sc.addOutput(s.stream, sel("addStreamOutput:type:sampleHandlerQueue:error:"), s.output, scOutputScreen, s.queue, &refused) {
		s.free()
		return nil, ErrUnsupported
	}
	if err := complete(s.stream, "startCaptureWithCompletionHandler:", scStartTimeout); err != nil {
		s.free()
		return nil, err
	}
	return s, nil
}

// Size is the frames' size in pixels.
func (s *ScreenStream) Size() (width, height int) { return s.width, s.height }

// Next waits up to wait for a frame newer than the last one taken, or
// returns nil, at once when the stream has ended. The caller releases the
// frame.
func (s *ScreenStream) Next(wait time.Duration) Surface {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-s.ready:
	case <-s.ended:
	case <-timer.C:
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pending == nil {
		return nil
	}
	frame := s.pending
	s.pending = nil
	return frame
}

// Ended reports whether the stream has stopped, by itself or by Stop: no
// frame comes after the one Next has not taken yet. macOS stops it by itself
// when the display goes away or the Agent may no longer record the screen.
func (s *ScreenStream) Ended() bool {
	select {
	case <-s.ended:
		return true
	default:
		return false
	}
}

// finish marks the stream as ended.
func (s *ScreenStream) finish() { s.end.Do(func() { close(s.ended) }) }

// Stop ends the stream and gives back any frame not taken.
func (s *ScreenStream) Stop() {
	s.stop.Do(func() {
		_ = complete(s.stream, "stopCaptureWithCompletionHandler:", scStopTimeout)
		var refused objc.ID
		sc.removeOutput(s.stream, sel("removeStreamOutput:type:error:"), s.output, scOutputScreen, &refused)
		s.free()
	})
}

// free gives back the stream's objects and any pending frame.
func (s *ScreenStream) free() {
	s.finish()
	s.mu.Lock()
	s.stopped = true
	if s.pending != nil {
		s.pending.Release()
		s.pending = nil
	}
	s.mu.Unlock()
	sc.streams.Delete(s.output)
	for _, id := range []objc.ID{s.stream, s.filter, s.config, s.output} {
		if id != 0 {
			id.Send(sel("release"))
		}
	}
	if s.queue != 0 {
		sc.queueRelease(s.queue)
	}
}

// offer keeps frame as the newest, giving back one that was not taken.
func (s *ScreenStream) offer(frame *macSurface) {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		frame.Release()
		return
	}
	if s.pending != nil {
		s.pending.Release()
	}
	s.pending = frame
	s.mu.Unlock()
	select {
	case s.ready <- struct{}{}:
	default:
	}
}

// streamOutput runs on the stream's queue for each sample ScreenCaptureKit
// sends; only complete frames carry a new picture.
func streamOutput(self objc.ID, _ objc.SEL, _ objc.ID, sample uintptr, kind int) {
	if kind != scOutputScreen || sample == 0 || frameStatus(sample) != scFrameComplete {
		return
	}
	value, ok := sc.streams.Load(self)
	if !ok {
		return
	}
	buffer := sc.imageBuffer(sample)
	if buffer == 0 {
		return
	}
	shown := frameInfo(sample, sc.displayTimeKey)
	if shown <= 0 {
		return // a frame that does not say when it was shown cannot be checked
	}
	sc.retain(buffer)
	value.(*ScreenStream).offer(&macSurface{buffer: buffer, width: int(sc.bufferWidth(buffer)), height: int(vt.pixelBufferHeight(buffer)), at: nanos(uint64(shown))})
}

// streamStopped runs when macOS stops the stream with an error, as when the
// display goes away or Screen Recording is turned off. No frame follows, so
// the stream ends: Live Desktop stops waiting for one and captures instead.
func streamStopped(self objc.ID, _ objc.SEL, _ objc.ID, _ objc.ID) {
	if value, ok := sc.streams.Load(self); ok {
		value.(*ScreenStream).finish()
	}
}

// frameStatus is the SCFrameStatus a sample carries, or -1.
func frameStatus(sample uintptr) int64 { return frameInfo(sample, sc.statusKey) }

// frameInfo is a number a sample's frame information carries, or -1.
func frameInfo(sample, key uintptr) int64 {
	array := sc.attachments(sample, false)
	if array == 0 || sc.arrayCount(array) < 1 {
		return -1
	}
	value := sc.dictValue(sc.arrayAt(array, 0), key)
	var number int64
	if value == 0 || !sc.numberValue(value, numberSInt64, unsafe.Pointer(&number)) {
		return -1
	}
	return number
}

// shareableContent asks ScreenCaptureKit for the displays this process may
// capture; the caller releases the content.
func shareableContent() (objc.ID, error) {
	got := make(chan objc.ID, 1)
	block := objc.NewBlock(func(_ objc.Block, content, _ objc.ID) {
		if content != 0 {
			content.Send(sel("retain"))
		}
		got <- content
	})
	defer block.Release()
	objc.ID(objc.GetClass("SCShareableContent")).Send(sel("getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:"), false, true, block)
	select {
	case content := <-got:
		if content == 0 {
			// Most often the Screen Recording permission is missing.
			return 0, ErrUnsupported
		}
		return content, nil
	case <-time.After(scStartTimeout):
		return 0, ErrUnsupported
	}
}

// findDisplay is the content's display with these bounds and its
// CoreGraphics number, or 0.
func findDisplay(content objc.ID, bounds image.Rectangle) (objc.ID, uint32) {
	displays := content.Send(sel("displays"))
	for i := range objc.Send[int](displays, sel("count")) {
		display := displays.Send(sel("objectAtIndex:"), i)
		id := objc.Send[uint32](display, sel("displayID"))
		r := sc.displayBounds(id)
		at := image.Rect(round(r.X), round(r.Y), round(r.X+r.W), round(r.Y+r.H))
		if at == bounds {
			return display, id
		}
	}
	return 0, 0
}

// streamSize is the display's resolution in pixels (twice its points on a
// Retina display), scaled down to at most maxWidth by maxSide, even sides.
func streamSize(id uint32, bounds image.Rectangle, maxWidth int) (int, int) {
	width, height := bounds.Dx(), bounds.Dy()
	if mode := sc.copyMode(id); mode != 0 {
		w, h := int(sc.modeWidth(mode)), int(sc.modeHeight(mode))
		sc.modeRelease(mode)
		if (w > h) != (width > height) {
			w, h = h, w // a rotated display
		}
		if w > 0 && h > 0 {
			width, height = w, h
		}
	}
	return fitSize(width, height, min(maxWidth, maxSide), maxSide)
}

func round(v float64) int { return int(math.Round(v)) }

// complete calls a method whose only argument is a completion handler taking
// an NSError, and waits for it.
func complete(target objc.ID, method string, wait time.Duration) error {
	done := make(chan bool, 1)
	block := objc.NewBlock(func(_ objc.Block, failure objc.ID) { done <- failure == 0 })
	defer block.Release()
	target.Send(sel(method), block)
	select {
	case ok := <-done:
		if !ok {
			return ErrUnsupported
		}
		return nil
	case <-time.After(wait):
		return ErrUnsupported
	}
}

// macSurface is one frame: a retained IOSurface-backed BGRA pixel buffer,
// and when it is shown on the screen (HostTime's clock).
type macSurface struct {
	buffer        uintptr
	width, height int
	at            uint64
	release       sync.Once
}

func (s *macSurface) Size() (int, int) { return s.width, s.height }

// At is when the frame is shown on the screen, on HostTime's clock:
// ScreenCaptureKit's display time, the refresh the picture is composed for,
// which can come a little after the frame arrives.
func (s *macSurface) At() uint64 { return s.at }

// Paint fills each rectangle with the mask colour in the frame's own memory.
// A frame that cannot be painted must not be encoded, so the error says so.
func (s *macSurface) Paint(rects []image.Rectangle) error {
	if len(rects) == 0 {
		return nil
	}
	if vt.pixelBufferLock(s.buffer, 0) != 0 {
		return ErrEncode
	}
	defer vt.pixelBufferUnlock(s.buffer, 0)
	base, stride, rows := vt.pixelBufferBase(s.buffer), int(vt.pixelBufferBytesPerRow(s.buffer)), int(vt.pixelBufferHeight(s.buffer))
	if base == nil || stride < 4*s.width || rows < s.height {
		return ErrEncode
	}
	paintMask(unsafe.Slice((*byte)(base), stride*rows), stride, image.Rect(0, 0, s.width, s.height), rects, maskBGRA)
	return nil
}

func (s *macSurface) Release() { s.release.Do(func() { vt.cfRelease(s.buffer) }) }
