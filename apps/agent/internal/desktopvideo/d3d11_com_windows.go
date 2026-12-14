package desktopvideo

import (
	"math"
	"math/bits"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The Direct3D 11 and DXGI layer under a Windows screen stream
// (screenstream_windows.go): the system functions it loads, the GUIDs,
// method numbers and structures it calls with. They are from the Windows SDK
// headers (dxgi.h, dxgi1_2.h, d3d11.h), and COM methods are reached with
// comCall (mediafoundation_com_windows.go).

var (
	d3d11dll                         = windows.NewLazySystemDLL("d3d11.dll")
	dxgidll                          = windows.NewLazySystemDLL("dxgi.dll")
	kernel32dll                      = windows.NewLazySystemDLL("kernel32.dll")
	user32dll                        = windows.NewLazySystemDLL("user32.dll")
	procD3D11CreateDevice            = d3d11dll.NewProc("D3D11CreateDevice")
	procCreateDXGIFactory1           = dxgidll.NewProc("CreateDXGIFactory1")
	procQueryPerformanceCounter      = kernel32dll.NewProc("QueryPerformanceCounter")
	procQueryPerformanceFrequency    = kernel32dll.NewProc("QueryPerformanceFrequency")
	procSetThreadDpiAwarenessContext = user32dll.NewProc("SetThreadDpiAwarenessContext")
	procMonitorFromPoint             = user32dll.NewProc("MonitorFromPoint")
)

var (
	iidDXGIFactory1      = windows.GUID{Data1: 0x770aae78, Data2: 0xf26f, Data3: 0x4dba, Data4: [8]byte{0xa8, 0x29, 0x25, 0x3c, 0x83, 0xd1, 0xb3, 0x87}}
	iidDXGIOutput1       = windows.GUID{Data1: 0x00cddea8, Data2: 0x939b, Data3: 0x4b83, Data4: [8]byte{0xa3, 0x40, 0xa6, 0x85, 0x22, 0x66, 0x66, 0xcc}}
	iidD3D11Texture2D    = windows.GUID{Data1: 0x6f15aaf2, Data2: 0xd208, Data3: 0x4e89, Data4: [8]byte{0x9a, 0xb4, 0x48, 0x95, 0x35, 0xd3, 0x4f, 0x9c}}
	iidD3D11VideoDevice  = windows.GUID{Data1: 0x10ec4d5b, Data2: 0x975a, Data3: 0x4689, Data4: [8]byte{0xb9, 0xe4, 0xd0, 0xaa, 0xc3, 0x0f, 0xe3, 0x33}}
	iidD3D11VideoContext = windows.GUID{Data1: 0x61f21c45, Data2: 0x3c0e, Data3: 0x4a74, Data4: [8]byte{0x9c, 0xea, 0x67, 0x10, 0x0d, 0x9a, 0xd5, 0xe4}}
)

const (
	d3dSDKVersion        = 7
	d3dBGRASupport       = 0x20
	d3dVideoSupport      = 0x800
	d3dBindRenderTarget  = 0x20
	d3dUsageStaging      = 3
	d3dCPURead           = 0x20000
	d3dMapRead           = 1
	formatBGRA           = 0x57 // DXGI_FORMAT_B8G8R8A8_UNORM
	formatNV12Texture    = 0x67 // DXGI_FORMAT_NV12
	vpFormatInput        = 0x1
	vpFormatOutput       = 0x2
	vpUsageOptimalSpeed  = 1
	vpViewTexture2D      = 1
	vpColorStudio601     = 0x10 // YCbCr_Matrix 0 (BT.601), Nominal_Range 16-235
	rotationUnspecified  = 0
	rotationIdentity     = 1
	dxgiNotFound         = 0x887a0002
	dxgiAccessLost       = 0x887a0026
	dxgiWaitTimeout      = 0x887a0027
	dpiPerMonitorAwareV2 = ^uintptr(3) // DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2, -4
)

// COM method numbers, IUnknown's first.
const (
	fEnumAdapters1         = 12 // IDXGIFactory1
	aEnumOutputs           = 7  // IDXGIAdapter
	oGetDesc               = 7  // IDXGIOutput
	oDuplicateOutput       = 22 // IDXGIOutput1
	dGetDesc               = 7  // IDXGIOutputDuplication
	dAcquireNextFrame      = 8
	dReleaseFrame          = 14
	devCreateTexture2D     = 5  // ID3D11Device
	ctxMap                 = 14 // ID3D11DeviceContext
	ctxUnmap               = 15
	ctxCopyResource        = 47
	vdCreateProcessor      = 4 // ID3D11VideoDevice
	vdCreateInputView      = 8
	vdCreateOutputView     = 9
	vdCreateEnumerator     = 10
	veCheckFormat          = 8  // ID3D11VideoProcessorEnumerator
	vcOutputTargetRect     = 13 // ID3D11VideoContext
	vcOutputColorSpace     = 15
	vcStreamFrameFormat    = 27
	vcStreamColorSpace     = 28
	vcStreamSourceRect     = 30
	vcStreamDestRect       = 31
	vcStreamAutoProcessing = 37
	vcBlt                  = 53
)

type winRect struct{ Left, Top, Right, Bottom int32 }

type outputDesc struct {
	DeviceName [32]uint16
	Desktop    winRect
	Attached   int32
	Rotation   uint32
	Monitor    uintptr
}

type duplDesc struct {
	Width, Height      uint32
	RefreshN, RefreshD uint32
	Format             uint32
	Scanline, Scaling  uint32
	Rotation           uint32
	DesktopInSysMemory int32
}

type frameInfo struct {
	LastPresentTime     int64
	LastMouseUpdateTime int64
	AccumulatedFrames   uint32
	RectsCoalesced      int32
	ProtectedMasked     int32
	PointerX, PointerY  int32
	PointerVisible      int32
	MetadataSize        uint32
	PointerShapeSize    uint32
}

type texture2DDesc struct {
	Width, Height, MipLevels, ArraySize uint32
	Format                              uint32
	SampleCount, SampleQuality          uint32
	Usage, BindFlags, CPUAccess, Misc   uint32
}

type mappedSubresource struct {
	Data       uintptr
	RowPitch   uint32
	DepthPitch uint32
}

type vpContentDesc struct {
	FrameFormat         uint32
	InRateN, InRateD    uint32
	InWidth, InHeight   uint32
	OutRateN, OutRateD  uint32
	OutWidth, OutHeight uint32
	Usage               uint32
}

// The video processor's view descriptions, for one plain 2D texture.
type vpInputViewDesc struct{ FourCC, Dimension, MipSlice, ArraySlice uint32 }

type vpOutputViewDesc struct{ Dimension, MipSlice, FirstSlice, Slices uint32 }

type vpStream struct {
	Enable                   int32
	OutputIndex, InputFrame  uint32
	PastFrames, FutureFrames uint32
	Past                     uintptr
	Input                    uintptr
	Future, PastRight        uintptr
	InputRight, FutureRight  uintptr
}

func d3dLoad() error {
	for _, p := range []*windows.LazyProc{procD3D11CreateDevice, procCreateDXGIFactory1, procQueryPerformanceCounter, procQueryPerformanceFrequency, procMonitorFromPoint} {
		if p.Find() != nil {
			return ErrUnsupported
		}
	}
	return nil
}

// qpc is the performance counter's frequency, read once.
var qpc = sync.OnceValue(func() uint64 {
	var hz int64
	if ok, _, _ := procQueryPerformanceFrequency.Call(uintptr(unsafe.Pointer(&hz))); ok == 0 || hz <= 0 {
		return 0
	}
	return uint64(hz)
})

// HostTime is the clock a frame's At is on: the performance counter, which
// DXGI stamps frames with, in nanoseconds, or 0 when it cannot be read.
func HostTime() uint64 {
	if d3dLoad() != nil || qpc() == 0 {
		return 0
	}
	var now int64
	if ok, _, _ := procQueryPerformanceCounter.Call(uintptr(unsafe.Pointer(&now))); ok == 0 || now < 0 {
		return 0
	}
	return qpcNanos(uint64(now))
}

// qpcNanos turns performance counter ticks into nanoseconds.
func qpcNanos(ticks uint64) uint64 {
	hz := qpc()
	if hz == 0 {
		return 0
	}
	hi, lo := bits.Mul64(ticks, 1_000_000_000)
	if hi >= hz {
		return math.MaxUint64
	}
	ns, _ := bits.Div64(hi, lo, hz)
	return ns
}
