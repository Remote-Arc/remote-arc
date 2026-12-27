package agent

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/netway"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// company is a network in which Windows' settings name a proxy. What goes through
// the proxy reaches one handler, and what goes straight another.
type company struct {
	proxied, direct *memoryNetwork
	roots           *x509.CertPool
	note            string
	servers         []*http.Server
	served          sync.WaitGroup
	away            atomic.Bool // the proxy cannot be reached
	blocked         atomic.Bool // what goes straight gets no answer at all
	mu              sync.Mutex
	ways            []netway.Way // of each connection that was opened
}

// newCompany is called in a synctest bubble. certificate is of a server outside it.
func newCompany(t *testing.T, certificate *httptest.Server, proxied, direct http.Handler) *company {
	c := &company{roots: x509.NewCertPool(), note: filepath.Join(t.TempDir(), "network-way.json")}
	c.roots.AddCert(certificate.Certificate())
	serve := func(handler http.Handler) *memoryNetwork {
		network := &memoryNetwork{accept: make(chan net.Conn), closed: make(chan struct{})}
		server := &http.Server{Handler: handler}
		c.servers = append(c.servers, server)
		c.served.Go(func() {
			_ = server.Serve(tls.NewListener(network, &tls.Config{Certificates: certificate.TLS.Certificates}))
		})
		return network
	}
	c.proxied, c.direct = serve(proxied), serve(direct)
	return c
}

func (c *company) close() {
	for _, server := range c.servers {
		server.Close()
	}
	c.served.Wait()
}

func (c *company) dial(ctx context.Context, network, address string) (net.Conn, error) {
	way, to := netway.Direct, c.direct
	if address == "proxy.test:8080" {
		way, to = netway.System, c.proxied
	}
	c.mu.Lock()
	c.ways = append(c.ways, way)
	c.mu.Unlock()
	if way == netway.Direct {
		if c.blocked.Load() {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		return to.dial(ctx, network, address)
	}
	if c.away.Load() {
		return nil, errors.New("connection refused")
	}
	here, there := net.Pipe()
	c.served.Go(func() {
		if _, err := http.ReadRequest(bufio.NewReader(there)); err != nil {
			there.Close()
			return
		}
		_, _ = io.WriteString(there, "HTTP/1.1 200 Connection established\r\n\r\n")
		select {
		case to.accept <- there:
		case <-to.closed:
			there.Close()
		}
	})
	return here, nil
}

func (c *company) went() []netway.Way {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]netway.Way(nil), c.ways...)
}

// join puts an Agent into the company.
func (c *company) join(a *Agent) {
	a.Config.Origin, a.dial = "https://relay.test", c.dial
	if err := config.Save(a.Config); err != nil {
		panic(err)
	}
	a.ways = &netway.Router{
		Read: func() (netway.Setting, error) { return netway.Setting{Proxy: "proxy.test:8080"}, nil },
		File: func() string { return c.note },
		Dial: c.dial, TLS: &tls.Config{RootCAs: c.roots, ServerName: "example.com"},
		Getenv: func(string) string { return "" },
	}
	a.Client.HTTP.Transport = everythingIsFine{}
}

// everythingIsFine answers what an Agent asks beside its connection.
type everythingIsFine struct{}

func (everythingIsFine) RoundTrip(r *http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("{}")), Request: r}, nil
}

func certificate(t *testing.T) *httptest.Server {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	return server
}

// A proxy that ends connections again and again is left for the straight way that
// holds, soon when it does so after seconds and after some more when it takes
// minutes. The Relay is told which way the lost ones went.
func TestAProxyThatKeepsBreakingOffIsLeft(t *testing.T) {
	server := certificate(t)
	for after, times := range map[time.Duration]int{20 * time.Second: 2, 10 * time.Minute: 4, 50 * time.Minute: 4} {
		synctest.Test(t, func(t *testing.T) {
			breaks, holds := lasting(after), lasting(24*time.Hour)
			c := newCompany(t, server, breaks, holds)
			defer c.close()
			began, most := time.Now(), time.Duration(times)*(after+2*time.Minute)+2*steadyAfter
			live(t, breaks, fakeBackground{}, func() bool { return time.Since(began) >= most }, c.join)
			if through, straight := len(breaks.connections()), len(holds.connections()); through != times || straight != 1 {
				t.Fatalf("after %v: %d connections through the proxy and %d straight: %v", after, through, straight, c.went())
			}
			if way := breaks.connections()[1].previous["way"]; way != "system" {
				t.Errorf("the first connection is said to have gone %v", way)
			}
			if way := holds.connections()[0].previous["way"]; way != "system" {
				t.Errorf("the last one through the proxy is said to have gone %v", way)
			}
			// It has held, so the next start of the Agent begins with it.
			live(t, breaks, fakeBackground{}, func() bool { return len(holds.connections()) == 2 }, c.join)
			if through := len(breaks.connections()); through != times {
				t.Errorf("after %v: a new start went through the proxy again", after)
			}
		})
	}
}

