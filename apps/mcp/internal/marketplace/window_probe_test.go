package marketplace

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
)

// A test-only comparison. Never return a partial response to the provider.
// A GraphQL error or a patch can follow the data even if the target matches.
func prefixMatches(body io.Reader, want Listing) (bool, int64) {
	reader := bufio.NewReader(io.LimitReader(body, 5_000_001))
	if prefix, _ := reader.Peek(9); string(prefix) == "for (;;);" {
		reader.Discard(9)
	}
	d := json.NewDecoder(reader)
	if tok, err := d.Token(); err != nil || tok != json.Delim('{') {
		return false, d.InputOffset()
	}
	if tok, err := d.Token(); err != nil || tok != "data" {
		return false, d.InputOffset()
	}
	var data object
	if err := d.Decode(&data); err != nil || d.InputOffset() > 5_000_000 {
		return false, d.InputOffset()
	}
	target, _ := get(data, "viewer", "marketplace_product_details_page", "target").(object)
	got, err := parseListing(target)
	return err == nil && got.ID == want.ID && got.Location != nil && want.Location != nil &&
		*got.Location == *want.Location && got.Description != "" && got.Description == want.Description, d.InputOffset()
}

type windowTransport struct {
	tr              *http.Transport
	last            *http.Request
	proto, encoding string
	reused          bool
}

func (w *windowTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	w.last = req
	trace := &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) { w.reused = info.Reused }}
	r, err := w.tr.RoundTrip(req.WithContext(httptrace.WithClientTrace(req.Context(), trace)))
	if err == nil {
		w.proto, w.encoding = r.Proto, r.Header.Get("Content-Encoding")
	}
	return r, err
}

