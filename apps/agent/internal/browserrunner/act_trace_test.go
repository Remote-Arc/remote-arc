package browserrunner

import (
	"bytes"
	"context"
	"log"
	"regexp"
	"strings"
	"testing"
	"time"
)

func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	out, flags := log.Writer(), log.Flags()
	log.SetOutput(&buf)
	log.SetFlags(0)
	t.Cleanup(func() { log.SetOutput(out); log.SetFlags(flags) })
	return &buf
}

// A slow act names each phase and how long it took; a quick one logs nothing.
func TestSlowActLogsItsPhases(t *testing.T) {
	buf := captureLog(t)
	ctx := withActTrace(context.Background())
	tracePhase(ctx, "locate")
	pause(ctx, 30*time.Millisecond)
	time.Sleep(slowAct + 50*time.Millisecond)
	tracePhase(ctx, "mouseMoved")
	tracePhase(ctx, "settle_still_polls3_unreadable0_slowestpoll2")
	logSlowAct(ctx, "pace", "click")
	line := buf.String()
	if !regexp.MustCompile(`^browser_runner_act session="pace" action="click" elapsed_ms=1\d{3} waited_ms=30 phases_ms=locate=\d+,mouseMoved=1\d{3},settle_still_polls3_unreadable0_slowestpoll2=\d+,rest=\d+\n$`).MatchString(line) {
		t.Fatalf("slow act log: %q", line)
	}

	buf.Reset()
	quick := withActTrace(context.Background())
	tracePhase(quick, "locate")
	logSlowAct(quick, "pace", "click")
	if buf.Len() != 0 {
		t.Fatalf("a quick act logged: %q", buf.String())
	}
	// Without a trace (fill_form steps call act directly) nothing happens.
	tracePhase(context.Background(), "locate")
	logSlowAct(context.Background(), "pace", "click")
	if buf.Len() != 0 {
		t.Fatalf("an untraced act logged: %q", buf.String())
	}
}

// A real click through the browser records where its time went, and the
// trace carries only phase names and numbers, never the page's text.
func TestE2EClickTraceNamesItsPhases(t *testing.T) {
	h, snap := paceStart(t, "/apply")
	ctx := withActTrace(context.Background())
	s := h.m.sessions["pace"]
	if s == nil {
		t.Fatal("no session")
	}
	_, err := h.m.act(ctx, s, map[string]any{"snapshot_id": snap["snapshot_id"], "ref": ref(t, snap, "button", "preferred office"), "action": "click"})
	if err != nil {
		t.Fatal(err)
	}
	tr := ctx.Value(actTraceKey{}).(*actTrace)
	got := strings.Join(tr.phases, ",")
	for _, phase := range []string{"classify=", "dom_before=", "locate=", "settle_still_"} {
		if !strings.Contains(got, phase) {
			t.Fatalf("trace %q lacks %s", got, phase)
		}
	}
	// A visible window gets mouse events. A hidden task window is minimized
	// on macOS and some Linux desktops, so the click goes to the element
	// directly. Either way the trace names the path taken.
	mouse := strings.Contains(got, "mousePressed=") && strings.Contains(got, "mouseReleased=")
	direct := strings.Contains(got, "jsclick_minimized=") || strings.Contains(got, "jsclick_covered=")
	if mouse == direct {
		t.Fatalf("trace %q names neither one mouse click nor one direct click", got)
	}
	if strings.Contains(strings.ToLower(got), "office") || strings.Contains(got, "http") {
		t.Fatalf("trace carries page content: %q", got)
	}
}