// A proxy whose connections end only after they have held is kept, however often
// that is.
func TestAProxyThatHoldsIsKept(t *testing.T) {
	server := certificate(t)
	synctest.Test(t, func(t *testing.T) {
		holds, straight := lasting(70*time.Minute), lasting(24*time.Hour)
		c := newCompany(t, server, holds, straight)
		defer c.close()
		began := time.Now()
		live(t, holds, fakeBackground{}, func() bool { return time.Since(began) >= 7*time.Hour }, c.join)
		if n := len(holds.connections()); n < 6 || len(straight.connections()) > 0 {
			t.Fatalf("%d connections through the proxy and %d straight", n, len(straight.connections()))
		}
	})
}

// The other way round: the proxy is away for a moment, and the straight line that
// the Agent then takes ends every ten minutes. It is left for the proxy.
func TestAStraightWayThatKeepsBreakingOffIsLeft(t *testing.T) {
	server := certificate(t)
	synctest.Test(t, func(t *testing.T) {
		holds, breaks := lasting(24*time.Hour), lasting(10*time.Minute)
		c := newCompany(t, server, holds, breaks)
		defer c.close()
		c.away.Store(true)
		began := time.Now()
		live(t, breaks, fakeBackground{}, func() bool {
			if len(breaks.connections()) > 0 {
				c.away.Store(false)
			}
			return time.Since(began) >= 48*time.Minute+2*steadyAfter
		}, c.join)
		if straight, through := len(breaks.connections()), len(holds.connections()); straight != 4 || through != 1 {
			t.Fatalf("%d straight connections and %d through the proxy: %v", straight, through, c.went())
		}
		if way := holds.connections()[0].previous["way"]; way != "direct" {
			t.Errorf("the last straight one is said to have gone %v", way)
		}
		live(t, breaks, fakeBackground{}, func() bool { return len(holds.connections()) == 2 }, c.join)
		if straight := len(breaks.connections()); straight != 4 {
			t.Error("a new start went straight again")
		}
	})
}

// The proxy's connections die after twenty seconds, and the straight line is well,
// with a pause now and then. What the proxy did says nothing about that line: it is
// not given up for a pause that every other computer would sit out, and the Agent
// does not go back and forth between the two.
func TestAWayIsJudgedByItsOwnConnections(t *testing.T) {
	server := certificate(t)
	synctest.Test(t, func(t *testing.T) {
		dies, pauses := lasting(20*time.Second), lasting(24*time.Hour)
		pauses.late = func(age time.Duration) time.Duration {
			if in := age % (100 * time.Second); in > 30*time.Second && in < 42*time.Second {
				return 42*time.Second - in
			}
			return 0
		}
		c := newCompany(t, server, dies, pauses)
		defer c.close()
		began := time.Now()
		live(t, dies, fakeBackground{}, func() bool { return time.Since(began) >= 14*time.Minute }, c.join)
		if through, straight := len(dies.connections()), pauses.connections(); through != dyingAfter || len(straight) != 1 {
			t.Fatalf("%d connections through the proxy and %d straight: %v", through, len(straight), c.went())
		} else if got := everyPing(straight[0]); got != closeRhythm.ping {
			t.Errorf("the straight one was asked every %s, want %s", got, closeRhythm.ping)
		}
	})
}

