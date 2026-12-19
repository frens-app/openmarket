package marketplace

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"
)

func fixtureProvider(t *testing.T, handler http.HandlerFunc) *FacebookProvider {
	t.Helper()
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	f.endpoint, f.config.RequestInterval = ts.URL, 0
	return NewFacebookProvider(f)
}

func TestCursorReportsMatches(t *testing.T) {
	for _, cursor := range []string{
		`{"c2c":{"it":15}}`, `{"b2c":{"it":1}}`, `{"c2c":false,"b2c":{"it":2}}`,
	} {
		if !cursorReportsMatches(cursor) {
			t.Errorf("missed matches in %s", cursor)
		}
	}
	for _, cursor := range []string{
		"", "opaque", `{"c2c":{"it":0},"b2c":{"it":-1}}`, `{"c2c":{"it":true}}`,
		`{"b2c":{"it":"5"}}`, `{"c2c":{"it":1.5}}`, `{"other":{"it":5}}`, `{"c2c":null}`,
	} {
		if cursorReportsMatches(cursor) {
			t.Errorf("false positive for %q", cursor)
		}
	}
}

func TestIncompleteFeedIsNotCached(t *testing.T) {
	var calls atomic.Int32
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		edges := []object{}
		cursor := `{"c2c":{"it":1}}`
		switch calls.Add(1) {
		case 2:
			card := fixtureListing("1", nil)
			card["marketplace_listing_title"] = " [Sold] Desk"
			edges = append(edges, object{"node": object{"listing": card}})
		case 3:
			cursor = `{"c2c":{"it":0}}`
		}
		feed := object{"edges": edges, "page_info": object{"end_cursor": cursor, "has_next_page": false}}
		_ = json.NewEncoder(w).Encode(object{"data": object{"marketplace_search": object{"feed_units": feed}}})
	})
	in := SearchInput{Query: "desk", Latitude: ptr(0), Longitude: ptr(0), Radius: 5}
	if _, err := p.Search(t.Context(), in); ErrorCode(err) != "upstream_incomplete_results" || calls.Load() != 1 {
		t.Fatalf("expected incomplete feed without retry, got %v", err)
	}
	res, err := p.Search(t.Context(), in)
	if err != nil || len(res.Listings) != 0 || res.Unavailable != 1 || calls.Load() != 2 {
		t.Fatalf("sold listing should be filtered without a detail call: %+v %v", res, err)
	}
	in.Query = "chair"
	res, err = p.Search(t.Context(), in)
	if err != nil || len(res.Listings) != 0 || res.CandidatesScanned != 0 || res.StopReason != "source_exhausted" {
		t.Fatalf("genuine empty feed: %+v %v", res, err)
	}
}

func TestNewerSoldDetailExcludesListing(t *testing.T) {
	var details atomic.Int32
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		var data object
		switch r.FormValue("fb_api_req_friendly_name") {
		case "CometMarketplaceSearchContentPaginationQuery":
			edges := []object{{"node": object{"listing": fixtureListing("1", nil)}}}
			feed := object{"edges": edges, "page_info": object{"has_next_page": false}}
			data = object{"marketplace_search": object{"feed_units": feed}}
		case "MarketplacePDPContainerQuery":
			details.Add(1)
			item := fixtureListing("1", ptr(0.01))
			item["is_sold"] = true
			data = object{"viewer": object{"marketplace_product_details_page": object{"target": item}}}
		default:
			t.Error("unexpected lookup")
		}
		_ = json.NewEncoder(w).Encode(object{"data": data})
	})
	in := SearchInput{Query: "desk", Latitude: ptr(0), Longitude: ptr(0), Radius: 5}
	res, err := p.Search(t.Context(), in)
	if err != nil || len(res.Listings) != 0 || res.Unavailable != 1 || res.CandidatesScanned != 1 {
		t.Fatalf("newer sold detail should exclude the listing once: %+v %v", res, err)
	}
	in.Radius = 6 // New feed observation with a previously cached point.
	res, err = p.Search(t.Context(), in)
	if err != nil || len(res.Listings) != 1 || res.Unavailable != 0 || details.Load() != 1 {
		t.Fatalf("stale detail should not override the fresh card: %+v %v", res, err)
	}
}

func TestSoldTitle(t *testing.T) {
	for _, title := range []string{"SOLD", " sold ", " [SoLd] desk", "Sold - desk"} {
		if !soldTitle(title) {
			t.Errorf("missed marker %q", title)
		}
	}
	for _, title := range []string{"Sold separately", "Desk sold as a set", "Unsold", "Solid wood desk", "Desk [sold separately]"} {
		if soldTitle(title) {
			t.Errorf("misclassified %q", title)
		}
	}
}

