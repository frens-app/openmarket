package server

import (
	"strings"
	"testing"

	"frens.lol/openmarket/mcp/internal/marketplace"
)

func TestFilterSummary(t *testing.T) {
	input := marketplace.SearchInput{Radius: 1.5}
	r := marketplace.SearchResult{
		CandidatesScanned: 12, Listings: make([]marketplace.Listing, 2), OutsideRadius: 3, UnknownLocation: 1, Unavailable: 2, PriceExcluded: 1, ShippingExcluded: 2, RelevanceExcluded: 1, MoreCandidates: true, StopReason: "limit_reached",
	}
	o := searchOutput("facebook", input, r)
	if o.FilteredOut != 10 || o.FilteredOut+len(o.Listings) != o.CandidatesScanned || o.RadiusChecked != 5 {
		t.Fatalf("invalid totals %+v", o)
	}
	for _, phrase := range []string{"Returned 2 of 12", "Filtered out 10", "3 with approximate locations outside the 1.5-km radius", "1 without a known location", "2 unavailable", "1 outside the price filter", "2 shipping only", "1 without a matching keyword"} {
		if !strings.Contains(o.FilterSummary, phrase) {
			t.Errorf("missing %q in %q", phrase, o.FilterSummary)
		}
	}
	for _, tc := range []struct {
		result marketplace.SearchResult
		want   string
	}{
		{marketplace.SearchResult{}, "No listings were available to check on this page."},
		{marketplace.SearchResult{CandidatesScanned: 1, Listings: make([]marketplace.Listing, 1), MoreCandidates: true}, "Returned 1 of 1 listing checked."},
		{marketplace.SearchResult{CandidatesScanned: 2, UnknownLocation: 2}, "Returned 0 of 2 listings checked. Filtered out 2 without a known location."},
		{marketplace.SearchResult{CandidatesScanned: 15, OutsideRadius: 13, Listings: make([]marketplace.Listing, 2)}, "Returned 2 of 15 listings checked. Filtered out 13 with approximate locations outside the 2-mile radius."},
	} {
		got := searchOutput("facebook", marketplace.SearchInput{Radius: 2, RadiusUnit: "miles"}, tc.result)
		if got.FilterSummary != tc.want || got.FilteredOut+len(got.Listings) != got.CandidatesScanned {
			t.Errorf("unexpected summary: %+v", got)
		}
	}
}
