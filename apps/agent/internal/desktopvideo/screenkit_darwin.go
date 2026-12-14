package desktopvideo

import (
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

// ScreenCaptureKit, CoreMedia and CoreGraphics as the screen stream
// (screenstream_darwin.go) calls them: loaded once, through purego, since the
// Agent is built without cgo.

// cgRect is CoreGraphics' CGRect, returned by value.
type cgRect struct{ X, Y, W, H float64 }

var sc struct {
	once sync.Once
	err  error

	queueCreate   func(label *byte, attr uintptr) uintptr
	queueRelease  func(queue uintptr)
	imageBuffer   func(sample uintptr) uintptr
	attachments   func(sample uintptr, create bool) uintptr
	arrayCount    func(array uintptr) int
	arrayAt       func(array uintptr, index int) uintptr
	dictValue     func(dict, key uintptr) uintptr
	numberValue   func(number uintptr, kind int, out unsafe.Pointer) bool
	retain        func(ref uintptr) uintptr
	bufferWidth   func(buffer uintptr) uintptr
	mainDisplay   func() uint32
	displayBounds func(display uint32) cgRect
	preflight     func() bool
	copyMode      func(display uint32) uintptr
	modeWidth     func(mode uintptr) uintptr
	modeHeight    func(mode uintptr) uintptr
	modeRelease   func(mode uintptr)
	hostTime      func() uint64
	timebase      func(info *[2]uint32) int32
	// tickNumer/tickDenom turn host ticks into nanoseconds.
	tickNumer, tickDenom uint64

	// objc_msgSend with the argument types of each setter.
	sendTime     func(objc.ID, objc.SEL, cmTime)
	sendSize     func(objc.ID, objc.SEL, uintptr)
	sendU32      func(objc.ID, objc.SEL, uint32)
	sendBool     func(objc.ID, objc.SEL, bool)
	sendInt      func(objc.ID, objc.SEL, int)
	addOutput    func(objc.ID, objc.SEL, objc.ID, int, uintptr, *objc.ID) bool
	removeOutput func(objc.ID, objc.SEL, objc.ID, int, *objc.ID) bool

	statusKey, displayTimeKey uintptr
	output                    objc.Class
	// streams finds a stream from the output object its frames arrive on.
	streams sync.Map
}

func sel(name string) objc.SEL { return objc.RegisterName(name) }

func loadSC() error {
	sc.once.Do(func() { sc.err = loadSCOnce() })
	return sc.err
}

func loadSCOnce() (err error) {
	defer func() {
		// purego panics on a malformed function type; never let that reach Live Desktop.
		if recover() != nil {
			err = ErrUnsupported
		}
	}()
	if err := loadVT(); err != nil {
		return err
	}
	open := func(path string) uintptr {
		handle, e := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if e != nil {
			err = ErrUnsupported
		}
		return handle
	}
	kit := open(frameworks + "ScreenCaptureKit.framework/ScreenCaptureKit")
	media := open(frameworks + "CoreMedia.framework/CoreMedia")
	video := open(frameworks + "CoreVideo.framework/CoreVideo")
	foundation := open(frameworks + "CoreFoundation.framework/CoreFoundation")
	graphics := open(frameworks + "CoreGraphics.framework/CoreGraphics")
	system := open("/usr/lib/libSystem.B.dylib")
	runtime := open("/usr/lib/libobjc.A.dylib")
	if err != nil {
		return err
	}
	fn := func(target any, lib uintptr, name string) {
		addr, e := purego.Dlsym(lib, name)
		if e != nil || addr == 0 {
			err = ErrUnsupported
			return
		}
		purego.RegisterFunc(target, addr)
	}
	fn(&sc.queueCreate, system, "dispatch_queue_create")
	fn(&sc.queueRelease, system, "dispatch_release")
	fn(&sc.imageBuffer, media, "CMSampleBufferGetImageBuffer")
	fn(&sc.attachments, media, "CMSampleBufferGetSampleAttachmentsArray")
	fn(&sc.arrayCount, foundation, "CFArrayGetCount")
	fn(&sc.arrayAt, foundation, "CFArrayGetValueAtIndex")
	fn(&sc.dictValue, foundation, "CFDictionaryGetValue")
	fn(&sc.numberValue, foundation, "CFNumberGetValue")
	fn(&sc.retain, foundation, "CFRetain")
	fn(&sc.bufferWidth, video, "CVPixelBufferGetWidth")
	fn(&sc.mainDisplay, graphics, "CGMainDisplayID")
	fn(&sc.displayBounds, graphics, "CGDisplayBounds")
	fn(&sc.preflight, graphics, "CGPreflightScreenCaptureAccess")
	fn(&sc.copyMode, graphics, "CGDisplayCopyDisplayMode")
	fn(&sc.modeWidth, graphics, "CGDisplayModeGetPixelWidth")
	fn(&sc.modeHeight, graphics, "CGDisplayModeGetPixelHeight")
	fn(&sc.modeRelease, graphics, "CGDisplayModeRelease")
	fn(&sc.hostTime, system, "mach_absolute_time")
	fn(&sc.timebase, system, "mach_timebase_info")
	for _, target := range []any{&sc.sendTime, &sc.sendSize, &sc.sendU32, &sc.sendBool, &sc.sendInt, &sc.addOutput, &sc.removeOutput} {
		fn(target, runtime, "objc_msgSend")
	}
	if err != nil {
		return err
	}
	// macOS before 12.3 has no ScreenCaptureKit streams.
	addr, e := purego.Dlsym(kit, "SCStreamFrameInfoStatus")
	shown, e2 := purego.Dlsym(kit, "SCStreamFrameInfoDisplayTime")
	if e != nil || e2 != nil || addr == 0 || shown == 0 || objc.GetClass("SCStream") == 0 || objc.GetClass("SCShareableContent") == 0 {
		return ErrUnsupported
	}
	sc.statusKey, sc.displayTimeKey = deref(addr), deref(shown)
	var base [2]uint32
	if sc.timebase(&base) != 0 || base[0] == 0 || base[1] == 0 {
		return ErrUnsupported
	}
	sc.tickNumer, sc.tickDenom = uint64(base[0]), uint64(base[1])
	// One object is the stream's output and its delegate. The protocols are
	// not always registered with the runtime; the stream only needs the
	// methods.
	protocols := []*objc.Protocol{}
	for _, name := range []string{"SCStreamOutput", "SCStreamDelegate"} {
		if p := objc.GetProtocol(name); p != nil {
			protocols = append(protocols, p)
		}
	}
	class, e := objc.RegisterClass("RemoteArcScreenOutput", objc.GetClass("NSObject"), protocols, nil, []objc.MethodDef{
		{Cmd: sel("stream:didOutputSampleBuffer:ofType:"), Fn: streamOutput},
		{Cmd: sel("stream:didStopWithError:"), Fn: streamStopped},
	})
	if e != nil {
		return ErrUnsupported
	}
	sc.output = class
	return nil
}

// ScreenStreamAvailable reports whether this Mac can stream its screen:
// ScreenCaptureKit loads and the Agent may record the screen.
func ScreenStreamAvailable() bool { return loadSC() == nil && sc.preflight() }
