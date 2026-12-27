package netway

import (
	"context"
	"net"
	"net/http"
	"strings"
)

// Line is the way of one of the Agent's main connections.
type Line struct {
	router  *Router
	choice  choice
	way     Way
	address string
}

// Line looks at the settings as they are now. address is host:port.
func (r *Router) Line(ctx context.Context, address string) *Line {
	if r != nil {
		r.mu.Lock()
		r.main = hostOf(address)
		r.mu.Unlock()
	}
	l := &Line{router: r, choice: r.choose(ctx, address), way: Direct, address: address}
	if host := hostOf(address); len(l.choice.order) == 0 && !onThisComputer(host) && r.environment(host) == Environment {
		l.way = Environment
	}
	return l
}

// DialTLS opens the connection up to and including TLS, over base. It is nil when
// the connection goes as if there were no Router.
func (l *Line) DialTLS(base DialFunc) DialFunc {
	if len(l.choice.order) == 0 {
		return nil
	}
	return func(ctx context.Context, _, address string) (net.Conn, error) {
		var err error
		slow := false
		for i, way := range l.choice.order {
			limited, cancel := l.router.limit(ctx, i == len(l.choice.order)-1)
			var conn net.Conn
			conn, err = l.router.open(limited, way, l.choice.proxies, base, address)
			cancel()
			if err == nil {
				l.way = way
				l.router.worked(way, l.choice.mark)
				return conn, nil
			}
			l.router.failed(way, l.choice.mark, err)
			slow = slow || ranOut(err)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
		l.router.neither(l.choice.mark, slow)
		return nil, err
	}
}

// Way is the way the connection went.
func (l *Line) Way() Way { return l.way }

// Mark is the same for every connection that goes this way with these settings,
// and for no other. It is a fingerprint, as in the note on disk.
func (l *Line) Mark() string { return l.choice.mark + string(l.way) }

// Believe reports whether an answer that refuses the connection is the service's
// own. A company's proxy may refuse in its place, or break the connection off
// without an answer (nil), and the next connection then goes the other way.
func (l *Line) Believe(answer *http.Response) bool {
	if l.way != System || answer != nil && fromService(answer) {
		return true
	}
	l.router.leave(System, l.choice.mark, whyNot(errNotTheService))
	return false
}

// Held notes that the connection has lasted long enough to trust its way, also
// after a restart.
func (l *Line) Held() {
	if len(l.choice.order) == 0 {
		return
	}
	r := l.router
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.mark != l.choice.mark {
		return
	}
	r.held[l.way], r.breaks, r.soon = heldCounts, 0, 0
	r.remember(l.way, l.choice.mark)
}

// End is how a connection was lost, as far as its way may be the reason.
type End int

const (
	// Explained: by the service or the computer, or it had held before it broke off.
	Explained End = iota
	BrokeOff      // before it had held
	BrokeSoon     // shortly after it began
)

// Ended notes how the connection was lost. An explained end says nothing about
// the way, neither for nor against it.
func (l *Line) Ended(end End) {
	r := l.router
	if len(l.choice.order) == 0 || end == Explained {
		return
	}
	r.mu.Lock()
	if r.mark != l.choice.mark {
		r.mu.Unlock()
		return
	}
	if r.breaking != l.way {
		r.breaking, r.breaks, r.soon = l.way, 0, 0
	}
	r.breaks++
	if r.soon++; end != BrokeSoon {
		r.soon = 0
	}
	why := "broke off"
	if r.breaks > 1 {
		why = "kept breaking off"
	}
	leave := r.soon >= soonAllowed || r.breaks >= breaksAllowed || r.held[l.way.other()] > 0 && r.held[l.way] == 0
	if leave && r.first == l.way && r.held[l.way] > 0 {
		r.held[l.way]--
	}
	r.mu.Unlock()
	if leave {
		r.leave(l.way, l.choice.mark, why)
	}
}

// fromService reports whether an answer comes from the service, which Cloudflare
// marks, and not from something on the way.
func fromService(answer *http.Response) bool { return answer.Header.Get("Cf-Ray") != "" }

// marked are the domains whose every answer Cloudflare marks.
var marked = []string{"remotearc.app", "workers.dev"}

func isMarked(host string) bool {
	for _, domain := range marked {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}
