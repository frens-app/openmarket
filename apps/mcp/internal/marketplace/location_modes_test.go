package marketplace

import (
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestFastDistanceAndStrictCacheIsolation(t *testing.T) {
	var pages, details atomic.Int32
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		var data object
		switch r.FormValue("fb_api_req_friendly_name") {
		case "CometMarketplaceSearchContentPaginationQuery":
			pages.Add(1)
			var edges []object
			for i, city := range []string{"San Francisco, CA", "Oakland, California", "San Jose, CA", "San Francisco, CA", "", "", "San Jose, CA", "San Francisco, CA"} {
				card := fixtureListing(string(rune('1'+i)), nil)
				card["location_text"] = object{"text": city}
				switch i {
				case 3:
					card["location"] = Point{36, -122}
				case 5:
					card["location"] = Point{37.80, -122.42}
				case 7:
					card["is_sold"] = true
				}
				edges = append(edges, object{"node": object{"listing": card}})
			}
			data = object{"marketplace_search": object{"feed_units": object{"edges": edges, "page_info": object{"has_next_page": false}}}}
		case "MarketplacePDPContainerQuery":
			details.Add(1)
			data = object{"viewer": object{"marketplace_product_details_page": object{"target": nil}}}
		default:
			t.Error("unexpected request")
		}
		json.NewEncoder(w).Encode(object{"data": data})
	})
	now := time.Now()
	p.rememberLocation(Listing{ID: "7", Location: &Point{37.78, -122.42}, LocationObservedAt: &now})
	in := SearchInput{Query: "desk", StrictDistance: new(false), Latitude: ptr(37.7793), Longitude: ptr(-122.419), Radius: 25, RadiusUnit: "miles", Limit: 10}
	r, err := p.Search(t.Context(), in)
	if err != nil || r.CandidatesScanned != 8 || len(r.Listings) != 4 || r.CityOnly != 2 || r.CityExcluded != 1 || r.UnknownLocation != 1 || r.OutsideRadius != 1 || r.Unavailable != 1 || details.Load() != 0 {
		t.Fatalf("unexpected fast response: %+v %v details %d", r, err, details.Load())
	}
	for i, id := range []string{"7", "6", "1", "2"} {
		l := r.Listings[i]
		if l.ID != id {
			t.Fatalf("unexpected order: %+v", r.Listings)
		}
		if i < 2 {
			if l.LocationBasis != "coordinates" || l.DistanceKM == nil || !strings.HasSuffix(l.DistanceEstimate, " miles") {
				t.Fatal(l)
			}
		} else if l.LocationBasis != "city" || l.DistanceEstimate != "" || l.DistanceKM != nil || l.Location != nil {
			t.Fatal(l)
		}
	}
	in.Limit = 1
	limited, err := p.Search(t.Context(), in)
	if err != nil || len(limited.Listings) != 1 || limited.Listings[0].DistanceKM == nil || limited.CityOnly != 0 || details.Load() != 0 {
		t.Fatal("expected a point ahead of an earlier city-only match", limited, err)
	}
	in.Limit = 10
	in.StrictDistance = nil
	r, err = p.Search(t.Context(), in)
	if err != nil || r.Reused || r.CityOnly != 0 || len(r.Listings) != 2 || details.Load() != 4 || pages.Load() != 3 {
		t.Fatalf("strict result: %+v %v", r, err)
	}
	in.StrictDistance = new(true)
	if cached, err := p.Search(t.Context(), in); err != nil || !cached.Reused {
		t.Fatal("explicit and default strict must share a result")
	}
}

func TestLocalCityIndex(t *testing.T) {
	for key := range centerIndex() {
		city, ok := localCity(key)
		if !ok || !city.Valid() || !nearPlace(placeIndex()[key], city.Point, 0.001) {
			t.Fatalf("invalid or unresolved USGS place %q", key)
		}
	}
}

