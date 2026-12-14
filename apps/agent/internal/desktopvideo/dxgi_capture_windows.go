package desktopvideo

import (
	"errors"
	"image"
	"time"
	"unsafe"
)

// dxgiCapture duplicates one display with DXGI Desktop Duplication and turns
// each new desktop image into NV12 at the stream's size on the graphics
// card, with the Direct3D 11 video processor, which scales and converts in
// one pass. Only the NV12 picture, a quarter of the pixels' bytes at 1080p,
// comes back to memory. It is used only on its stream's locked thread.
type dxgiCapture struct {
	output1, device, context uintptr
	dupl                     uintptr
	video, videoContext      uintptr
	enum, processor          uintptr
	input, inputView         uintptr // the desktop image, copied
	target, targetView       uintptr // NV12 at the stream's size
	staging                  uintptr // the NV12 picture, readable
	srcW, srcH               int
	width, height            int
	// started is when the duplication began, in nanoseconds on HostTime's
	// clock: the first image can be older, from before anything changed.
	started uint64
	// acquired is when the last image was handed over.
	acquired time.Time
}

var errAccessLost = errors.New("DESKTOP_VIDEO_ACCESS_LOST")

// openCapture duplicates the display with these bounds, in physical pixels,
// for a stream at most maxWidth pixels wide. The calling thread must be
// per-monitor DPI aware.
func openCapture(bounds image.Rectangle, maxWidth, fps int) (*dxgiCapture, error) {
	c := &dxgiCapture{}
	if err := c.open(bounds, maxWidth, fps); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *dxgiCapture) open(bounds image.Rectangle, maxWidth, fps int) error {
	adapter, err := c.findOutput(bounds)
	if err != nil {
		return err
	}
	defer release(adapter)
	var level uint32
	// Video support makes old drivers give a 9.x device; try without it after.
	for _, flags := range []uintptr{d3dBGRASupport | d3dVideoSupport, d3dBGRASupport} {
		if hr, _, _ := procD3D11CreateDevice.Call(adapter, 0, 0, flags, 0, 0, d3dSDKVersion, uintptr(unsafe.Pointer(&c.device)), uintptr(unsafe.Pointer(&level)), uintptr(unsafe.Pointer(&c.context))); hr == 0 && c.device != 0 {
			break
		}
		c.device, c.context = 0, 0
	}
	if c.device == 0 || c.context == 0 {
		return ErrUnsupported
	}
	if err := c.duplicate(); err != nil {
		return err
	}
	var desc duplDesc
	comCall(c.dupl, dGetDesc, uintptr(unsafe.Pointer(&desc)))
	// A rotated display comes unrotated; it keeps the screenshot path.
	if desc.Format != formatBGRA || (desc.Rotation != rotationIdentity && desc.Rotation != rotationUnspecified) {
		return ErrUnsupported
	}
	c.srcW, c.srcH = int(desc.Width), int(desc.Height)
	c.width, c.height = fitSize(c.srcW, c.srcH, min(maxWidth, maxSide), maxSide)
	if c.width < minSide || c.height < minSide {
		return errors.New("DESKTOP_VIDEO_BAD_SIZE")
	}
	if err := c.openProcessor(fps); err != nil {
		return err
	}
	return c.openTextures()
}

// findOutput finds the display's output and returns its adapter.
func (c *dxgiCapture) findOutput(bounds image.Rectangle) (uintptr, error) {
	center := bounds.Min.Add(bounds.Size().Div(2))
	monitor, _, _ := procMonitorFromPoint.Call(uintptr(uint32(int32(center.X)))|uintptr(uint32(int32(center.Y)))<<32, 0)
	if monitor == 0 {
		return 0, ErrNoDisplay
	}
	var factory uintptr
	if hr, _, _ := procCreateDXGIFactory1.Call(uintptr(unsafe.Pointer(&iidDXGIFactory1)), uintptr(unsafe.Pointer(&factory))); hr != 0 || factory == 0 {
		return 0, ErrUnsupported
	}
	defer release(factory)
	for a := uintptr(0); a < 16; a++ {
		var adapter uintptr
		if comCall(factory, fEnumAdapters1, a, uintptr(unsafe.Pointer(&adapter))) != 0 || adapter == 0 {
			break
		}
		for o := uintptr(0); o < 16; o++ {
			var output uintptr
			if comCall(adapter, aEnumOutputs, o, uintptr(unsafe.Pointer(&output))) != 0 || output == 0 {
				break
			}
			var desc outputDesc
			found := comCall(output, oGetDesc, uintptr(unsafe.Pointer(&desc))) == 0 && desc.Monitor == monitor &&
				comCall(output, mQueryInterface, uintptr(unsafe.Pointer(&iidDXGIOutput1)), uintptr(unsafe.Pointer(&c.output1))) == 0 && c.output1 != 0
			release(output)
			if found {
				return adapter, nil
			}
			c.output1 = 0
		}
		release(adapter)
	}
	return 0, ErrNoDisplay
}

