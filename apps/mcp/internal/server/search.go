package server

import (
	"fmt"
	"strconv"
	"strings"

	"frens.lol/openmarket/mcp/internal/marketplace"
)

type SearchOutput struct {
	StrictDistance bool   `json:"strict_distance" jsonschema:"If false, some matches may be based only on city-level overlap."`
	Marketplace    string `json:"marketplace"`
	FilterSummary  string `json:"filter_summary" jsonschema:"Share this explanation when listings were filtered out. Counts cover checked listings only."`
	FilteredOut    int    `json:"filtered_out" jsonschema:"Listings excluded from those checked. Each listing counts once under the first applicable reason."`
	RadiusChecked  int    `json:"radius_checked" jsonschema:"Listings whose approximate distance was checked, excluding city-only results."`
	marketplace.SearchResult
}

func searchOutput(name string, input marketplace.SearchInput, r marketplace.SearchResult) SearchOutput {
	out := SearchOutput{Marketplace: name, SearchResult: r, StrictDistance: input.Strict(), RadiusChecked: len(r.Listings) - r.CityOnly + r.OutsideRadius}
	if r.CandidatesScanned == 0 {
		out.FilterSummary = "No listings were available to check on this page."
		return out
	}
	var reasons []string
	add := func(n int, reason string) {
		if n > 0 {
			out.FilteredOut += n
			reasons = append(reasons, fmt.Sprintf("%d %s", n, reason))
		}
	}
	if r.OutsideRadius > 0 {
		unit := "km"
		if input.RadiusUnit == "miles" {
			unit = "mile"
		}
		radius := strconv.FormatFloat(input.Radius, 'f', -1, 64)
		add(r.OutsideRadius, "with approximate locations outside the "+radius+"-"+unit+" radius")
	}
	add(r.CityExcluded, "with city bounds outside the search area")
	add(r.UnknownLocation, "without a known location")
	add(r.Unavailable, "unavailable")
	add(r.PriceExcluded, "outside the price filter or missing a price")
	add(r.ShippingExcluded, "shipping only")
	add(r.RelevanceExcluded, "without a matching keyword")
	noun := "listings"
	if r.CandidatesScanned == 1 {
		noun = "listing"
	}
	out.FilterSummary = fmt.Sprintf("Returned %d of %d %s checked.", len(r.Listings), r.CandidatesScanned, noun)
	if len(reasons) == 1 {
		out.FilterSummary += " Filtered out " + reasons[0] + "."
	} else if len(reasons) > 1 {
		out.FilterSummary += fmt.Sprintf(" Filtered out %d (%s).", out.FilteredOut, strings.Join(reasons, ", "))
	}
	if r.CityOnly > 0 {
		out.FilterSummary += fmt.Sprintf(" %d matched by city only and may be outside the radius.", r.CityOnly)
	}
	return out
}

// Keep seller text, identifiers, coordinates and search inputs out of analytics.
func (s SearchOutput) metrics() map[string]any {
	return map[string]any{
		"strict_distance": s.StrictDistance, "city_only": s.CityOnly, "city_excluded": s.CityExcluded,
		"returned": len(s.Listings), "scanned": s.CandidatesScanned, "filtered_out": s.FilteredOut,
		"radius_checked": s.RadiusChecked, "outside_radius": s.OutsideRadius, "unknown_location": s.UnknownLocation,
		"unavailable": s.Unavailable, "price_excluded": s.PriceExcluded, "shipping_excluded": s.ShippingExcluded,
		"relevance_excluded": s.RelevanceExcluded, "stop_reason": s.StopReason, "more_candidates": s.MoreCandidates,
		"search_reused": s.Reused,
	}
}

func searchFailureMetrics(err error, input marketplace.SearchInput) map[string]any {
	props := marketplace.FailureMetrics(err)
	props["strict_distance"] = input.Strict()
	props["origin_resolver"] = input.OriginResolver()
	return props
}
