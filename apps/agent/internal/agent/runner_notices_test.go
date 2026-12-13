package agent

import (
	"errors"
	"reflect"
	"testing"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/browserrunner"
)

type fakeRunner struct {
	attention []browserrunner.Attention
	listed    string
}

func (f *fakeRunner) PendingAttention() []browserrunner.Attention { return f.attention }
func (f *fakeRunner) InventoryFingerprint() string                { return f.listed }

func TestRunnerNoticesReportOnlyChanges(t *testing.T) {
	runner := &fakeRunner{}
	sent := []any{}
	send := func(v any) error { sent = append(sent, v); return nil }
	notices := runnerNotices{}

	if e := notices.flushFrom(runner, send); e != nil || len(sent) != 0 {
		t.Fatalf("no tasks and no reminders must send nothing: %v %#v", e, sent)
	}
	if e := notices.flush(nil, send); e != nil || len(sent) != 0 {
		t.Fatalf("a paused Agent without a browser runner must send nothing: %v %#v", e, sent)
	}

	runner.listed = "task-1 active"
	_ = notices.flushFrom(runner, send)
	_ = notices.flushFrom(runner, send)
	if !reflect.DeepEqual(sent, []any{runnerChanged}) {
		t.Fatalf("one change must be reported once: %#v", sent)
	}

	reminder := browserrunner.Attention{Type: "runner_attention", EventID: "e1", SessionID: "task-1", Kind: "captcha"}
	runner.attention = []browserrunner.Attention{reminder}
	runner.listed = "task-1 needs_user"
	sent = nil
	_ = notices.flushFrom(runner, send)
	if !reflect.DeepEqual(sent, []any{reminder, runnerChanged}) {
		t.Fatalf("reminders go first, then the change: %#v", sent)
	}

	// A failed send is reported and retried on the next flush.
	runner.attention = nil
	runner.listed = "task-1 paused"
	failing := func(any) error { return errors.New("closed") }
	if notices.flushFrom(runner, failing) == nil {
		t.Fatal("a failed send must end the connection")
	}
	sent = nil
	_ = notices.flushFrom(runner, send)
	if !reflect.DeepEqual(sent, []any{runnerChanged}) {
		t.Fatalf("a change whose send failed must be sent again: %#v", sent)
	}

	// A new connection starts empty, so it reports the open task once.
	fresh := runnerNotices{}
	sent = nil
	_ = fresh.flushFrom(runner, send)
	if !reflect.DeepEqual(sent, []any{runnerChanged}) {
		t.Fatalf("a reconnect must report open tasks: %#v", sent)
	}
}
