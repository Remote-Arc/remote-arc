package desktopvideo

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// boolReader is the decoder's side of boolWriter (RFC 6386 section 7.3).
type boolReader struct {
	data  []byte
	pos   int
	value uint32
	rng   uint32
	bits  int
}

func newBoolReader(data []byte) *boolReader {
	r := &boolReader{data: data, rng: 255}
	r.value = uint32(r.next())<<8 | uint32(r.next())
	return r
}

func (r *boolReader) next() byte {
	if r.pos >= len(r.data) {
		return 0
	}
	r.pos++
	return r.data[r.pos-1]
}

func (r *boolReader) read(prob uint8) bool {
	split := 1 + (((r.rng - 1) * uint32(prob)) >> 8)
	big := split << 8
	bit := r.value >= big
	if bit {
		r.rng -= split
		r.value -= big
	} else {
		r.rng = split
	}
	for r.rng < 128 {
		r.value <<= 1
		r.rng <<= 1
		r.bits++
		if r.bits == 8 {
			r.bits = 0
			r.value |= uint32(r.next())
		}
	}
	return bit
}

func TestBoolWriterIsReadBackBitForBit(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	probs := make([]uint8, 20000)
	bits := make([]bool, len(probs))
	w := newBoolWriter(nil)
	for i := range probs {
		probs[i] = uint8(1 + rng.Intn(255))
		// Mostly the likely value, as real data is, with some surprises.
		bits[i] = rng.Intn(256) >= int(probs[i])
		w.put(probs[i], bits[i])
	}
	r := newBoolReader(w.finish())
	for i := range probs {
		if got := r.read(probs[i]); got != bits[i] {
			t.Fatalf("bit %d: read %v, wrote %v", i, got, bits[i])
		}
	}
}

func TestVP8TransformsRebuildTheBlockTheyTook(t *testing.T) {
	rng := rand.New(rand.NewSource(2))
	for n := 0; n < 1000; n++ {
		var in, coeffs [16]int16
		pred := make([]byte, 16)
		for i := range in {
			pred[i] = byte(rng.Intn(256))
			in[i] = int16(rng.Intn(256)) - int16(pred[i])
		}
		fdct4x4(&in, &coeffs)
		out := make([]byte, 16)
		idctAdd(&coeffs, pred, 4, out, 4)
		for i := range in {
			if d := int(out[i]) - int(pred[i]) - int(in[i]); d < -1 || d > 1 {
				t.Fatalf("block %d pixel %d: rebuilt %d, want %d", n, i, int(out[i])-int(pred[i]), in[i])
			}
		}
	}
}

// The encoder skips the transform of a block no flatter than flatMost and
// takes only its DC: the transform must agree for every quantizer, however
// the residual is spread.
func TestVP8FlatBlocksHaveOnlyTheirDC(t *testing.T) {
	rng := rand.New(rand.NewSource(3))
	check := func(q int, step int32, in *[16]int16) {
		var sum, abs int32
		for _, v := range in {
			sum, abs = sum+int32(v), abs+int32(max(v, -v))
		}
		var out, levels [16]int16
		fdct4x4(in, &out)
		if out[0] != fdctDC(sum) {
			t.Fatalf("q %d %v: DC %d, fdctDC %d", q, in, out[0], fdctDC(sum))
		}
		if quantizeBlock(&out, &levels, 1, step, step) {
			t.Fatalf("q %d step %d %v (sum of absolutes %d, flatMost %d): an AC coefficient %v does not round to zero", q, step, in, abs, flatMost(step), out)
		}
	}
	for q := range 128 {
		step := vp8Quantizer(q).y1AC
		most := int(flatMost(step))
		if most == 0 {
			continue
		}
		// All of it on one pixel, or half and half with either sign.
		for p := range 16 {
			for _, sign := range []int16{1, -1} {
				var in [16]int16
				in[p] = sign * int16(most)
				check(q, step, &in)
				for p2 := range 16 {
					if p2 != p {
						in = [16]int16{}
						in[p], in[p2] = sign*int16(most/2), -sign*int16(most-most/2)
						check(q, step, &in)
					}
				}
			}
		}
		// Spread at random.
		for range 2000 {
			var in [16]int16
			for left := 1 + rng.Intn(most); left > 0; left-- {
				in[rng.Intn(16)] += int16(1 - 2*rng.Intn(2))
			}
			check(q, step, &in)
		}
	}
}