// Both ways die. The Agent takes turns and learns about each once, so that it
// notices the next silence soon on either. The Relay is still not asked for more
// than two connections a minute, and is told how many died in a row altogether.
func TestTwoWaysThatDieAreTriedNoMoreOftenThanOne(t *testing.T) {
	server := certificate(t)
	synctest.Test(t, func(t *testing.T) {
		ways := []*dyingPath{lasting(20 * time.Second), lasting(20 * time.Second)}
		c := newCompany(t, server, ways[0], ways[1])
		defer c.close()
		began := time.Now()
		live(t, ways[0], fakeBackground{}, func() bool { return time.Since(began) >= 14*time.Minute }, c.join)
		var seen []pathConnection
		for way, path := range ways {
			for n, one := range path.connections() {
				seen = append(seen, one)
				if got := everyPing(one); n >= dyingAfter && len(one.pings) > 1 && got > tiredRhythm.ping {
					t.Errorf("connection %d on way %d was asked every %s", n, way, got)
				}
			}
		}
		slices.SortFunc(seen, func(a, b pathConnection) int { return a.began.Compare(b.began) })
		if len(seen) < 20 {
			t.Fatalf("%d connections in 14 minutes", len(seen))
		}
		for n := dyingAfter; n < len(seen)-1; n++ {
			if cycle := seen[n+1].began.Sub(seen[n].began); n >= dyingAfter+tiredAfter && cycle < tiredCycle {
				t.Errorf("connection %d: %s until the next one", n, cycle)
			}
			if got := seen[n].previous["diedInARow"]; got != float64(n) {
				t.Errorf("connection %d says that %v died in a row", n, got)
			}
		}
	})
}

// The Relay holds calls for ten seconds once it knows that a line is gone. The
// Agent is back by then, also when the way it tries first says nothing.
func TestCallsAreHandedOverAlthoughAWaySaysNothing(t *testing.T) {
	server := certificate(t)
	synctest.Test(t, func(t *testing.T) {
		dies := lasting(20 * time.Second)
		c := newCompany(t, server, dies, lasting(time.Hour))
		defer c.close()
		c.blocked.Store(true)
		waits := func(a *Agent) {
			a.calls.begun(a.calls.enter("waits", time.Now().Add(24*time.Hour), time.Now(), nil, false, func() {}))
		}
		seen := after(t, dies, 10*time.Minute, c.join, waits)
		for n := range len(seen) - 1 {
			if seen[n+1].reported.IsZero() {
				continue
			}
			ended := seen[n].began.Add(time.Duration(seen[n+1].previous["seconds"].(float64)) * time.Second)
			if away := seen[n+1].began.Sub(ended); away >= 10*time.Second {
				t.Errorf("after connection %d the Agent was away for %s", n, away)
			}
		}
		if tried := slices.Contains(c.went(), netway.Direct); !tried || len(seen) < 15 {
			t.Errorf("%d connections, and the straight way tried: %v", len(seen), tried)
		}
	})
}

// marked answers as Cloudflare lets the service answer.
func marked(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Cf-Ray", "1"); w.WriteHeader(status) }
}

// A company's proxy that forbids the connection in the service's place must not
// make the Agent believe that this computer was removed from the account.
func TestAProxysRefusalIsNoRevokedPairing(t *testing.T) {
	server := certificate(t)
	for _, status := range []int{401, 402, 403, 429} {
		synctest.Test(t, func(t *testing.T) {
			holds := lasting(time.Hour)
			c := newCompany(t, server, answering(status), holds)
			defer c.close()
			began := time.Now()
			live(t, holds, fakeBackground{}, func() bool { return len(holds.connections()) == 1 }, c.join)
			if took := time.Since(began); took > 5*time.Second {
				t.Errorf("%d: connected only after %v", status, took)
			}
		})
	}
	synctest.Test(t, func(t *testing.T) {
		c := newCompany(t, server, marked(401), lasting(time.Hour))
		defer c.close()
		ended, end := begin(t, lasting(time.Hour), fakeBackground{}, c.join)
		defer end()
		if err := <-ended; !errors.Is(err, ErrRevoked) {
			t.Fatalf("the service's own word, through the proxy: %v", err)
		}
	})
}

// A paused computer must find its way out as a running one does, or its owner
// could not resume it from afar.
func TestAPausedAgentTakesTheSameWay(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	cfg := config.Config{DeviceID: "way", DeviceToken: "private-token", Origin: "http://relay.invalid", Mode: "managed"}
	running := New(cfg, "test", false, nil)
	defer running.Core.Close()
	for what, a := range map[string]*Agent{"running": running, "paused": NewWake(cfg, "test", nil)} {
		if a.ways != netway.Shared() {
			t.Errorf("the %s Agent connects without the system's proxy settings", what)
		}
	}
}
