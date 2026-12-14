package desktopvideo

import "time"

// Rate control for the VP8 encoder. The bitrate is a budget that fills as
// time passes, so frames that come less often may each be larger. What
// changes is coded with a quantizer that rises while the budget is
// overspent and falls back while it is not; what the budget has left goes
// to refining macroblocks that stopped changing, with the finest quantizer,
// a frame's worth at a time so no frame holds the rest up for long.

const (
	vp8FineQ  = 20  // a refined macroblock: text sharp (about 45 dB)
	vp8StartQ = 40  // changing pictures at first
	vp8MinQ   = 24  // changing pictures at their finest
	vp8MaxQ   = 100 // changing pictures at their coarsest
	// vp8Banked is the most unspent budget kept, as a share of a second.
	vp8Banked = 4
	// vp8DropAfter is how far over budget, in seconds of bitrate, frames
	// are dropped until the network catches up.
	vp8DropAfter = 1
)

type vp8Rate struct {
	perSecond float64 // bytes
	perFrame  float64 // bytes, at the configured frame rate
	q         int
	debt      float64 // bytes sent beyond the budget; negative is unspent
	last      time.Time
	perMB     float64 // bytes an average coded macroblock takes
}

type vp8Plan struct {
	q      [2]int
	refine int
	drop   bool
}

func newVP8Rate(cfg Config) vp8Rate {
	perSecond := float64(cfg.Bitrate) / 8
	return vp8Rate{perSecond: perSecond, perFrame: perSecond / float64(cfg.FPS), q: vp8StartQ, perMB: 64}
}

// plan is how the next frame is coded, now.
func (r *vp8Rate) plan(now time.Time, f *vp8Frames, key bool) vp8Plan {
	if !r.last.IsZero() {
		elapsed := min(now.Sub(r.last), time.Second).Seconds()
		r.debt = max(r.debt-elapsed*r.perSecond, -r.perSecond/vp8Banked)
	}
	r.last = now
	switch {
	case r.debt > r.perSecond/4:
		r.q = min(r.q+4, vp8MaxQ)
	case r.debt > 0:
		r.q = min(r.q+1, vp8MaxQ)
	case r.debt < -r.perFrame:
		r.q = max(r.q-1, vp8MinQ)
	}
	plan := vp8Plan{q: [2]int{r.q, vp8FineQ}}
	if !key && r.debt > r.perSecond*vp8DropAfter {
		plan.drop = true
		return plan
	}
	// Refine with what is unspent, at most a few frames' worth at once.
	if spare := min(-r.debt, 3*r.perFrame); !key && spare > 0 {
		plan.refine = int(spare / r.perMB)
	}
	return plan
}

// spent records a frame of n bytes that coded this many macroblocks.
func (r *vp8Rate) spent(coded, n int) {
	r.debt += float64(n)
	if coded >= 16 {
		r.perMB += (float64(n)/float64(coded) - r.perMB) / 4
	}
}
