package desktopvideo

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"runtime"
	"testing"
)

func avcc(units ...[]byte) []byte {
	var out []byte
	for _, u := range units {
		n := len(u)
		out = append(out, byte(n>>24), byte(n>>16), byte(n>>8), byte(n))
		out = append(out, u...)
	}
	return out
}

func TestAnnexBPutsParameterSetsBeforeKeyFrames(t *testing.T) {
	sps, pps := []byte{0x67, 1, 2}, []byte{0x68, 3}
	idr, slice := []byte{0x65, 9, 9, 9}, []byte{0x41, 7}

	key, err := annexB(avcc(idr), 4, [][]byte{sps, pps})
	if err != nil || !key.Key {
		t.Fatalf("key frame: %+v %v", key, err)
	}
	want := []byte{0, 0, 0, 1, 0x67, 1, 2, 0, 0, 0, 1, 0x68, 3, 0, 0, 0, 1, 0x65, 9, 9, 9}
	if !bytes.Equal(key.Data, want) {
		t.Fatalf("key frame bytes %x, want %x", key.Data, want)
	}
	if got := nalTypes(key.Data); len(got) != 3 || got[0] != nalSPS || got[1] != nalPPS || got[2] != nalIDR {
		t.Fatalf("key frame units %v", got)
	}

	delta, err := annexB(avcc(slice, slice), 4, [][]byte{sps, pps})
	if err != nil || delta.Key {
		t.Fatalf("delta frame: %+v %v", delta, err)
	}
	if got := nalTypes(delta.Data); len(got) != 2 || got[0] != nalSlice {
		t.Fatalf("a delta frame carries no parameter sets: %v", got)
	}

	short, err := annexB([]byte{0, 2, 0x41, 7}, 2, nil)
	if err != nil || len(nalTypes(short.Data)) != 1 {
		t.Fatalf("two-byte lengths: %+v %v", short, err)
	}
}

func TestAnnexBRejectsBrokenInput(t *testing.T) {
	idr := []byte{0x65, 1}
	for name, run := range map[string]func() error{
		"length past the end": func() error { _, err := annexB([]byte{0, 0, 0, 9, 0x41}, 4, nil); return err },
		"empty unit":          func() error { _, err := annexB([]byte{0, 0, 0, 0}, 4, nil); return err },
		"truncated length":    func() error { _, err := annexB([]byte{0, 0}, 4, nil); return err },
		"nothing":             func() error { _, err := annexB(nil, 4, nil); return err },
		"odd length size":     func() error { _, err := annexB(avcc(idr), 3, nil); return err },
		"key without params":  func() error { _, err := annexB(avcc(idr), 4, nil); return err },
	} {
		if err := run(); !errors.Is(err, errBadAVCC) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCopyBGRASwapsRedAndBlueAndKeepsTheStride(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	img.SetRGBA(0, 0, color.RGBA{R: 10, G: 20, B: 30, A: 255})
	img.SetRGBA(2, 1, color.RGBA{R: 200, G: 100, B: 50, A: 128})
	stride := 16 // padded rows, as CoreVideo gives them
	dst := bytes.Repeat([]byte{0xee}, stride*2)
	copyBGRA(dst, stride, img)
	if got := dst[0:4]; !bytes.Equal(got, []byte{30, 20, 10, 255}) {
		t.Fatalf("first pixel %v", got)
	}
	if got := dst[stride+8 : stride+12]; !bytes.Equal(got, []byte{50, 100, 200, 128}) {
		t.Fatalf("last pixel %v", got)
	}
	if dst[12] != 0xee || dst[stride+12] != 0xee {
		t.Fatal("the padding at the end of a row is left alone")
	}
}

func TestNewChecksTheSize(t *testing.T) {
	for _, cfg := range []Config{{Width: 8, Height: 720}, {Width: 1280, Height: 0}, {Width: 5000, Height: 720}} {
		if _, err := New(cfg); err == nil || errors.Is(err, ErrUnsupported) {
			t.Errorf("%+v: %v", cfg, err)
		}
	}
	// macOS and Windows have a system encoder (Windows may lack Media
	// Foundation, as N editions and some servers do), and Linux the Agent's
	// own VP8 encoder; elsewhere there is none.
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" && runtime.GOOS != "linux" {
		if _, err := New(Config{Width: 1280, Height: 720}); !errors.Is(err, ErrUnsupported) {
			t.Fatalf("no system encoder here yet: %v", err)
		}
	}
}

// spsSize reads the picture size from an SPS (Baseline profile), as a
// decoder would, so tests check the parameter sets and not only their type.
func spsSize(sps []byte) (width, height int, ok bool) {
	var rbsp []byte // without emulation prevention bytes
	for i := 0; i < len(sps); i++ {
		if i >= 2 && sps[i] == 3 && sps[i-1] == 0 && sps[i-2] == 0 {
			continue
		}
		rbsp = append(rbsp, sps[i])
	}
	pos := 8 * 4 // NAL header, profile, constraints, level
	bit := func() int {
		if pos/8 >= len(rbsp) {
			ok = false
			return 0
		}
		v := int(rbsp[pos/8]>>(7-pos%8)) & 1
		pos++
		return v
	}
	ue := func() int {
		zeros := 0
		for bit() == 0 && zeros < 32 {
			zeros++
		}
		v := 0
		for i := 0; i < zeros; i++ {
			v = v<<1 | bit()
		}
		return v + (1 << zeros) - 1
	}
	ok = len(rbsp) > 4 && rbsp[1] == 66 // Baseline
	ue()                                // seq_parameter_set_id
	ue()                                // log2_max_frame_num_minus4
	if poc := ue(); poc == 0 {
		ue()
	} else if poc == 1 {
		bit()
		ue()
		ue()
		for n := ue(); n > 0; n-- {
			ue()
		}
	}
	ue()  // max_num_ref_frames
	bit() // gaps_in_frame_num_value_allowed_flag
	wMbs, hMaps := ue()+1, ue()+1
	frameOnly := bit()
	if frameOnly == 0 {
		bit()
	}
	bit() // direct_8x8_inference_flag
	width, height = wMbs*16, (2-frameOnly)*hMaps*16
	if bit() == 1 {
		left, right, top, bottom := ue(), ue(), ue(), ue()
		width -= 2 * (left + right)
		height -= 2 * (2 - frameOnly) * (top + bottom)
	}
	return width, height, ok
}

func TestSplitAnnexBTakesThreeAndFourByteStartCodes(t *testing.T) {
	stream := []byte{0, 0, 0, 1, 0x67, 1, 2, 0, 0, 1, 0x68, 3, 0, 0, 0, 1, 0x65, 4, 5, 0}
	got := splitAnnexB(stream)
	want := [][]byte{{0x67, 1, 2}, {0x68, 3}, {0x65, 4, 5}}
	if len(got) != len(want) {
		t.Fatalf("got %d units, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if !bytes.Equal(got[i], want[i]) {
			t.Fatalf("unit %d = %v, want %v", i, got[i], want[i])
		}
	}
	if len(splitAnnexB([]byte{1, 2, 3})) != 0 || len(splitAnnexB([]byte{0, 0, 1})) != 0 {
		t.Fatal("no start code, or nothing after one, is no unit")
	}
}
