package browserrunner

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// boundsPage is a careers page with a few controls and a long description,
// embedding two forms from the same site that each carry many fields and a
// long text of their own.
func boundsPage() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var b strings.Builder
		b.WriteString(`<!doctype html><html><head><title>Careers</title></head><body><h1>Careers</h1>`)
		for i := 1; i <= 4; i++ {
			fmt.Fprintf(&b, `<button type="button">Filter %d</button>`, i)
		}
		fmt.Fprintf(&b, `<p>%s</p>`, strings.Repeat("Main description. ", 300))
		b.WriteString(`<iframe src="/form/a" style="width:600px;height:400px"></iframe>`)
		b.WriteString(`<iframe src="/form/b" style="width:600px;height:400px"></iframe></body></html>`)
		fmt.Fprint(w, b.String())
	})
	mux.HandleFunc("/form/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		var b strings.Builder
		b.WriteString(`<!doctype html><html><body><h2>Apply</h2>`)
		for i := 1; i <= 30; i++ {
			fmt.Fprintf(&b, `<label>Answer %d <input name="q%d"></label>`, i, i)
		}
		fmt.Fprintf(&b, `<p>%s</p></body></html>`, strings.Repeat("Form terms. ", 400))
		fmt.Fprint(w, b.String())
	})
	return mux
}

// A snapshot stays inside the max_elements and max_text it was asked for,
// counting what embedded frames add, and says when it left something out (#275).
func TestE2ESnapshotStaysInsideItsSizeBounds(t *testing.T) {
	h, _, _, _ := newHarness(t)
	srv := httptest.NewServer(boundsPage())
	t.Cleanup(srv.Close)
	h.call("browser_runner_start", map[string]any{"task_id": "bounds", "allowed_origins": []any{srv.URL}, "start_url": srv.URL + "/"})

	const maxElements, maxText = 10, 1000
	snap := h.call("browser_runner_snapshot", map[string]any{"session_id": "bounds", "max_elements": maxElements, "max_text": maxText})
	elements, _ := snap["elements"].([]any)
	inFrames := 0
	for _, raw := range elements {
		if el, _ := raw.(map[string]any); el["frame"] != nil {
			inFrames++
		}
	}
	if len(elements) > maxElements {
		t.Fatalf("snapshot lists %d elements, more than max_elements %d (%d from frames)", len(elements), maxElements, inFrames)
	}
	if inFrames == 0 {
		t.Fatalf("the embedded forms' fields are listed while room is left: %v", elements)
	}
	if snap["elements_truncated"] != true {
		t.Fatalf("elements_truncated says fields were left out: %v", snap["elements_truncated"])
	}
	// The page's own text keeps max_text; every embedded frame together adds
	// at most half as much again, plus each frame's one-line heading.
	text, _ := snap["text"].(string)
	if limit := maxText + maxText/2 + 2*80; len([]rune(text)) > limit {
		t.Fatalf("snapshot text is %d characters, over %d", len([]rune(text)), limit)
	}
	if snap["text_truncated"] != true {
		t.Fatalf("text_truncated says text was left out: %v", snap["text_truncated"])
	}

	// Within the bounds, a small page comes back whole.
	full := h.call("browser_runner_snapshot", map[string]any{"session_id": "bounds", "max_elements": 400, "max_text": 20000})
	if all, _ := full["elements"].([]any); len(all) != 4+30+30 {
		t.Fatalf("every control of the page and both forms is listed: %d", len(all))
	}
	if full["elements_truncated"] != false {
		t.Fatalf("nothing was left out: %v", full["elements_truncated"])
	}

	// Values outside the published range are refused, not stretched.
	h.fail("browser_runner_snapshot", map[string]any{"session_id": "bounds", "max_elements": 401}, "max_elements must be an integer between 10 and 400")
	h.fail("browser_runner_snapshot", map[string]any{"session_id": "bounds", "max_text": 20001}, "max_text must be an integer between 500 and 20000")
}
