//go:build windows && desktopvideo_mf

package desktopvideo

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The COM layer under the Media Foundation encoder (mediafoundation_windows.go):
// the system functions it loads, the GUIDs and method numbers it calls with,
// and the plain system calls that reach a COM method without cgo. The method
// numbers and GUIDs are from the Windows SDK headers (mftransform.h,
// mfobjects.h, mfapi.h, icodecapi.h, codecapi.h).

var (
	mfplat               = windows.NewLazySystemDLL("mfplat.dll")
	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procMFStartup        = mfplat.NewProc("MFStartup")
	procMFShutdown       = mfplat.NewProc("MFShutdown")
	procMFCreateType     = mfplat.NewProc("MFCreateMediaType")
	procMFCreateSample   = mfplat.NewProc("MFCreateSample")
	procMFCreateBuffer   = mfplat.NewProc("MFCreateMemoryBuffer")
	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

var (
	clsidH264Encoder = windows.GUID{Data1: 0x6ca50344, Data2: 0x051a, Data3: 0x4ded, Data4: [8]byte{0x97, 0x79, 0xa4, 0x33, 0x05, 0x16, 0x5e, 0x35}}
	iidTransform     = windows.GUID{Data1: 0xbf94c121, Data2: 0x5b05, Data3: 0x4e6f, Data4: [8]byte{0x80, 0x00, 0xba, 0x59, 0x89, 0x61, 0x41, 0x4d}}
	iidCodecAPI      = windows.GUID{Data1: 0x901db4c7, Data2: 0x31ce, Data3: 0x41a2, Data4: [8]byte{0x85, 0xdc, 0x8f, 0xa0, 0xbf, 0x41, 0xb8, 0xda}}
	mtMajorType      = windows.GUID{Data1: 0x48eba18e, Data2: 0xf8c9, Data3: 0x4687, Data4: [8]byte{0xbf, 0x11, 0x0a, 0x74, 0xc9, 0xf9, 0x6a, 0x8f}}
	mtSubtype        = windows.GUID{Data1: 0xf7e34c9a, Data2: 0x42e8, Data3: 0x4714, Data4: [8]byte{0xb7, 0x4b, 0xcb, 0x29, 0xd7, 0x2c, 0x35, 0xe5}}
	mtFrameSize      = windows.GUID{Data1: 0x1652c33d, Data2: 0xd6b2, Data3: 0x4012, Data4: [8]byte{0xb8, 0x34, 0x72, 0x03, 0x08, 0x49, 0xa3, 0x7d}}
	mtFrameRate      = windows.GUID{Data1: 0xc459a2e8, Data2: 0x3d2c, Data3: 0x4e44, Data4: [8]byte{0xb1, 0x32, 0xfe, 0xe5, 0x15, 0x6c, 0x7b, 0xb0}}
	mtPixelAspect    = windows.GUID{Data1: 0xc6376a1e, Data2: 0x8d0a, Data3: 0x4027, Data4: [8]byte{0xbe, 0x45, 0x6d, 0x9a, 0x0a, 0xd3, 0x9b, 0xb6}}
	mtInterlace      = windows.GUID{Data1: 0xe2724bb8, Data2: 0xe676, Data3: 0x4806, Data4: [8]byte{0xb4, 0xb2, 0xa8, 0xd6, 0xef, 0xb4, 0x4c, 0xcd}}
	mtAvgBitrate     = windows.GUID{Data1: 0x20332624, Data2: 0xfb0d, Data3: 0x4d9e, Data4: [8]byte{0xbd, 0x0d, 0xcb, 0xf6, 0x78, 0x6c, 0x10, 0x2e}}
	mtProfile        = windows.GUID{Data1: 0xad76a80b, Data2: 0x2d5c, Data3: 0x4e0b, Data4: [8]byte{0xb3, 0x75, 0x64, 0xe5, 0x20, 0x13, 0x70, 0x36}}
	mtSequenceHeader = windows.GUID{Data1: 0x3c036de7, Data2: 0x3ad0, Data3: 0x4c9e, Data4: [8]byte{0x92, 0x16, 0xee, 0x6d, 0x6a, 0xc2, 0x1c, 0xb3}}
	mediaTypeVideo   = windows.GUID{Data1: 0x73646976, Data2: 0x0000, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	formatH264       = windows.GUID{Data1: 0x34363248, Data2: 0x0000, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	formatNV12       = windows.GUID{Data1: 0x3231564e, Data2: 0x0000, Data3: 0x0010, Data4: [8]byte{0x80, 0x00, 0x00, 0xaa, 0x00, 0x38, 0x9b, 0x71}}
	apiLowLatency    = windows.GUID{Data1: 0x9c27891a, Data2: 0xed7a, Data3: 0x40e1, Data4: [8]byte{0x88, 0xe8, 0xb2, 0x27, 0x27, 0xa0, 0x24, 0xee}}
	apiGOPSize       = windows.GUID{Data1: 0x95f31b26, Data2: 0x95a4, Data3: 0x41aa, Data4: [8]byte{0x93, 0x03, 0x24, 0x6a, 0x7f, 0xc6, 0xee, 0xf1}}
	apiBPictures     = windows.GUID{Data1: 0x8d390aac, Data2: 0xdc5c, Data3: 0x4200, Data4: [8]byte{0xb5, 0x7f, 0x81, 0x4d, 0x04, 0xba, 0xba, 0xb2}}
	apiForceKeyFrame = windows.GUID{Data1: 0x398c1b98, Data2: 0x8353, Data3: 0x475a, Data4: [8]byte{0x9e, 0xf2, 0x8f, 0x26, 0x5d, 0x26, 0x03, 0x45}}
)

const (
	mfVersion            = 0x00020070 // MF_SDK_VERSION 2 << 16 | MF_API_VERSION
	coinitMultithreaded  = 0x0
	clsctxInprocServer   = 0x1
	interlaceProgressive = 2
	profileConstrained   = 256           // eAVEncH264VProfile_ConstrainedBase
	profileBaseline      = 66            // eAVEncH264VProfile_Base
	messageBegin         = 0x10000000    // MFT_MESSAGE_NOTIFY_BEGIN_STREAMING
	messageStart         = 0x10000003    // MFT_MESSAGE_NOTIFY_START_OF_STREAM
	providesSamples      = 0x100 | 0x200 // MFT_OUTPUT_STREAM_(CAN_)PROVIDES_SAMPLES
	needMoreInput        = 0xc00d6d72    // MF_E_TRANSFORM_NEED_MORE_INPUT
	notAccepting         = 0xc00d36b5    // MF_E_NOTACCEPTING
	vtUI4                = 19
	vtBool               = 11
	maxEncodedFrame      = 16 << 20
	ticksPerSecond       = 10_000_000 // Media Foundation counts time in 100 ns ticks
)

// COM method numbers: IUnknown, then each interface's own in header order.
const (
	mRelease           = 2
	mQueryInterface    = 0
	tGetOutputInfo     = 7  // IMFTransform::GetOutputStreamInfo
	tGetInputAvailable = 13 // IMFTransform::GetInputAvailableType
	tSetInputType      = 15
	tSetOutputType     = 16
	tGetOutputCurrent  = 18
	tProcessMessage    = 23
	tProcessInput      = 24
	tProcessOutput     = 25
	aGetGUID           = 10 // IMFAttributes::GetGUID
	aGetBlobSize       = 14
	aGetBlob           = 15
	aSetUINT32         = 21
	aSetUINT64         = 22
	aSetGUID           = 24
	sSetSampleTime     = 36 // IMFSample::SetSampleTime
	sSetSampleDuration = 38
	sGetBufferByIndex  = 40
	sConvertContiguous = 41
	sAddBuffer         = 42
	sRemoveAllBuffers  = 44
	bLock              = 3 // IMFMediaBuffer::Lock
	bUnlock            = 4
	bGetCurrentLength  = 5
	bSetCurrentLength  = 6
	cSetValue          = 9 // ICodecAPI::SetValue
)

// comCall calls method number m of the COM object obj.
//
//go:uintptrescapes
func comCall(obj uintptr, m int, args ...uintptr) uint32 {
	// The object starts with its method table; entry m is the method.
	slot := deref(obj) + uintptr(m)*unsafe.Sizeof(uintptr(0))
	r, _, _ := syscall.SyscallN(deref(slot), append([]uintptr{obj}, args...)...)
	return uint32(r)
}

// deref reads the pointer-sized value at a system address.
func deref(addr uintptr) uintptr { return **(**uintptr)(unsafe.Pointer(&addr)) }

// bytesAt is the n bytes at a system address.
func bytesAt(addr uintptr, n int) []byte { return unsafe.Slice(*(**byte)(unsafe.Pointer(&addr)), n) }

func release(obj uintptr) {
	if obj != 0 {
		comCall(obj, mRelease)
	}
}

// variant is the Windows VARIANT, 24 bytes on 64-bit Windows, holding a
// VT_UI4 or VT_BOOL.
type variant struct {
	vt       uint16
	reserved [3]uint16
	value    uint64
	_        uint64
}

func mfLoad() error {
	for _, p := range []*windows.LazyProc{procMFStartup, procMFShutdown, procMFCreateType, procMFCreateSample, procMFCreateBuffer, procCoInitializeEx, procCoUninitialize, procCoCreateInstance} {
		if p.Find() != nil {
			return ErrUnsupported
		}
	}
	return nil
}
