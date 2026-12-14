package desktopvideo

import (
	"testing"
	"time"
)

// A screen that keeps changing streams at the full rate however late within
// its slot each image comes; after a still spell the next image waits a
// whole interval, so two never come close together.
func TestPaceNextKeepsTheRateAndSpacesImagesAfterAStill(t *testing.T) {
	const interval = time.Second / 60
	start := time.Unix(1000, 0)
	next := start
	// The display presents every 6 ms, so an image comes up to 6 ms into
	// its slot; the stream still takes 60 in a second.
	for i := range 60 {
		acquired := next.Add(time.Duration(i%7) * time.Millisecond)
		next = paceNext(next, acquired, interval)
	}
	if want := start.Add(60 * interval); !next.Equal(want) {
		t.Fatalf("after 60 images the next is due at %v, want %v", next.Sub(start), want.Sub(start))
	}
	// After a still spell the next is a whole interval after the image.
	acquired := next.Add(3 * time.Second)
	if got := paceNext(next, acquired, interval); !got.Equal(acquired.Add(interval)) {
		t.Fatalf("after a still spell the next is %v after the image, want %v", got.Sub(acquired), interval)
	}
}
