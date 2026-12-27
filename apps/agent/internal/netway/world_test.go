package netway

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
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	service = "service.test:443"
	proxy   = "proxy.test:8080"
)

// world is a small network of names, with our service in it and nothing else.
// Nothing here reaches a real network.
type world struct {
	t       *testing.T
	service *httptest.Server
	mu      sync.Mutex
	names   map[string]string // where each address leads; none is refused
	behind  map[string]string // the same, for a proxy only
	silent  map[string]bool   // takes a connection and never says anything
	dialled []string
	setting Setting
	file    string
	logged  []string
	env     map[string]string
}

func newWorld(t *testing.T) *world {
	w := &world{t: t, names: map[string]string{}, behind: map[string]string{}, silent: map[string]bool{}, file: filepath.Join(t.TempDir(), "network-way.json"), env: map[string]string{}}
	w.service = httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		rw.Header().Set("Cf-Ray", "1")
		body, _ := io.ReadAll(r.Body)
		_, _ = rw.Write([]byte("service " + r.Method + " " + string(body)))
	}))
	w.service.EnableHTTP2 = true
	w.service.StartTLS()
	t.Cleanup(w.service.Close)
	w.names[service] = w.service.Listener.Addr().String()
	return w
}

func (w *world) dial(ctx context.Context, network, address string) (net.Conn, error) {
	w.mu.Lock()
	w.dialled = append(w.dialled, address)
	to, silent := w.names[address], w.silent[address]
	w.mu.Unlock()
	if silent {
		here, there := net.Pipe()
		go func() { _, _ = io.Copy(io.Discard, there) }()
		return here, nil
	}
	if to == "" {
		return nil, errors.New("connection refused")
	}
	return (&net.Dialer{}).DialContext(ctx, network, to)
}

// asked is what was dialled since the last call.
func (w *world) asked() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	asked := strings.Join(w.dialled, " ")
	w.dialled = nil
	return asked
}

func (w *world) set(change func()) { w.mu.Lock(); defer w.mu.Unlock(); change() }

// router is an Agent that starts on this computer, and knows where the service is.
func (w *world) router() *Router {
	roots := x509.NewCertPool()
	roots.AddCert(w.service.Certificate())
	r := &Router{
		main:   hostOf(service),
		Read:   func() (Setting, error) { w.mu.Lock(); defer w.mu.Unlock(); return w.setting, nil },
		File:   func() string { return w.file },
		Dial:   w.dial,
		TLS:    &tls.Config{RootCAs: roots, ServerName: "example.com"},
		Getenv: func(name string) string { return w.env[name] },
	}
	r.Tell(func(text string) { w.set(func() { w.logged = append(w.logged, text) }) })
	return r
}

// serve starts a proxy at address that treats each CONNECT as answer says.
func (w *world) serve(address string, answer func(conn net.Conn, target string)) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		w.t.Fatal(err)
	}
	w.t.Cleanup(func() { listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				request, err := http.ReadRequest(bufio.NewReader(conn))
				if err != nil || request.Method != http.MethodConnect {
					return
				}
				if len(request.Header) > 1 || request.Header.Get("Proxy-Authorization") != "" {
					w.t.Errorf("the proxy is told more than it needs: %v", request.Header)
				}
				answer(conn, request.Host)
			}()
		}
	}()
	w.set(func() { w.names[address] = listener.Addr().String() })
}

const connected = "HTTP/1.1 200 Connection established\r\n\r\n"

// passesOn is a proxy as it should be.
func (w *world) passesOn(conn net.Conn, target string) {
	w.mu.Lock()
	to := w.names[target] + w.behind[target]
	w.mu.Unlock()
	there, err := net.Dial("tcp", to)
	if err != nil {
		_, _ = io.WriteString(conn, "HTTP/1.1 502 Bad Gateway\r\n\r\n")
		return
	}
	defer there.Close()
	_, _ = io.WriteString(conn, connected)
	go func() { _, _ = io.Copy(there, conn); there.Close() }()
	_, _ = io.Copy(conn, there)
}

func says(status string) func(net.Conn, string) {
	return func(conn net.Conn, _ string) { _, _ = io.WriteString(conn, "HTTP/1.1 "+status+"\r\n\r\n") }
}

// inspects is a company's proxy that opens the connection, whose certificate this
// computer trusts, and that answers itself with status. With 0 it takes the
// request and then breaks off.
func (w *world) inspects(status int) func(net.Conn, string) {
	blocked := httptest.NewUnstartedServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if status == 0 {
			_, _ = io.Copy(io.Discard, r.Body)
			panic(http.ErrAbortHandler)
		}
		rw.WriteHeader(status)
		_, _ = io.WriteString(rw, "<h1>Blocked by your company</h1>")
	}))
	blocked.StartTLS()
	w.t.Cleanup(blocked.Close)
	return func(conn net.Conn, _ string) {
		there, err := net.Dial("tcp", blocked.Listener.Addr().String())
		if err != nil {
			return
		}
		defer there.Close()
		_, _ = io.WriteString(conn, connected)
		go func() { _, _ = io.Copy(there, conn) }()
		_, _ = io.Copy(conn, there)
	}
}

// get makes one request as pairing, updates and file transfers do, on a
// connection of its own.
func (w *world) get(r *Router, method string, body io.Reader) (string, error) {
	w.t.Helper()
	return w.getFrom(r, service, method, body)
}

func (w *world) getFrom(r *Router, address, method string, body io.Reader) (string, error) {
	w.t.Helper()
	request, err := http.NewRequest(method, "https://"+hostOf(address)+"/x", body)
	if err != nil {
		w.t.Fatal(err)
	}
	request.Close = true
	client := &http.Client{Transport: r.Transport(plain(w)), Timeout: 20 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer response.Body.Close()
	text, err := io.ReadAll(response.Body)
	return response.Status + " " + string(text), err
}

// plain is the transport of a computer without any proxy.
func plain(w *world) *http.Transport {
	roots := x509.NewCertPool()
	roots.AddCert(w.service.Certificate())
	return &http.Transport{DialContext: w.dial, TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: "example.com"}}
}

// line makes the Agent's main connection, and says which way it went.
func (w *world) line(r *Router) (*Line, error) {
	w.t.Helper()
	line := r.Line(context.Background(), service)
	dial := line.DialTLS(w.dial)
	if dial == nil {
		return line, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	conn, err := dial(ctx, "tcp", service)
	if err == nil {
		conn.Close()
	}
	return line, err
}