// vp8Screen draws NV12 screen-like frames: a desktop, windows with text
// and a window that moves.
type vp8Screen struct {
	w, h   int
	scroll int // pixels the page scrolls a frame
	nv12   []byte
}

func newVP8Screen(w, h int) *vp8Screen {
	return &vp8Screen{w: w, h: h, scroll: 7, nv12: make([]byte, w*h*3/2)}
}

func (s *vp8Screen) fill(x0, y0, x1, y1 int, y, u, v byte) {
	x0, y0 = max(x0, 0), max(y0, 0)
	x1, y1 = min(x1, s.w), min(y1, s.h)
	for yy := y0; yy < y1; yy++ {
		for xx := x0; xx < x1; xx++ {
			s.nv12[yy*s.w+xx] = y
		}
	}
	for yy := y0 / 2; yy < (y1+1)/2; yy++ {
		for xx := x0 / 2; xx < (x1+1)/2; xx++ {
			o := s.w*s.h + yy*s.w + xx*2
			s.nv12[o], s.nv12[o+1] = u, v
		}
	}
}

// draw paints frame n: a page of text that scrolls up s.scroll pixels a
// frame, beside it a window that moves 6 pixels right and 2 down a frame.
func (s *vp8Screen) draw(n int) {
	for y := 0; y < s.h; y++ {
		for x := 0; x < s.w; x++ {
			s.nv12[y*s.w+x] = byte(40 + (x+y)/8)
		}
	}
	s.fill(0, 0, s.w, s.h, 235, 128, 128)
	s.fill(0, 0, s.w, 24, 60, 140, 120)
	page := s.w * 2 / 3
	for line := 0; line < 200; line++ {
		top := 30 + line*14 - n*s.scroll
		if top < 24 || top+9 > s.h {
			continue
		}
		for word := 0; word < 12; word++ {
			x := 10 + word*36 + (line*7)%11
			if x+28 > page {
				break
			}
			s.fill(x, top, x+28-(word+line)%4*5, top+9, byte(20+line%5*9), byte(128-line%3), 128)
		}
	}
	x, y := page+n*6%40, 30+n*2
	s.fill(x, y, x+120, y+90, 200, 90, 170)
	s.fill(x+10, y+30, x+110, y+40, 20, 128, 128)
}

// psnr is the peak signal to noise ratio of b against a, in decibels.
func psnr(a, b []byte) float64 {
	var sum float64
	for i := range a {
		d := float64(a[i]) - float64(b[i])
		sum += d * d
	}
	if sum == 0 {
		return 99
	}
	return 10 * math.Log10(255*255*float64(len(a))/sum)
}

// vp8Decoders are two decoders that share no code: FFmpeg's own and
// libvpx, the one browsers use.
var vp8Decoders = []string{"vp8", "libvpx"}

