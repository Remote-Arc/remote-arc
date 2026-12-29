package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lease"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

func TestOptionsVersionAndForeignLeasePreservesPairing(t *testing.T) {
	for _, args := range [][]string{{"--safe", "--developer"}, {"--background", "--no-background"}, {"--foreground", "--background"}, {"--unknown"}, {"--origin=https://user:secret@host"}} {
		if _, e := Parse(args); e == nil {
			t.Fatal("invalid options accepted")
		}
	}
	if _, e := Parse([]string{"--ts", "--version"}); e == nil || e.Error() != RetiredTSRuntime {
		t.Fatal("--ts must fail instead of falling back", e)
	}
	var output bytes.Buffer
	if e := Main(context.Background(), []string{"--version"}, "test", os.Stdin, &output, &output); e != nil || strings.TrimSpace(output.String()) != "test" {
		t.Fatal("version")
	}
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	cfg := config.Config{DeviceID: "old", DeviceToken: "private", Origin: "https://mcp.remotearc.app", Mode: "managed"}
	config.Save(cfg)
	owned, e := lease.Acquire(filepath.Join(config.Dir(), "agent"), "execution")
	if e != nil {
		t.Fatal(e)
	}
	defer owned.Release()
	for _, args := range [][]string{{"--foreground"}, {"--reset"}, {"--background"}, {"--safe"}} {
		ctx := context.Background()
		cancel := func() {}
		if args[0] == "--background" {
			// Recovery may safely wait for a stale owner, but must never
			// steal a continuously refreshed lease. Bound this unit check.
			ctx, cancel = context.WithTimeout(ctx, 400*time.Millisecond)
		}
		e := Main(ctx, args, "test", os.Stdin, &output, &output)
		cancel()
		if e == nil {
			t.Fatal("foreign owner not refused")
		}
		current, _ := config.Load()
		if current.DeviceToken != "private" || current.Mode != "managed" || current.BackgroundEnabled != nil {
			t.Fatal("foreign config mutated")
		}
	}
}
func TestNativeForegroundCLIHardCapAndLocalControl(t *testing.T) {
	// A stuck optional client integration must not delay hello, tool calls,
	// local status, or graceful device shutdown.
	previousHook := startClientIntegrations
	started, stopped := make(chan struct{}), make(chan struct{})
	startClientIntegrations = func(ctx context.Context, _ string, _ func(string, string)) context.CancelFunc {
		hookCtx, cancel := context.WithCancel(ctx)
		go func() { close(started); <-hookCtx.Done(); close(stopped) }()
		return cancel
	}
	t.Cleanup(func() { startClientIntegrations = previousHook })
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	file := filepath.Join(home, "fixture.txt")
	os.WriteFile(file, []byte("fixture"), 0600)
	hellos := make(chan map[string]any, 1)
	replies := make(chan map[string]any, 1)
	upgrader := websocket.Upgrader{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/agent" {
			w.WriteHeader(204)
			return
		}
		conn, e := upgrader.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer conn.Close()
		var message map[string]any
		if conn.ReadJSON(&message) != nil {
			return
		}
		hellos <- message
		conn.WriteJSON(map[string]any{"type": "call", "id": "fixture", "tool": "read_file", "arguments": map[string]any{"path": file}})
		var reply map[string]any
		if conn.ReadJSON(&reply) == nil {
			replies <- reply
		}
		for {
			if _, _, e := conn.ReadMessage(); e != nil {
				return
			}
		}
	}))
	defer server.Close()
	cfg := config.Config{DeviceID: "fixture", DeviceToken: "private-token", DeviceName: "fixture", Origin: server.URL, Mode: "managed"}
	if e := config.Save(cfg); e != nil {
		t.Fatal(e)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	var output bytes.Buffer
	go func() { done <- Main(ctx, []string{"--foreground", "--safe"}, "test", os.Stdin, &output, &output) }()
	select {
	case hello := <-hellos:
		// Safe mode: read-only core tools plus agent controls, including the
		// read-only list_agent_sessions metadata tool and send_file, which
		// only reads a file to copy it to the owner's other computer, and
		// list_deleted_files, without the requests that put back or empty.
		// A Mac or Windows also offers its own startup settings page, which
		// only the owner's press opens and only a person can change there.
		want := 16
		if runtime.GOOS != "linux" {
			want++
		}
		if len(hello["tools"].([]any)) != want {
			t.Fatal("native CLI did not apply the safe cap")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("native CLI did not connect")
	}
	select {
	case reply := <-replies:
		if reply["error"] != nil {
			t.Fatal("native CLI read failed")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("native CLI did not execute")
	}
	select {
	case <-started:
	default:
		t.Fatal("ordinary startup did not launch optional setup")
	}
	select {
	case <-stopped:
		t.Fatal("hook did not remain blocked during real execution")
	default:
	}
	var status bytes.Buffer
	if e := Main(ctx, []string{"--status"}, "test", os.Stdin, &status, &status); e != nil {
		t.Fatal(e)
	}
	var state map[string]any
	if json.Unmarshal(status.Bytes(), &state) != nil || state["agent"].(map[string]any)["engine"] != "go" || strings.Contains(status.String(), "private-token") {
		t.Fatal("invalid local status")
	}
	var conflict bytes.Buffer
	if e := Main(ctx, []string{"--developer"}, "test", os.Stdin, &conflict, &conflict); e == nil {
		t.Fatal("active profile change allowed")
	}
	cancel()
	select {
	case e := <-done:
		if e != nil && !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("native CLI did not stop")
	}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not cancel optional setup")
	}
	if lease.Active(filepath.Join(config.Dir(), "agent"), "execution") {
		t.Fatal("CLI leaked execution lease")
	}
	saved, e := config.Load()
	if e != nil || saved.Mode != "safe" || saved.BackgroundEnabled != nil {
		t.Fatal("CLI changed recovery defaults")
	}
	if !strings.Contains(output.String(), "tool.done") || strings.Contains(output.String(), "private-token") {
		t.Fatal("CLI operation log invalid")
	}
}

func TestBackgroundIsOnByDefaultUntilTheUserChooses(t *testing.T) {
	on, off := true, false
	for _, tc := range []struct {
		name    string
		options Options
		saved   *bool
		want    *bool
	}{
		{"new computer", Options{}, nil, &on},
		{"new computer with --safe", Options{Safe: true}, nil, &on},
		{"turned off in Dashboard", Options{}, &off, &off},
		{"already on", Options{}, &on, &on},
		{"--foreground", Options{Foreground: true}, nil, nil},
		{"--no-background", Options{NoBackground: true}, nil, nil},
		{"background worker", Options{Agent: true}, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Config{BackgroundEnabled: tc.saved}
			changed := defaultBackgroundOn(tc.options, &cfg)
			if (tc.want == nil) != (cfg.BackgroundEnabled == nil) || (tc.want != nil && *tc.want != *cfg.BackgroundEnabled) {
				t.Fatalf("BackgroundEnabled=%v, want %v", cfg.BackgroundEnabled, tc.want)
			}
			if changed != (tc.saved == nil && tc.want != nil) {
				t.Fatalf("changed=%v for saved=%v want=%v", changed, tc.saved, tc.want)
			}
		})
	}
}
