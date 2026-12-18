package marketplace

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

// Stand-in for an HTTP CONNECT proxy. The only permitted upstream is the
// loopback test server. Count bytes at the origin-facing side as well.
func localTunnel(t *testing.T, origin string, total *atomic.Int64) *url.URL {
	t.Helper()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "CONNECT" || r.Host != origin {
			http.Error(w, "invalid destination", http.StatusForbidden)
			return
		}
		up, err := net.DialTimeout("tcp", origin, time.Second)
		if err != nil {
			http.Error(w, "dial failed", http.StatusBadGateway)
			return
		}
		defer up.Close()
		down, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		defer down.Close()
		if _, err := io.WriteString(down, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		conn := &meteredConn{up, total}
		go func() { io.Copy(conn, down); up.Close() }()
		io.Copy(down, conn)
	}))
	t.Cleanup(proxy.Close)
	u, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// Keep payload order and bytes constant across transports without saving real listings.
func replayBody(t *testing.T, dataBytes int) []byte {
	rng := rand.New(rand.NewSource(1))
	padding := func(n int) string {
		b := make([]byte, n)
		rng.Read(b)
		return base64.StdEncoding.EncodeToString(b)
	}
	target := fixtureListing("17", ptr(0.01))
	target["redacted_description"] = object{"text": "Oak top"}
	target["fixture"] = padding(dataBytes)
	data := object{"viewer": object{"marketplace_product_details_page": object{"target": target}}}
	raw, err := json.Marshal(object{"data": data, "extensions": object{"fixture": padding(93000)}})
	if err != nil {
		t.Fatal(err)
	}
	return encodeDetail(t, "br", raw)
}

// Run only on demand. Timing and read-ahead vary by machine and scheduling.
func TestWindowReplay(t *testing.T) {
	if os.Getenv("MCP_WINDOW_REPLAY") != "1" {
		t.Skip("opt-in loopback experiment")
	}
	for _, size := range []int{5400, 20000} {
		wire := replayBody(t, size)
		ts := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.Copy(io.Discard, r.Body)
			w.Header().Set("Content-Encoding", "br")
			w.Write(wire)
		}))
		ts.EnableHTTP2 = true
		ts.StartTLS()
		t.Cleanup(ts.Close)
		for _, kib := range []int{0, 16, 8, 4} {
			t.Run(fmt.Sprintf("padding_%d/window_%d", size, kib), func(t *testing.T) {
				var upstream atomic.Int64
				cfg := DefaultFacebookConfig()
				cfg.ProxyURL = localTunnel(t, ts.Listener.Addr().String(), &upstream)
				cfg.RequestInterval = 0
				f := NewFacebook(cfg, quietLogger())
				f.endpoint = ts.URL
				tr := f.client.Transport.(*http.Transport)
				defer tr.CloseIdleConnections()
				tr.TLSClientConfig = ts.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
				tr.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: kib * 1024}
				w := &windowTransport{tr: tr}
				f.client.Transport = w
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				if _, err := f.Core(ctx, "17"); err != nil {
					t.Fatal(err)
				}
				time.Sleep(50 * time.Millisecond)
				var full, part, client []int64
				for range 5 {
					f.core = newCache[Listing](time.Minute, 1)
					before := upstream.Load()
					l, err := f.Core(ctx, "17")
					if err != nil || w.proto != "HTTP/2.0" || !w.reused {
						t.Fatalf("expected warm HTTP/2 full: %v", err)
					}
					time.Sleep(50 * time.Millisecond)
					full = append(full, upstream.Load()-before)
					before = upstream.Load()
					atClient := f.proxyBytes.Load()
					ok, _, err := w.compare(ctx, f.client, l)
					if err != nil || !ok || w.proto != "HTTP/2.0" || !w.reused {
						t.Fatalf("expected matching warm HTTP/2 partial: %v", err)
					}
					time.Sleep(100 * time.Millisecond)
					part = append(part, upstream.Load()-before)
					client = append(client, f.proxyBytes.Load()-atClient)
				}
				slices.Sort(full)
				slices.Sort(part)
				slices.Sort(client)
				t.Logf("body=%d normal=%d partial=%d range=%d-%d client_partial=%d savings=%.1f%%", len(wire), full[2], part[2], part[0], part[4], client[2], 100*(1-float64(part[2])/float64(full[2])))
			})
		}
	}
}
