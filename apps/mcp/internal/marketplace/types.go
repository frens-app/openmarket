package marketplace

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"
)

type Point struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (p Point) Valid() bool {
	return !math.IsNaN(p.Latitude) && !math.IsInf(p.Latitude, 0) && !math.IsNaN(p.Longitude) && !math.IsInf(p.Longitude, 0) && math.Abs(p.Latitude) <= 90 && math.Abs(p.Longitude) <= 180
}

func DistanceKM(a, b Point) float64 {
	rad := math.Pi / 180
	dlat, dlon := (b.Latitude-a.Latitude)*rad, (b.Longitude-a.Longitude)*rad
	h := math.Pow(math.Sin(dlat/2), 2) + math.Cos(a.Latitude*rad)*math.Cos(b.Latitude*rad)*math.Pow(math.Sin(dlon/2), 2)
	return 6371.0088 * 2 * math.Asin(math.Sqrt(math.Min(1, h)))
}

type Origin struct {
	Point
	Name   string `json:"name,omitempty"`
	Source string `json:"source"`
}

type SearchInput struct {
	Query      string   `json:"query" jsonschema:"Product keywords to search for."`
	Location   string   `json:"location,omitempty" jsonschema:"City with state and country, for example San Francisco, California, United States. Searches around the resolved city center. Supply this OR both latitude and longitude."`
	Latitude   *float64 `json:"latitude,omitempty" jsonschema:"Exact search-center latitude. Supply longitude too; omit location."`
	Longitude  *float64 `json:"longitude,omitempty" jsonschema:"Exact search-center longitude. Supply latitude too; omit location."`
	Radius     float64  `json:"radius" jsonschema:"Required search radius greater than zero, up to 500 km or its equivalent in miles."`
	RadiusUnit string   `json:"radius_unit,omitempty" jsonschema:"km or miles. Defaults to km. Distance outputs are always in km."`
	Limit      int      `json:"limit,omitempty" jsonschema:"Maximum returned listings, 1 to 10; default 5. This alpha scans at most the first 24 source candidates, so a short result is not proof that no other nearby listings exist."`
	MinPrice   *float64 `json:"min_price,omitempty" jsonschema:"Minimum price in the local listing currency; no currency conversion."`
	MaxPrice   *float64 `json:"max_price,omitempty" jsonschema:"Maximum price in the local listing currency; zero means free."`
}

func (s *SearchInput) Normalize() error {
	s.Query, s.Location = strings.TrimSpace(s.Query), strings.TrimSpace(s.Location)
	if len(s.Query) == 0 || len(s.Query) > 120 || len(s.Location) > 200 {
		return errors.New("query must be 1–120 bytes; location must be at most 200 bytes")
	}
	if s.Location != "" {
		if s.Latitude != nil || s.Longitude != nil {
			return errors.New("supply location OR latitude and longitude, not both")
		}
	} else if s.Latitude == nil || s.Longitude == nil || !(Point{*s.Latitude, *s.Longitude}).Valid() {
		return errors.New("supply a city in location or a valid latitude/longitude pair")
	}
	if s.RadiusUnit == "" {
		s.RadiusUnit = "km"
	}
	if s.RadiusUnit != "km" && s.RadiusUnit != "miles" {
		return errors.New("radius_unit must be km or miles")
	}
	if math.IsNaN(s.Radius) || math.IsInf(s.Radius, 0) || s.Radius <= 0 || s.RadiusKM() > 500 {
		return errors.New("radius must be greater than zero and at most 500 km (310.68 miles)")
	}
	if s.Limit == 0 {
		s.Limit = 5
	}
	if s.Limit < 1 || s.Limit > 10 {
		return errors.New("limit must be between 1 and 10")
	}
	for _, p := range []*float64{s.MinPrice, s.MaxPrice} {
		if p != nil && (math.IsNaN(*p) || math.IsInf(*p, 0) || *p < 0 || *p > 1e9) {
			return errors.New("prices must be finite nonnegative amounts, at most 1 billion")
		}
	}
	if s.MinPrice != nil && s.MaxPrice != nil && *s.MinPrice > *s.MaxPrice {
		return errors.New("min_price must not exceed max_price")
	}
	return nil
}

func (s SearchInput) RadiusKM() float64 {
	if s.RadiusUnit == "miles" {
		return s.Radius * 1.609344
	}
	return s.Radius
}

type PhotoWarning struct {
	Code              string `json:"code"`
	RetryAfterSeconds int    `json:"retry_after_seconds,omitempty"`
}

type Listing struct {
	ID                    string        `json:"id"`
	URL                   string        `json:"url"`
	Title                 string        `json:"title"`
	Price                 string        `json:"price,omitempty"`
	PriceAmount           *float64      `json:"price_amount,omitempty"`
	Currency              string        `json:"currency,omitempty"`
	City                  string        `json:"city,omitempty"`
	Location              *Point        `json:"approximate_location,omitempty"`
	LocationObservedAt    *time.Time    `json:"location_observed_at,omitempty"`
	DistanceKM            *float64      `json:"distance_km,omitempty"`
	Description           string        `json:"description,omitempty"`
	DescriptionObservedAt *time.Time    `json:"description_observed_at,omitempty"`
	Condition             string        `json:"condition,omitempty"`
	Photos                []string      `json:"photos,omitempty"`
	PhotoWarning          *PhotoWarning `json:"photo_warning,omitempty" jsonschema:"Gallery lookup failed. Any photos are from the listing preview."`
	Availability          string        `json:"availability"`
	DeliveryTypes         []string      `json:"delivery_types,omitempty"`
	ObservedAt            time.Time     `json:"observed_at"`
}

type SearchResult struct {
	// Used for analytics only. Cache hits and coalesced calls return the
	// same public observation as the original search.
	Reused            bool      `json:"-"`
	Origin            Origin    `json:"origin"`
	RadiusKM          float64   `json:"radius_km"`
	Listings          []Listing `json:"listings"`
	CandidatesScanned int       `json:"candidates_scanned"`
	OutsideRadius     int       `json:"outside_radius"`
	UnknownLocation   int       `json:"unknown_location"`
	Unavailable       int       `json:"unavailable"`
	PriceExcluded     int       `json:"price_excluded"`
	ShippingExcluded  int       `json:"shipping_excluded"`
	RelevanceExcluded int       `json:"relevance_excluded"`
	MoreCandidates    bool      `json:"more_candidates"`
	StopReason        string    `json:"stop_reason"`
	Warnings          []string  `json:"warnings"`
	ObservedAt        time.Time `json:"observed_at"`
}

type SourceError struct {
	Code              string
	RetryAfterSeconds int
}

func (e *SourceError) Error() string {
	if e.Code == "upstream_incomplete_results" {
		return e.Code + ": Facebook reported matches but returned an empty page. The number of available listings is unknown."
	}
	return fmt.Sprintf("%s: Facebook did not supply a usable result; retry_after_seconds=%d. This does not mean there are no matching listings.", e.Code, e.RetryAfterSeconds)
}

func ErrorCode(err error) string {
	var e *SourceError
	if errors.As(err, &e) {
		return e.Code
	}
	return "request_failed"
}
