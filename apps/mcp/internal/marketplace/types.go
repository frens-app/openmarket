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
	StrictDistance *bool    `json:"strict_distance,omitempty" jsonschema:"Default true: require a published listing point inside the radius. Set false for faster browsing with approximate city-level matches and no extra detail lookups."`
	Address        string   `json:"address,omitempty" jsonschema:"US street address including city and state or ZIP. Sent to the US Census geocoder. Supply only one of address, location, or a coordinate pair."`
	Query          string   `json:"query" jsonschema:"Product keywords to search for."`
	Location       string   `json:"location,omitempty" jsonschema:"Include the state for US cities (San Francisco, CA) to allow offline lookup. For neighborhoods include city and region (Inner Sunset, San Francisco, CA). For streets use address instead."`
	Latitude       *float64 `json:"latitude,omitempty" jsonschema:"Exact search-center latitude. Supply longitude too; omit location."`
	Longitude      *float64 `json:"longitude,omitempty" jsonschema:"Exact search-center longitude. Supply latitude too; omit location."`
	Radius         float64  `json:"radius" jsonschema:"Required search radius greater than zero, up to 500 km or its equivalent in miles."`
	RadiusUnit     string   `json:"radius_unit,omitempty" jsonschema:"km or miles. Defaults to km. distance_estimate uses this unit and distance_km stays in km."`
	Limit          int      `json:"limit,omitempty" jsonschema:"Maximum returned listings, 1 to 10; default 5. This alpha scans at most the first 24 source candidates, so a short result is not proof that no other nearby listings exist."`
	MinPrice       *float64 `json:"min_price,omitempty" jsonschema:"Minimum price in the local listing currency; no currency conversion."`
	MaxPrice       *float64 `json:"max_price,omitempty" jsonschema:"Maximum price in the local listing currency; zero means free."`
}

func (s *SearchInput) Normalize() error {
	s.Query, s.Location, s.Address = strings.TrimSpace(s.Query), strings.TrimSpace(s.Location), strings.TrimSpace(s.Address)
	if s.StrictDistance == nil {
		s.StrictDistance = new(true)
	}
	if len(s.Query) == 0 || len(s.Query) > 120 || len(s.Location) > 200 {
		return errors.New("query must be 1–120 bytes; location must be at most 200 bytes")
	}
	if s.Location != "" || s.Address != "" {
		if s.Latitude != nil || s.Longitude != nil || (s.Address != "" && s.Location != "") {
			return errors.New("supply exactly one of location, address or a coordinate pair")
		}
		if s.Address != "" && (len(s.Address) > 200 || !streetStart.MatchString(s.Address)) {
			return errors.New("supply a US street address with a house number and city/state or ZIP, or use coordinates")
		}
		if streetStart.MatchString(s.Location) {
			return errors.New("use the address field for US street addresses, or supply coordinates")
		}
	} else if s.Latitude == nil || s.Longitude == nil || !(Point{*s.Latitude, *s.Longitude}).Valid() {
		return errors.New("supply a city, neighborhood, US address or a valid latitude/longitude pair")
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

func (s SearchInput) Strict() bool { return s.StrictDistance == nil || *s.StrictDistance }

// Use unrounded great-circle distances for filtering and sorting.
func (l *Listing) SetDistance(km float64, unit string) {
	l.DistanceKM = &km
	display := km
	if unit == "miles" {
		display /= 1.609344
	}
	if display < 0.1 {
		l.DistanceEstimate = "<0.1 " + unit
		return
	}
	rounded := math.Round(display*10) / 10
	if rounded == 1 && unit == "miles" {
		unit = "mile"
	}
	l.DistanceEstimate = fmt.Sprintf("%g %s", rounded, unit)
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
	LocationBasis         string        `json:"location_basis,omitempty" jsonschema:"coordinates for a published approximate point, city for an unverified city-level match."`
	DistanceEstimate      string        `json:"distance_estimate,omitempty" jsonschema:"Estimated straight-line distance from the requested origin to the published point, not travel distance."`
	DistanceKM            *float64      `json:"distance_km,omitempty"`
	Description           string        `json:"description,omitempty"`
	DescriptionObservedAt *time.Time    `json:"description_observed_at,omitempty"`
	Condition             string        `json:"condition,omitempty"`
	SellerRating          *float64      `json:"seller_rating,omitempty" jsonschema:"Public seller rating out of 5. Only returned by get_listing with a positive seller_rating_count."`
	SellerRatingCount     *int          `json:"seller_rating_count,omitempty" jsonschema:"Public number of seller ratings from get_listing, excluding buyer ratings. Missing means unknown."`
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
	CityOnly          int       `json:"city_only" jsonschema:"Returned listings matched by city only. Their individual distances are unknown."`
	CityExcluded      int       `json:"city_excluded" jsonschema:"Excluded using city geography without checking listing coordinates."`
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
