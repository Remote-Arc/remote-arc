package desktopvideo

import (
	"errors"
	"image"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Media Foundation, Windows's own H.264 encoder: the Microsoft H.264 Video
// Encoder transform, in software, which every Windows edition with Media
// Foundation has (N editions need the Media Feature Pack). It is called
// through COM with plain system calls (mediafoundation_com_windows.go), as
// the Agent is built without cgo, and only from one locked thread per
// encoder. Anything that does not load or start makes New return
// ErrUnsupported, and Live Desktop stays on JPEG.

// mfEncoder runs one transform on its own locked thread; Encode hands it
// frames one at a time.
type mfEncoder struct {
	cfg Config
	// hardware: the graphics card encodes, not the software encoder.
	hardware bool
	jobs     chan mfJob
	done     chan struct{}
	mu       sync.Mutex
	closed   bool
}

// mfJob is one picture: an image, or a stream's NV12 picture.
type mfJob struct {
	img   *image.RGBA
	nv12  []byte
	key   bool
	reply chan mfResult
}

type mfResult struct {
	frame Frame
	err   error
}

func newEncoder(cfg Config) (Encoder, error) {
	if err := mfLoad(); err != nil {
		return nil, err
	}
	e := &mfEncoder{cfg: cfg, jobs: make(chan mfJob), done: make(chan struct{})}
	started := make(chan error, 1)
	go e.run(started)
	if err := <-started; err != nil {
		return nil, err
	}
	return e, nil
}

func (e *mfEncoder) run(started chan<- error) {
	defer close(e.done)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if hr, _, _ := procCoInitializeEx.Call(0, coinitMultithreaded); uint32(hr) > 1 {
		started <- ErrUnsupported
		return
	}
	defer procCoUninitialize.Call()
	if hr, _, _ := procMFStartup.Call(mfVersion, 0); hr != 0 {
		started <- ErrUnsupported
		return
	}
	defer procMFShutdown.Call()
	t := &mfTransform{cfg: e.cfg, start: time.Now()}
	err := t.open()
	e.hardware = t.async
	started <- err
	defer t.close()
	if err != nil {
		return
	}
	for job := range e.jobs {
		nv12 := job.nv12
		if nv12 == nil {
			nv12 = t.convert(job.img)
		}
		frame, err := t.encode(nv12, job.key)
		job.reply <- mfResult{frame, err}
	}
}

func (e *mfEncoder) Encode(img *image.RGBA, key bool) (Frame, error) {
	if !sized(img, e.cfg) {
		return Frame{}, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	return e.do(mfJob{img: img, key: key})
}

// EncodeSurface encodes a stream's frame (screenstream_windows.go), which
// is NV12 already.
func (e *mfEncoder) EncodeSurface(s Surface, key bool) (Frame, error) {
	surface, ok := s.(*nv12Surface)
	if w, h := s.Size(); !ok || w != e.cfg.Width || h != e.cfg.Height || len(surface.nv12) != w*h*3/2 {
		return Frame{}, errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	return e.do(mfJob{nv12: surface.nv12, key: key})
}

func (e *mfEncoder) do(job mfJob) (Frame, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return Frame{}, ErrEncode
	}
	job.reply = make(chan mfResult, 1)
	e.jobs <- job
	r := <-job.reply
	return r.frame, r.err
}

func (e *mfEncoder) Close() {
	e.mu.Lock()
	if !e.closed {
		e.closed = true
		close(e.jobs)
	}
	e.mu.Unlock()
	<-e.done
}

// mfTransform is the encoder's COM state, used only on its thread.
type mfTransform struct {
	cfg       Config
	start     time.Time
	transform uintptr
	codec     uintptr // ICodecAPI, or 0 where the transform has none
	outSample uintptr // reused when the transform does not give samples
	outBuffer uintptr
	nv12      []byte
	params    [][]byte // the SPS and PPS, put ahead of key frames that lack them
	forceKey  bool     // the next picture is a key frame
	// A hardware encoder (mediafoundation_hw_windows.go) is asynchronous.
	async     bool
	activate  uintptr
	events    uintptr
	needInput int
}

// open starts the graphics card's encoder where Windows has one that works,
// and the software encoder otherwise.
func (t *mfTransform) open() error {
	if tryHardware && t.openHardware() == nil && t.configure() == nil && t.probe() == nil {
		return nil
	}
	t.close()
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidH264Encoder)), 0, clsctxInprocServer, uintptr(unsafe.Pointer(&iidTransform)), uintptr(unsafe.Pointer(&t.transform))); hr != 0 || t.transform == 0 {
		t.transform = 0
		return ErrUnsupported
	}
	return t.configure()
}

