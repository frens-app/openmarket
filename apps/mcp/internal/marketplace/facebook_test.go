package marketplace

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"
	"time"
)

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
func ptr(n float64) *float64    { return &n }
func TestNormalize(t *testing.T) {
	base := SearchInput{Query: "desk", Latitude: ptr(0), Longitude: ptr(0), Radius: 5, RadiusUnit: "miles"}
	if err := base.Normalize(); err != nil || math.Abs(base.RadiusKM()-8.04672) > 1e-8 {
		t.Fatalf("normalize: %v %+v", err, base)
	}
	for _, alter := range []func(*SearchInput){func(s *SearchInput) { s.Location = "Paris" }, func(s *SearchInput) { s.Longitude = nil }, func(s *SearchInput) { s.Latitude = ptr(91) }, func(s *SearchInput) { s.Radius = 0 }, func(s *SearchInput) { s.Radius = 400 }, func(s *SearchInput) { s.MinPrice = ptr(5); s.MaxPrice = ptr(0) }} {
		s := base
		alter(&s)
		if s.Normalize() == nil {
			t.Errorf("accepted invalid input: %+v", s)
		}
	}
	if d := DistanceKM(Point{0, 0}, Point{0, 1}); math.Abs(d-111.195) > 0.01 {
		t.Fatalf("distance %v", d)
	}
}
func TestCityMatch(t *testing.T) {
	for _, tc := range []struct {
		query   []string
		address string
		want    bool
	}{
		{[]string{"San Francisco", " California", " United States"}, "San Francisco, California", true},
		{[]string{"San Francisco", "California"}, "South San Francisco, California", false},
		{[]string{"Portland", "Maine"}, "Portland, Oregon", false},
		{[]string{"Paris", "France"}, "Paris, Texas", false},
		{[]string{"San Francisco", "California", "Canada"}, "San Francisco, California", false},
	} {
		if got := matchesCity(tc.query, tc.address); got != tc.want {
			t.Errorf("%v / %s: %v", tc.query, tc.address, got)
		}
	}
}
func TestGraphDecoder(t *testing.T) {
	good := `for (;;);{"data":{"viewer":{"marketplace_product_details_page":{"target":{"id":"123"}}}}}
{"path":["viewer","marketplace_product_details_page","target"],"data":{"location":{"latitude":0,"longitude":0}}}
{"extensions":{"is_final":true}}`
	root, err := decodeGraph([]byte(good))
	if err != nil || get(root, "viewer", "marketplace_product_details_page", "target", "id") != "123" {
		t.Fatalf("decode: %v", err)
	}
	for _, s := range []string{`<html>Login</html>`, `{"data":null}`, `{"errors":[{"message":"rate limit"}]}`, `{"path":["related"],"data":{"id":"999"}}`} {
		if _, err := decodeGraph([]byte(s)); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
}
func fixtureListing(id string, lon *float64) object {
	o := object{"id": id, "marketplace_listing_title": "Desk", "listing_price": object{"amount": "20", "formatted_amount": "$20", "currency": "USD"}, "is_sold": false}
	if lon != nil {
		o["location"] = object{"latitude": 0, "longitude": *lon}
	}
	return o
}
func TestRadiusAndCache(t *testing.T) {
	var requests atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("authenticated upstream")
		}
		if err := r.ParseForm(); err != nil {
			t.Error(err)
		}
		if r.Form.Get("__user") != "0" {
			t.Error("nonanonymous actor")
		}
		var vars object
		_ = json.Unmarshal([]byte(r.Form.Get("variables")), &vars)
		var data object
		switch r.Form.Get("fb_api_req_friendly_name") {
		case "CometMarketplaceSearchContentPaginationQuery":
			if get(vars, "params", "browse_request_params", "filter_radius_km") != float64(4) {
				t.Error("wrong upstream radius")
			}
			edges := []any{}
			for _, id := range []string{"1", "2", "3"} {
				edges = append(edges, object{"node": object{"listing": fixtureListing(id, nil)}})
			}
			data = object{"marketplace_search": object{"feed_units": object{"edges": edges, "page_info": object{"has_next_page": true}}}}
		case "MarketplacePDPContainerQuery":
			id := text(vars["targetId"])
			var lon *float64
			if id == "1" {
				lon = ptr(0.01)
			}
			if id == "2" {
				lon = ptr(0.032) // 3.56 km, inside the upstream 4 km but beyond two miles
			}
			data = object{"viewer": object{"marketplace_product_details_page": object{"target": fixtureListing(id, lon)}}}
		default:
			t.Errorf("unexpected operation %s", r.Form.Get("fb_api_req_friendly_name"))
		}
		_ = json.NewEncoder(w).Encode(object{"data": data})
	}))
	defer ts.Close()
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	f.endpoint = ts.URL
	f.config.RequestInterval = 0
	p := NewFacebookProvider(f)
	input := SearchInput{Query: "desk", Latitude: ptr(0), Longitude: ptr(0), Radius: 2, RadiusUnit: "miles"}
	result, err := p.Search(context.Background(), input)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(result.RadiusKM-3.218688) > 1e-9 || len(result.Listings) != 1 || result.Listings[0].ID != "1" || result.OutsideRadius != 1 || result.UnknownLocation != 1 || result.CandidatesScanned != 3 || result.StopReason != "source_page_limit" {
		t.Fatalf("incorrect filtering: %+v", result)
	}
	before := requests.Load()
	if repeat, err := p.Search(context.Background(), input); err != nil || requests.Load() != before || result.Reused || !repeat.Reused {
		t.Fatalf("repeat missed cache: %v", err)
	}
	// Expire the short detail cache to isolate positive location reuse.
	f.core = newCache[Listing](time.Minute, 512)
	input.Query = "office desk"
	// Two known locations are reusable. The third had no point and needs
	// another detail read now that the short cache is empty.
	if result, err = p.Search(context.Background(), input); err != nil || result.Reused || requests.Load() != before+2 || len(result.Listings) != 1 || result.UnknownLocation != 1 || result.OutsideRadius != 1 {
		t.Fatalf("listing locations not reused: %v", err)
	}
}
func TestThrottlingAndWrongID(t *testing.T) {
	var requests atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { requests.Add(1); w.WriteHeader(429) }))
	defer ts.Close()
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	f.endpoint = ts.URL
	for range 2 {
		_, err := f.Core(context.Background(), "123")
		if ErrorCode(err) != "upstream_throttled" {
			t.Fatalf("throttle: %v", err)
		}
	}
	if requests.Load() != 1 {
		t.Fatal("retried during cooldown")
	}
	wrong := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(object{"data": object{"viewer": object{"marketplace_product_details_page": object{"target": fixtureListing("999", ptr(0))}}}})
	}))
	defer wrong.Close()
	f = NewFacebook(DefaultFacebookConfig(), quietLogger())
	f.endpoint = wrong.URL
	if _, err := f.Core(context.Background(), "123"); ErrorCode(err) != "upstream_invalid_response" {
		t.Fatalf("wrong ID accepted: %v", err)
	}
}
func TestLiveFacebook(t *testing.T) {
	if os.Getenv("MCP_LIVE_TEST") != "1" {
		t.Skip("opt-in signed-out network check")
	}
	startLiveProbe(t)
	config := DefaultFacebookConfig()
	var err error
	config.ProxyURL, err = ParseProxyURL(os.Getenv("FACEBOOK_PROXY_URL"))
	if err != nil {
		t.Fatal(err)
	}
	p := NewFacebookProvider(NewFacebook(config, quietLogger()))
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	start := time.Now()
	r, err := p.Search(ctx, SearchInput{Query: "desk", Location: "San Francisco, CA, United States", Radius: 5, Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("search_ms=%d returned=%d scanned=%d outside=%d unknown=%d origin=%+v", time.Since(start).Milliseconds(), len(r.Listings), r.CandidatesScanned, r.OutsideRadius, r.UnknownLocation, r.Origin)
	for _, l := range r.Listings {
		if l.DistanceKM == nil || *l.DistanceKM > 5 {
			t.Fatal("radius violated")
		}
	}
	if len(r.Listings) == 0 {
		t.Fatal("no live listings to verify detail")
	}
	start = time.Now()
	d, err := p.GetListing(ctx, r.Listings[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("detail_ms=%d location=%t photos=%d", time.Since(start).Milliseconds(), d.Location != nil, len(d.Photos))
	start = time.Now()
	_, err = p.Search(ctx, SearchInput{Query: "desk", Location: "San Francisco, CA, United States", Radius: 5, Limit: 3})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("warm_search_ms=%d", time.Since(start).Milliseconds())
}

func TestForbiddenIsNotThrottling(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(403) }))
	defer ts.Close()
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	f.endpoint = ts.URL
	for range 2 {
		if _, err := f.Core(context.Background(), "123"); ErrorCode(err) != "upstream_access_denied" {
			t.Fatalf("misclassified forbidden: %v", err)
		}
	}
}
func TestMissingTargetIsNotUnavailable(t *testing.T) {
	for _, tc := range []struct {
		body string
		code string
	}{
		{`{"data":{"viewer":{}}}`, "upstream_invalid_response"},
		{`{"data":{"viewer":{"marketplace_product_details_page":{}}}}`, "upstream_invalid_response"},
		{`{"data":{"viewer":{"marketplace_product_details_page":{"target":null}}}}`, "listing_unavailable"},
	} {
		ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, tc.body) }))
		f := NewFacebook(DefaultFacebookConfig(), quietLogger())
		f.endpoint = ts.URL
		_, err := f.Core(context.Background(), "123")
		ts.Close()
		if ErrorCode(err) != tc.code {
			t.Errorf("got %v want %s", err, tc.code)
		}
	}
}
