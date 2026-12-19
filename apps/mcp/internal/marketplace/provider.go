package marketplace

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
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
	geocoder  *http.Client
	locations *cache[locationObservation]
	searches  *cache[SearchResult]
}

func NewFacebookProvider(source *Facebook) *FacebookProvider {
	return &FacebookProvider{source: source, geocoder: censusClient(), locations: newCache[locationObservation](time.Hour, 2048), searches: newCache[SearchResult](30*time.Second, 128)}
}

func (p *FacebookProvider) GetListing(ctx context.Context, id string) (Listing, error) {
	l, err := p.source.Core(ctx, id)
	if err != nil {
		return Listing{}, err
	}
	p.rememberLocation(l)
	if l.Location == nil {
		if obs, ok := p.locations.lookup(l.ID); ok {
			l.Location, l.LocationObservedAt = obs.Point, obs.ObservedAt
		}
	}
	photos, err := p.source.Photos(ctx, id)
	if err != nil {
		if ctx.Err() != nil {
			return Listing{}, ctx.Err()
		}
		// Preserve the validated core and its preview. The source still
		// enforces any cooldown and only caches successful gallery reads.
		l.PhotoWarning = &PhotoWarning{Code: ErrorCode(err)}
		var sourceErr *SourceError
		if errors.As(err, &sourceErr) {
			l.PhotoWarning.RetryAfterSeconds = sourceErr.RetryAfterSeconds
		}
		return l, nil
	}
	l.Photos = photos
	return l, nil
}

func (p *FacebookProvider) Search(ctx context.Context, input SearchInput) (SearchResult, error) {
	if err := input.Normalize(); err != nil {
		return SearchResult{}, err
	}
	// Equivalent city spellings should coalesce before any upstream call.
	local, ok := localCity(input.Location)
	if ok {
		input.Location = local.Name
	}
	encoded, _ := json.Marshal(input)
	// Do not retain raw street addresses or queries in cache keys.
	key := sha256.Sum256(encoded)
	reused := true
	result, err := p.searches.get(ctx, string(key[:]), func(ctx context.Context) (SearchResult, error) {
		reused = false
		return p.search(ctx, input, local)
	})
	if err == nil {
		result.Reused = reused
	}
	return result, err
}

