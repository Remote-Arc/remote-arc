package browserrunner

import (
	"fmt"
	"testing"
	"time"
)

// What a page asks for on its own must never pass for the answer to a step.
func TestPageActivityTellsAnswersFromPolling(t *testing.T) {
	start := time.Now()
	at := func(ms int) time.Time { return start.Add(time.Duration(ms) * time.Millisecond) }
	page := map[string]bool{"": true}
	answered := func(a *pageActivity, mark time.Time) bool { return !a.answered.Before(mark) }

	a := &pageActivity{}
	a.began(":1", "Fetch", "GET", "https://site.test/api/poll?t=1", at(0))
	a.ended(":1", true, at(20))
	if !answered(a, at(0)) || a.news != at(20) {
		t.Fatalf("the first request to an address is news: %+v", a)
	}

	// The step is taken at 100 ms. The page goes on polling.
	a.began(":2", "Fetch", "GET", "https://site.test/api/poll?t=2", at(200))
	if !a.outstanding(at(100), at(210), page) {
		t.Fatal("a running request was not waited for")
	}
	a.ended(":2", true, at(220))
	if answered(a, at(100)) || a.news != at(20) || a.repeated != at(200) {
		t.Fatalf("polling passed for the step's answer: %+v", a)
	}

	// Its answer still gets a moment to show, but not as long as a new one's.
	if !a.busy(at(100), at(300), quietFor, page) || a.busy(at(100), at(430), quietFor, page) {
		t.Fatal("a repeated answer did not get its moment")
	}

	// The same address with another method is the step's own request.
	a.began(":3", "XHR", "POST", "https://site.test/api/poll", at(300))
	if answered(a, at(100)) {
		t.Fatal("a request counted as answered while it was running")
	}
	a.ended(":3", true, at(400))
	if !answered(a, at(100)) || a.outstanding(at(100), at(410), page) {
		t.Fatalf("the step's answer was missed: %+v", a)
	}
	if !a.busy(at(100), at(750), quietFor, page) || a.busy(at(100), at(850), quietFor, page) {
		t.Fatal("the step's answer did not get its time")
	}
	if answered(a, at(350)) {
		t.Fatal("an answer to a request from before a step counted for it")
	}
}

func TestPageActivityWaitsOnlyForWhatMatters(t *testing.T) {
	start := time.Now()
	later := start.Add(time.Second)
	page := map[string]bool{"": true}
	for _, kind := range []string{"Image", "Font", "Media", "Ping", "EventSource", "Stylesheet", "Document", "WebSocket"} {
		a := &pageActivity{}
		a.began(":1", kind, "GET", "https://site.test/x", start)
		if a.outstanding(start, later, page) || !a.news.IsZero() {
			t.Errorf("%s was waited for", kind)
		}
	}

	a := &pageActivity{}
	a.began(":1", "Script", "GET", "https://site.test/view.js", start)
	if !a.outstanding(start, later, page) {
		t.Error("the code of the next view was not waited for")
	}
	if a.outstanding(start.Add(time.Millisecond), later, page) {
		t.Error("a request from before the step was waited for")
	}
	a.ended(":1", true, later)
	if !a.answered.IsZero() {
		t.Error("a script passed for an answer")
	}

	// A request that fails is over, but it is not an answer.
	a.began(":2", "Fetch", "POST", "https://site.test/send", start)
	a.ended(":2", false, later)
	if a.outstanding(start, later, page) || !a.answered.IsZero() {
		t.Error("a failed request passed for an answer")
	}

	// Frames of other sites are not read, so they are not waited for.
	a.began("ad:1", "Fetch", "GET", "https://ads.test/bid", start)
	if a.outstanding(start, later, page) || !a.outstanding(start, later, map[string]bool{"": true, "ad": true}) {
		t.Error("the wait did not follow the frames it was given")
	}

	// A stream is dropped after a while instead of being waited for again.
	a = &pageActivity{}
	a.began(":1", "Fetch", "GET", "https://site.test/stream", start)
	if a.outstanding(start, start.Add(requestAge+time.Second), page) || len(a.open) != 0 {
		t.Error("a stream was still waited for")
	}

	// A new document starts over: the last one's requests may never end.
	a.began(":1", "Fetch", "GET", "https://site.test/api", start)
	a.content = 7
	a.opened()
	if a.outstanding(start, later, page) || a.content != 0 {
		t.Error("the last document's activity was kept")
	}
	a.began(":2", "Fetch", "GET", "https://site.test/api", later)
	if a.news != later {
		t.Error("a new document's first request was taken for a repeated one")
	}

	// Beyond the limit, new addresses are taken for repeated ones.
	for i := range maxAddresses + 5 {
		a.began(fmt.Sprintf(":n%d", i), "Fetch", "GET", fmt.Sprintf("https://site.test/%d", i), later)
	}
	if len(a.asked) != maxAddresses {
		t.Errorf("remembered %d addresses", len(a.asked))
	}
}