func TestLocalCitySearch(t *testing.T) {
	var requests atomic.Int32
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.FormValue("fb_api_req_friendly_name") != "CometMarketplaceSearchContentPaginationQuery" {
			t.Error("expected only the listing page")
		}
		var vars object
		if err := json.Unmarshal([]byte(r.FormValue("variables")), &vars); err != nil {
			t.Error(err)
		}
		params, _ := get(vars, "params", "browse_request_params").(object)
		if params["filter_location_latitude"] != 37.775 || params["filter_location_longitude"] != -122.419444 {
			t.Error("missing resolved coordinates")
		}
		card := fixtureListing("42", nil)
		card["location"] = Point{37.776, -122.419}
		page := object{"edges": []object{{"node": object{"listing": card}}}, "page_info": object{"has_next_page": false}}
		json.NewEncoder(w).Encode(object{"data": object{"marketplace_search": object{"feed_units": page}}})
	})
	in := SearchInput{Query: "desk", Location: "San Francisco, CA", Radius: 25, RadiusUnit: "miles", StrictDistance: new(false)}
	for i, city := range []string{"San Francisco, CA", "san francisco, California, United States", "San Francisco, ca, USA"} {
		in.Location = city
		res, err := p.Search(t.Context(), in)
		if err != nil || in.OriginResolver() != "usgs" || res.Origin.Name != "San Francisco, California" || res.Origin.Source != "city_center" ||
			len(res.Listings) != 1 || res.Reused != (i > 0) || requests.Load() != 1 {
			t.Fatalf("expected one page across equivalent cities: %v %+v", err, res)
		}
	}
	in.StrictDistance = new(true)
	res, err := p.Search(t.Context(), in)
	if err != nil || len(res.Listings) != 1 || res.Listings[0].DistanceKM == nil || *res.Listings[0].DistanceKM > 0.15 || requests.Load() != 2 {
		t.Fatalf("expected strict distance from local origin: %v %+v", err, res)
	}
	for _, name := range []string{"San Francisco", "San Francisco, CA, Canada", "Paris, France", "Inner Sunset, San Francisco, CA", "San Francisco, TX"} {
		in.Location = name
		if in.OriginResolver() != "facebook" {
			t.Errorf("should keep remote resolution for %q", name)
		}
	}
}

func TestRemoteOriginLeavesGapAfterSlowResponse(t *testing.T) {
	const gap = 35 * time.Millisecond
	var finished atomic.Int64
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.FormValue("fb_api_req_friendly_name") {
		case "MarketplaceCometLocationSearchQuery":
			time.Sleep(2 * gap)
			finished.Store(time.Now().UnixNano())
			city := object{"subtitle": "City", "single_line_address": "Paris, France", "location": Point{48.855, 2.349}}
			json.NewEncoder(w).Encode(object{"data": object{"city_street_search": object{"street_results": object{"edges": []object{{"node": city}}}}}})
		case "CometMarketplaceSearchContentPaginationQuery":
			if finished.Load() == 0 || time.Since(time.Unix(0, finished.Load())) < gap {
				io.WriteString(w, `{"errors":[{"code":1675004}]}`)
				return
			}
			io.WriteString(w, `{"data":{"marketplace_search":{"feed_units":{"edges":[],"page_info":{"has_next_page":false}}}}}`)
		default:
			t.Error("unexpected operation")
		}
	})
	p.source.config.RequestInterval = gap
	if _, err := p.Search(t.Context(), SearchInput{Query: "desk", Location: "Paris, France", Radius: 2}); err != nil {
		t.Fatal(err)
	}
}

func TestResolveNeighborhood(t *testing.T) {
	var calls atomic.Int32
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if !strings.Contains(r.FormValue("variables"), "Inner Sunset, San Francisco, California") {
			t.Error("missing qualified neighborhood")
		}
		node := object{"subtitle": "Inner Sunset, CA · 12,149 people checked in here", "single_line_address": "Inner Sunset", "location": Point{37.76, -122.47}}
		ob := object{"edges": []object{{"node": node}}}
		json.NewEncoder(w).Encode(object{"data": object{"city_street_search": object{"street_results": ob}}})
	})
	o, err := p.source.Resolve(t.Context(), "Inner Sunset, San Francisco, CA")
	if err != nil || o.Source != "neighborhood_center" || o.Point != (Point{37.76, -122.47}) || calls.Load() != 1 {
		t.Fatal(o, err)
	}
	if got, ok := matchPlace(cityParts("Inner Sunset, San Francisco"), "Inner Sunset", "Inner Sunset, CA", o.Point); !ok || got != o {
		t.Error("expected state from the neighborhood subtitle", got)
	}
	for _, place := range []string{"Inner Sunset, Oakland", "Inner Sunset, Oakland, CA", "Inner Sunset, San Francisco, TX", "Outer Sunset, San Francisco, CA", "Inner Sunset, San Francisco, CA, Canada"} {
		if _, ok := matchPlace(cityParts(place), "Inner Sunset", "Inner Sunset, CA", o.Point); ok {
			t.Error("wrong neighborhood", place)
		}
	}
	if _, ok := matchPlace(cityParts("Mission, San Francisco, CA"), "Mission, San Francisco, CA", "Neighborhood", o.Point); !ok {
		t.Error("standard neighborhood not found")
	}
}