// configure sets the transform up for this picture and starts it.
func (t *mfTransform) configure() error {
	if comCall(t.transform, mQueryInterface, uintptr(unsafe.Pointer(&iidCodecAPI)), uintptr(unsafe.Pointer(&t.codec))) != 0 {
		t.codec = 0
	}
	// Low latency: one picture out for each picture in, no reordering.
	t.setCodec(&apiLowLatency, vtBool, 0xffff)
	t.setCodec(&apiBPictures, vtUI4, 0)
	t.setCodec(&apiGOPSize, vtUI4, uint64(max(1, int(t.cfg.KeyEvery.Seconds()*float64(t.cfg.FPS)))))
	t.setHardwareRate()
	// The output type goes first: Constrained Baseline, which browsers ask
	// for, or Baseline where this Windows does not offer it.
	if t.setOutput(profileConstrained) != nil && t.setOutput(profileBaseline) != nil {
		return ErrUnsupported
	}
	if t.setInput() != nil {
		return ErrUnsupported
	}
	var info struct{ flags, size, alignment uint32 }
	if comCall(t.transform, tGetOutputInfo, 0, uintptr(unsafe.Pointer(&info))) != 0 {
		return ErrUnsupported
	}
	if info.flags&providesSamples == 0 {
		size := max(info.size, uint32(t.cfg.Width*t.cfg.Height*3/2))
		if hr, _, _ := procMFCreateSample.Call(uintptr(unsafe.Pointer(&t.outSample))); hr != 0 {
			return ErrUnsupported
		}
		if hr, _, _ := procMFCreateBuffer.Call(uintptr(size), uintptr(unsafe.Pointer(&t.outBuffer))); hr != 0 || comCall(t.outSample, sAddBuffer, t.outBuffer) != 0 {
			return ErrUnsupported
		}
	}
	if comCall(t.transform, tProcessMessage, messageBegin, 0) != 0 || comCall(t.transform, tProcessMessage, messageStart, 0) != 0 {
		return ErrUnsupported
	}
	return nil
}

func (t *mfTransform) setCodec(key *windows.GUID, kind uint16, value uint64) bool {
	if t.codec == 0 {
		return false
	}
	v := variant{vt: kind, value: value}
	return comCall(t.codec, cSetValue, uintptr(unsafe.Pointer(key)), uintptr(unsafe.Pointer(&v))) == 0
}

func (t *mfTransform) videoType(subtype *windows.GUID) (uintptr, error) {
	var mt uintptr
	if hr, _, _ := procMFCreateType.Call(uintptr(unsafe.Pointer(&mt))); hr != 0 || mt == 0 {
		return 0, ErrUnsupported
	}
	if comCall(mt, aSetGUID, uintptr(unsafe.Pointer(&mtMajorType)), uintptr(unsafe.Pointer(&mediaTypeVideo))) != 0 ||
		comCall(mt, aSetGUID, uintptr(unsafe.Pointer(&mtSubtype)), uintptr(unsafe.Pointer(subtype))) != 0 ||
		t.setSizeAndRate(mt) != nil {
		release(mt)
		return 0, ErrUnsupported
	}
	return mt, nil
}

func (t *mfTransform) setSizeAndRate(mt uintptr) error {
	if comCall(mt, aSetUINT64, uintptr(unsafe.Pointer(&mtFrameSize)), uintptr(t.cfg.Width)<<32|uintptr(t.cfg.Height)) != 0 ||
		comCall(mt, aSetUINT64, uintptr(unsafe.Pointer(&mtFrameRate)), uintptr(t.cfg.FPS)<<32|1) != 0 ||
		comCall(mt, aSetUINT64, uintptr(unsafe.Pointer(&mtPixelAspect)), 1<<32|1) != 0 ||
		comCall(mt, aSetUINT32, uintptr(unsafe.Pointer(&mtInterlace)), interlaceProgressive) != 0 {
		return ErrUnsupported
	}
	return nil
}