func (w *windowTransport) compare(ctx context.Context, client *http.Client, want Listing) (bool, int64, error) {
	req := w.last.Clone(ctx)
	var err error
	req.Body, err = req.GetBody()
	if err != nil {
		return false, 0, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return false, 0, fmt.Errorf("prefix request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return false, 0, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var body io.Reader = resp.Body
	switch w.encoding {
	case "br":
		body = brotli.NewReader(body)
	case "gzip":
		gz, err := gzip.NewReader(body)
		if err != nil {
			return false, 0, err
		}
		defer gz.Close()
		body = gz
	case "", "identity":
	default:
		return false, 0, fmt.Errorf("unexpected encoding")
	}
	match, n := prefixMatches(body, want)
	return match, n, nil
}

func meteredDirectTransport(f *Facebook) *http.Transport {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	dial := tr.DialContext
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		c, err := dial(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		return &meteredConn{c, &f.proxyBytes}, nil
	}
	return tr
}

// Opt in with MCP_WINDOW_PROBE=direct or proxy and MCP_WINDOW_KIB=0,4,8,16.
// One search and one full/partial pair, sequentially, with no retry on errors.
func TestWindowProbe(t *testing.T) {
	mode := os.Getenv("MCP_WINDOW_PROBE")
	if mode != "direct" && mode != "proxy" {
		t.Skip("opt-in bandwidth comparison")
	}
	kib, err := strconv.Atoi(os.Getenv("MCP_WINDOW_KIB"))
	if err != nil || (kib != 0 && kib != 4 && kib != 8 && kib != 16) {
		t.Fatal("expected 0, 4, 8, or 16 KiB")
	}
	cfg := DefaultFacebookConfig()
	if mode == "proxy" {
		cfg.ProxyURL, err = ParseProxyURL(os.Getenv("FACEBOOK_PROXY_URL"))
		if err != nil || cfg.ProxyURL == nil {
			t.Fatal("configured proxy required")
		}
	}
	startLiveProbe(t)
	f := NewFacebook(cfg, quietLogger())
	var tr *http.Transport
	if mode == "proxy" {
		tr = f.client.Transport.(*http.Transport)
	} else {
		tr = meteredDirectTransport(f)
	}
	defer tr.CloseIdleConnections()
	tr.HTTP2 = &http.HTTP2Config{MaxReceiveBufferPerStream: kib * 1024}
	w := &windowTransport{tr: tr}
	f.client.Transport = w
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	page, err := f.SearchPage(ctx, SearchInput{Query: "desk", Radius: 5}, Origin{Point: Point{37.7793, -122.419}, Source: "coordinates"})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Listings) == 0 || w.proto != "HTTP/2.0" {
		t.Fatal("requires a populated HTTP/2 feed")
	}
	t.Logf("mode=%s window_kib=%d candidates=%d cold_feed_bytes=%d", mode, kib, len(page.Listings), f.proxyBytes.Load())
	id := page.Listings[0].ID
	time.Sleep(probeGap)
	before := f.proxyBytes.Load()
	start := time.Now()
	l, err := f.Core(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	fullMS := time.Since(start).Milliseconds()
	time.Sleep(time.Second)
	full := f.proxyBytes.Load() - before
	t.Logf("full proto=%s reused=%v encoding=%s bytes=%d ms=%d", w.proto, w.reused, w.encoding, full, fullMS)
	if l.Location == nil || l.Description == "" || !w.reused || w.proto != "HTTP/2.0" {
		t.Fatal("need complete detail on a warm HTTP/2 connection")
	}
	encoding := w.encoding
	time.Sleep(probeGap)
	if err := f.wait(ctx); err != nil {
		t.Fatal(err)
	}
	before = f.proxyBytes.Load()
	start = time.Now()
	match, n, err := w.compare(ctx, f.client, l)
	if err != nil {
		t.Fatal(err)
	}
	ms, atClose := time.Since(start).Milliseconds(), f.proxyBytes.Load()-before
	time.Sleep(time.Second)
	after := f.proxyBytes.Load() - before
	t.Logf("prefix proto=%s reused=%v encoding=%s match=%t decoded=%d close_bytes=%d settled_bytes=%d ms=%d reduction=%.1f%%", w.proto, w.reused, w.encoding, match, n, atClose, after, ms, 100*(1-float64(after)/float64(full)))
	if !w.reused || w.proto != "HTTP/2.0" || encoding != w.encoding {
		t.Fatal("connection or compression changed during comparison")
	}
	if !match {
		t.Fatal("ID, description, or point did not match")
	}
}

func TestPrefixComparison(t *testing.T) {
	want := Listing{ID: "17", Location: &Point{1, 2}, Description: "Oak top"}
	good := `{"data":{"viewer":{"marketplace_product_details_page":{"target":{"id":"17","marketplace_listing_title":"Desk","location":{"latitude":1,"longitude":2},"redacted_description":{"text":"Oak top"}}}}}`
	for _, tc := range []struct {
		body  string
		match bool
	}{
		{good + `,"extensions":{}}`, true},
		{"for (;;);" + good + `}`, true},
		{good[:len(good)-1], false},
		{`{"errors":[{}]}`, false},
	} {
		ok, _ := prefixMatches(bytes.NewBufferString(tc.body), want)
		if ok != tc.match {
			t.Fatal("unexpected prefix result")
		}
	}
	// These are counterexamples to treating prefix equality as success.
	lateError := []byte(good + `,"errors":[{"message":"rate limit"}]}`)
	if ok, _ := prefixMatches(bytes.NewReader(lateError), want); !ok {
		t.Fatal("expected a matching prefix")
	}
	if _, err := decodeGraph(lateError); ErrorCode(err) != "upstream_throttled" {
		t.Fatal("missed trailing error on full decode")
	}
	patch := []byte(good + `}` + "\n" + `{"path":["viewer","marketplace_product_details_page","target"],"data":{"location":{"latitude":3,"longitude":4}}}`)
	if ok, _ := prefixMatches(bytes.NewReader(patch), want); !ok {
		t.Fatal("expected a matching prefix before patch")
	}
	root, err := decodeGraph(patch)
	if err != nil || get(root, "viewer", "marketplace_product_details_page", "target", "location", "latitude") != float64(3) {
		t.Fatal("missed coordinate correction on full decode")
	}

}
