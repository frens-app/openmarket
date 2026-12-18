package marketplace

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"testing"
	"time"
)

type diagnosticTransport struct {
	t         *testing.T
	transport http.RoundTripper
}

func (d diagnosticTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	response, err := d.transport.RoundTrip(r)
	if err != nil || response.StatusCode != http.StatusOK {
		return response, err
	}
	body, err := readGraphBody(response)
	response.Body.Close()
	if err != nil {
		return nil, err
	}
	response.Body = io.NopCloser(bytes.NewReader(body))
	response.Header.Del("Content-Encoding")
	response.Header.Del("Content-Length")
	response.ContentLength = int64(len(body))
	// Retain source error metadata only. Never log request cookies, tokens, or listings.
	dec := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(bytes.TrimSpace(body), []byte("for (;;);"))))
	for {
		var record object
		if dec.Decode(&record) != nil {
			break
		}
		for _, raw := range array(record["errors"]) {
			e, _ := raw.(map[string]any)
			safe := object{}
			for _, k := range []string{"code", "message", "summary", "description", "severity", "is_transient"} {
				if v, ok := e[k]; ok {
					safe[k] = v
				}
			}
			b, _ := json.Marshal(object{"check": "source_error", "http_status": response.StatusCode, "error": safe})
			d.t.Log(string(b))
		}
	}
	return response, nil
}
func TestDiagnosticSearch(t *testing.T) {
	if os.Getenv("MCP_DIAGNOSTIC") != "1" {
		t.Skip("opt-in single network request")
	}
	startLiveProbe(t)
	config := DefaultFacebookConfig()
	var err error
	config.ProxyURL, err = ParseProxyURL(os.Getenv("FACEBOOK_PROXY_URL"))
	if err != nil {
		t.Fatal(err)
	}
	f := NewFacebook(config, quietLogger())
	transport := f.client.Transport
	if transport == nil {
		transport = http.DefaultTransport
	}
	f.client.Transport = diagnosticTransport{t, transport}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	start := time.Now()
	input := SearchInput{Query: "desk", Radius: 5}
	if os.Getenv("MCP_DIAGNOSTIC_MILES") == "1" {
		input = SearchInput{Query: "bicycle", Radius: 2, RadiusUnit: "miles"}
	}
	page, err := f.SearchPage(ctx, input, Origin{Point: Point{37.7793, -122.419}, Source: "coordinates"})
	code := "ok"
	if err != nil {
		code = ErrorCode(err)
	}
	known := 0
	for _, l := range page.Listings {
		if l.Location != nil {
			known++
		}
	}
	b, _ := json.Marshal(object{"check": "go_search", "proxy_enabled": config.ProxyURL != nil, "proxy_bytes": f.proxyBytes.Load(), "duration_ms": time.Since(start).Milliseconds(), "outcome": code, "listings": len(page.Listings), "listings_with_coordinates": known})
	t.Log(string(b))
}
