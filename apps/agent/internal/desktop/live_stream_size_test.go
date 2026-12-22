package desktop

import (
	"slices"
	"testing"
)

// The Relay's limits count down to 640 wide and 5 frames a second and never
// past what the Agent streams at most; data saver is the lower of the two.
func TestStreamSizeKeepsTheRelaysLimitsWithinItsOwn(t *testing.T) {
	for _, c := range []struct {
		maxWidth, fps int
		low           bool
		want          streamSize
	}{
		{0, 0, false, streamSize{2560, 60, false}}, // a Relay that says nothing
		{1920, 30, false, streamSize{1920, 30, false}},
		{1280, 30, false, streamSize{1280, 30, false}},
		{2560, 60, false, streamSize{2560, 60, false}},
		{7680, 240, false, streamSize{2560, 60, false}},
		{1, 1, false, streamSize{640, 5, false}},
		{-1920, -30, false, streamSize{2560, 60, false}},
		{1920, 0, false, streamSize{1920, 60, false}},
		{0, 0, true, streamSize{1280, 30, true}},
		{1920, 30, true, streamSize{1280, 30, true}},
		{960, 15, true, streamSize{960, 15, true}},
	} {
		if got := liveStreamSize(c.maxWidth, c.fps, c.low); got != c.want {
			t.Errorf("liveStreamSize(%d, %d, %v) = %v, want %v", c.maxWidth, c.fps, c.low, got, c.want)
		}
	}
}

func TestStreamBitrateFollowsThePicture(t *testing.T) {
	full, pro, trial := streamSize{2560, 60, false}, streamSize{1920, 30, false}, streamSize{1280, 30, false}
	for _, c := range []struct {
		name          string
		width, height int
		size          streamSize
		want          int
	}{
		{"full, 1080p display", 1920, 1080, full, 6_220_800},
		{"full, 1440p display", 2560, 1440, full, 11_059_200},
		{"full, at most 12", 2560, 1600, full, 12_000_000},
		{"full, on its side", 1440, 2560, full, 11_059_200},
		{"full, at least 2", 640, 360, full, 2_000_000},
		{"1920 at 30", 1920, 1080, pro, 3_110_400},
		{"1920 at 30, 16:10", 1920, 1200, pro, 3_456_000},
		{"1920 at 30, on its side: no more than 16:10 across", 1920, 3412, pro, 3_456_000},
		{"1280 at 30", 1280, 720, trial, 1_382_400},
		{"1280 at 30, at least 1", 640, 360, trial, 1_000_000},
		{"data saver", 1280, 800, streamSize{1280, 30, true}, 1_200_000},
	} {
		if got := liveStreamBitrate(c.width, c.height, c.size); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

// The Relay's limits hold from the stream's first frame. New ones start the
// stream again at their size, the same ones leave it alone, and data saver
// lowers them further.
func TestStreamStartsWithinTheRelaysLimits(t *testing.T) {
	m, p, _, surfaces, _ := streamFixture(t)
	m.LiveStreamLimits(1920, 30)
	stream := func() (int, int, int) {
		m.liveFrame()
		p.mu.Lock()
		defer p.mu.Unlock()
		return p.stream.width, p.fps[len(p.fps)-1], len(p.fps)
	}
	if width, fps, streams := stream(); width != 1920 || fps != 30 || streams != 1 {
		t.Fatalf("the first stream is %d wide at %d, stream %d", width, fps, streams)
	}
	if cfg := (*surfaces)[0].cfg; cfg.Width != 1920 || cfg.FPS != 30 {
		t.Fatalf("the encoder is set for the stream: %+v", cfg)
	}
	first := p.current()
	m.LiveStreamLimits(1920, 30) // every watch says them again
	if _, _, streams := stream(); streams != 1 || first.isStopped() {
		t.Fatal("the same limits leave the stream alone")
	}
	m.LiveStreamLimits(2560, 60) // the plan went up
	if width, fps, _ := stream(); width != 2560 || fps != 60 || !first.isStopped() {
		t.Fatalf("a higher limit starts another stream: %d wide at %d", width, fps)
	}
	m.LiveStreamLimits(1920, 30)
	m.LiveOptions(-1, "low")
	if width, fps, _ := stream(); width != 1280 || fps != 30 {
		t.Fatalf("data saver is lower still: %d wide at %d", width, fps)
	}
	m.LiveOptions(-1, "")
	m.LiveStreamLimits(0, 0) // a Relay from before the limits
	if width, fps, _ := stream(); width != 2560 || fps != 60 {
		t.Fatalf("no limits: %d wide at %d", width, fps)
	}
	if !slices.Equal(p.fps, []int{30, 60, 30, 60}) {
		t.Fatalf("one stream for each change: %v", p.fps)
	}
}