// duplicate starts, or after access was lost starts again, duplicating.
func (c *dxgiCapture) duplicate() error {
	release(c.dupl)
	c.dupl = 0
	c.started = HostTime()
	if comCall(c.output1, oDuplicateOutput, c.device, uintptr(unsafe.Pointer(&c.dupl))) != 0 || c.dupl == 0 {
		c.dupl = 0
		return ErrUnsupported
	}
	return nil
}

func (c *dxgiCapture) openProcessor(fps int) error {
	if comCall(c.device, mQueryInterface, uintptr(unsafe.Pointer(&iidD3D11VideoDevice)), uintptr(unsafe.Pointer(&c.video))) != 0 || c.video == 0 ||
		comCall(c.context, mQueryInterface, uintptr(unsafe.Pointer(&iidD3D11VideoContext)), uintptr(unsafe.Pointer(&c.videoContext))) != 0 || c.videoContext == 0 {
		return ErrUnsupported
	}
	content := vpContentDesc{
		InRateN: uint32(fps), InRateD: 1, InWidth: uint32(c.srcW), InHeight: uint32(c.srcH),
		OutRateN: uint32(fps), OutRateD: 1, OutWidth: uint32(c.width), OutHeight: uint32(c.height),
		Usage: vpUsageOptimalSpeed,
	}
	if comCall(c.video, vdCreateEnumerator, uintptr(unsafe.Pointer(&content)), uintptr(unsafe.Pointer(&c.enum))) != 0 || c.enum == 0 {
		return ErrUnsupported
	}
	var in, out uint32
	if comCall(c.enum, veCheckFormat, formatBGRA, uintptr(unsafe.Pointer(&in))) != 0 || in&vpFormatInput == 0 ||
		comCall(c.enum, veCheckFormat, formatNV12Texture, uintptr(unsafe.Pointer(&out))) != 0 || out&vpFormatOutput == 0 {
		return ErrUnsupported
	}
	if comCall(c.video, vdCreateProcessor, c.enum, 0, uintptr(unsafe.Pointer(&c.processor))) != 0 || c.processor == 0 {
		return ErrUnsupported
	}
	// Full-range RGB in, BT.601 studio range out, as toNV12 makes it, with
	// none of the driver's own picture enhancements.
	inSpace, outSpace := uint32(0), uint32(vpColorStudio601)
	src := winRect{0, 0, int32(c.srcW), int32(c.srcH)}
	dst := winRect{0, 0, int32(c.width), int32(c.height)}
	comCall(c.videoContext, vcStreamColorSpace, c.processor, 0, uintptr(unsafe.Pointer(&inSpace)))
	comCall(c.videoContext, vcOutputColorSpace, c.processor, uintptr(unsafe.Pointer(&outSpace)))
	comCall(c.videoContext, vcStreamFrameFormat, c.processor, 0, 0)
	comCall(c.videoContext, vcStreamAutoProcessing, c.processor, 0, 0)
	comCall(c.videoContext, vcStreamSourceRect, c.processor, 0, 1, uintptr(unsafe.Pointer(&src)))
	comCall(c.videoContext, vcStreamDestRect, c.processor, 0, 1, uintptr(unsafe.Pointer(&dst)))
	comCall(c.videoContext, vcOutputTargetRect, c.processor, 1, uintptr(unsafe.Pointer(&dst)))
	return nil
}