type geocoderFunc func(*http.Request) (*http.Response, error)

func (f geocoderFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestUSAddressSearch(t *testing.T) {
	const address = "1 Dr Carlton B Goodlett Pl, San Francisco, CA 94102"
	in := SearchInput{Query: "book", Address: address, Radius: 3}
	p := fixtureProvider(t, func(w http.ResponseWriter, r *http.Request) {
		if r.FormValue("fb_api_req_friendly_name") != "CometMarketplaceSearchContentPaginationQuery" {
			t.Error("unexpected lookup")
		}
		raw := r.FormValue("variables")
		if strings.Contains(raw, "Goodlett") || !strings.Contains(raw, "37.7785") || !strings.Contains(raw, "-122.4183") {
			t.Error("expected coordinates only")
		}
		io.WriteString(w, `{"data":{"marketplace_search":{"feed_units":{"edges":[],"page_info":{"has_next_page":false}}}}}`)
	})
	const match = `{"coordinates":{"x":-122.4183,"y":37.7785},"addressComponents":{"city":"SAN FRANCISCO","state":"CA","zip":"94102"}}`
	response := "[" + match + "]"
	p.geocoder.Transport = geocoderFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "geocoding.geo.census.gov" || r.URL.Query().Get("address") != address || strings.Contains(r.URL.RawQuery, "book") {
			t.Fatal("wrong address request")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"result":{"addressMatches":` + response + `}}`))}, nil
	})
	res, err := p.Search(t.Context(), in)
	if err != nil || res.Origin.Source != "address" || res.Origin.Point != (Point{37.7785, -122.4183}) || strings.Contains(res.Origin.Name, "Goodlett") {
		t.Fatal(res, err)
	}
	for _, body := range []string{"[]", "[" + match + "," + match + "]", "[{}]", strings.Replace("["+match+"]", "SAN FRANCISCO", "OAKLAND", 1), strings.Replace("["+match+"]", "94102", "94120", 1)} {
		response = body
		if _, err := geocodeUS(t.Context(), p.geocoder, address); err == nil || strings.Contains(err.Error(), "Goodlett") {
			t.Fatal("accepted or exposed bad match", err)
		}
	}
	for _, invalid := range []SearchInput{{Location: address}, {Location: "Paris", Address: address}, {Latitude: ptr(0), Address: address}, {Address: "no house number"}} {
		invalid.Query = "desk"
		invalid.Radius = 3
		if invalid.Normalize() == nil {
			t.Fatal("accepted invalid origin", invalid)
		}
	}
}

func TestCityBoundsAndUnits(t *testing.T) {
	origin := Origin{Point{37.7793, -122.419}, "San Francisco, California", "city_center"}
	for _, tc := range []struct {
		city        string
		known, near bool
	}{
		{"San Francisco", true, true}, {"Oakland, CA", true, true}, {"San Jose, CA", true, false},
		{"San Francisco, TX", false, false}, {"Portland, OR", true, false}, {"Missing", false, false},
	} {
		known, near := cityOverlap(tc.city, origin, 25*1.609344)
		if known != tc.known || near != tc.near {
			t.Errorf("%s known %t near %t", tc.city, known, near)
		}
	}
	if d := (box{1790000, -10000, 1800000, 10000}).nearest(Point{0, -179.5}); math.Abs(d-55.5975) > .01 {
		t.Error(d)
	}
	for _, tc := range []struct {
		km            float64
		unit, display string
	}{{11.2654, "miles", "7 miles"}, {6, "km", "6 km"}, {1.609344, "miles", "1 mile"}, {.01, "km", "<0.1 km"}} {
		l := Listing{}
		l.SetDistance(tc.km, tc.unit)
		if l.DistanceEstimate != tc.display || *l.DistanceKM != tc.km {
			t.Error(l)
		}
	}
}
