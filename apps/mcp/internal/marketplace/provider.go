package marketplace

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"time"
)

// Providers own marketplace-specific location, auth and retrieval semantics.
// Adding a shipping-oriented source must not inherit Facebook's radius policy.
type Provider interface {
	Search(context.Context, SearchInput) (SearchResult, error)
	GetListing(context.Context, string) (Listing, error)
}

type locationObservation struct {
	Point      *Point
	ObservedAt *time.Time
}

type FacebookProvider struct {
	source    *Facebook
	locations *cache[locationObservation]
	searches  *cache[SearchResult]
}

func NewFacebookProvider(source *Facebook) *FacebookProvider {
	return &FacebookProvider{source: source, locations: newCache[locationObservation](time.Hour, 2048), searches: newCache[SearchResult](30*time.Second, 128)}
}

func (p *FacebookProvider) GetListing(ctx context.Context, id string) (Listing, error) {
	l, err := p.source.Core(ctx, id)
	if err != nil {
		return Listing{}, err
	}
	photos, err := p.source.Photos(ctx, id)
	if err != nil {
		return Listing{}, err
	}
	l.Photos = photos
	return l, nil
}

func (p *FacebookProvider) Search(ctx context.Context, input SearchInput) (SearchResult, error) {
	if err := input.Normalize(); err != nil {
		return SearchResult{}, err
	}
	key, _ := json.Marshal(input)
	return p.searches.get(ctx, string(key), func(ctx context.Context) (SearchResult, error) { return p.search(ctx, input) })
}

func (p *FacebookProvider) search(ctx context.Context, input SearchInput) (SearchResult, error) {
	var origin Origin
	if input.Location != "" {
		var err error
		origin, err = p.source.Resolve(ctx, input.Location)
		if err != nil {
			return SearchResult{}, err
		}
	} else {
		origin = Origin{Point: Point{*input.Latitude, *input.Longitude}, Source: "coordinates"}
	}
	page, err := p.source.SearchPage(ctx, input, origin)
	if err != nil {
		return SearchResult{}, err
	}
	result := SearchResult{Origin: origin, RadiusKM: input.RadiusKM(), Listings: []Listing{}, MoreCandidates: page.More, ObservedAt: time.Now().UTC(), Warnings: []string{
		"Radius is enforced against Facebook's published approximate listing coordinates, not exact pickup addresses. Boundary accuracy is unknown.",
		"This alpha scans one source page (at most 24 candidates), not all listings in the area. Product relevance is Facebook's keyword matching.",
		"Search results may be cached for 30 seconds, listing details for 60 seconds, and listing coordinates for one hour. See observation timestamps.",
	}}
	if origin.Source == "city_center" {
		result.Warnings = append(result.Warnings, "The origin is the resolved city center, not your current location. Verify origin.name or supply coordinates.")
	}
	count := len(page.Listings)
	if count > 24 {
		count = 24
		result.MoreCandidates = true
	}
	// Three detail fetches at once; the shared HTTP pacer also bounds requests
	// across different searches and full-detail calls.
	for start := 0; start < count; start += 3 {
		end := min(start+3, count)
		type observed struct {
			location locationObservation
			err      error
		}
		batch := make([]observed, end-start)
		done := make(chan int, len(batch))
		for i := range batch {
			go func(i int) {
				id := page.Listings[start+i].ID
				batch[i].location, batch[i].err = p.locations.get(ctx, id, func(ctx context.Context) (locationObservation, error) {
					detail, err := p.source.Core(ctx, id)
					if err != nil {
						return locationObservation{}, err
					}
					return locationObservation{detail.Location, detail.LocationObservedAt}, nil
				})
				done <- i
			}(i)
		}
		for range batch {
			<-done
		}
		for i, obs := range batch {
			result.CandidatesScanned++
			if obs.err != nil {
				var sourceErr *SourceError
				if errors.As(obs.err, &sourceErr) && sourceErr.Code == "listing_unavailable" {
					result.Unavailable++
					continue
				}
				return SearchResult{}, obs.err
			}
			l := page.Listings[start+i]
			if l.Availability != "available" && l.Availability != "unknown" {
				result.Unavailable++
				continue
			}
			if obs.location.Point == nil {
				result.UnknownLocation++
				continue
			}
			distance := DistanceKM(origin.Point, *obs.location.Point)
			if distance > result.RadiusKM {
				result.OutsideRadius++
				continue
			}
			if (input.MinPrice != nil || input.MaxPrice != nil) && (l.PriceAmount == nil || (input.MinPrice != nil && *l.PriceAmount < *input.MinPrice) || (input.MaxPrice != nil && *l.PriceAmount > *input.MaxPrice)) {
				result.PriceExcluded++
				continue
			}
			l.Location, l.LocationObservedAt, l.DistanceKM = obs.location.Point, obs.location.ObservedAt, &distance
			result.Listings = append(result.Listings, l)
		}
		if len(result.Listings) >= input.Limit {
			result.MoreCandidates = result.MoreCandidates || end < count
			result.StopReason = "limit_reached"
			break
		}
	}
	sort.SliceStable(result.Listings, func(i, j int) bool { return *result.Listings[i].DistanceKM < *result.Listings[j].DistanceKM })
	if len(result.Listings) > input.Limit {
		result.Listings = result.Listings[:input.Limit]
		result.MoreCandidates = true
	}
	if result.StopReason == "" {
		if result.MoreCandidates {
			result.StopReason = "source_page_limit"
		} else {
			result.StopReason = "source_exhausted"
		}
	}
	return result, nil
}