func TestCityPriorityAndRadius(t *testing.T) {
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		var data object
		switch r.FormValue("fb_api_req_friendly_name") {
		case "MarketplaceCometLocationSearchQuery":
			city := object{"subtitle": "City", "single_line_address": "San Francisco, California", "location": Point{0, 0}}
			data = object{"city_street_search": object{"street_results": object{"edges": []object{{"node": city}}}}}
		case "CometMarketplaceSearchContentPaginationQuery":
			var edges []object
			for _, item := range []struct {
				id, city string
				lon      float64
			}{
				{"1", "South San Francisco, CA", .01},
				{"2", "", .02},
				{"3", "San Francisco, TX", .03},
				{"4", "San Francisco", .1}, // correct label but outside
				{"5", " san francisco, CA", .04},
			} {
				card := fixtureListing(item.id, ptr(item.lon))
				card["location_text"] = object{"text": item.city}
				edges = append(edges, object{"node": object{"listing": card}})
			}
			data = object{"marketplace_search": object{"feed_units": object{"edges": edges, "page_info": object{"has_next_page": false}}}}
		default:
			t.Error("unexpected detail call")
		}
		_ = json.NewEncoder(w).Encode(object{"data": data})
	})
	// Exercise the remote resolver with a synthetic (0, 0) center.
	in := SearchInput{Query: "desk", Location: "San Francisco", Radius: 5, Limit: 1}
	res, err := p.Search(t.Context(), in)
	if err != nil || len(res.Listings) != 1 || res.Listings[0].ID != "5" || res.OutsideRadius != 1 || res.CandidatesScanned != 2 || !res.MoreCandidates {
		t.Fatalf("city priority: %+v %v", res, err)
	}
	in.Limit = 3
	res, err = p.Search(t.Context(), in)
	if err != nil || len(res.Listings) != 3 || res.Listings[0].ID != "1" || res.Listings[1].ID != "2" || res.Listings[2].ID != "5" {
		t.Fatalf("expected neighbor, unlabeled and local sorted by distance: %+v %v", res, err)
	}
	in.Location, in.Latitude, in.Longitude, in.Limit = "", ptr(0), ptr(0), 1
	res, err = p.Search(t.Context(), in)
	if err != nil || len(res.Listings) != 1 || res.Listings[0].ID != "1" || res.CandidatesScanned != 1 {
		t.Fatalf("coordinate search should preserve feed order: %+v %v", res, err)
	}
}

func TestGalleryFailurePreservesCore(t *testing.T) {
	const preview = "https://cdn.fbcdn.net/preview"
	const photo = "https://cdn.fbcdn.net/photo"
	var calls atomic.Int32
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		var target object
		switch calls.Add(1) {
		case 1:
			target = fixtureListing("1", ptr(0))
			target["primary_listing_photo"] = object{"image": object{"uri": preview}}
		case 2, 3:
			id := "1"
			if calls.Load() == 2 {
				id = "999"
			}
			target = object{"id": id, "listing_photos": []object{{"image": object{"uri": photo}}}}
		default:
			t.Error("unexpected extra fetch")
		}
		_ = json.NewEncoder(w).Encode(object{"data": object{"viewer": object{"marketplace_product_details_page": object{"target": target}}}})
	})
	l, err := p.GetListing(t.Context(), "1")
	if err != nil || l.PhotoWarning == nil || l.PhotoWarning.Code != "upstream_invalid_response" || l.Title != "Desk" || !slices.Equal(l.Photos, []string{preview}) {
		t.Fatalf("expected core with preview only: %+v %v", l, err)
	}
	l, err = p.GetListing(t.Context(), "1")
	if err != nil || l.PhotoWarning != nil || !slices.Equal(l.Photos, []string{photo}) || calls.Load() != 3 {
		t.Fatalf("gallery did not recover: %+v %v", l, err)
	}
}

func TestGalleryThrottleAndCancellation(t *testing.T) {
	var calls atomic.Int32
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	p.source.core.observe("1", Listing{ID: "1", Title: "Desk"}, time.Now())
	l, err := p.GetListing(t.Context(), "1")
	if err != nil || l.ID != "1" || l.PhotoWarning == nil || l.PhotoWarning.Code != "upstream_throttled" || l.PhotoWarning.RetryAfterSeconds != 120 {
		t.Fatalf("expected partial result with cooldown: %+v %v", l, err)
	}
	if _, err := p.GetListing(t.Context(), "2"); ErrorCode(err) != "upstream_throttled" || calls.Load() != 1 {
		t.Fatalf("expected cooldown blocking new core request: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := p.GetListing(ctx, "1"); err != context.Canceled {
		t.Fatalf("expected cancellation, got %v", err)
	}
}
