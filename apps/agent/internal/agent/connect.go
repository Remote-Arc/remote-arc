package agent

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/netway"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/trial"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// dialFunc makes the connection to the Relay. Tests connect in memory, where a
// clock of their own can run.
type dialFunc func(ctx context.Context, network, address string) (net.Conn, error)

// wayToRelay is how this computer reaches the Relay.
type wayToRelay struct {
	dial dialFunc       // nil is over the network
	ways *netway.Router // straight, or through the proxy in the system's settings
	path pathMemory     // what earlier connections say
}

// over connects with dial and counts from then on.
func (t *traffic) over(dial dialFunc) dialFunc {
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		conn, err := dial(ctx, network, address)
		if err != nil {
			return nil, err
		}
		t.Conn = conn
		return t, nil
	}
}

// identityValid reports whether this computer is still paired as it was when the
// Agent started, and takes over what else was saved since then.
func (a *Agent) identityValid() bool {
	saved, e := a.Load()
	cfg := a.cfg()
	valid := e == nil && saved.DeviceID == cfg.DeviceID && saved.DeviceToken == cfg.DeviceToken
	if valid {
		a.mu.Lock()
		a.Config.BackgroundEnabled = saved.BackgroundEnabled
		a.Config.Extra = saved.Extra
		a.mu.Unlock()
	}
	return valid
}

// The Relay closes with these when the computer was removed, and when it is one
// too many for its owner's plan (registry-sockets.ts).
const (
	closeRevoked   = 4001
	closePlanLimit = 4003
)

// turnedAway says whether a connection ended because this computer may not work
// for the Relay any more. Nothing goes on after that, as it does over a lost line.
func turnedAway(e error) bool {
	return errors.Is(e, ErrRevoked) || websocket.IsCloseError(e, closeRevoked, closePlanLimit)
}

// connect makes one connection to the Relay and keeps it until it ends. It
// returns how long to wait before the next one, and an error only when there
// must be none.
func (a *Agent) connect(ctx context.Context, cfg config.Config) (time.Duration, error) {
	origin, e := Origin(cfg.Origin)
	if e != nil {
		return 0, e
	}
	u, _ := url.Parse(origin)
	if u.Scheme == "https" {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	u.Path = "/agent"
	line, way := &traffic{}, a.ways.Line(ctx, u.Host)
	dialer := websocket.Dialer{HandshakeTimeout: 15 * time.Second, Proxy: http.ProxyFromEnvironment, NetDialContext: line.over(a.dial)}
	if dial := way.DialTLS(line.over(a.dial)); dial != nil && u.Scheme == "wss" {
		// There is a second way to try when the first says nothing.
		dialer.NetDialTLSContext, dialer.HandshakeTimeout = dial, 25*time.Second
	}
	conn, resp, e := dialer.DialContext(ctx, u.String(), http.Header{"Authorization": []string{"Bearer " + cfg.DeviceToken}})
	if e != nil {
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
		if !way.Believe(resp) {
			resp = nil // a proxy on the way spoke, which says nothing about this computer
		}
		if resp != nil && (resp.StatusCode == 401 || resp.StatusCode == 403) {
			return 0, ErrRevoked
		}
		if resp != nil && resp.StatusCode == http.StatusPaymentRequired {
			a.calls.stopAll() // the plan leaves this computer out since the line was lost
		}
		wait := a.calls.soon(a.path.wait(), a.wallNow())
		if resp != nil && resp.StatusCode == http.StatusTooManyRequests {
			wait = max(wait, retryAfter(resp)) // also with calls to hand over
		}
		a.log("warn", "Relay unavailable; reconnecting in "+strconv.Itoa(int(wait/time.Second))+"s.")
		if trial.Refused(resp) {
			a.couldNotConnect(ctx, origin)
		}
		return wait, nil
	}
	a.path.takes(way.Mark())
	started, peer, writer := time.Now(), newPeerSignal(a.wallNow, a.path.rhythm()), newRelayWriter(conn)
	held := time.AfterFunc(steadyAfter, way.Held)
	e = a.session(ctx, writer, peer)
	held.Stop()
	conn.Close()
	end := connectionEnd{reason: endReason(e), lasted: time.Since(started), answered: peer.answered(),
		silent: peer.silent(), handsOver: peer.handsOver.Load(), way: way.Way(),
		sent: line.sent.Load(), received: line.received.Load(), unfinished: writer.pace.unfinished()}
	a.path.ended(end)
	if ctx.Err() == nil {
		way.Ended(end.onItsWay())
	}
	wait := max(a.calls.soon(a.path.wait(), a.wallNow()), a.path.pace)
	if errors.Is(e, ErrRevoked) {
		return 0, e
	}
	if ctx.Err() == nil {
		if errors.Is(e, errConnectionSignalGap) {
			a.log("warn", "Connection signal expired after suspension or a network gap; reconnecting without replaying queued calls.")
		} else {
			a.log("warn", "Relay disconnected; reconnecting.")
		}
		if !peer.spoke.Load() && !serviceTrouble(e) {
			a.couldNotConnect(ctx, origin)
		}
	}
	return wait, nil
}

// retryAfter is how long the Relay asks this computer to wait, half a minute at
// most: an answer from something on the way must not keep it offline.
func retryAfter(resp *http.Response) time.Duration {
	seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
	return time.Duration(min(max(seconds, 0), 30)) * time.Second
}

// serviceTrouble says whether a connection ended for a reason of the service's
// own, a restart or an error there, or of this computer's: it slept.
func serviceTrouble(e error) bool {
	return errors.Is(e, errConnectionSignalGap) ||
		websocket.IsCloseError(e, websocket.CloseGoingAway, websocket.CloseInternalServerErr, websocket.CloseServiceRestart, websocket.CloseTryAgainLater)
}

// firstWord notes the first message of a connection: the Relay answers each
// hello, so this release works on this computer. Its trial is over, and what
// was kept in case of going back is not needed.
func (a *Agent) firstWord(peer *peerSignal) {
	if peer.spoke.Swap(true) {
		return
	}
	if e := errors.Join(a.Trial.Connected(), a.Returned.Connected(), config.ForgetBeforeUpdate()); e != nil {
		a.log("warn", "Could not note that this release has connected: "+journal.Reason(e))
	}
	a.scheduleReleasePrune()
}

// trialNow is the clock of the checks; tests let a minute pass between two.
var trialNow = time.Now

// couldNotConnect is called when a connection failed for a reason that may be
// this release's own. When it has failed its trial, the one before it returns.
func (a *Agent) couldNotConnect(ctx context.Context, origin string) {
	reachable := func() bool { return a.Client.Healthy(ctx, origin) }
	e := a.Returned.Failed(trialNow(), reachable)
	failed := false
	if a.GoBack != nil && e == nil {
		failed, e = a.Trial.Failed(trialNow(), reachable)
	}
	if e != nil {
		a.log("warn", "Could not note that this release did not connect: "+journal.Reason(e))
	}
	if failed {
		a.GoBack()
	}
}

// Healthy asks the Relay's own health page, which needs no pairing, whether the
// network and the service are there.
func (c *Client) Healthy(ctx context.Context, origin string) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var health struct {
		OK bool `json:"ok"`
	}
	_, e := c.Request(ctx, origin, "", http.MethodGet, "/health", nil, &health)
	return e == nil && health.OK
}

// takeSharedWay lets the main connection share with every request what this
// program learns about the way to the service (docs/agent-proxy.zh.md).
func (a *Agent) takeSharedWay() *Agent {
	a.ways = netway.Shared()
	a.ways.Tell(func(text string) { a.log("info", text) })
	return a
}
