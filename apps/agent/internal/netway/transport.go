package netway

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
)

// errNotTheService is for an answer that something on the way gave in the
// service's place.
var errNotTheService = errors.New("the proxy answered in place of the service")

// unsent is for a request that never left: there was no connection to send it on.
type unsent struct{ error }

func (u unsent) Unwrap() error { return u.error }

// transport makes requests by the same ways as the main connection: pairing, looking
// for updates and downloading them, file transfers. What it learns counts for the
// main connection too, unless another website said it (elsewhere).
type transport struct {
	router *Router
	plain  http.RoundTripper
	by     map[Way]*http.Transport
}

type attemptKey struct{}
type attempt struct {
	proxies []string
	last    bool
}

// Transport is plain on a computer without a proxy in its settings.
func (r *Router) Transport(plain *http.Transport) http.RoundTripper {
	if r == nil || r.Read == nil {
		return plain
	}
	t := &transport{router: r, plain: plain, by: map[Way]*http.Transport{}}
	for _, way := range []Way{System, Direct} {
		by := plain.Clone()
		by.Proxy = nil
		by.ForceAttemptHTTP2 = false
		by.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
		by.DialTLSContext = func(ctx context.Context, _, address string) (net.Conn, error) {
			this, _ := ctx.Value(attemptKey{}).(attempt)
			limited, cancel := r.limit(ctx, this.last)
			defer cancel()
			conn, err := r.open(limited, way, this.proxies, r.base(), address)
			if err != nil {
				return nil, unsent{err}
			}
			return conn, nil
		}
		t.by[way] = by
	}
	return t
}

func (r *Router) base() DialFunc {
	if r.Dial != nil {
		return r.Dial
	}
	return (&net.Dialer{}).DialContext
}

func (t *transport) RoundTrip(request *http.Request) (*http.Response, error) {
	address := request.URL.Host
	var choice choice
	if request.URL.Scheme == "https" {
		choice = t.router.choose(request.Context(), address)
	}
	if len(choice.order) == 0 {
		return t.plain.RoundTrip(request)
	}
	var err error
	slow := false
	for i, way := range choice.order {
		last := i == len(choice.order)-1
		this := request.WithContext(context.WithValue(request.Context(), attemptKey{}, attempt{choice.proxies, last}))
		if i > 0 && request.Body != nil && request.Body != http.NoBody {
			body, again := request.GetBody()
			if again != nil {
				return nil, err
			}
			this.Body = body
		}
		var response *http.Response
		response, err = t.by[way].RoundTrip(this)
		mayRepeat := errors.As(err, new(unsent))
		if err == nil {
			if way != System || !t.doubtful(request, response) {
				t.router.worked(way, choice.mark)
				return response, nil
			}
			mayRepeat = refusedOutright(response.StatusCode)
			response.Body.Close()
			err = errNotTheService
		}
		t.router.failed(way, choice.mark, err)
		slow = slow || ranOut(err)
		if err == errNotTheService {
			t.router.leave(way, choice.mark, whyNot(err))
		}
		switch {
		case request.Context().Err() != nil:
			return nil, err
		case !mayRepeat && !repeatable(request), !rewinds(request):
			// The next request to the service goes the other way, which the caller makes itself.
			t.router.leave(way, choice.mark, whyNot(err))
			return nil, err
		}
	}
	t.router.neither(choice.mark, slow)
	return nil, err
}

// doubtful reports whether an answer that came through a proxy may be the proxy's own.
func (t *transport) doubtful(request *http.Request, response *http.Response) bool {
	if fromService(response) {
		return false
	}
	switch response.StatusCode {
	case 401, 502, 503, 504:
		return true
	}
	return refusedOutright(response.StatusCode) || isMarked(request.URL.Hostname())
}

// refusedOutright is for an answer that a proxy gives without passing the request on.
func refusedOutright(status int) bool {
	return status == 403 || status == 407 || status == 451 || status == 511
}

// repeatable reports whether a request may be made again although it may have arrived.
func repeatable(request *http.Request) bool {
	return request.Method == http.MethodGet || request.Method == http.MethodHead
}

// rewinds reports whether the body of a request can be sent a second time.
func rewinds(request *http.Request) bool {
	return request.Body == nil || request.Body == http.NoBody || request.GetBody != nil
}
