package server

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"frens.lol/openmarket/mcp/internal/marketplace"
)

type captureSearch func(*http.Request) (*http.Response, error)

func (f captureSearch) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// Run both paths through the HTTP handler and the real signed-out provider.
// Intercept the outgoing request before the network. Each client gets a cold
// provider so neither result caching nor cooldown can suppress the comparison.
func TestSmokeAndNormalSearchParity(t *testing.T) {
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	const body = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_listings","arguments":{"query":"anthurium forgetii","location":"San Francisco, CA","radius":25,"radius_unit":"miles","strict_distance":false,"limit":10}}}`
	var baseline string
	for _, throttle := range []bool{false, true} {
		for _, smoke := range []bool{false, true} {
			var sent bytes.Buffer
			calls := 0
			http.DefaultTransport = captureSearch(func(r *http.Request) (*http.Response, error) {
				calls++
				if err := r.Write(&sent); err != nil {
					return nil, err
				}
				response := `{"data":{"marketplace_search":{"feed_units":{"edges":[],"page_info":{"has_next_page":false}}}}}`
				if throttle {
					response = `{"errors":[{"code":1675004,"message":"Rate limit exceeded"}]}`
				}
				return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}, nil
			})
			f := marketplace.NewFacebook(marketplace.DefaultFacebookConfig(), logger)
			var event map[string]any
			handler := New(map[string]marketplace.Provider{"facebook": marketplace.NewFacebookProvider(f)}, logger,
				func(_ string, props map[string]any) { event = props })
			req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("MCP-Protocol-Version", "2025-11-25")
			if smoke {
				req.Header.Set("X-OpenMarket-Smoke", "1")
				req.Header.Set("User-Agent", "test-client")
			} else {
				req.Header.Set("User-Agent", "ordinary-client")
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			var reply struct{ Result struct{ IsError bool } }
			if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || rec.Code != 200 || reply.Result.IsError != throttle {
				t.Fatalf("unexpected response %d: %s", rec.Code, rec.Body)
			}
			if calls != 1 || !strings.Contains(sent.String(), "CometMarketplaceSearchContentPaginationQuery") ||
				event["is_smoke"] != smoke || event["origin_resolver"] != "usgs" {
				t.Fatalf("unexpected path: calls=%d event=%v", calls, event)
			}
			if throttle && (event["graphql_error_code"] != 1675004 || event["cooldown_hit"] != false) {
				t.Fatal("expected upstream rejection")
			}
			if baseline == "" {
				baseline = sent.String()
			} else if sent.String() != baseline {
				t.Fatal("identical tool arguments should generate identical outbound requests")
			}
		}
	}
}
