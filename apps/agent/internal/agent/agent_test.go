package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/browserrunner"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/codingagent"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/machineid"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

type fakeBackground struct{}

func (fakeBackground) Status(context.Context) service.Status {
	return service.Status{Supported: true, Service: "test", Engine: "go"}
}
func (f fakeBackground) Enable(ctx context.Context) (service.Status, error) {
	return f.Status(ctx), nil
}
func (fakeBackground) Disable(context.Context) error { return nil }
func TestClientRevocationTransientFailuresAndOriginValidation(t *testing.T) {
	var status atomic.Int32
	status.Store(503)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing device authentication")
		}
		w.WriteHeader(int(status.Load()))
	}))
	defer s.Close()
	c := NewClient()
	cfg := config.Config{Origin: s.URL, DeviceToken: "test-token"}
	if c.Validate(context.Background(), cfg) != nil {
		t.Fatal("transient error destroyed pairing")
	}
	for _, code := range []int32{401, 403} {
		status.Store(code)
		if !errors.Is(c.Validate(context.Background(), cfg), ErrRevoked) {
			t.Fatal("revocation ignored")
		}
	}
	for _, origin := range []string{"file:///tmp", "https://user:secret@example.com", "https://example.com/path", "https://example.com?secret=1"} {
		if _, e := Origin(origin); e == nil {
			t.Fatal("unsafe origin accepted")
		}
	}
}
func TestPairingAndApprovalDecision(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	var decision atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/device/start":
			json.NewEncoder(w).Encode(PairingStart{DeviceCode: "code", DeviceSecret: "pair-secret", UserCode: "ABCD", VerificationComplete: "https://example.com/authorize", ExpiresIn: 10, Interval: 1})
		case "/api/device/token":
			var b map[string]string
			json.NewDecoder(r.Body).Decode(&b)
			if b["device_secret"] != "pair-secret" {
				t.Error("pairing secret omitted")
			}
			json.NewEncoder(w).Encode(PairingToken{DeviceID: "test-device", DeviceToken: "test-token"})
		case "/api/device/approvals/pending":
			json.NewEncoder(w).Encode([]Approval{{ID: "approval", ToolName: "write_file", TargetPath: "fixture", ExpiresAt: time.Now().Add(time.Minute).UTC().Format(time.RFC3339)}})
		case "/api/device/approvals/approval/decision":
			var b map[string]string
			json.NewDecoder(r.Body).Decode(&b)
			if b["decision"] != "allow_10m" {
				t.Error("incorrect approval")
			}
			decision.Add(1)
			w.WriteHeader(204)
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	c := NewClient()
	var output bytes.Buffer
	opened := false
	cfg, e := c.Pair(context.Background(), s.URL, "managed", &output, func(u string) error { opened = u == "https://example.com/authorize"; return nil })
	if e != nil || cfg.DeviceID != "test-device" || !opened {
		t.Fatal("pairing failed", e)
	}
	if strings.Contains(output.String(), "pair-secret") || strings.Contains(output.String(), "test-token") {
		t.Fatal("pairing secret printed")
	}
	if e = c.PromptApproval(context.Background(), cfg, &output, func(context.Context, string) (string, error) { return "2", nil }); e != nil || decision.Load() != 1 {
		t.Fatal("approval failed", e)
	}
	if e = c.PromptApproval(context.Background(), cfg, &output, func(context.Context, string) (string, error) { return "", nil }); e != nil || decision.Load() != 1 {
		t.Fatal("later implicitly granted approval")
	}
	for answer, expected := range map[string]string{"1": "allow_once", "2": "allow_10m", "3": "always_folder", "D": "deny", "anything": ""} {
		if Decision(answer) != expected {
			t.Fatal("decision mapping")
		}
	}
}