func (c *dxgiCapture) openTextures() error {
	texture := func(w, h int, format, usage, bind, cpu uint32) uintptr {
		desc := texture2DDesc{Width: uint32(w), Height: uint32(h), MipLevels: 1, ArraySize: 1, Format: format, SampleCount: 1, Usage: usage, BindFlags: bind, CPUAccess: cpu}
		var t uintptr
		if comCall(c.device, devCreateTexture2D, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&t))) != 0 {
			return 0
		}
		return t
	}
	c.input = texture(c.srcW, c.srcH, formatBGRA, 0, d3dBindRenderTarget, 0)
	c.target = texture(c.width, c.height, formatNV12Texture, 0, d3dBindRenderTarget, 0)
	c.staging = texture(c.width, c.height, formatNV12Texture, d3dUsageStaging, 0, d3dCPURead)
	if c.input == 0 || c.target == 0 || c.staging == 0 {
		return ErrUnsupported
	}
	in := vpInputViewDesc{Dimension: vpViewTexture2D}
	out := vpOutputViewDesc{Dimension: vpViewTexture2D}
	if comCall(c.video, vdCreateInputView, c.input, c.enum, uintptr(unsafe.Pointer(&in)), uintptr(unsafe.Pointer(&c.inputView))) != 0 || c.inputView == 0 ||
		comCall(c.video, vdCreateOutputView, c.target, c.enum, uintptr(unsafe.Pointer(&out)), uintptr(unsafe.Pointer(&c.targetView))) != 0 || c.targetView == 0 {
		return ErrUnsupported
	}
	return nil
}

// grab waits up to wait milliseconds for a new desktop image and writes it
// into nv12 as width×height NV12. It returns the image's time, 0 when there
// was none, or errAccessLost when the duplication must start again.
func (c *dxgiCapture) grab(wait uint32, nv12 []byte) (uint64, error) {
	var info frameInfo
	var resource uintptr
	switch hr := comCall(c.dupl, dAcquireNextFrame, uintptr(wait), uintptr(unsafe.Pointer(&info)), uintptr(unsafe.Pointer(&resource))); hr {
	case 0:
		c.acquired = time.Now()
	case dxgiWaitTimeout:
		return 0, nil
	case dxgiAccessLost:
		return 0, errAccessLost
	default:
		return 0, ErrEncode
	}
	var desktop uintptr
	ok := info.LastPresentTime > 0 && resource != 0 &&
		comCall(resource, mQueryInterface, uintptr(unsafe.Pointer(&iidD3D11Texture2D)), uintptr(unsafe.Pointer(&desktop))) == 0 && desktop != 0
	if ok {
		comCall(c.context, ctxCopyResource, c.input, desktop)
	}
	release(desktop)
	release(resource)
	comCall(c.dupl, dReleaseFrame)
	if !ok {
		return 0, nil // only the pointer moved
	}
	stream := vpStream{Enable: 1, Input: c.inputView}
	if comCall(c.videoContext, vcBlt, c.processor, c.targetView, 0, 1, uintptr(unsafe.Pointer(&stream))) != 0 {
		return 0, ErrEncode
	}
	comCall(c.context, ctxCopyResource, c.staging, c.target)
	var mapped mappedSubresource
	if comCall(c.context, ctxMap, c.staging, 0, d3dMapRead, 0, uintptr(unsafe.Pointer(&mapped))) != 0 || mapped.Data == 0 {
		return 0, ErrEncode
	}
	readNV12(nv12, mapped, c.width, c.height)
	comCall(c.context, ctxUnmap, c.staging, 0)
	// The first image can be from before the duplication began, when
	// nothing has changed since: it is the screen as it still is then.
	return max(qpcNanos(uint64(info.LastPresentTime)), c.started), nil
}

// readNV12 copies a mapped NV12 texture, whose chroma rows follow its
// height's luma rows at the same pitch, into a packed width×height picture.
func readNV12(dst []byte, m mappedSubresource, width, height int) {
	pitch := int(m.RowPitch)
	src := bytesAt(m.Data, pitch*height*3/2)
	for y := 0; y < height*3/2; y++ {
		copy(dst[y*width:(y+1)*width], src[y*pitch:])
	}
}

func (c *dxgiCapture) close() {
	for _, obj := range []*uintptr{&c.staging, &c.targetView, &c.target, &c.inputView, &c.input, &c.processor, &c.enum, &c.videoContext, &c.video, &c.dupl, &c.context, &c.device, &c.output1} {
		release(*obj)
		*obj = 0
	}
}
