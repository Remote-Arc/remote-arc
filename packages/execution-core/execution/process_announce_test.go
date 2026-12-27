package execution

import (
	"context"
	"encoding/json"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// ends collects what OnEnd hears, with what the core says of the command then.
func ends(c *Core) <-chan [2]any {
	heard := make(chan [2]any, 8)
	c.Processes.OnEnd = func(end Ended) {
		status, err := c.Processes.Status(end.ProcessID)
		if err != nil {
			heard <- [2]any{end, err.Error()}
			return
		}
		heard <- [2]any{end, status["status"]}
	}
	return heard
}

func heardEnd(t *testing.T, heard <-chan [2]any) Ended {
	t.Helper()
	select {
	case got := <-heard:
		if got[1] != "exited" {
			t.Fatalf("whoever hears of the end and asks at once is told %v", got[1])
		}
		return got[0].(Ended)
	case <-time.After(time.Minute):
		t.Fatal("nobody heard of the end")
	}
	return Ended{}
}

func announced(t *testing.T, c *Core, command string, turn int) string {
	t.Helper()
	started, err := c.Call(context.Background(), "start_process", map[string]any{
		"command": command, "background": true,
		"announce": map[string]any{"tag": "ar_0123456789ab", "turn": float64(turn)},
	}, protocol.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	var process struct {
		ID string `json:"process_id"`
	}
	if err := json.Unmarshal([]byte(started.Content[0].Text), &process); err != nil || process.ID == "" {
		t.Fatalf("started %+v: %v", started, err)
	}
	return process.ID
}

// The Relay reads a coding agent's output as soon as it hears that the agent
// ended, so it hears of it only once the command counts as exited.
func TestACommandWithAnAnnounceTellsOfItsEndOnce(t *testing.T) {
	c := New("managed")
	defer c.Processes.Close()
	heard := ends(c)
	id := announced(t, c, helper(t, "success"), 3)
	end := heardEnd(t, heard)
	if end.ProcessID != id || end.Tag != "ar_0123456789ab" || end.Turn != 3 || end.ExitCode == nil || *end.ExitCode != 0 {
		t.Fatalf("heard %+v of %s", end, id)
	}

	// A Relay that lost the answer to the start finds the command by its name.
	if status, err := c.Processes.Status(id); err != nil || !reflect.DeepEqual(status["announce"], map[string]any{"tag": "ar_0123456789ab", "turn": 3}) {
		t.Fatalf("listed as %v (%v)", status, err)
	}

	// One that is stopped is told of too. A signal leaves no exit code; Windows has none.
	id = announced(t, c, helper(t, "wait"), 4)
	if _, err := c.Processes.Stop(id); err != nil {
		t.Fatal(err)
	}
	end = heardEnd(t, heard)
	if end.ProcessID != id || end.Turn != 4 || (runtime.GOOS != "windows" && end.ExitCode != nil) {
		t.Fatalf("heard %+v of the stopped %s", end, id)
	}

	// Any other command ends without a word, in the background or not.
	if _, err := c.Processes.Run(context.Background(), helper(t, "success"), "", 60000); err != nil {
		t.Fatal(err)
	}
	quiet, err := c.Processes.Background(helper(t, "success"), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if status, err := c.Processes.WaitStatus(context.Background(), quiet["process_id"].(string), 40000, ""); err != nil || status["announce"] != nil {
		t.Fatal(status, err)
	}
	announced(t, c, helper(t, "success"), 5)
	if end = heardEnd(t, heard); end.Turn != 5 {
		t.Fatalf("a command nobody asked about was told of: %+v", end)
	}
	select {
	case got := <-heard:
		t.Fatalf("one end was told of twice: %+v", got)
	default:
	}
}

func TestAnAnnounceThatSaysTooLittleStartsNothing(t *testing.T) {
	c := New("managed")
	defer c.Processes.Close()
	whole := map[string]any{"tag": "ar_0123456789ab", "turn": 1.0}
	for name, call := range map[string]map[string]any{
		"not an object":     {"background": true, "announce": "ar_0123456789ab"},
		"no tag":            {"background": true, "announce": map[string]any{"turn": 1.0}},
		"no turn":           {"background": true, "announce": map[string]any{"tag": "ar_0123456789ab"}},
		"turn 0":            {"background": true, "announce": map[string]any{"tag": "ar_0123456789ab", "turn": 0.0}},
		"half a turn":       {"background": true, "announce": map[string]any{"tag": "ar_0123456789ab", "turn": 1.5}},
		"a tag with spaces": {"background": true, "announce": map[string]any{"tag": "ar 1", "turn": 1.0}},
		"a long tag":        {"background": true, "announce": map[string]any{"tag": strings.Repeat("a", 65), "turn": 1.0}},
		"in the foreground": {"announce": whole},
	} {
		call["command"] = helper(t, "wait")
		if _, err := c.Call(context.Background(), "start_process", call, protocol.Policy{}); err == nil || !strings.HasPrefix(err.Error(), "announce ") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if running := c.Processes.List(); len(running) != 0 {
		t.Fatalf("a refused start left %d commands", len(running))
	}
}
