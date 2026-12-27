// Package netway finds the way from this computer to the service: straight, or
// through the proxy that the person or their company entered in Windows'
// settings. docs/agent-proxy.zh.md says when it takes which.
package netway

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// DialFunc opens a connection, as net.Dialer's DialContext does.
type DialFunc = func(ctx context.Context, network, address string) (net.Conn, error)

// Way is how a connection reaches the service. The word is reported; nothing
// else about a proxy ever is.
type Way string

const (
	Direct      Way = "direct"
	Environment Way = "environment" // a proxy that HTTPS_PROXY names
	System      Way = "system"      // the proxy in the system's settings
)

func (w Way) other() Way {
	if w == System {
		return Direct
	}
	return System
}

// Tests shorten these.
var (
	// patience is how long the first way may take before the other is tried. It
	// doubles once neither has worked, for a network that is only very slow.
	patience = 5 * time.Second
	// longest is how long the last way may take.
	longest = 15 * time.Second
	// scriptLimit is how long a configuration script may take.
	scriptLimit = 3 * time.Second
)

const (
	// How many connections in a row may break off on one way, soon after they
	// began or before they have held, until the other way is tried. One is enough
	// when the other has held and this one never has.
	soonAllowed   = 2
	breaksAllowed = 4
	// heldCounts is how many times a way may be left until its having held no
	// longer speaks for it: a line that was good last week may be dead today.
	heldCounts = 2
	// What a script said counts for scriptHolds, and that it said nothing for
	// scriptAgain.
	scriptHolds = 5 * time.Minute
	scriptAgain = time.Minute
)

// Router chooses the way. A nil Router, and one without Read, changes nothing.
type Router struct {
	// Read is what the system's settings say now; nil on a system where they are
	// not read.
	Read func() (Setting, error)
	// Script asks the system's own service what a configuration script says about
	// target: proxies, or none to go straight.
	Script func(ctx context.Context, script, target string) ([]string, error)
	// File remembers over a restart which way has held.
	File func() string
	Dial DialFunc    // nil is over the network
	TLS  *tls.Config // nil is what the system trusts
	// Getenv is os.Getenv when nil.
	Getenv func(string) string

	tell atomic.Pointer[func(string)]

	mu       sync.Mutex
	main     string // the host of the main connection
	known    bool   // the fields below have been set for a setting
	mark     string // of the setting that they are about
	first    Way
	why      string // why the proxy is not the first, for the log
	said     string
	widened  bool        // neither way was quick enough since one last worked
	held     map[Way]int // ways on which a connection has held, see heldCounts
	breaking Way         // the way on which connections have been breaking off
	breaks   int         // how many in a row
	soon     int         // and how many of the last ones soon after they began
	script   scriptWord
}

type scriptWord struct {
	host    string
	proxies []string
	failed  bool
	until   time.Time
}

// Tell sets where the Router says which way it went. It never names a proxy.
func (r *Router) Tell(tell func(string)) {
	if r != nil {
		r.tell.Store(&tell)
	}
}

// elsewhere is the mark of every choice for another website, such as the one that
// updates come from. No setting has it, so nothing is noted from such a connection:
// the website may be blocked straight, or refuse the address that a company shares,
// and neither says anything about the way to the service.
const elsewhere = "elsewhere"

// choice is what can be tried for one connection. Without an order, the
// connection goes as if there were no Router.
type choice struct {
	mark    string // of the setting, or elsewhere
	proxies []string
	order   []Way
}

func (r *Router) choose(ctx context.Context, address string) choice {
	if r == nil || r.Read == nil {
		return choice{}
	}
	host := hostOf(address)
	if onThisComputer(host) || r.environment(host) != "" {
		return choice{}
	}
	setting, err := r.Read()
	if err != nil {
		return choice{} // it says nothing now, and may again in a moment
	}
	mark := setting.mark()
	first := r.turnTo(mark)
	proxies := r.proxies(ctx, setting, host)
	if len(proxies) == 0 {
		return choice{}
	}
	if !r.isService(host) {
		mark = elsewhere
	}
	return choice{mark: mark, proxies: proxies, order: []Way{first, first.other()}}
}

// isService reports whether host is the service: one of our own domains, or
// wherever the main connection goes on a computer that uses another.
func (r *Router) isService(host string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return host == r.main || isMarked(host)
}

// turnTo starts anew when the setting is not the one before, and returns the way
// to try first: the one that last held with this setting, else the proxy.
func (r *Router) turnTo(mark string) Way {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.known && r.mark == mark {
		return r.first
	}
	r.known, r.mark, r.first, r.why, r.said = true, mark, System, "", ""
	r.widened, r.breaks, r.soon, r.script, r.held = false, 0, 0, scriptWord{}, map[Way]int{}
	if way := r.remembered(mark); way != "" {
		r.first, r.held[way] = way, heldCounts
	}
	return r.first
}

// proxies are the ones that lead to host, none to go straight. A script comes
// before a proxy that is entered beside it, as in Windows.
func (r *Router) proxies(ctx context.Context, setting Setting, host string) []string {
	if setting.Script != "" && r.Script != nil {
		if proxies, ok := r.askScript(ctx, setting.Script, host); ok {
			return proxies
		}
	}
	if bypassed(setting.Bypass, host) {
		return nil
	}
	return parseProxies(setting.Proxy)
}

