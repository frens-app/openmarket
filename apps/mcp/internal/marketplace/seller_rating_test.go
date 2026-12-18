package marketplace

import (
	"encoding/json"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPublicSellerRating(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		private, count, score any
		wantCount             *int
		wantScore             *float64
	}{
		{"public", false, 12.0, 4.8, new(12), new(4.8)},
		{"numeric strings", false, "3", "5", new(3), new(5.0)},
		{"unrated", false, 0.0, 4.8, new(0), nil},
		{"private", true, 12.0, 4.8, nil, nil},
		{"unknown", nil, 12.0, 4.8, nil, nil},
		{"string flag", "false", 12.0, 4.8, nil, nil},
		{"numeric flag", 0.0, 12.0, 4.8, nil, nil},
		{"missing count", false, nil, 4.8, nil, nil},
		{"fractional count", false, 1.5, 4.8, nil, nil},
		{"negative count", false, -1.0, 4.8, nil, nil},
		{"overflow", false, "1e50", 4.8, nil, nil},
		{"missing score", false, 2.0, nil, new(2), nil},
		{"zero score", false, 2.0, 0.0, new(2), nil},
		{"invalid score", false, 2.0, 5.1, new(2), nil},
		{"nan", false, 2.0, "NaN", new(2), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ratings := object{
				"seller_ratings_are_private": tc.private,
				"seller_stats":               object{"five_star_ratings_average": tc.score, "five_star_total_rating_count_by_role": tc.count},
				"seller_buyer_combined":      object{"five_star_ratings_average": 4.9, "five_star_total_rating_count_by_role": 99.0},
			}
			score, count := publicSellerRating(object{"marketplace_listing_seller": object{"marketplace_ratings_stats_by_role_v2": ratings}})
			if (score == nil) != (tc.wantScore == nil) || score != nil && *score != *tc.wantScore {
				t.Error("unexpected score")
			}
			if (count == nil) != (tc.wantCount == nil) || count != nil && *count != *tc.wantCount {
				t.Error("unexpected count")
			}
		})
	}
}

func TestSellerRedaction(t *testing.T) {
	for _, tc := range []struct{ name, text, want string }{
		{"Al", "Al sells walnut tables", "[redacted] sells walnut tables"},
		{"E. Seller", "E.  SELLER sells desks", "[redacted] sells desks"},
		{"王明", "联系王明", "联系[redacted]"},
		{"", "Oak desk", "Oak desk"},
	} {
		if got := redactSellerText(tc.text, object{"name": tc.name}); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestMissingSellerAndUnratedSeller(t *testing.T) {
	for _, target := range []object{
		{}, {"marketplace_listing_seller": nil},
		{"marketplace_listing_seller": object{"marketplace_ratings_stats_by_role_v2": object{
			"seller_stats": object{"five_star_ratings_average": 5.0, "five_star_total_rating_count_by_role": 30.0},
		}}},
	} {
		rating, count := publicSellerRating(target)
		if rating != nil || count != nil {
			t.Error("missing seller or privacy flag must omit both fields")
		}
	}
	for _, count := range []*int{nil, new(0)} {
		data, err := json.Marshal(Listing{SellerRatingCount: count})
		if err != nil || strings.Contains(string(data), `"seller_rating":`) ||
			strings.Contains(string(data), `"seller_rating_count":0`) != (count != nil) {
			t.Error("serialization must distinguish an unrated seller from an unknown count")
		}
	}
}

func TestGetListingReturnsOnlyPublicSellerStats(t *testing.T) {
	var calls atomic.Int32
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		target := fixtureListing("123", nil)
		switch r.FormValue("fb_api_req_friendly_name") {
		case "MarketplacePDPContainerQuery":
			target["marketplace_listing_title"] = "Desk by EXAMPLE SELLER"
			target["redacted_description"] = object{"text": "Contact Example Seller at facebook.com/987654321"}
			target["marketplace_listing_seller"] = object{
				"id": "987654321", "name": "Example Seller", "profile_picture": object{"uri": "https://cdn.fbcdn.net/avatar.jpg"},
				"marketplace_ratings_stats_by_role_v2": object{
					"seller_ratings_are_private": false,
					"seller_stats":               object{"five_star_ratings_average": 4.8, "five_star_total_rating_count_by_role": 12},
				},
			}
		case "MarketplacePDPC2CMediaViewerWithImagesQuery":
			target["listing_photos"] = []object{}
		default:
			t.Error("unexpected request")
		}
		json.NewEncoder(w).Encode(object{"data": object{"viewer": object{"marketplace_product_details_page": object{"target": target}}}})
	})
	for range 2 {
		l, err := p.GetListing(t.Context(), "123")
		if err != nil || l.ID != "123" || l.SellerRating == nil || *l.SellerRating != 4.8 || l.SellerRatingCount == nil || *l.SellerRatingCount != 12 {
			t.Fatalf("expected listing ID and public stats: %v", err)
		}
		raw, err := json.Marshal(l)
		if err != nil {
			t.Fatal(err)
		}
		for _, private := range []string{"987654321", "example seller", "avatar.jpg", "marketplace_listing_seller"} {
			if strings.Contains(strings.ToLower(string(raw)), private) {
				t.Error("seller identity leaked")
			}
		}
	}
	if calls.Load() != 2 {
		t.Error("expected only the normal detail and gallery calls")
	}
}
