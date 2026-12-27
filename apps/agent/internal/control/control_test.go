package control

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAuthenticatedStatusStopAndEndpointValidation(t *testing.T) {
	dir := t.TempDir()
	stopped := make(chan bool, 1)
	s, e := Start(dir, "test", func() any { return map[string]any{"engine": "go"} }, func(replaced bool) { stopped <- replaced })
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	resp, e := http.Get(s.endpoint.URL + "/status")
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 {
		t.Fatal("unauthenticated request accepted")
	}
	if m, e := Request(context.Background(), dir, "GET", "/status"); e != nil || m["engine"] != "go" {
		t.Fatal(e)
	}
	for path, want := range map[string]bool{"/stop": false, StopToReplace: true} {
		if _, e := Request(context.Background(), dir, "POST", path); e != nil {
			t.Fatal(e)
		}
		select {
		case replaced := <-stopped:
			if replaced != want {
				t.Fatalf("%s: to be replaced is %v", path, replaced)
			}
		case <-time.After(time.Second):
			t.Fatal("stop callback missing")
		}
	}
	for _, u := range []string{"http://127.0.0.1:80@evil.example", "http://127.0.0.1:80/path", "https://127.0.0.1:80", "http://localhost:80", "http://127.0.0.1:80?secret=1"} {
		ep := s.endpoint
		ep.URL = u
		b, _ := json.Marshal(ep)
		os.WriteFile(filepath.Join(dir, "control.json"), b, 0600)
		if _, e := Request(context.Background(), dir, "GET", "/status"); e == nil {
			t.Fatalf("unsafe endpoint accepted: %s", u)
		}
	}
}

func TestDesktopPauseNeedsTheTokenAndTheHook(t *testing.T) {
	post := func(s *Server, path, token string) int {
		req, _ := http.NewRequest("POST", s.endpoint.URL+path, nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	without, err := Start(t.TempDir(), "test", func() any { return nil }, func(bool) {})
	if err != nil {
		t.Fatal(err)
	}
	defer without.Close()
	if code := post(without, "/desktop/pause", without.endpoint.Token); code != 404 {
		t.Fatalf("an Agent without desktop control serves no pause: %d", code)
	}
	calls := make(chan bool, 2)
	s, err := Start(t.TempDir(), "test", func() any { return nil }, func(bool) {}, func(paused bool) { calls <- paused })
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if code := post(s, "/desktop/pause", ""); code != 401 {
		t.Fatalf("pause without the token: %d", code)
	}
	if code := post(s, "/desktop/pause", strings.Repeat("a", 64)); code != 401 {
		t.Fatalf("pause with a wrong token: %d", code)
	}
	select {
	case <-calls:
		t.Fatal("an unauthenticated request reached the hook")
	default:
	}
	for path, want := range map[string]bool{"/desktop/pause": true, "/desktop/resume": false} {
		if code := post(s, path, s.endpoint.Token); code != 200 {
			t.Fatalf("%s: %d", path, code)
		}
		select {
		case got := <-calls:
			if got != want {
				t.Fatalf("%s paused=%v", path, got)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s never reached the hook", path)
		}
	}
}
