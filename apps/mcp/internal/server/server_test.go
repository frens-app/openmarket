package server

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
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
	if !in.Strict() {
		return marketplace.SearchResult{CandidatesScanned: 3, CityOnly: 1, CityExcluded: 1, OutsideRadius: 1,
			StopReason: "source_exhausted", Listings: []marketplace.Listing{{ID: "456", Title: "Desk", City: "San Francisco, CA", LocationBasis: "city", ObservedAt: time.Now()}},
			Warnings: []string{}, Origin: marketplace.Origin{Source: "address"}, RadiusKM: in.RadiusKM(), ObservedAt: time.Now()}, nil
	}
	return marketplace.SearchResult{CandidatesScanned: 3, OutsideRadius: 2, PriceExcluded: 1, Reused: true, StopReason: "source_exhausted", Listings: []marketplace.Listing{}, Warnings: []string{}, Origin: marketplace.Origin{Point: marketplace.Point{Latitude: 1, Longitude: 2}, Source: "coordinates"}, RadiusKM: in.RadiusKM(), ObservedAt: time.Now()}, nil
}
func (fixtureProvider) GetListing(_ context.Context, id string) (marketplace.Listing, error) {
	if id == "456" {
		return marketplace.Listing{ID: id, Title: "Desk", SellerRating: new(4.8), SellerRatingCount: new(12),
			Location: &marketplace.Point{Latitude: 0, Longitude: 0.1}, ObservedAt: time.Now(), PhotoWarning: &marketplace.PhotoWarning{Code: "upstream_throttled", RetryAfterSeconds: 120}}, nil
	}
	return marketplace.Listing{}, &marketplace.SourceError{Code: "upstream_throttled", RetryAfterSeconds: 60}
}

type smokeTransport struct{}

func (smokeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("X-OpenMarket-Smoke", "1")
	return http.DefaultTransport.RoundTrip(r)
}

