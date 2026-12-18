package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"frens.lol/openmarket/mcp/internal/marketplace"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type fixtureProvider struct{}

func (fixtureProvider) Search(_ context.Context, in marketplace.SearchInput) (marketplace.SearchResult, error) {
	if err := in.Normalize(); err != nil {
		return marketplace.SearchResult{}, err
	}
	return marketplace.SearchResult{Listings: []marketplace.Listing{}, Warnings: []string{}, Origin: marketplace.Origin{Point: marketplace.Point{Latitude: 1, Longitude: 2}, Source: "coordinates"}, RadiusKM: in.RadiusKM(), ObservedAt: time.Now()}, nil
}
func (fixtureProvider) GetListing(_ context.Context, id string) (marketplace.Listing, error) {
	if id == "456" {
		return marketplace.Listing{ID: id, Title: "Desk", ObservedAt: time.Now(), PhotoWarning: &marketplace.PhotoWarning{Code: "upstream_throttled", RetryAfterSeconds: 120}}, nil
	}
	return marketplace.Listing{}, &marketplace.SourceError{Code: "upstream_throttled", RetryAfterSeconds: 60}
}

type authTransport struct{ key string }

func (t authTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+t.key)
	return http.DefaultTransport.RoundTrip(r)
}
func TestMCPHTTP(t *testing.T) {
	const key = "test-key-abcdefghijklmnopqrstuvwxyz"
	ts := httptest.NewServer(New(map[string]marketplace.Provider{"facebook": fixtureProvider{}}, key, slog.New(slog.NewTextHandler(io.Discard, nil))))
	defer ts.Close()
	r, err := http.Post(ts.URL+"/mcp", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 401 {
		t.Fatalf("unauthenticated: %d", r.StatusCode)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/mcp", nil)
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Origin", "https://untrusted.example")
	r, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != 403 {
		t.Fatalf("cross-origin: %d", r.StatusCode)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: ts.URL + "/mcp", HTTPClient: &http.Client{Transport: authTransport{key}}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	listed, err := session.ListTools(ctx, nil)
	if err != nil || len(listed.Tools) != 2 {
		t.Fatalf("tools: %v %+v", err, listed)
	}
	for _, tool := range listed.Tools {
		if tool.Name == "search_listings" {
			b, _ := json.Marshal(tool.InputSchema)
			var schema map[string]any
			_ = json.Unmarshal(b, &schema)
			props := schema["properties"].(map[string]any)
			for _, k := range []string{"query", "latitude", "longitude", "location", "radius", "marketplace"} {
				if props[k] == nil {
					t.Errorf("missing schema field %s", k)
				}
			}
		}
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "search_listings", Arguments: map[string]any{"query": "desk", "latitude": 1, "longitude": 2, "radius": 5}})
	if err != nil || result.IsError || result.StructuredContent == nil {
		t.Fatalf("search: %v %+v", err, result)
	}
	for _, args := range []map[string]any{{"query": "desk", "radius": 5}, {"query": "desk", "location": "Paris", "radius": 5, "marketplace": "vinted"}} {
		result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "search_listings", Arguments: args})
		if err != nil || !result.IsError {
			t.Fatalf("expected tool error: %v %+v", err, result)
		}
	}
	result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_listing", Arguments: map[string]any{"listing_id": "123"}})
	if err != nil || !result.IsError {
		t.Fatalf("upstream failure became success: %v %+v", err, result)
	}
	result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_listing", Arguments: map[string]any{"listing_id": "456"}})
	if err != nil || result.IsError {
		t.Fatalf("partial response: %v %+v", err, result)
	}
	raw, err := json.Marshal(result.StructuredContent)
	var detail DetailOutput
	if err != nil || json.Unmarshal(raw, &detail) != nil || detail.Listing.Title != "Desk" || detail.Listing.PhotoWarning == nil || detail.Listing.PhotoWarning.RetryAfterSeconds != 120 {
		t.Fatalf("missing partial detail or photo warning: %s", raw)
	}
}
