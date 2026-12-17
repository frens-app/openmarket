package marketplace

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"sync/atomic"
)

// Errors from net/url can include credentials. Only return a fixed message.
func ParseProxyURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}
	invalid := errors.New("invalid FACEBOOK_PROXY_URL (expected http[s]://login:password@host:port)")
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery {
		return nil, invalid
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	password, _ := u.User.Password()
	if err != nil || port == 0 || u.User.Username() == "" || password == "" {
		return nil, invalid
	}
	return u, nil
}

func proxyTransport(proxy *url.URL, total *atomic.Int64) *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = http.ProxyURL(proxy)
	tr.OnProxyConnectResponse = func(_ context.Context, _ *url.URL, _ *http.Request, resp *http.Response) error {
		switch resp.StatusCode {
		case http.StatusOK:
			return nil
		case http.StatusProxyAuthRequired:
			return &SourceError{"proxy_auth_failed", 0}
		default:
			return &SourceError{"proxy_connect_failed", 10}
		}
	}
	dial := tr.DialContext
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return &meteredConn{c, total}, nil
	}
	return tr
}

// Count both directions below TLS. A process-wide counter avoids double
// counting multiplexed traffic when lookups share a connection.
type meteredConn struct {
	net.Conn
	total *atomic.Int64
}

func (c *meteredConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.total.Add(int64(n))
	return n, err
}
func (c *meteredConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.total.Add(int64(n))
	return n, err
}
