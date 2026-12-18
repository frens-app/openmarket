package marketplace

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestFilterBeforeLocation(t *testing.T) {
	var mu sync.Mutex
	var requested []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Error(err)
			return
		}
		var data object
		switch r.Form.Get("fb_api_req_friendly_name") {
		case "CometMarketplaceSearchContentPaginationQuery":
			var edges []any
			for _, id := range []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12", "13", "14"} {
				o := fixtureListing(id, nil)
				switch id {
				case "1":
					o["is_sold"] = true
				case "2":
					o["is_pending"] = true
				case "3":
					o["is_hidden"] = true
				case "4":
					o["listing_price"] = object{"amount": "9"}
				case "5":
					o["listing_price"] = object{"amount": "21"}
				case "6":
					delete(o, "listing_price")
				case "7":
					o["delivery_types"] = []string{"SHIPPING_ONSITE"}
				case "8":
					o["marketplace_listing_title"] = "Kitchen chairs"
				case "9":
					o = fixtureListing(id, ptr(0.1)) // out of radius directly in feed
				case "10":
					o = fixtureListing(id, ptr(0.02))
					o["delivery_types"] = []string{"SHIPPING", "IN_PERSON"}
				case "11":
					o["location"] = object{"latitude": 95, "longitude": 0} // must fetch
				case "12":
					o["listing_price"] = object{"amount": "10"}
				}
				edges = append(edges, object{"node": object{"listing": o}})
			}
			data = object{"marketplace_search": object{"feed_units": object{"edges": edges, "page_info": object{"has_next_page": false}}}}
		case "MarketplacePDPContainerQuery":
			var vars object
			if err := json.Unmarshal([]byte(r.Form.Get("variables")), &vars); err != nil {
				t.Error(err)
				return
			}
			id := text(vars["targetId"])
			mu.Lock()
			requested = append(requested, id)
			mu.Unlock()
			lon := 0.01
			if id == "11" {
				lon = 0.1
			}
			target := fixtureListing(id, &lon)
			target["redacted_description"] = object{"text": "Desk " + id}
			data = object{"viewer": object{"marketplace_product_details_page": object{"target": target}}}
		default:
			t.Error("unexpected operation")
		}
		_ = json.NewEncoder(w).Encode(object{"data": data})
	}))
	defer ts.Close()
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	f.endpoint, f.config.RequestInterval = ts.URL, 0
	p := NewFacebookProvider(f)
	in := SearchInput{Query: "desk", Latitude: ptr(0), Longitude: ptr(0), Radius: 5, MinPrice: ptr(10), MaxPrice: ptr(20), Limit: 2}
	got, err := p.Search(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(requested, []string{"11", "12"}) {
		t.Fatalf("location requests %v", requested)
	}
	if len(got.Listings) != 2 || got.Listings[0].ID != "12" || got.Listings[1].ID != "10" || got.Listings[1].LocationObservedAt == nil ||
		got.CandidatesScanned != 12 || got.Unavailable != 3 || got.PriceExcluded != 3 || got.ShippingExcluded != 1 ||
		got.RelevanceExcluded != 1 || got.OutsideRadius != 2 || got.UnknownLocation != 0 || !got.MoreCandidates || got.StopReason != "limit_reached" {
		t.Fatalf("unexpected result: %+v", got)
	}
	if got.Listings[0].Description != "Desk 12" || got.Listings[0].DescriptionObservedAt == nil || got.Listings[1].Description != "" {
		t.Fatal("expected a description only for the item whose location required a detail read")
	}
}

func TestProductTerms(t *testing.T) {
	for _, tc := range []struct {
		query, title, description string
		want                      bool
	}{
		{"Desk", "desktop computer", "", false},
		{"desk", "Standing DESKS!", "", true},
		{"bicycle", "Mountain bike", "", true},
		{"Herman Miller Aeron", "Aeron", "", true},
		{"TV", "Electronics", "television", true},
		{"sofa", "Couches", "", true},
		{"used desk", "Used chairs", "", false},
		{"桌子", "实木桌子", "", true},
		{"PS5", "PS4", "", false},
	} {
		if got := productTerms(tc.query).match(Listing{Title: tc.title, Description: tc.description}); got != tc.want {
			t.Errorf("%q matching %q: got %t", tc.query, tc.title, got)
		}
	}
}

func TestPriceAndShipping(t *testing.T) {
	free := SearchInput{MaxPrice: ptr(0)}
	if !matchesPrice(ptr(0), free) || matchesPrice(ptr(1), free) || matchesPrice(nil, free) || !matchesPrice(nil, SearchInput{}) {
		t.Fatal("free or missing price misclassified")
	}
	if shippingOnly(nil) || shippingOnly([]string{"SHIPPING", "unknown"}) || !shippingOnly([]string{"SHIPPING_ONSITE"}) {
		t.Fatal("unknown delivery options must remain eligible")
	}
}

func TestReuseLocationAfterDetailExpiry(t *testing.T) {
	p := NewFacebookProvider(NewFacebook(DefaultFacebookConfig(), quietLogger()))
	now := time.Now()
	old := now.Add(-time.Minute)
	newer := Listing{ID: "1", Location: &Point{0, 0.01}, LocationObservedAt: &now}
	older := Listing{ID: "1", Location: &Point{0, 0.02}, LocationObservedAt: &old}
	p.rememberLocation(newer)
	p.rememberLocation(older)
	p.rememberLocation(Listing{ID: "1"})
	if got, ok := p.locations.lookup("1"); !ok || *got.Point != *newer.Location || !got.ObservedAt.Equal(now) {
		t.Fatalf("newer location lost: %+v", got)
	}
	expired := now.Add(-2 * time.Hour)
	p.rememberLocation(Listing{ID: "2", Location: newer.Location, LocationObservedAt: &expired})
	if _, ok := p.locations.lookup("2"); ok {
		t.Fatal("revived expired observation")
	}
}

func TestStandaloneDetailSeedsLocation(t *testing.T) {
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	p := NewFacebookProvider(f)
	now := time.Now()
	l := Listing{ID: "1", Location: &Point{0, 0.01}, LocationObservedAt: &now}
	f.core.observe(l.ID, l, now)
	f.media.observe(l.ID, []string{}, now)
	if _, err := p.GetListing(context.Background(), l.ID); err != nil {
		t.Fatal(err)
	}
	f.core = newCache[Listing](time.Minute, 1)
	f.endpoint = "://invalid"
	got, err := p.location(context.Background(), l.ID)
	if err != nil || got.Point == nil || *got.Point != *l.Location {
		t.Fatalf("location was not reusable: %+v %v", got, err)
	}
}
