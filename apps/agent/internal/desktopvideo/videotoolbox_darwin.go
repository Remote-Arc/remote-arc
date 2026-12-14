package desktopvideo

import (
	"errors"
	"image"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// VideoToolbox, macOS's own H.264 encoder (hardware where the Mac has it),
// called through purego: the Agent is built without cgo, so the system
// frameworks are loaded at run time. Any symbol that does not load makes New
// return ErrUnsupported, and Live Desktop stays on JPEG.

const (
	codecH264     = 0x61766331 // 'avc1'
	pixelBGRA     = 0x42475241 // 'BGRA'
	numberSInt32  = 3          // kCFNumberSInt32Type
	numberFloat64 = 13         // kCFNumberFloat64Type
	cmTimeValid   = 1          // kCMTimeFlags_Valid
	encodeDropped = 1 << 1     // kVTEncodeInfo_FrameDropped
	microsPerSec  = 1_000_000
	frameworks    = "/System/Library/Frameworks/"
)

// cmTime is CoreMedia's CMTime, passed by value.
type cmTime struct {
	Value     int64
	Timescale int32
	Flags     uint32
	Epoch     int64
}

var vt struct {
	once sync.Once
	err  error

	cfRelease            func(uintptr)
	cfDictionaryCreate   func(alloc uintptr, capacity int, keys, values uintptr) uintptr
	cfDictionarySetValue func(dict, key, value uintptr)
	cfNumberCreate       func(alloc uintptr, kind int, value unsafe.Pointer) uintptr

	pixelBufferCreate      func(alloc, width, height uintptr, format uint32, attrs uintptr, out *uintptr) int32
	pixelBufferPoolCreate  func(alloc, pool uintptr, out *uintptr) int32
	pixelBufferLock        func(buffer uintptr, flags uint64) int32
	pixelBufferUnlock      func(buffer uintptr, flags uint64) int32
	pixelBufferBase        func(buffer uintptr) unsafe.Pointer
	pixelBufferBytesPerRow func(buffer uintptr) uintptr
	pixelBufferHeight      func(buffer uintptr) uintptr

	sampleData       func(sample uintptr) uintptr
	sampleFormat     func(sample uintptr) uintptr
	blockLength      func(block uintptr) uintptr
	blockCopy        func(block, offset, length uintptr, dest []byte) int32
	h264ParameterSet func(desc, index uintptr, set *unsafe.Pointer, size, count *uintptr, lengthSize *int32) int32

	sessionCreate  func(alloc uintptr, width, height int32, codec uint32, spec, attrs, dataAlloc, callback, refcon uintptr, out *uintptr) int32
	setProperty    func(session, key, value uintptr) int32
	prepare        func(session uintptr) int32
	pool           func(session uintptr) uintptr
	encodeFrame    func(session, image uintptr, pts, duration cmTime, props, refcon uintptr, info *uint32) int32
	completeFrames func(session uintptr, until cmTime) int32
	invalidate     func(session uintptr)
	callback       uintptr
	boolTrue       uintptr
	boolFalse      uintptr
	keyCallbacks   uintptr
	valueCallbacks uintptr
	keys           map[string]uintptr
	encoders       map[uintptr]*vtEncoder
	encodersMu     sync.Mutex
	nextEncoderID  uintptr
	// constrainedProfile is Constrained Baseline, which browsers ask for;
	// zero on macOS that has only Baseline.
	constrainedProfile uintptr
	// lowLatency is the encoder specification key for low-latency rate
	// control (macOS 11.3 and later); zero where it is missing.
	lowLatency uintptr
}

func loadVT() error {
	vt.once.Do(func() { vt.err = loadVTOnce() })
	return vt.err
}

func loadVTOnce() (err error) {
	defer func() {
		// purego panics on a malformed function type; never let that reach Live Desktop.
		if recover() != nil {
			err = ErrUnsupported
		}
	}()
	libs := map[string]uintptr{}
	for _, name := range []string{"CoreFoundation", "CoreVideo", "CoreMedia", "VideoToolbox"} {
		handle, err := purego.Dlopen(frameworks+name+".framework/"+name, purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return ErrUnsupported
		}
		libs[name] = handle
	}
	sym := func(lib, name string) uintptr {
		if err != nil {
			return 0
		}
		addr, e := purego.Dlsym(libs[lib], name)
		if e != nil || addr == 0 {
			err = ErrUnsupported
		}
		return addr
	}
	fn := func(target any, lib, name string) {
		if addr := sym(lib, name); addr != 0 {
			purego.RegisterFunc(target, addr)
		}
	}
	// A global constant: the symbol's address holds the value.
	global := func(lib, name string) uintptr {
		if addr := sym(lib, name); addr != 0 {
			return deref(addr)
		}
		return 0
	}
	fn(&vt.cfRelease, "CoreFoundation", "CFRelease")
	fn(&vt.cfDictionaryCreate, "CoreFoundation", "CFDictionaryCreateMutable")
	fn(&vt.cfDictionarySetValue, "CoreFoundation", "CFDictionarySetValue")
	fn(&vt.cfNumberCreate, "CoreFoundation", "CFNumberCreate")
	fn(&vt.pixelBufferCreate, "CoreVideo", "CVPixelBufferCreate")
	fn(&vt.pixelBufferPoolCreate, "CoreVideo", "CVPixelBufferPoolCreatePixelBuffer")
	fn(&vt.pixelBufferLock, "CoreVideo", "CVPixelBufferLockBaseAddress")
	fn(&vt.pixelBufferUnlock, "CoreVideo", "CVPixelBufferUnlockBaseAddress")
	fn(&vt.pixelBufferBase, "CoreVideo", "CVPixelBufferGetBaseAddress")
	fn(&vt.pixelBufferBytesPerRow, "CoreVideo", "CVPixelBufferGetBytesPerRow")
	fn(&vt.pixelBufferHeight, "CoreVideo", "CVPixelBufferGetHeight")
	fn(&vt.sampleData, "CoreMedia", "CMSampleBufferGetDataBuffer")
	fn(&vt.sampleFormat, "CoreMedia", "CMSampleBufferGetFormatDescription")
	fn(&vt.blockLength, "CoreMedia", "CMBlockBufferGetDataLength")
	fn(&vt.blockCopy, "CoreMedia", "CMBlockBufferCopyDataBytes")
	fn(&vt.h264ParameterSet, "CoreMedia", "CMVideoFormatDescriptionGetH264ParameterSetAtIndex")
	fn(&vt.sessionCreate, "VideoToolbox", "VTCompressionSessionCreate")
	fn(&vt.setProperty, "VideoToolbox", "VTSessionSetProperty")
	fn(&vt.prepare, "VideoToolbox", "VTCompressionSessionPrepareToEncodeFrames")
	fn(&vt.pool, "VideoToolbox", "VTCompressionSessionGetPixelBufferPool")
	fn(&vt.encodeFrame, "VideoToolbox", "VTCompressionSessionEncodeFrame")
	fn(&vt.completeFrames, "VideoToolbox", "VTCompressionSessionCompleteFrames")
	fn(&vt.invalidate, "VideoToolbox", "VTCompressionSessionInvalidate")
	vt.boolTrue = global("CoreFoundation", "kCFBooleanTrue")
	vt.boolFalse = global("CoreFoundation", "kCFBooleanFalse")
	// The callback tables are structs: their address is what CoreFoundation takes.
	vt.keyCallbacks = sym("CoreFoundation", "kCFTypeDictionaryKeyCallBacks")
	vt.valueCallbacks = sym("CoreFoundation", "kCFTypeDictionaryValueCallBacks")
	vt.keys = map[string]uintptr{}
	for lib, names := range map[string][]string{
		"CoreVideo": {"kCVPixelBufferPixelFormatTypeKey", "kCVPixelBufferWidthKey", "kCVPixelBufferHeightKey", "kCVPixelBufferIOSurfacePropertiesKey"},
		"VideoToolbox": {
			"kVTCompressionPropertyKey_RealTime", "kVTCompressionPropertyKey_ProfileLevel",
			"kVTCompressionPropertyKey_AllowFrameReordering", "kVTCompressionPropertyKey_AverageBitRate",
			"kVTCompressionPropertyKey_MaxKeyFrameIntervalDuration", "kVTCompressionPropertyKey_ExpectedFrameRate",
			"kVTProfileLevel_H264_Baseline_AutoLevel", "kVTEncodeFrameOptionKey_ForceKeyFrame",
		},
	} {
		for _, name := range names {
			vt.keys[name] = global(lib, name)
		}
	}
	if err != nil {
		return err
	}
	// Optional: older macOS has neither.
	if addr, e := purego.Dlsym(libs["VideoToolbox"], "kVTProfileLevel_H264_ConstrainedBaseline_AutoLevel"); e == nil && addr != 0 {
		vt.constrainedProfile = deref(addr)
	}
	if addr, e := purego.Dlsym(libs["VideoToolbox"], "kVTVideoEncoderSpecification_EnableLowLatencyRateControl"); e == nil && addr != 0 {
		vt.lowLatency = deref(addr)
	}
	vt.encoders = map[uintptr]*vtEncoder{}
	vt.callback = purego.NewCallback(vtOutput)
	return nil
}

// deref reads the pointer-sized value at a C address (a framework constant).
func deref(addr uintptr) uintptr { return **(**uintptr)(unsafe.Pointer(&addr)) }

// vtOutput runs on a VideoToolbox thread for each encoded frame. refcon is
// the encoder's number, never a Go pointer.
func vtOutput(refcon, _ uintptr, status int32, flags uint32, sample uintptr) {
	vt.encodersMu.Lock()
	e := vt.encoders[refcon]
	vt.encodersMu.Unlock()
	if e == nil {
		return
	}
	var out Frame
	var err error
	switch {
	case status != 0:
		err = ErrEncode
	case sample == 0 || flags&encodeDropped != 0:
		// Dropped: no picture this time.
	default:
		out, err = vtFrame(sample)
	}
	e.outMu.Lock()
	e.out, e.outErr, e.got = out, err, true
	e.outMu.Unlock()
}

// vtFrame copies one encoded sample out of CoreMedia as Annex B.
func vtFrame(sample uintptr) (Frame, error) {
	block := vt.sampleData(sample)
	if block == 0 {
		return Frame{}, ErrEncode
	}
	n := vt.blockLength(block)
	if n == 0 || n > 16<<20 {
		return Frame{}, ErrEncode
	}
	avcc := make([]byte, n)
	if vt.blockCopy(block, 0, n, avcc) != 0 {
		return Frame{}, ErrEncode
	}
	desc := vt.sampleFormat(sample)
	if desc == 0 {
		return Frame{}, ErrEncode
	}
	var count uintptr
	var lengthSize int32
	var params [][]byte
	for i := uintptr(0); i == 0 || i < count; i++ {
		var set unsafe.Pointer
		var size uintptr
		if vt.h264ParameterSet(desc, i, &set, &size, &count, &lengthSize) != 0 || set == nil || size == 0 || size > 4096 {
			return Frame{}, ErrEncode
		}
		params = append(params, append([]byte(nil), unsafe.Slice((*byte)(set), size)...))
	}
	return annexB(avcc, int(lengthSize), params)
}

type vtEncoder struct {
	cfg     Config
	id      uintptr
	session uintptr
	force   uintptr // frame options asking for a key frame
	start   time.Time
	mu      sync.Mutex // one Encode at a time
	closed  bool

	outMu  sync.Mutex
	out    Frame
	outErr error
	got    bool
}

func newEncoder(cfg Config) (Encoder, error) {
	if err := loadVT(); err != nil {
		return nil, err
	}
	e := &vtEncoder{cfg: cfg, start: time.Now()}
	vt.encodersMu.Lock()
	vt.nextEncoderID++
	e.id = vt.nextEncoderID
	vt.encoders[e.id] = e
	vt.encodersMu.Unlock()
	if err := e.open(); err != nil {
		e.Close()
		return nil, err
	}
	return e, nil
}

func dictionary() uintptr { return vt.cfDictionaryCreate(0, 0, vt.keyCallbacks, vt.valueCallbacks) }

func number32(v int32) uintptr { return vt.cfNumberCreate(0, numberSInt32, unsafe.Pointer(&v)) }

func number64f(v float64) uintptr { return vt.cfNumberCreate(0, numberFloat64, unsafe.Pointer(&v)) }

// set stores value (released afterwards) under a dictionary key.
func set(dict uintptr, key string, value uintptr) {
	vt.cfDictionarySetValue(dict, vt.keys[key], value)
	vt.cfRelease(value)
}

// open starts the session with low-latency rate control, VideoToolbox's mode
// for real-time video, and without it where it is missing or refused (on an
// Intel Mac, a picture too small for the hardware encoder). Intel's hardware
// encoder starts a new key frame after every VTCompressionSessionCompleteFrames
// unless it runs in that mode, so every frame would be a key frame.
func (e *vtEncoder) open() error {
	if vt.lowLatency != 0 {
		spec := dictionary()
		vt.cfDictionarySetValue(spec, vt.lowLatency, vt.boolTrue)
		err := e.openSession(spec)
		vt.cfRelease(spec)
		if err == nil {
			return nil
		}
	}
	return e.openSession(0)
}

// openSession starts and configures a session for spec (0 for none), or
// leaves none behind and returns ErrUnsupported.
func (e *vtEncoder) openSession(spec uintptr) error {
	attrs := dictionary()
	defer vt.cfRelease(attrs)
	set(attrs, "kCVPixelBufferPixelFormatTypeKey", number32(pixelBGRA))
	set(attrs, "kCVPixelBufferWidthKey", number32(int32(e.cfg.Width)))
	set(attrs, "kCVPixelBufferHeightKey", number32(int32(e.cfg.Height)))
	set(attrs, "kCVPixelBufferIOSurfacePropertiesKey", dictionary())
	if vt.sessionCreate(0, int32(e.cfg.Width), int32(e.cfg.Height), codecH264, spec, attrs, 0, vt.callback, e.id, &e.session) != 0 || e.session == 0 {
		e.session = 0
		return ErrUnsupported
	}
	prop := func(key string, value uintptr, owned bool) int32 {
		status := vt.setProperty(e.session, vt.keys[key], value)
		if owned {
			vt.cfRelease(value)
		}
		return status
	}
	// Constrained Baseline where the encoder takes it; Intel's software
	// encoder takes only Baseline.
	profile := func() bool {
		if vt.constrainedProfile != 0 && prop("kVTCompressionPropertyKey_ProfileLevel", vt.constrainedProfile, false) == 0 {
			return true
		}
		return prop("kVTCompressionPropertyKey_ProfileLevel", vt.keys["kVTProfileLevel_H264_Baseline_AutoLevel"], false) == 0
	}
	keySeconds := e.cfg.KeyEvery.Seconds()
	if prop("kVTCompressionPropertyKey_RealTime", vt.boolTrue, false) != 0 ||
		prop("kVTCompressionPropertyKey_AllowFrameReordering", vt.boolFalse, false) != 0 ||
		!profile() ||
		prop("kVTCompressionPropertyKey_AverageBitRate", number32(int32(e.cfg.Bitrate)), true) != 0 ||
		prop("kVTCompressionPropertyKey_MaxKeyFrameIntervalDuration", number64f(keySeconds), true) != 0 {
		e.closeSession()
		return ErrUnsupported
	}
	// Only a hint to rate control; not every encoder takes it.
	prop("kVTCompressionPropertyKey_ExpectedFrameRate", number32(int32(e.cfg.FPS)), true)
	if vt.prepare(e.session) != 0 {
		e.closeSession()
		return ErrUnsupported
	}
	e.force = dictionary()
	vt.cfDictionarySetValue(e.force, vt.keys["kVTEncodeFrameOptionKey_ForceKeyFrame"], vt.boolTrue)
	return nil
}

// closeSession ends the session, if there is one.
func (e *vtEncoder) closeSession() {
	if e.session != 0 {
		vt.invalidate(e.session)
		vt.cfRelease(e.session)
		e.session = 0
	}
}

// pixelBuffer returns a BGRA buffer holding img, from the session's pool when
// it has one. The caller releases it.
func (e *vtEncoder) pixelBuffer(img *image.RGBA) (uintptr, error) {
	var buffer uintptr
	if pool := vt.pool(e.session); pool == 0 || vt.pixelBufferPoolCreate(0, pool, &buffer) != 0 || buffer == 0 {
		buffer = 0
		if vt.pixelBufferCreate(0, uintptr(e.cfg.Width), uintptr(e.cfg.Height), pixelBGRA, 0, &buffer) != 0 || buffer == 0 {
			return 0, ErrEncode
		}
	}
	if vt.pixelBufferLock(buffer, 0) != 0 {
		vt.cfRelease(buffer)
		return 0, ErrEncode
	}
	base, stride, rows := vt.pixelBufferBase(buffer), int(vt.pixelBufferBytesPerRow(buffer)), int(vt.pixelBufferHeight(buffer))
	if base == nil || stride < 4*e.cfg.Width || rows < e.cfg.Height {
		vt.pixelBufferUnlock(buffer, 0)
		vt.cfRelease(buffer)
		return 0, ErrEncode
	}
	copyBGRA(unsafe.Slice((*byte)(base), stride*rows), stride, img)
	vt.pixelBufferUnlock(buffer, 0)
	return buffer, nil
}

func (e *vtEncoder) Encode(img *image.RGBA, key bool) (Frame, error) {
	if !sized(img, e.cfg) {
		return Frame{}, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return Frame{}, ErrEncode
	}
	buffer, err := e.pixelBuffer(img)
	if err != nil {
		return Frame{}, err
	}
	defer vt.cfRelease(buffer)
	return e.encodeBuffer(buffer, key)
}

// EncodeSurface encodes a ScreenStream frame of the encoder's size as it is:
// VideoToolbox reads the IOSurface itself.
func (e *vtEncoder) EncodeSurface(s Surface, key bool) (Frame, error) {
	surface, ok := s.(*macSurface)
	if w, h := s.Size(); !ok || w != e.cfg.Width || h != e.cfg.Height {
		return Frame{}, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return Frame{}, ErrEncode
	}
	return e.encodeBuffer(surface.buffer, key)
}

// encodeBuffer encodes one pixel buffer; e.mu is held.
func (e *vtEncoder) encodeBuffer(buffer uintptr, key bool) (Frame, error) {
	e.outMu.Lock()
	e.out, e.outErr, e.got = Frame{}, nil, false
	e.outMu.Unlock()
	// Time stamps follow the clock, as frames come at a varying rate.
	pts := cmTime{Value: time.Since(e.start).Microseconds(), Timescale: microsPerSec, Flags: cmTimeValid}
	props := uintptr(0)
	if key {
		props = e.force
	}
	var info uint32
	if vt.encodeFrame(e.session, buffer, pts, cmTime{}, props, 0, &info) != 0 {
		return Frame{}, ErrEncode
	}
	// Without reordering, completing the frames hands this one to vtOutput
	// before it returns, so each call gives back its own picture.
	if vt.completeFrames(e.session, cmTime{}) != 0 {
		return Frame{}, ErrEncode
	}
	e.outMu.Lock()
	defer e.outMu.Unlock()
	if !e.got && info&encodeDropped == 0 {
		return Frame{}, ErrEncode
	}
	return e.out, e.outErr
}

func (e *vtEncoder) Close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	e.closed = true
	e.closeSession()
	if e.force != 0 {
		vt.cfRelease(e.force)
		e.force = 0
	}
	vt.encodersMu.Lock()
	delete(vt.encoders, e.id)
	vt.encodersMu.Unlock()
}
