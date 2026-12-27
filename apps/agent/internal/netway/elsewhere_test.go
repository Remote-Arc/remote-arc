package netway

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

// website is where updates come from. It is not ours, and says so by not having
// the mark of our answers.
const website = "website.test:443"

func (w *world) opensWebsite() string {
	server := httptest.NewTLSServer(http.HandlerFunc(func(rw http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(rw, "update")
	}))
	w.t.Cleanup(server.Close)
	return server.Listener.Addr().String()
}

// saysNothing makes a request to the website that ends as want, and checks that the
// main connection still goes the way it went, with nothing new in the log.
func (w *world) saysNothing(r *Router, way Way, want string) {
	w.t.Helper()
	logged := slices.Clone(w.logged)
	for range 2 {
		if got, _ := w.getFrom(r, website, "GET", nil); got != want {
			w.t.Fatalf("the website: %q, want %q", got, want)
		}
		w.lines(r, lost{way, Explained})
	}
	if !slices.Equal(w.logged, logged) {
		w.t.Fatalf("logged %q after %q", w.logged, logged)
	}
}

func TestAnotherWebsiteIsNoGuideToTheService(t *testing.T) {
	leftTheProxy := []lost{{System, BrokeSoon}, {System, BrokeSoon}, {Direct, Explained}}

	t.Run("it is only reached through the proxy that the main connection left", func(t *testing.T) {
		w := newWorld(t)
		w.setting.Proxy = proxy
		w.serve(proxy, w.passesOn)
		w.behind[website] = w.opensWebsite()
		r := w.router()
		r.main = "" // the main connection says itself where the service is
		w.lines(r, leftTheProxy...)
		w.saysNothing(r, Direct, "200 OK update")
	})

	t.Run("it refuses the address that the company shares", func(t *testing.T) {
		w := newWorld(t)
		w.setting.Proxy = proxy
		refuses := w.inspects(403)
		w.serve(proxy, func(conn net.Conn, target string) {
			if target == website {
				refuses(conn, target)
				return
			}
			w.passesOn(conn, target)
		})
		w.names[website] = w.opensWebsite()
		r := w.router()
		w.lines(r, lost{System, Explained})
		w.saysNothing(r, System, "200 OK update")
	})

	t.Run("it is not reached at all", func(t *testing.T) {
		w := newWorld(t)
		w.setting.Proxy = proxy
		w.serve(proxy, w.passesOn)
		r := w.router()
		w.lines(r, leftTheProxy...)
		w.saysNothing(r, Direct, "")
	})

	t.Run("it says nothing for ever", func(t *testing.T) {
		quicker(t, 50*time.Millisecond)
		longer := longest
		longest = 50 * time.Millisecond
		t.Cleanup(func() { longest = longer })
		w := newWorld(t)
		w.setting.Proxy = proxy
		w.silent[proxy], w.silent[website] = true, true
		r := w.router()
		if got, err := w.getFrom(r, website, "GET", nil); err == nil || r.widened {
			t.Fatalf("%q, and the network is taken for slow: %v", got, r.widened)
		}
	})
}

// Pairing comes before the first main connection, so our own domains count from
// the start.
func TestWhichHostsAreTheService(t *testing.T) {
	r := &Router{}
	for _, main := range []string{"", "relay.example.test:8443"} {
		if main != "" {
			r.Line(t.Context(), main)
		}
		for host, want := range map[string]bool{
			"remotearc.app": true, "relay.remotearc.app": true, "relay.example.test": main != "",
			"github.com": false, "remotearc.app.example.test": false, "notremotearc.app": false,
		} {
			if r.isService(host) != want {
				t.Errorf("after a connection to %q, %q is the service: %v", main, host, !want)
			}
		}
	}
}
