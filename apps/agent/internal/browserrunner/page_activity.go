package browserrunner

import (
	"context"
	_ "embed"
	"encoding/json"
	"hash/fnv"
	"strings"
	"time"
)

//go:embed quiet.js
var quietJS string

// helperScript is the page script that holds an operation.
func helperScript(op string) string {
	if op == "quiet" {
		return strings.TrimSuffix(strings.TrimSpace(quietJS), ";")
	}
	return passwordsJS + pageJS
}

const (
	// quietFor is how long a page must have nothing outstanding and an
	// unchanged document before a step counts as taken in.
	quietFor = 400 * time.Millisecond
	// newPageQuietFor is the same for a document that a step has opened. Many
	// pages ask for their data only a moment after they have loaded.
	newPageQuietFor = 800 * time.Millisecond
	// drawFor is the least time between an answer and the end of the step, for
	// the page to show it.
	drawFor = 100 * time.Millisecond
	// requestAge is how long a request may stay open and still be waited for.
	// Long polling and streams stay open for longer.
	requestAge = 20 * time.Second
	// maxAddresses bounds what is remembered of one document. A page beyond it
	// has its new requests taken for repeated ones, which waits for longer.
	maxAddresses = 2000
)

// pageActivity is what the page has asked for and shown since its document
// opened. It tells the answer to a step from the traffic a page makes anyway.
// Only times and hashed addresses are kept, never an address or a body.
type pageActivity struct {
	open  map[string]openRequest // running requests, by CDP session and request id
	asked map[uint64]bool        // addresses this document has asked for
	// news is when a request to an address new to this document last began or
	// ended. Repeated requests (polling) do not count.
	news time.Time
	// lastEnd is when any request, repeated or not, last ended.
	lastEnd time.Time
	// answered is when the latest such data request that has since been
	// answered began; repeated is when the latest repeated one began.
	answered, repeated time.Time
	// content counts changes to what the page shows, as last read.
	content int
}

type openRequest struct {
	at            time.Time
	repeated, api bool
}

// opened starts over for a new document. What the last one was still asking
// for no longer matters, and its end may never be reported.
func (a *pageActivity) opened() {
	for key := range a.open {
		if strings.HasPrefix(key, ":") {
			delete(a.open, key)
		}
	}
	a.asked, a.content = nil, 0
}

func (a *pageActivity) began(key, kind, method, address string, now time.Time) {
	api := kind == "XHR" || kind == "Fetch"
	// Scripts count as well: a page may load the code of its next view first.
	if !api && kind != "Script" {
		return
	}
	if r, redirected := a.open[key]; redirected {
		r.api = r.api || api
		a.open[key] = r
		return
	}
	if at := strings.IndexAny(address, "?#"); at >= 0 {
		address = address[:at]
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(method + " " + address))
	id := h.Sum64()
	repeated := a.asked[id] || len(a.asked) >= maxAddresses
	if a.open == nil {
		a.open = map[string]openRequest{}
	}
	if a.asked == nil {
		a.asked = map[uint64]bool{}
	}
	if !repeated {
		a.asked[id], a.news = true, now
	} else if api {
		a.repeated = now
	}
	a.open[key] = openRequest{at: now, repeated: repeated, api: api}
}

func (a *pageActivity) ended(key string, answered bool, now time.Time) {
	r, ok := a.open[key]
	if !ok {
		return
	}
	delete(a.open, key)
	a.lastEnd = now
	if r.repeated {
		return
	}
	a.news = now
	if answered && r.api && r.at.After(a.answered) {
		a.answered = r.at
	}
}

// outstanding reports a request begun since t that is still running, in the
// page itself or in one of the given frame sessions.
func (a *pageActivity) outstanding(t, now time.Time, frames map[string]bool) bool {
	for key, r := range a.open {
		if now.Sub(r.at) > requestAge {
			delete(a.open, key)
			continue
		}
		if !r.at.Before(t) && frames[key[:strings.Index(key, ":")]] {
			return true
		}
	}
	return false
}

// busy reports whether the page is still working on a step taken at t, going by
// its requests alone.
func (a *pageActivity) busy(t, now time.Time, still time.Duration, frames map[string]bool) bool {
	return now.Sub(a.news) < still || now.Sub(a.lastEnd) < drawFor || a.outstanding(t, now, frames)
}

// noteTraffic records every request of the page and its frames.
func (s *session) noteTraffic(cdpSession, method string, raw json.RawMessage) {
	if method != "Network.requestWillBeSent" && method != "Network.loadingFinished" && method != "Network.loadingFailed" {
		return
	}
	var event struct {
		RequestID string `json:"requestId"`
		Type      string `json:"type"`
		Request   struct {
			URL    string `json:"url"`
			Method string `json:"method"`
		} `json:"request"`
	}
	if json.Unmarshal(raw, &event) != nil {
		return
	}
	s.ev.Lock()
	defer s.ev.Unlock()
	if s.networkRequests == nil {
		s.networkRequests = map[string]bool{}
	}
	key, now := cdpSession+":"+event.RequestID, time.Now()
	if method == "Network.requestWillBeSent" {
		s.networkRequests[key] = true
		s.activity.began(key, event.Type, event.Request.Method, event.Request.URL, now)
	} else {
		delete(s.networkRequests, key)
		s.activity.ended(key, method == "Network.loadingFinished", now)
	}
	s.networkChanged = now
}

// quiet reports whether the page has taken in the step taken at mark: its
// document is loaded, nothing it has asked for since is outstanding, and it
// has not changed for a moment.
func (s *session) quiet(ctx context.Context, mark navMark) bool {
	frames := map[string]bool{"": true}
	for _, f := range s.childFrames() {
		if f.session != "" && s.readableFrame(f) {
			frames[f.session] = true
		}
	}
	still := quietFor
	s.ev.Lock()
	if s.epoch != mark.epoch {
		still = newPageQuietFor
	}
	busy := s.loading || s.activity.busy(mark.at, time.Now(), still, frames)
	s.ev.Unlock()
	// Asked while busy too. The quiet watcher starts with each document, so
	// a new page is still only once it has not changed since it loaded.
	idle, _, ok := s.domState(ctx, "")
	return !busy && ok && idle >= still
}

// hasResult reports whether anything has come of the step taken at mark: the
// page moved on, a request it had not made before was answered, or it shows
// something else. On a page that keeps asking for the same thing, a change may
// come from that, so it does not count.
func (s *session) hasResult(mark navMark) bool {
	s.ev.Lock()
	defer s.ev.Unlock()
	if s.epoch != mark.epoch || s.routes != mark.routes || !s.activity.answered.Before(mark.at) {
		return true
	}
	return s.activity.content != mark.content && s.activity.repeated.Before(mark.at)
}
