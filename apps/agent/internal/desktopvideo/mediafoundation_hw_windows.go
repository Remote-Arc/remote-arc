package desktopvideo

import (
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The graphics card's own H.264 encoder (NVIDIA NVENC, Intel Quick Sync,
// AMD VCE), as the hardware Media Foundation transform its driver installs.
// Such a transform is asynchronous: it says by an event when it wants a
// picture and when one is encoded, and is only called then. It takes the
// same NV12 pictures in the Agent's memory as the software encoder. One that
// does not start, or does not give back a first picture within
// hardwareWait, is set aside and the software encoder is used instead.

// tryHardware is false only in tests of the software encoder.
var tryHardware = true

var (
	procMFTEnumEx      = mfplat.NewProc("MFTEnumEx")
	procCoTaskMemFree  = ole32.NewProc("CoTaskMemFree")
	videoEncoders      = windows.GUID{Data1: 0xf79eac7d, Data2: 0xe545, Data3: 0x4387, Data4: [8]byte{0xbd, 0xee, 0xd6, 0x47, 0xd7, 0xbd, 0xe4, 0x2a}}
	attrAsyncUnlock    = windows.GUID{Data1: 0xe5666d6b, Data2: 0x3422, Data3: 0x4eb6, Data4: [8]byte{0xa4, 0x21, 0xda, 0x7d, 0xb1, 0xf8, 0xe2, 0x07}}
	iidEventGenerator  = windows.GUID{Data1: 0x2cd0bd52, Data2: 0xbcd5, Data3: 0x4b89, Data4: [8]byte{0xb6, 0x2c, 0xea, 0xdc, 0x0c, 0x03, 0x1e, 0x7d}}
	apiRateControl     = windows.GUID{Data1: 0x1c0608e9, Data2: 0x370c, Data3: 0x4710, Data4: [8]byte{0x8a, 0x58, 0xcb, 0x61, 0x81, 0xc4, 0x24, 0x23}}
	apiMeanBitRate     = windows.GUID{Data1: 0xf7222374, Data2: 0x2144, Data3: 0x4815, Data4: [8]byte{0xb5, 0x50, 0xa3, 0x7f, 0x8e, 0x12, 0xee, 0x52}}
	apiMaxBitRate      = windows.GUID{Data1: 0x9651eae4, Data2: 0x39b9, Data3: 0x4ebf, Data4: [8]byte{0x85, 0xef, 0xd7, 0xf4, 0x44, 0xec, 0x74, 0x65}}
	hardwareTypesIn    = [2]windows.GUID{mediaTypeVideo, formatNV12}
	hardwareTypesOut   = [2]windows.GUID{mediaTypeVideo, formatH264}
	hardwareWait       = time.Second
	hardwarePoll       = 200 * time.Microsecond
	hardwareEnumFlags  = uintptr(0x4 | 0x40) // MFT_ENUM_FLAG_HARDWARE | MFT_ENUM_FLAG_SORTANDFILTER
	hardwareMaxEncoder = uint32(16)
)

const (
	tGetStreamIDs     = 5  // IMFTransform::GetStreamIDs
	tGetAttributes    = 8  // IMFTransform::GetAttributes
	actActivate       = 33 // IMFActivate::ActivateObject
	actShutdown       = 34
	evGetEvent        = 3  // IMFMediaEventGenerator::GetEvent
	meGetType         = 33 // IMFMediaEvent::GetType
	meGetStatus       = 35
	eventNoWait       = 1 // MF_EVENT_FLAG_NO_WAIT
	noEvents          = 0xc00d3e80
	notImplemented    = 0x80004001
	eventNeedInput    = 601 // METransformNeedInput
	eventHaveOutput   = 602 // METransformHaveOutput
	peakConstrained   = 1   // eAVEncCommonRateControlMode_PeakConstrainedVBR
	hresultFailureBit = 0x80000000
)

// mftEnumEx calls MFTEnumEx, whose first argument is a GUID by value: by
// reference on x64, in two registers on Arm64.
func mftEnumEx(list *uintptr, count *uint32) uintptr {
	in, out := hardwareTypesIn, hardwareTypesOut
	category := videoEncoders
	switch runtime.GOARCH {
	case "amd64":
		hr, _, _ := procMFTEnumEx.Call(uintptr(unsafe.Pointer(&category)), hardwareEnumFlags, uintptr(unsafe.Pointer(&in)), uintptr(unsafe.Pointer(&out)), uintptr(unsafe.Pointer(list)), uintptr(unsafe.Pointer(count)))
		return hr
	case "arm64":
		words := (*[2]uint64)(unsafe.Pointer(&category))
		hr, _, _ := procMFTEnumEx.Call(uintptr(words[0]), uintptr(words[1]), hardwareEnumFlags, uintptr(unsafe.Pointer(&in)), uintptr(unsafe.Pointer(&out)), uintptr(unsafe.Pointer(list)), uintptr(unsafe.Pointer(count)))
		return hr
	}
	return notImplemented
}

// openHardware makes the first hardware encoder Windows lists for NV12 to
// H.264 the transform, unlocked for asynchronous use.
func (t *mfTransform) openHardware() error {
	if procMFTEnumEx.Find() != nil || procCoTaskMemFree.Find() != nil {
		return ErrUnsupported
	}
	var list uintptr
	var count uint32
	if mftEnumEx(&list, &count) != 0 || list == 0 {
		return ErrUnsupported
	}
	defer procCoTaskMemFree.Call(list)
	for i := range min(count, hardwareMaxEncoder) {
		activate := deref(list + uintptr(i)*unsafe.Sizeof(uintptr(0)))
		if t.transform == 0 && comCall(activate, actActivate, uintptr(unsafe.Pointer(&iidTransform)), uintptr(unsafe.Pointer(&t.transform))) == 0 && t.transform != 0 {
			t.activate = activate // shut down when the encoder closes
			continue
		}
		release(activate)
	}
	if t.transform == 0 {
		return ErrUnsupported
	}
	var attrs uintptr
	if comCall(t.transform, tGetAttributes, uintptr(unsafe.Pointer(&attrs))) != 0 || attrs == 0 {
		return ErrUnsupported
	}
	unlocked := comCall(attrs, aSetUINT32, uintptr(unsafe.Pointer(&attrAsyncUnlock)), 1) == 0
	comCall(attrs, aSetUINT32, uintptr(unsafe.Pointer(&apiLowLatency)), 1) // MF_LOW_LATENCY
	release(attrs)
	// The software encoder's streams are numbered 0; so must these be.
	var in, out uint32
	hr := comCall(t.transform, tGetStreamIDs, 1, uintptr(unsafe.Pointer(&in)), 1, uintptr(unsafe.Pointer(&out)))
	if !unlocked || (hr != 0 && hr != notImplemented) || in != 0 || out != 0 {
		return ErrUnsupported
	}
	if comCall(t.transform, mQueryInterface, uintptr(unsafe.Pointer(&iidEventGenerator)), uintptr(unsafe.Pointer(&t.events))) != 0 || t.events == 0 {
		t.events = 0
		return ErrUnsupported
	}
	t.async = true
	return nil
}

// setHardwareRate keeps a hardware encoder's bitrate as a ceiling. Left to
// itself one can hold a constant rate, padding a still screen up to it.
func (t *mfTransform) setHardwareRate() {
	if !t.async {
		return
	}
	t.setCodec(&apiRateControl, vtUI4, peakConstrained)
	t.setCodec(&apiMeanBitRate, vtUI4, uint64(t.cfg.Bitrate))
	t.setCodec(&apiMaxBitRate, vtUI4, uint64(t.cfg.Bitrate))
}

// probe encodes one grey picture, which a hardware encoder must give back
// within hardwareWait. The next picture is a key frame.
func (t *mfTransform) probe() error {
	grey := make([]byte, t.cfg.Width*t.cfg.Height*3/2)
	for i := range grey {
		grey[i] = 128
	}
	_, err := t.encode(grey, true)
	t.forceKey = true
	return err
}

// encodeAsync gives sample to the transform once it asks for a picture and
// waits for the encoded picture, which a low-latency encoder gives back
// before it needs another.
func (t *mfTransform) encodeAsync(sample uintptr) ([]byte, error) {
	deadline := time.Now().Add(hardwareWait)
	var out []byte
	var err error
	for t.needInput == 0 {
		if out, err = t.next(out, deadline); err != nil {
			return nil, err
		}
	}
	if comCall(t.transform, tProcessInput, 0, sample, 0) != 0 {
		return nil, ErrEncode
	}
	t.needInput--
	for len(out) == 0 {
		if out, err = t.next(out, deadline); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// next waits until deadline for the transform's next event: a request for a
// picture is counted, an encoded picture is appended to out.
func (t *mfTransform) next(out []byte, deadline time.Time) ([]byte, error) {
	for {
		var event uintptr
		hr := comCall(t.events, evGetEvent, eventNoWait, uintptr(unsafe.Pointer(&event)))
		if hr == noEvents {
			if time.Now().After(deadline) {
				return nil, ErrEncode
			}
			time.Sleep(hardwarePoll)
			continue
		}
		if hr != 0 || event == 0 {
			return nil, ErrEncode
		}
		var kind, status uint32
		comCall(event, meGetType, uintptr(unsafe.Pointer(&kind)))
		comCall(event, meGetStatus, uintptr(unsafe.Pointer(&status)))
		release(event)
		if status&hresultFailureBit != 0 {
			return nil, ErrEncode
		}
		switch kind {
		case eventNeedInput:
			t.needInput++
		case eventHaveOutput:
			var err error
			if out, _, err = t.takeOutput(out); err != nil {
				return nil, err
			}
		}
		return out, nil
	}
}

// closeHardware lets go of the event generator and shuts the encoder down.
func (t *mfTransform) closeHardware() {
	release(t.events)
	if t.activate != 0 {
		comCall(t.activate, actShutdown)
		release(t.activate)
	}
	t.events, t.activate, t.async, t.needInput = 0, 0, false, 0
}
