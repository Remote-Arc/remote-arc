package netway

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// refusal is a proxy's own answer to CONNECT.
type refusal struct{ status int }

func (r refusal) Error() string { return "the proxy refused: " + http.StatusText(r.status) }

// whyNot says for the log why the proxy did not lead to the service.
func whyNot(err error) string {
	var refused refusal
	switch {
	case errors.Is(err, errNotTheService):
		return "answered in place of the service"
	case errors.As(err, &refused) && refused.status == http.StatusProxyAuthRequired:
		return "asks for a sign-in, which the Agent cannot do"
	case errors.As(err, &refused):
		return "refused"
	}
	return "did not answer"
}

// through asks proxy for a connection to address. The proxy is told that address
// and nothing else.
func through(ctx context.Context, base DialFunc, proxy, address string) (net.Conn, error) {
	conn, err := base(ctx, "tcp", proxy)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = conn.SetDeadline(time.Unix(1, 0)) })
	err = connect(conn, address)
	if !stop() && err == nil {
		err = ctx.Err()
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func connect(conn net.Conn, address string) error {
	request := &http.Request{Method: http.MethodConnect, URL: &url.URL{Opaque: address}, Host: address, Header: http.Header{"User-Agent": {"RemoteArc"}}}
	if err := request.Write(conn); err != nil {
		return err
	}
	const most = 64 << 10 // a proxy's answer has no body, and few headers
	reader := bufio.NewReader(io.LimitReader(conn, most))
	answer, err := http.ReadResponse(reader, request)
	if err != nil {
		return err
	}
	if answer.StatusCode/100 != 2 {
		return refusal{answer.StatusCode}
	}
	if reader.Buffered() > 0 {
		return errors.New("the proxy said more than it was asked")
	}
	return nil
}