// pastHellos reads the next message that is no hello. A computer that takes long
// to learn its own state says hello without it and again once it knows.
func pastHellos(conn *websocket.Conn) (map[string]any, error) {
	for {
		var message map[string]any
		if err := conn.ReadJSON(&message); err != nil || message["type"] != "hello" {
			return message, err
		}
	}
}
func TestAuthenticatedWebsocketToolCallsReconnectAndPrivateJournal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	file := filepath.Join(home, "fixture.txt")
	secret := "private-file-payload"
	var connections atomic.Int32
	replies := make(chan map[string]any, 8)
	upgrader := websocket.Upgrader{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/agent" {
			w.WriteHeader(204)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-token" {
			w.WriteHeader(401)
			return
		}
		conn, e := upgrader.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer conn.Close()
		number := connections.Add(1)
		var hello map[string]any
		if conn.ReadJSON(&hello) != nil {
			return
		}
		replies <- hello
		call := map[string]any{"type": "call", "id": "read", "tool": "read_file", "arguments": map[string]any{"path": file}}
		if number == 1 {
			call["id"] = "write"
			call["tool"] = "write_file"
			call["arguments"] = map[string]any{"path": file, "content": secret}
		}
		if conn.WriteJSON(call) != nil {
			return
		}
		reply, e := pastHellos(conn)
		if e != nil {
			return
		}
		replies <- reply
		if number == 1 {
			return
		}
		for {
			if _, _, e := conn.ReadMessage(); e != nil {
				return
			}
		}
	}))
	defer s.Close()
	cfg := config.Config{DeviceID: "test-device", DeviceToken: "test-token", DeviceName: "fixture", Origin: s.URL, Mode: "managed"}
	if e := config.Save(cfg); e != nil {
		t.Fatal(e)
	}
	j := &journal.Journal{Dir: filepath.Join(home, "logs")}
	a := New(cfg, "test", false, j)
	a.Background = fakeBackground{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	defer cancel()
	var previousConnection map[string]any
	for i := 0; i < 4; i++ {
		select {
		case reply := <-replies:
			if reply["type"] == "hello" {
				device := reply["device"].(map[string]any)
				if device["connectionSequence"] != float64(connections.Load()) {
					t.Fatal("session counter did not follow WebSocket handshakes")
				}
				if previousConnection != nil && (device["connectedAt"] == previousConnection["connectedAt"] || device["pid"] != previousConnection["pid"]) {
					t.Fatal("reconnect did not keep PID and update session timestamp")
				}
				previousConnection = device
				if reply["device"].(map[string]any)["id"] != cfg.DeviceID {
					t.Fatal("device identity changed")
				}
				core, runner, screen, sessions := 0, 0, 0, 0
				for _, name := range reply["tools"].([]any) {
					switch {
					case browserrunner.IsTool(name.(string)):
						runner++
					case slices.Contains(desktop.Tools, name.(string)) || name == desktop.UnlockUse:
						screen++
					case slices.Contains(codingagent.Tools, name.(string)):
						sessions++
					default:
						core++
					}
				}
				// browser_runner tools are advertised only where a browser exists,
				// desktop tools only where the screen can be used (desktop_unlock
				// too, where the screen can also be locked and unlocked, as on a Mac);
				// 25 core and Agent tools (receive_file and send_file included) plus
				// secret_prepare, secret_deliver and secret_restore, and the owner's
				// three requests about deleted files; the Agent
				// Orchestration sessions come with terminal mode, all or none.
				if core != 31 || (runner != 0 && runner != len(browserrunner.Tools)) || (screen != 0 && screen != len(a.desktopTools())) || (sessions != 0 && sessions != len(codingagent.Tools)) {
					t.Fatalf("tool surface incomplete: core=%d runner=%d desktop=%d sessions=%d", core, runner, screen, sessions)
				}
			} else if reply["error"] != nil {
				t.Fatal("remote tool failed", reply["error"])
			}
		case <-time.After(10 * time.Second):
			t.Fatal("websocket/reconnect timed out")
		}
	}
	// Publishing presence on the same socket must not fabricate a reconnect.
	presence := a.hello(ctx)["device"].(map[string]any)
	if presence["connectedAt"] != previousConnection["connectedAt"] || presence["connectionSequence"] != uint64(2) {
		t.Fatal("presence changed session identity")
	}
	if hash := machineid.Hash(); hash != "" && presence["machineHash"] != hash {
		t.Fatalf("hello machineHash = %v, want this computer's hash", presence["machineHash"])
	} else if hash == "" && presence["machineHash"] != nil {
		t.Fatal("hello must omit machineHash when the computer has no identifier")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("agent failed to drain")
	}
	b, _ := os.ReadFile(file)
	if string(b) != secret {
		t.Fatal("remote file not written")
	}
	log, _ := os.ReadFile(filepath.Join(home, "logs", "events.log"))
	if strings.Contains(string(log), secret) || strings.Contains(string(log), "test-token") {
		t.Fatal("sensitive request data logged")
	}
	if !strings.Contains(string(log), "tool.done") || !strings.Contains(string(log), "reconnecting") {
		t.Fatal("operation/reconnect records missing")
	}
	cfg.DeviceToken = "replacement"
	config.Save(cfg)
	if a.identityValid() {
		t.Fatal("replacement credentials were not detected")
	}
}
func TestWebsocketUnauthorizedStopsWithoutRetry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer s.Close()
	cfg := config.Config{DeviceID: "test", DeviceToken: "test-token", Origin: s.URL, Mode: "safe"}
	config.Save(cfg)
	a := New(cfg, "test", false, nil)
	a.Background = fakeBackground{}
	if e := a.Run(context.Background()); !errors.Is(e, ErrRevoked) {
		t.Fatal("unauthorized connection retried", e)
	}
}

// The Relay refuses a computer that connects too often, and one paused by its
// plan, with answers other than 401 and 403. Either must keep the pairing and
// come back by itself.
func TestWebsocketRefusalKeepsPairingAndReconnects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	refusals := []int{http.StatusTooManyRequests, http.StatusPaymentRequired}
	var attempts atomic.Int32
	connected := make(chan struct{})
	upgrader := websocket.Upgrader{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/agent" {
			w.WriteHeader(204)
			return
		}
		if n := int(attempts.Add(1)); n <= len(refusals) {
			w.Header().Set("Retry-After", "10")
			w.WriteHeader(refusals[n-1])
			return
		}
		conn, e := upgrader.Upgrade(w, r, nil)
		if e != nil {
			return
		}
		defer conn.Close()
		var hello map[string]any
		if conn.ReadJSON(&hello) != nil {
			return
		}
		close(connected)
		for {
			if _, _, e := conn.ReadMessage(); e != nil {
				return
			}
		}
	}))
	defer s.Close()
	cfg := config.Config{DeviceID: "test", DeviceToken: "test-token", Origin: s.URL, Mode: "safe"}
	if e := config.Save(cfg); e != nil {
		t.Fatal(e)
	}
	a := New(cfg, "test", false, nil)
	a.Background = fakeBackground{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	select {
	case <-connected:
	case e := <-done:
		t.Fatalf("a refusal stopped the agent: %v", e)
	case <-time.After(20 * time.Second):
		t.Fatalf("the agent did not come back after %d attempts", attempts.Load())
	}
	if !a.identityValid() {
		t.Fatal("a refusal removed the saved pairing")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("agent failed to stop")
	}
}