func TestAnonymousMCPHTTP(t *testing.T) {
	type event struct {
		name  string
		props map[string]any
	}
	events := make(chan event, 10)
	capture := func(name string, props map[string]any) {
		response, ok := props["response_ms"].(float64)
		tool, timed := props["duration_ms"].(int64)
		if !ok || !timed || response < float64(tool) || props["response_status"] != "flushed" {
			t.Errorf("bad timing on %s: %+v", name, props)
		}
		events <- event{name, props}
	}
	ts := httptest.NewServer(New(map[string]marketplace.Provider{"facebook": fixtureProvider{}}, slog.New(slog.NewTextHandler(io.Discard, nil)), capture))
	defer ts.Close()
	r, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	var info struct {
		Authentication string `json:"authentication"`
		Endpoint       string `json:"endpoint"`
	}
	err = json.NewDecoder(r.Body).Decode(&info)
	r.Body.Close()
	if err != nil || r.StatusCode != http.StatusOK || info.Authentication != "none" || info.Endpoint != "/mcp" {
		t.Fatalf("public endpoint metadata: %+v %v", info, err)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/mcp", nil)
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
	session, err := c.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: ts.URL + "/mcp", HTTPClient: &http.Client{Transport: smokeTransport{}}, DisableStandaloneSSE: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	listed, err := session.ListTools(ctx, nil)
	if err != nil || len(listed.Tools) != 2 {
		t.Fatalf("tools: %v %+v", err, listed)
	}
	for _, tool := range listed.Tools {
		if tool.Name == "get_listing" {
			b, _ := json.Marshal(tool.OutputSchema)
			for _, k := range []string{"seller_rating", "seller_rating_count"} {
				if !strings.Contains(string(b), `"`+k+`"`) {
					t.Errorf("missing detail output field %s", k)
				}
			}
			for _, k := range []string{"seller_name", "seller_id", "seller_user_id", "seller_profile", "seller_photo"} {
				if strings.Contains(string(b), k) {
					t.Errorf("unexpected identity field %s", k)
				}
			}
		}
		if tool.Name == "search_listings" {
			b, _ := json.Marshal(tool.InputSchema)
			var schema map[string]any
			_ = json.Unmarshal(b, &schema)
			props := schema["properties"].(map[string]any)
			for _, k := range []string{"query", "latitude", "longitude", "location", "address", "strict_distance", "radius", "marketplace"} {
				if props[k] == nil {
					t.Errorf("missing schema field %s", k)
				}
			}
		}
	}
	result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "search_listings", Arguments: map[string]any{"query": "private-desk", "latitude": 1, "longitude": 2, "radius": 2, "radius_unit": "miles", "max_price": 101}})
	if err != nil || result.IsError || result.StructuredContent == nil {
		t.Fatalf("search: %v %+v", err, result)
	}
	rawSearch, err := json.Marshal(result.StructuredContent)
	var output SearchOutput
	if err != nil || json.Unmarshal(rawSearch, &output) != nil || !output.StrictDistance || output.FilteredOut != 3 || output.RadiusChecked != 2 || !strings.Contains(output.FilterSummary, "2-mile radius") || !strings.Contains(output.FilterSummary, "1 outside the price filter") || strings.Contains(string(rawSearch), "reused") {
		t.Fatalf("bad structured summary: %s", rawSearch)
	}
	if len(result.Content) != 1 {
		t.Fatalf("missing text fallback: %+v", result.Content)
	}
	fallback, ok := result.Content[0].(*mcp.TextContent)
	if !ok || !strings.Contains(fallback.Text, output.FilterSummary) {
		t.Fatal("missing filter summary in text fallback")
	}
	got := <-events
	if got.name != "mcp_search_completed" || got.props["surface"] != "mcp" || got.props["is_smoke"] != true || got.props["search_reused"] != true || got.props["price_filter_applied"] != true || got.props["returned"] != 0 || got.props["filtered_out"] != 3 || got.props["radius_checked"] != 2 || got.props["outside_radius"] != 2 || got.props["price_excluded"] != 1 {
		t.Fatalf("wrong event %+v", got)
	}
	payload, _ := json.Marshal(got.props)
	for _, private := range []string{"private-desk", "latitude", "longitude", "max_price", "filter_summary", "\"listings\":"} {
		if strings.Contains(string(payload), private) {
			t.Fatal("exposed search content in analytics")
		}
	}
	result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "search_listings", Arguments: map[string]any{"strict_distance": false, "query": "desk", "address": "1 Dr Carlton B Goodlett Pl, San Francisco, CA 94102", "radius": 5}})
	if err != nil || result.IsError {
		t.Fatalf("fast search failed: %v %+v", err, result)
	}
	rawFast, _ := json.Marshal(result.StructuredContent)
	var fast SearchOutput
	if json.Unmarshal(rawFast, &fast) != nil || fast.StrictDistance || fast.RadiusChecked != 1 || fast.CityOnly != 1 || fast.FilteredOut != 2 || !strings.Contains(fast.FilterSummary, "city only") {
		t.Fatalf("fast response: %s", rawFast)
	}
	eventFast := <-events
	if got.props["origin_resolver"] != "coordinates" || eventFast.props["origin_resolver"] != "census" {
		t.Fatal("missing origin resolver metrics")
	}
	failure := searchFailureMetrics(&marketplace.SourceError{Code: "upstream_throttled"}, marketplace.SearchInput{Query: "desk", Location: "San Francisco, CA", Radius: 5})
	if failure["origin_resolver"] != "usgs" {
		t.Fatal("missing resolver on throttle")
	}
	propsFast, _ := json.Marshal(eventFast.props)
	if eventFast.props["strict_distance"] != false || eventFast.props["city_only"] != 1 || eventFast.props["city_excluded"] != 1 || eventFast.props["radius_checked"] != 1 || strings.Contains(string(propsFast), "Goodlett") {
		t.Fatal("invalid city-only metrics")
	}
	for _, args := range []map[string]any{{"query": "desk", "radius": 5}, {"query": "desk", "location": "Paris", "radius": 5, "marketplace": "vinted"}} {
		result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "search_listings", Arguments: args})
		if err != nil || !result.IsError {
			t.Fatalf("expected tool error: %v %+v", err, result)
		}
		failed := <-events
		if failed.name != "mcp_search_failed" || failed.props["filtered_out"] != nil || failed.props["returned"] != nil {
			t.Fatalf("error counted as search: %+v", failed)
		}
	}
	result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_listing", Arguments: map[string]any{"listing_id": "123"}})
	if err != nil || !result.IsError {
		t.Fatalf("upstream failure became success: %v %+v", err, result)
	}
	result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_listing", Arguments: map[string]any{"listing_id": "456", "latitude": 0, "longitude": 0, "distance_unit": "miles"}})
	if err != nil || result.IsError {
		t.Fatalf("partial response: %v %+v", err, result)
	}
	raw, err := json.Marshal(result.StructuredContent)
	var detail DetailOutput
	if err != nil || json.Unmarshal(raw, &detail) != nil || detail.Listing.DistanceEstimate != "6.9 miles" || detail.Listing.Title != "Desk" || detail.Listing.PhotoWarning == nil || detail.Listing.PhotoWarning.RetryAfterSeconds != 120 {
		t.Fatalf("missing partial detail or photo warning: %s", raw)
	}
	if rating, count := detail.Listing.SellerRating, detail.Listing.SellerRatingCount; rating == nil || *rating != 4.8 || count == nil || *count != 12 {
		t.Fatal("missing public seller rating or count")
	}
	if failed := <-events; failed.name != "mcp_listing_failed" || failed.props["outcome"] != "upstream_throttled" || failed.props["retry_after_seconds"] != 60 {
		t.Fatalf("missing listing failure: %+v", failed)
	}
	if partial := <-events; partial.name != "mcp_listing_retrieved" || partial.props["outcome"] != "partial_photos_upstream_throttled" {
		t.Fatalf("missing partial listing: %+v", partial)
	} else {
		for key := range partial.props {
			if strings.Contains(key, "seller") || strings.Contains(key, "rating") {
				t.Errorf("unexpected analytics property %s", key)
			}
		}
	}
	result, err = session.CallTool(ctx, &mcp.CallToolParams{Name: "get_listing", Arguments: map[string]any{"listing_id": "456", "latitude": 1}})
	if err != nil || !result.IsError {
		t.Fatal("incomplete origin accepted")
	}
}