func (t *mfTransform) setOutput(profile uintptr) error {
	mt, err := t.videoType(&formatH264)
	if err != nil {
		return err
	}
	defer release(mt)
	if comCall(mt, aSetUINT32, uintptr(unsafe.Pointer(&mtAvgBitrate)), uintptr(t.cfg.Bitrate)) != 0 ||
		comCall(mt, aSetUINT32, uintptr(unsafe.Pointer(&mtProfile)), profile) != 0 ||
		comCall(t.transform, tSetOutputType, 0, mt, 0) != 0 {
		return ErrUnsupported
	}
	return nil
}

// setInput picks the transform's own NV12 input type, with this size and rate.
func (t *mfTransform) setInput() error {
	for i := uintptr(0); i < 64; i++ {
		var mt uintptr
		if comCall(t.transform, tGetInputAvailable, 0, i, uintptr(unsafe.Pointer(&mt))) != 0 || mt == 0 {
			break
		}
		var subtype windows.GUID
		ok := comCall(mt, aGetGUID, uintptr(unsafe.Pointer(&mtSubtype)), uintptr(unsafe.Pointer(&subtype))) == 0 && subtype == formatNV12 &&
			t.setSizeAndRate(mt) == nil && comCall(t.transform, tSetInputType, 0, mt, 0) == 0
		release(mt)
		if ok {
			return nil
		}
	}
	return ErrUnsupported
}

func (t *mfTransform) close() {
	release(t.outSample)
	release(t.outBuffer)
	release(t.codec)
	release(t.transform)
	t.outSample, t.outBuffer, t.codec, t.transform = 0, 0, 0, 0
	t.closeHardware()
}

// convert is img as NV12, in a buffer the transform reuses.
func (t *mfTransform) convert(img *image.RGBA) []byte {
	if n := t.cfg.Width * t.cfg.Height * 3 / 2; len(t.nv12) != n {
		t.nv12 = make([]byte, n)
	}
	toNV12(t.nv12, img)
	return t.nv12
}

func (t *mfTransform) encode(nv12 []byte, key bool) (Frame, error) {
	if t.transform == 0 {
		return Frame{}, ErrEncode
	}
	if key || t.forceKey {
		t.setCodec(&apiForceKeyFrame, vtUI4, 1)
		t.forceKey = false
	}
	sample, err := t.inputSample(nv12)
	if err != nil {
		return Frame{}, err
	}
	defer release(sample)
	if t.async {
		out, err := t.encodeAsync(sample)
		if err != nil {
			return Frame{}, err
		}
		return t.frame(out)
	}
	hr := comCall(t.transform, tProcessInput, 0, sample, 0)
	var out []byte
	if hr == notAccepting {
		// Output was waiting: take it, then give the frame again.
		if out, err = t.drain(out); err != nil {
			return Frame{}, err
		}
		hr = comCall(t.transform, tProcessInput, 0, sample, 0)
	}
	if hr != 0 {
		return Frame{}, ErrEncode
	}
	if out, err = t.drain(out); err != nil || len(out) == 0 {
		return Frame{}, err // nothing yet: the transform is still holding the picture
	}
	return t.frame(out)
}

// inputSample holds an NV12 picture, stamped with the time since the
// encoder started.
func (t *mfTransform) inputSample(nv12 []byte) (uintptr, error) {
	var buffer, sample uintptr
	if hr, _, _ := procMFCreateBuffer.Call(uintptr(len(nv12)), uintptr(unsafe.Pointer(&buffer))); hr != 0 || buffer == 0 {
		return 0, ErrEncode
	}
	defer release(buffer)
	var data uintptr
	if comCall(buffer, bLock, uintptr(unsafe.Pointer(&data)), 0, 0) != 0 || data == 0 {
		return 0, ErrEncode
	}
	copy(bytesAt(data, len(nv12)), nv12)
	comCall(buffer, bUnlock)
	if comCall(buffer, bSetCurrentLength, uintptr(len(nv12))) != 0 {
		return 0, ErrEncode
	}
	if hr, _, _ := procMFCreateSample.Call(uintptr(unsafe.Pointer(&sample))); hr != 0 || sample == 0 {
		return 0, ErrEncode
	}
	duration := ticksPerSecond / t.cfg.FPS
	if comCall(sample, sAddBuffer, buffer) != 0 ||
		comCall(sample, sSetSampleTime, uintptr(time.Since(t.start)/100)) != 0 ||
		comCall(sample, sSetSampleDuration, uintptr(duration)) != 0 {
		release(sample)
		return 0, ErrEncode
	}
	return sample, nil
}