func (r *Router) askScript(ctx context.Context, script, host string) ([]string, bool) {
	r.mu.Lock()
	word := r.script
	r.mu.Unlock()
	if word.host == host && time.Now().Before(word.until) {
		return word.proxies, !word.failed
	}
	ctx, cancel := context.WithTimeout(ctx, scriptLimit)
	defer cancel()
	type answer struct {
		proxies []string
		err     error
	}
	answers := make(chan answer, 1)
	go func() {
		proxies, err := r.Script(ctx, script, "https://"+host+"/")
		answers <- answer{proxies, err}
	}()
	word = scriptWord{host: host, failed: true, until: time.Now().Add(scriptAgain)}
	select {
	case said := <-answers:
		if said.err == nil {
			word = scriptWord{host: host, proxies: said.proxies, until: time.Now().Add(scriptHolds)}
		}
	case <-ctx.Done():
	}
	r.mu.Lock()
	r.script = word
	r.mu.Unlock()
	return word.proxies, !word.failed
}

// environment is what the environment decides about host: Environment when it
// names a proxy for it, Direct when it makes an exception of it, else "".
func (r *Router) environment(host string) Way {
	getenv := os.Getenv
	if r != nil && r.Getenv != nil {
		getenv = r.Getenv
	}
	either := func(name string) string {
		if value := getenv(name); value != "" {
			return value
		}
		return getenv(strings.ToLower(name))
	}
	switch {
	case excepted(either("NO_PROXY"), host):
		return Direct
	case either("HTTPS_PROXY") != "":
		return Environment
	}
	return ""
}

// excepted reports whether NO_PROXY names host, as Go's own HTTP client reads it.
func excepted(list, host string) bool {
	for entry := range strings.SplitSeq(strings.ToLower(list), ",") {
		entry = strings.TrimPrefix(hostOf(strings.TrimSpace(entry)), "*.")
		if entry == "*" || entry != "" && host == entry || len(entry) > 1 && strings.HasSuffix(host, "."+strings.TrimPrefix(entry, ".")) {
			return true
		}
	}
	return false
}

func hostOf(address string) string {
	if host, _, err := net.SplitHostPort(address); err == nil {
		address = host
	}
	return strings.ToLower(address)
}

func onThisComputer(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || ip != nil && ip.IsLoopback()
}

// limit is how long one of the ways may take, by its place in the order.
func (r *Router) limit(ctx context.Context, last bool) (context.Context, context.CancelFunc) {
	if last {
		return context.WithTimeout(ctx, longest)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.widened {
		return context.WithTimeout(ctx, 2*patience)
	}
	return context.WithTimeout(ctx, patience)
}

// open makes the connection by one way, up to where the service has shown its
// certificate: only then has the way worked.
func (r *Router) open(ctx context.Context, way Way, proxies []string, base DialFunc, address string) (net.Conn, error) {
	if way == Direct {
		conn, err := base(ctx, "tcp", address)
		if err != nil {
			return nil, err
		}
		return r.secure(ctx, conn, address)
	}
	err := errors.New("no proxy")
	for i, proxy := range proxies {
		// One that says nothing must leave time for the next.
		each, cancel := ctx, context.CancelFunc(func() {})
		if until, ok := ctx.Deadline(); ok {
			each, cancel = context.WithTimeout(ctx, time.Until(until)/time.Duration(len(proxies)-i))
		}
		var conn net.Conn
		if conn, err = through(each, base, proxy, address); err == nil {
			conn, err = r.secure(each, conn, address)
		}
		cancel()
		if err == nil {
			return conn, nil
		}
	}
	return nil, err
}

func (r *Router) secure(ctx context.Context, conn net.Conn, address string) (net.Conn, error) {
	config := &tls.Config{}
	if r.TLS != nil {
		config = r.TLS.Clone()
	}
	if config.ServerName == "" {
		config.ServerName = hostOf(address)
	}
	config.NextProtos = []string{"http/1.1"}
	secure := tls.Client(conn, config)
	if err := secure.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	return secure, nil
}

// worked makes way the first from now on.
func (r *Router) worked(way Way, mark string) {
	r.mu.Lock()
	if r.mark != mark {
		r.mu.Unlock()
		return
	}
	r.first, r.widened = way, false
	text := ""
	switch {
	case way == System:
		r.why, text = "", "Connected through the proxy in this computer's settings."
	case r.why != "":
		text = "The proxy in this computer's settings " + r.why + ", so the Agent connects without it."
	}
	news := text != "" && text != r.said
	if news {
		r.said = text
	}
	r.mu.Unlock()
	if tell := r.tell.Load(); news && tell != nil {
		(*tell)(text)
	}
}

// failed notes that way did not work this time. The first stays the first until
// the other has worked: when the network is away, neither does.
func (r *Router) failed(way Way, mark string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.mark == mark && way == System {
		r.why = whyNot(err)
	}
}

// neither notes that no way worked. Only when one was too slow does the first get
// more time from now on: while the network is away nothing is slow, and once it is
// back, the Relay holds calls for ten seconds.
func (r *Router) neither(mark string, slow bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.mark == mark && slow {
		r.widened = true
	}
}

// ranOut reports whether a way was given up because its time was over.
func ranOut(err error) bool {
	var network net.Error
	return errors.Is(err, context.DeadlineExceeded) || errors.As(err, &network) && network.Timeout()
}

// leave makes the other way the first although this one opened.
func (r *Router) leave(way Way, mark, why string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.mark != mark || r.first != way {
		return
	}
	r.first, r.breaks, r.soon = way.other(), 0, 0
	if way == System {
		r.why = why
	}
}