// decodeVP8 decodes frames with decoder through ffmpeg and returns each
// picture as I420.
func decodeVP8(t *testing.T, decoder string, w, h int, frames [][]byte) [][]byte {
	t.Helper()
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skipf("no ffmpeg to decode with: %v", err)
	}
	dir := t.TempDir()
	var ivf bytes.Buffer
	ivf.WriteString("DKIF")
	for _, v := range []any{uint16(0), uint16(32), []byte("VP80"), uint16(w), uint16(h), uint32(60), uint32(1), uint32(len(frames)), uint32(0)} {
		binary.Write(&ivf, binary.LittleEndian, v)
	}
	for i, f := range frames {
		binary.Write(&ivf, binary.LittleEndian, uint32(len(f)))
		binary.Write(&ivf, binary.LittleEndian, uint64(i))
		ivf.Write(f)
	}
	in, out := filepath.Join(dir, "in.ivf"), filepath.Join(dir, "out.yuv")
	if err := os.WriteFile(in, ivf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(ffmpeg, "-v", "error", "-c:v", decoder, "-i", in, "-fps_mode", "passthrough",
		"-f", "rawvideo", "-pix_fmt", "yuv420p", out)
	if b, err := cmd.CombinedOutput(); err != nil {
		if bytes.Contains(b, []byte("Unknown decoder")) {
			t.Skipf("this ffmpeg has no %s decoder", decoder)
		}
		t.Fatalf("%s could not decode the stream: %v\n%s", decoder, err, b)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	size := w*h + 2*((w+1)/2)*((h+1)/2)
	if len(data) != size*len(frames) {
		t.Fatalf("%s gave %d bytes, want %d frames of %d", decoder, len(data), len(frames), size)
	}
	pictures := make([][]byte, len(frames))
	for i := range pictures {
		pictures[i] = data[i*size : (i+1)*size]
	}
	return pictures
}

// i420 crops the encoder's own picture to the frame's size.
func (p *vp8Planes) i420(w, h int) []byte {
	out := make([]byte, 0, w*h*3/2)
	for y := 0; y < h; y++ {
		out = append(out, p.y[y*p.stride:y*p.stride+w]...)
	}
	cs := p.stride / 2
	for _, plane := range [][]byte{p.u, p.v} {
		for y := 0; y < (h+1)/2; y++ {
			out = append(out, plane[y*cs:y*cs+(w+1)/2]...)
		}
	}
	return out
}

func firstDifference(a, b []byte, w, h int) string {
	for i := range a {
		if a[i] != b[i] {
			plane, o := "Y", i
			if i >= w*h {
				plane, o = "U", i-w*h
				if o >= (w/2)*(h/2) {
					plane, o = "V", o-(w/2)*(h/2)
				}
				return fmt.Sprintf("%s (%d,%d): decoder %d, encoder %d", plane, o%(w/2), o/(w/2), a[i], b[i])
			}
			return fmt.Sprintf("%s (%d,%d): decoder %d, encoder %d", plane, o%w, o/w, a[i], b[i])
		}
	}
	return ""
}

func TestVP8StreamDecodesToTheEncodersOwnPicture(t *testing.T) {
	// Not a whole number of macroblocks, so the edges are padded.
	const w, h = 330, 186
	// An odd scroll moves chroma by half a pixel, an even one by whole ones.
	for _, run := range [][2]int{{1, 7}, {4, 7}, {4, 8}} {
		workers, scroll := run[0], run[1]
		t.Run(fmt.Sprintf("%d workers, scroll %d", workers, scroll), func(t *testing.T) {
			screen := newVP8Screen(w, h)
			screen.scroll = scroll
			f := newVP8Frames(w, h)
			f.setWorkers(workers)
			f.q = [2]int{30, 6}
			var frames, pictures, sources [][]byte
			moved, onlyMoved := 0, 0
			for n := 0; n < 12; n++ {
				screen.draw(n)
				frame, key := f.encodeFrame(nv12Picture{screen.nv12, w, h}, n == 6, 40)
				if key != (n == 0 || n == 6) {
					t.Fatalf("frame %d: key %v", n, key)
				}
				for i, m := range f.modes {
					if m.inter && m.mv != (motion{}) {
						moved++
					}
					if f.state[i] == mbMoved {
						onlyMoved++
					}
				}
				frames = append(frames, frame)
				pictures = append(pictures, f.ref.i420(w, h))
				sources = append(sources, nv12ToI420(screen.nv12, w, h))
			}
			if moved == 0 || onlyMoved == 0 {
				t.Fatalf("%d macroblocks followed the scroll, %d of them as the move alone", moved, onlyMoved)
			}
			for _, decoder := range vp8Decoders {
				decoded := decodeVP8(t, decoder, w, h, frames)
				for n := range decoded {
					if diff := firstDifference(decoded[n], pictures[n], w, h); diff != "" {
						t.Fatalf("%s: frame %d differs at %s", decoder, n, diff)
					}
					if p := psnr(sources[n][:w*h], decoded[n][:w*h]); p < 30 {
						t.Fatalf("%s: frame %d: luma is %.1f dB from the screen", decoder, n, p)
					}
				}
			}
		})
	}
}

func nv12ToI420(nv12 []byte, w, h int) []byte {
	out := append([]byte(nil), nv12[:w*h]...)
	for plane := 0; plane < 2; plane++ {
		for i := 0; i < w*h/4; i++ {
			out = append(out, nv12[w*h+i*2+plane])
		}
	}
	return out
}
