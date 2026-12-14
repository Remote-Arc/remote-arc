package desktopvideo

import "time"

// paceNext is when to take the next image after one was handed over at
// acquired for the slot due at next: the slot after, so a screen that keeps
// changing streams at the full rate, or, after a still spell, one interval
// on from the image, so two never come close together.
func paceNext(next, acquired time.Time, interval time.Duration) time.Time {
	if acquired.Sub(next) < interval {
		return next.Add(interval)
	}
	return acquired.Add(interval)
}
