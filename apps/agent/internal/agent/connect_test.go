package agent

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/trial"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// closing accepts a connection and ends it with code, or without a word for 0.
func closing(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		_, _, _ = conn.ReadMessage() // the hello
		if code != 0 {
			_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, ""), time.Now().Add(time.Second))
		}
	}
}

func answering(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }
}

func healthy(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"ok":true}`)) }

// clockSpeed makes a minute of a connection's life pass in 1.2 seconds.
const clockSpeed = 50

func fastConnectionClock(t *testing.T) {
	usual, closer, steady, second, hello, wait := usualRhythm, closeRhythm, steadyAfter, aSecond, helloEvery, computerStateWait
	usualRhythm = rhythm{ping: usual.ping / clockSpeed, silence: usual.silence / clockSpeed}
	closeRhythm = rhythm{ping: closer.ping / clockSpeed, silence: closer.silence / clockSpeed}
	steadyAfter, aSecond, helloEvery, computerStateWait = steady/clockSpeed, second/clockSpeed, hello/clockSpeed, wait/clockSpeed
	t.Cleanup(func() {
		usualRhythm, closeRhythm, steadyAfter, aSecond, helloEvery, computerStateWait = usual, closer, steady, second, hello, wait
	})
}

// onTrial runs a release on trial against a service, a minute per look at the
// clock, until it wants to go back or has tried to connect attempts times.
func onTrial(t *testing.T, relay, health http.HandlerFunc, attempts int32, prepare ...func(*Agent)) (wentBack bool, err error) {
	t.Helper()
	fastConnectionClock(t)
	minute := time.Now()
	trialNow = func() time.Time { minute = minute.Add(trial.Between); return minute }
	t.Cleanup(func() { trialNow = time.Now })
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var tried atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/health", health)
	mux.HandleFunc("/agent", func(w http.ResponseWriter, r *http.Request) {
		if tried.Add(1) > attempts {
			cancel()
		}
		relay(w, r)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	cfg := config.Config{DeviceID: "trial", DeviceToken: "private-token", Origin: server.URL, Mode: "managed"}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	a := New(cfg, "0.9.9", true, nil)
	a.Background = &slowBackground{}
	a.capacity = &capacityProbe{last: time.Now().Add(time.Hour)}
	if a.Trial, err = trial.Begin(filepath.Join(config.Dir(), "agent"), "0.9.9", false); err != nil {
		t.Fatal(err)
	}
	a.GoBack = func() { wentBack = true; cancel() }
	for _, more := range prepare {
		more(a)
	}
	err = a.Run(ctx)
	if tried.Load() == 0 {
		t.Fatal("never tried to connect")
	}
	return wentBack, err
}

func TestAReleaseTheServiceTurnsAwayGoesBack(t *testing.T) {
	for name, relay := range map[string]http.HandlerFunc{
		"refused":         answering(404),
		"told to upgrade": answering(426),
		"no answer":       closing(0),
		"hello rejected":  closing(websocket.ClosePolicyViolation),
	} {
		t.Run(name, func(t *testing.T) {
			if back, err := onTrial(t, relay, healthy, 20); !back {
				t.Fatalf("stayed with a release that cannot connect: %v", err)
			}
		})
	}
}

func TestTroubleThatIsNotTheReleasesDoesNotTakeItBack(t *testing.T) {
	for name, service := range map[string][2]http.HandlerFunc{
		"over the plan's limit": {answering(402), healthy},
		"too many connections":  {answering(429), healthy},
		"an error there":        {answering(500), healthy},
		"not available":         {answering(503), healthy},
		"restarting":            {closing(websocket.CloseServiceRestart), healthy},
		"failed there":          {closing(websocket.CloseInternalServerErr), healthy},
		"no health page":        {answering(404), answering(503)},
		"a page of a hotel":     {answering(404), func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("<html>Sign in</html>")) }},
	} {
		t.Run(name, func(t *testing.T) {
			if back, _ := onTrial(t, service[0], service[1], 6); back {
				t.Fatal("took back a release that did nothing wrong")
			}
		})
	}
}

func TestARevokedPairingIsNoReasonToGoBack(t *testing.T) {
	if back, err := onTrial(t, answering(401), healthy, 6); back || !errors.Is(err, ErrRevoked) {
		t.Fatal(back, err)
	}
}

func TestTheFirstAnswerEndsTheTrial(t *testing.T) {
	var once sync.Once
	relay := func(w http.ResponseWriter, r *http.Request) {
		once.Do(func() {
			if err := config.KeepBeforeUpdate(); err != nil {
				t.Error(err)
			}
		})
		(&fakeRelay{talk: func(*websocket.Conn, int) bool { return false }}).ServeHTTP(w, r)
	}
	if back, _ := onTrial(t, relay, healthy, 6); back {
		t.Fatal("went back although the service answers this release")
	}
	if trial.Unproven(filepath.Join(config.Dir(), "agent"), "0.9.9") {
		t.Fatal("connected, and still on trial")
	}
	if _, err := os.Stat(filepath.Join(config.Dir(), "config-before-update.json")); !os.IsNotExist(err) {
		t.Fatal("the copy of the credential is still there")
	}
}

// inService is the background service of the release that runs.
type inService struct{ fakeBackground }

func (inService) Status(context.Context) service.Status {
	return service.Status{Supported: true, Enabled: true, Active: true, Engine: "go", Version: "0.9.9"}
}

// A release whose hello nobody answers may still have to give way, so nothing
// is cleaned up before.
func TestOlderReleasesStayUntilTheServiceAnswers(t *testing.T) {
	for name, relay := range map[string]http.HandlerFunc{"silent": closing(0), "answers": (&fakeRelay{talk: func(*websocket.Conn, int) bool { time.Sleep(300 * time.Millisecond); return false }}).ServeHTTP} {
		t.Run(name, func(t *testing.T) {
			var older string
			onTrial(t, relay, healthy, 2, func(a *Agent) {
				a.Background = inService{}
				older = testReleaseFile(t, config.Home(), "bin", "go-0.9.7", "remotelink")
				testReleaseFile(t, config.Home(), "bin", "go-0.9.8", "remotelink")
			})
			_, err := os.Stat(older)
			if gone := os.IsNotExist(err); gone != (name == "answers") {
				t.Fatalf("cleaned up: %v", gone)
			}
		})
	}
}

// A company network lets web pages through and stops the Agent's connection. The
// release that came back finds the same, so the new one is not blamed.
func TestANetworkThatStopsEveryReleaseIsNotTheNewOnesFault(t *testing.T) {
	for attempts, blamed := range map[int32]string{1: "0.9.10", 6: ""} {
		onTrial(t, answering(404), healthy, attempts, func(a *Agent) {
			dir := filepath.Join(config.Dir(), "agent")
			next, err := trial.Begin(dir, "0.9.10", false)
			if err != nil {
				t.Fatal(err)
			}
			if err := next.GoneBack(time.Now()); err != nil {
				t.Fatal(err)
			}
			a.GoBack, a.Trial, a.Returned = nil, nil, trial.Returned(dir, "0.9.9")
		})
		if got := trial.GaveWay(filepath.Join(config.Dir(), "agent"), "0.9.9"); got != blamed {
			t.Fatalf("after %d attempts: %q, want %q", attempts, got, blamed)
		}
	}
}

func TestTheReleaseBeforeSaysWhichOneGaveWay(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	a := New(config.Config{DeviceID: "d", DeviceToken: "private", Origin: "http://127.0.0.1"}, "0.9.8", true, nil)
	a.Background = &slowBackground{}
	device := func() map[string]any { return a.helloWith(computerSample{})["device"].(map[string]any) }
	if _, said := device()["updateWentBack"]; said {
		t.Fatal("no update was taken back here")
	}
	t9, err := trial.Begin(filepath.Join(config.Dir(), "agent"), "0.9.9", false)
	if err != nil {
		t.Fatal(err)
	}
	if err = t9.GoneBack(time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := device()["updateWentBack"]; got != "0.9.9" {
		t.Fatal(got)
	}
}