func (p *FacebookProvider) search(ctx context.Context, input SearchInput, origin Origin) (SearchResult, error) {
	var err error
	switch {
	case input.Address != "":
		origin, err = geocodeUS(ctx, p.geocoder, input.Address)
	case input.Location != "" && origin.Source == "":
		origin, err = p.source.Resolve(ctx, input.Location)
	case input.Latitude != nil:
		origin = Origin{Point: Point{*input.Latitude, *input.Longitude}, Source: "coordinates"}
	}
	if err != nil {
		return SearchResult{}, err
	}
	input.Address, input.Location = "", ""
	page, err := p.source.SearchPage(ctx, input, origin)
	if err != nil {
		return SearchResult{}, err
	}
	result := SearchResult{Origin: origin, RadiusKM: input.RadiusKM(), Listings: []Listing{}, MoreCandidates: page.More, ObservedAt: time.Now().UTC(), Warnings: []string{
		"Published listing coordinates are approximate. Distance estimates are straight-line distances, not driving distances or exact pickup locations.",
		"This alpha scans one source page (at most 24 candidates), not all listings in the area. Keyword filtering may miss synonyms. See relevance_excluded.",
		"Search results may be cached for 30 seconds, listing details for 60 seconds, and listing coordinates for one hour. See observation timestamps.",
	}}
	switch origin.Source {
	case "city_center", "neighborhood_center":
		result.Warnings = append(result.Warnings, "The origin is the resolved place center. Verify origin.name or supply coordinates.")
	case "address":
		result.Warnings = append(result.Warnings, "The US Census geocoder estimates the origin from a street address range. Verify the resolved city or supply coordinates.")
	}
	if !input.Strict() {
		result.Warnings = append(result.Warnings, "Fast search uses US city extents or a matching place label when no listing point is available. City-only results may be outside the radius. Use strict_distance=true to check individual points.")
	}
	count := len(page.Listings)
	if count > 24 {
		count = 24
		result.MoreCandidates = true
	}
	candidates := page.Listings[:count]
	if city := origin.parentCity(); city != "" {
		candidates = cityFirst(candidates, city)
	}
	// Preserve any available points even for items skipped by this search.
	for _, l := range candidates {
		p.rememberLocation(l)
	}
	if !input.Strict() {
		// Prefer verified results even if an unverified city match would
		// otherwise fill the requested limit first. Never fetch a detail.
		var known, remaining []Listing
		for _, l := range candidates {
			if l.Location == nil {
				if obs, ok := p.locations.lookup(l.ID); ok {
					l.Location, l.LocationObservedAt = obs.Point, obs.ObservedAt
				}
			}
			if l.Location != nil {
				known = append(known, l)
			} else {
				remaining = append(remaining, l)
			}
		}
		candidates = append(known, remaining...)
	}
	terms := productTerms(input.Query)
	// Reserve at most one candidate per open result slot. A failed radius
	// check frees the slot for the next pass through the feed.
	for next := 0; next < count; {
		type candidate struct {
			listing  Listing
			location locationObservation
			err      error
		}
		batch := make([]candidate, 0, min(3, input.Limit-len(result.Listings)))
		for next < count && len(batch) < cap(batch) {
			l := candidates[next]
			next++
			result.CandidatesScanned++
			switch {
			case l.Availability != "available" && l.Availability != "unknown":
				result.Unavailable++
			case !matchesPrice(l.PriceAmount, input):
				result.PriceExcluded++
			case shippingOnly(l.DeliveryTypes):
				result.ShippingExcluded++
			case !terms.match(l):
				result.RelevanceExcluded++
			default:
				batch = append(batch, candidate{listing: l})
			}
		}

		var wg sync.WaitGroup
		for i := range batch {
			c := &batch[i]
			if c.listing.Location != nil || !input.Strict() {
				c.location = locationObservation{c.listing.Location, c.listing.LocationObservedAt}
				continue
			}
			wg.Go(func() {
				c.location, c.err = p.location(ctx, c.listing.ID)
			})
		}
		wg.Wait()
		for _, obs := range batch {
			if obs.err != nil {
				var sourceErr *SourceError
				if errors.As(obs.err, &sourceErr) && sourceErr.Code == "listing_unavailable" {
					result.Unavailable++
					continue
				}
				return SearchResult{}, obs.err
			}
			l := obs.listing
			// A radius lookup can reveal a sale after the feed was read.
			// An older cached detail must not override a newer feed card.
			detail, hasDetail := p.source.core.lookup(l.ID)
			if hasDetail && detail.ObservedAt.After(l.ObservedAt) {
				switch detail.Availability {
				case "sold", "pending", "unavailable":
					result.Unavailable++
					continue
				}
			}
			if obs.location.Point != nil {
				distance := DistanceKM(origin.Point, *obs.location.Point)
				if distance > result.RadiusKM {
					result.OutsideRadius++
					continue
				}
				l.Location, l.LocationObservedAt = obs.location.Point, obs.location.ObservedAt
				l.LocationBasis = "coordinates"
				l.SetDistance(distance, input.RadiusUnit)
			} else {
				if input.Strict() {
					result.UnknownLocation++
					continue
				}
				known, nearby := cityOverlap(l.City, origin, result.RadiusKM)
				if !known {
					result.UnknownLocation++
					continue
				}
				if !nearby {
					result.CityExcluded++
					continue
				}
				result.CityOnly++
				l.LocationBasis = "city"
			}
			// Radius checks often fetch the description in the same response.
			// Never turn a feed or coordinate cache hit into a detail request.
			if l.Description == "" && hasDetail && detail.Description != "" {
				l.Description = detail.Description
				l.DescriptionObservedAt = detail.DescriptionObservedAt
			}
			result.Listings = append(result.Listings, l)
		}
		if len(result.Listings) >= input.Limit {
			result.MoreCandidates = result.MoreCandidates || next < count
			result.StopReason = "limit_reached"
			break
		}
	}
	sort.SliceStable(result.Listings, func(i, j int) bool {
		a, b := result.Listings[i].DistanceKM, result.Listings[j].DistanceKM
		return a != nil && (b == nil || *a < *b)
	})
	if result.StopReason == "" {
		if result.MoreCandidates {
			result.StopReason = "source_page_limit"
		} else {
			result.StopReason = "source_exhausted"
		}
	}
	return result, nil
}

// City labels guide lookup order only. Preserve source order in each group
// and keep unlabeled and neighboring cards eligible for the distance check.
func cityFirst(cards []Listing, city string) []Listing {
	city = strings.Join(cityParts(city), ",")
	local := make([]Listing, 0, len(cards))
	var rest []Listing
	for _, card := range cards {
		if matchesCity(cityParts(card.City), city) {
			local = append(local, card)
		} else {
			rest = append(rest, card)
		}
	}
	return append(local, rest...)
}

func (p *FacebookProvider) rememberLocation(l Listing) {
	if l.Location != nil && l.LocationObservedAt != nil {
		p.locations.observe(l.ID, locationObservation{l.Location, l.LocationObservedAt}, *l.LocationObservedAt)
	}
}

func (p *FacebookProvider) location(ctx context.Context, id string) (locationObservation, error) {
	if hit, ok := p.locations.lookup(id); ok {
		return hit, nil
	}
	// Core coalesces simultaneous misses with standalone detail calls.
	detail, err := p.source.Core(ctx, id)
	if err != nil {
		return locationObservation{}, err
	}
	p.rememberLocation(detail)
	return locationObservation{detail.Location, detail.LocationObservedAt}, nil
}
