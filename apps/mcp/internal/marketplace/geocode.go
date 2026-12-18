package marketplace

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

var streetStart = regexp.MustCompile(`^[0-9]+[a-zA-Z]?([-][0-9]+)?[[:space:]]+[^,]+`)
var zipEnd = regexp.MustCompile(`\b[0-9]{5}(-[0-9]{4})?$`)

func censusClient() *http.Client {
	return &http.Client{
		Timeout:       6 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// Only user-supplied addresses are geocoded. Never include a URL, street,
// or raw response in errors, logs, or the returned label.
func geocodeUS(ctx context.Context, client *http.Client, address string) (Origin, error) {
	if i := strings.LastIndex(address, ","); i >= 0 && isUS(address[i+1:]) {
		address = strings.TrimSpace(address[:i])
	}
	zip := zipEnd.FindString(address)
	head := strings.ToUpper(strings.TrimRight(strings.TrimSuffix(address, zip), ", "))
	state, matched := "", 0
	for abbr, name := range usStates {
		for _, s := range []string{abbr, name} {
			s = strings.ToUpper(s)
			if len(s) > matched && (strings.HasSuffix(head, " "+s) || strings.HasSuffix(head, ","+s)) {
				state, matched = abbr, len(s)
			}
		}
	}
	if state == "" && zip == "" {
		return Origin{}, errors.New("invalid_address: include a US state or ZIP code, or supply coordinates")
	}
	params := url.Values{"address": {address}, "benchmark": {"Public_AR_Current"}, "format": {"json"}}
	const endpoint = "https://geocoding.geo.census.gov/geocoder/locations/onelineaddress?"
	unavailable := errors.New("geocoder_unavailable: unable to resolve the address; supply coordinates or try again later")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+params.Encode(), nil)
	if err != nil {
		return Origin{}, unavailable
	}
	resp, err := client.Do(req)
	if err != nil {
		return Origin{}, unavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Origin{}, unavailable
	}
	var data struct {
		Result struct {
			Matches []struct {
				Coords struct{ X, Y *float64 }           `json:"coordinates"`
				Parts  struct{ City, State, Zip string } `json:"addressComponents"`
			} `json:"addressMatches"`
		} `json:"result"`
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil || json.Unmarshal(b, &data) != nil || data.Result.Matches == nil {
		return Origin{}, unavailable
	}
	if len(data.Result.Matches) > 1 {
		return Origin{}, errors.New("ambiguous_address: include the ZIP code or supply coordinates")
	}
	missing := errors.New("address_not_found: verify the US street address and ZIP code or supply coordinates")
	if len(data.Result.Matches) == 0 {
		return Origin{}, missing
	}
	m := data.Result.Matches[0]
	if m.Coords.X == nil || m.Coords.Y == nil || m.Parts.City == "" || m.Parts.State == "" {
		return Origin{}, unavailable
	}
	point := Point{*m.Coords.Y, *m.Coords.X}
	if !point.Valid() || (state != "" && state != m.Parts.State) || (zip != "" && zip[:5] != m.Parts.Zip) {
		return Origin{}, missing
	}
	// Reject a substituted city in a comma-qualified address, even if the
	// geocoder happened to find the street in the same state.
	if _, city, ok := strings.Cut(strings.TrimRight(head[:len(head)-matched], ", "), ","); ok && !strings.EqualFold(strings.TrimSpace(city), m.Parts.City) {
		return Origin{}, missing
	}
	return Origin{point, m.Parts.City + ", " + m.Parts.State, "address"}, nil
}

// Some neighborhood records contain just the neighborhood name and a state
// abbreviation in the subtitle. Validate the requested parent city locally.
func matchPlace(parts []string, name, subtitle string, point Point) (Origin, bool) {
	kind, _, _ := strings.Cut(subtitle, " ·")
	if kind == "City" {
		return Origin{point, name, "city_center"}, matchesCity(parts, strings.Join(cityParts(name), ","))
	}
	first, _, _ := strings.Cut(name, ",")
	if !strings.EqualFold(strings.TrimSpace(parts[0]), strings.TrimSpace(first)) {
		return Origin{}, false
	}
	if kind == "Neighborhood" || kind == "Subcity" || kind == "Sub-city" {
		if matchesCity(parts, strings.Join(cityParts(name), ",")) {
			return Origin{point, name, "neighborhood_center"}, true
		}
	}
	if len(parts) < 2 || len(parts) > 4 || (len(parts) == 4 && !isUS(parts[3])) {
		return Origin{}, false
	}
	label, abbr, ok := strings.Cut(kind, ",")
	state := stateCode(abbr)
	if !ok || !strings.EqualFold(strings.TrimSpace(label), first) || state == "" || (len(parts) >= 3 && stateCode(parts[2]) != state) {
		return Origin{}, false
	}
	city := strings.TrimSpace(parts[1])
	if !nearPlace(boxes(city, state), point, 0.001) {
		return Origin{}, false
	}
	return Origin{point, first + ", " + city + ", " + state, "neighborhood_center"}, true
}