// drain appends every encoded picture the transform has ready to out.
func (t *mfTransform) drain(out []byte) ([]byte, error) {
	for range 8 {
		var done bool
		var err error
		if out, done, err = t.takeOutput(out); err != nil || done {
			return out, err
		}
	}
	return out, nil
}

// takeOutput appends the transform's next encoded picture to out; done
// means it had none.
func (t *mfTransform) takeOutput(out []byte) ([]byte, bool, error) {
	var buffer struct {
		stream uint32
		sample uintptr
		status uint32
		events uintptr
	}
	if t.outSample != 0 {
		comCall(t.outBuffer, bSetCurrentLength, 0)
		buffer.sample = t.outSample
	}
	var status uint32
	hr := comCall(t.transform, tProcessOutput, 0, 1, uintptr(unsafe.Pointer(&buffer)), uintptr(unsafe.Pointer(&status)))
	release(buffer.events)
	if hr == needMoreInput {
		return out, true, nil
	}
	if hr != 0 || buffer.sample == 0 {
		return nil, false, ErrEncode
	}
	out, err := appendSample(out, buffer.sample)
	if buffer.sample != t.outSample {
		release(buffer.sample)
	}
	return out, false, err
}

func appendSample(out []byte, sample uintptr) ([]byte, error) {
	var buffer uintptr
	if comCall(sample, sConvertContiguous, uintptr(unsafe.Pointer(&buffer))) != 0 || buffer == 0 {
		return nil, ErrEncode
	}
	defer release(buffer)
	var data uintptr
	var length uint32
	if comCall(buffer, bLock, uintptr(unsafe.Pointer(&data)), 0, uintptr(unsafe.Pointer(&length))) != 0 {
		return nil, ErrEncode
	}
	defer comCall(buffer, bUnlock)
	if data == 0 || length == 0 || len(out)+int(length) > maxEncodedFrame {
		return nil, ErrEncode
	}
	return append(out, bytesAt(data, int(length))...), nil
}

// frame turns the transform's Annex B output into a Frame, with the SPS and
// PPS ahead of a key frame that came without them.
func (t *mfTransform) frame(stream []byte) (Frame, error) {
	units := splitAnnexB(stream)
	key, hasParams := false, false
	var params [][]byte
	for _, u := range units {
		switch u[0] & 0x1f {
		case nalIDR:
			key = true
		case nalSPS, nalPPS:
			hasParams = true
			params = append(params, u)
		}
	}
	if len(units) == 0 {
		return Frame{}, ErrEncode
	}
	if hasParams {
		t.params = cloneUnits(params)
	}
	if !key || hasParams {
		return Frame{Data: stream, Key: key}, nil
	}
	if len(t.params) == 0 {
		t.params = t.sequenceHeader()
	}
	if len(t.params) == 0 {
		return Frame{}, ErrEncode
	}
	data := make([]byte, 0, len(stream)+64)
	for _, p := range t.params {
		data = append(append(data, startCode...), p...)
	}
	return Frame{Data: append(data, stream...), Key: true}, nil
}

// sequenceHeader reads the SPS and PPS from the output type.
func (t *mfTransform) sequenceHeader() [][]byte {
	var mt uintptr
	if comCall(t.transform, tGetOutputCurrent, 0, uintptr(unsafe.Pointer(&mt))) != 0 || mt == 0 {
		return nil
	}
	defer release(mt)
	var size uint32
	if comCall(mt, aGetBlobSize, uintptr(unsafe.Pointer(&mtSequenceHeader)), uintptr(unsafe.Pointer(&size))) != 0 || size == 0 || size > 4096 {
		return nil
	}
	blob := make([]byte, size)
	if comCall(mt, aGetBlob, uintptr(unsafe.Pointer(&mtSequenceHeader)), uintptr(unsafe.Pointer(&blob[0])), uintptr(size), uintptr(unsafe.Pointer(&size))) != 0 {
		return nil
	}
	var params [][]byte
	for _, u := range splitAnnexB(blob[:size]) {
		if kind := u[0] & 0x1f; kind == nalSPS || kind == nalPPS {
			params = append(params, u)
		}
	}
	return cloneUnits(params)
}

func cloneUnits(units [][]byte) [][]byte {
	out := make([][]byte, len(units))
	for i, u := range units {
		out[i] = append([]byte(nil), u...)
	}
	return out
}
