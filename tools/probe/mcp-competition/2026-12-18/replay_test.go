// Run only via replay.py as an overlay in the marketplace package.
// Every outgoing HTTP request is intercepted. No network or credentials.
package marketplace

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/andybalholm/brotli"
)

type recordedTransport func(*http.Request) []byte

func (rt recordedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	defer req.Body.Close()
	body := rt(req)
	return &http.Response{StatusCode: 200, Body: io.NopCloser(bytes.NewReader(body)), Header: http.Header{}}, nil
}

func recordedSource(rt recordedTransport) *Facebook {
	cfg := DefaultFacebookConfig()
	cfg.RequestInterval = 0
	f := NewFacebook(cfg, quietLogger())
	f.client.Transport = rt
	return f
}

func TestAuditFeeds(t *testing.T) {
	for _, name := range []string{"search_page_ottawa_kayak", "browse_page_ottawa"} {
		raw, err := os.ReadFile(filepath.Join(os.Getenv("AUDIT_FEEDS"), name+".trimmed.html"))
		if err != nil {
			t.Fatal(err)
		}
		c := coverageOf(t, raw, true)
		if len(c.cards) == 0 || c.pairs == 0 || len(c.points) > 0 || len(c.descriptions) > 0 {
			t.Fatalf("unexpected listing coverage in %s", name)
		}
	}
	for _, kind := range []string{"replay", "withheld"} {
		raw, err := os.ReadFile(filepath.Join(os.Getenv("AUDIT_FEEDS"), "search_"+kind+"_ottawa_kayak.json"))
		if err != nil {
			t.Fatal(err)
		}
		f := recordedSource(func(*http.Request) []byte { return raw })
		page, err := f.SearchPage(context.Background(), SearchInput{Query: "kayak", Radius: 5}, Origin{Point: Point{45.42, -75.69}})
		var record object
		if e := json.Unmarshal(raw, &record); e != nil {
			t.Fatal(e)
		}
		var counts struct {
			C2C struct{ IT int }
			B2C struct{ IT int }
		}
		if e := json.Unmarshal([]byte(text(get(record, "data", "marketplace_search", "feed_units", "page_info", "end_cursor"))), &counts); e != nil {
			t.Fatal(e)
		}
		t.Logf("feed=%s c2c=%d b2c=%d", kind, counts.C2C.IT, counts.B2C.IT)
		if kind == "replay" {
			for _, level := range []int{4, 6} {
				var gz, br bytes.Buffer
				z, err := gzip.NewWriterLevel(&gz, level)
				if err != nil {
					t.Fatal(err)
				}
				for _, w := range []io.WriteCloser{z, brotli.NewWriterLevel(&br, level)} {
					if _, err := w.Write(raw); err != nil {
						t.Fatal(err)
					}
					if err := w.Close(); err != nil {
						t.Fatal(err)
					}
				}
				t.Logf("offline feed bytes raw=%d level=%d gzip=%d brotli=%d", len(raw), level, gz.Len(), br.Len())
			}
		}
		if kind == "withheld" {
			if ErrorCode(err) != "upstream_incomplete_results" {
				t.Fatalf("expected incomplete feed error, got %v", err)
			}
			t.Logf("provider error=%v", err)
			continue
		}
		if err != nil || len(page.Listings) != 15 {
			t.Fatalf("expected 15 listings, got %d error=%v", len(page.Listings), err)
		}
		pts, desc, city, matched := 0, 0, 0, 0
		for _, l := range page.Listings {
			if l.Location != nil {
				pts++
			}
			if l.Description != "" {
				desc++
			}
			if l.City != "" {
				city++
			}
			if productTerms("kayak").match(l) {
				matched++
			}
		}
		t.Logf("feed=%s rows=%d more=%t points=%d descriptions=%d city=%d keyword_pass=%d error=%v", kind, len(page.Listings), page.More, pts, desc, city, matched, err)
	}
}

func TestAuditRadius(t *testing.T) {
	raw, err := os.ReadFile(os.Getenv("AUDIT_POINTS"))
	if os.IsNotExist(err) {
		t.Skip("private results unavailable")
	}
	if err != nil {
		t.Fatal(err)
	}
	var rows struct {
		Origin, SearchCenter Point
		Listings             []struct {
			ID, Title, Availability string
			DeliveryTypes           []string
			LocationCoords          *Point
		}
	}
	if err = json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows.Listings) != 14 {
		t.Fatal("expected the December 3 Aeron sample")
	}
	// Rank only from city text on the original cards, never from the detail points.
	var results struct {
		Runs []struct {
			Result struct{ Content []struct{ Text string } }
		}
	}
	cards, err := os.ReadFile(filepath.Join(filepath.Dir(os.Getenv("AUDIT_POINTS")), "secondhand-results.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(cards, &results); err != nil {
		t.Fatal(err)
	}
	if len(results.Runs) == 0 || len(results.Runs[0].Result.Content) == 0 {
		t.Fatal("missing original search cards")
	}
	items := regexp.MustCompile(`(?s)📍 ([^\n]+)\n[^📍]*?🆔 ([0-9]+)`).FindAllStringSubmatch(results.Runs[0].Result.Content[0].Text, -1)
	if len(items) != len(rows.Listings) {
		t.Fatal("expected one city label per search card")
	}
	var edges, local, other []any
	details := map[string][]byte{}
	byID := make(map[string]int)
	for i, item := range rows.Listings {
		byID[item.ID] = i
	}
	for _, card := range items {
		index, found := byID[card[2]]
		if !found {
			t.Fatal("no matching detail")
		}
		item := rows.Listings[index]
		delete(byID, card[2])
		if item.LocationCoords == nil || item.Availability != "available" {
			t.Fatal("unexpected fixture")
		}
		row := object{"id": item.ID, "marketplace_listing_title": item.Title, "is_sold": false, "delivery_types": item.DeliveryTypes}
		row["location_text"] = object{"text": card[1]}

		edge := object{"node": object{"listing": row}}
		edges = append(edges, edge)
		if strings.HasPrefix(card[1], "San Francisco,") {
			local = append(local, edge)
		} else {
			other = append(other, edge)
		}
		details[item.ID], err = json.Marshal(object{"data": object{"viewer": object{"marketplace_product_details_page": object{"target": object{"id": item.ID, "marketplace_listing_title": item.Title, "location": item.LocationCoords}}}}})
		if err != nil {
			t.Fatal(err)
		}
	}
	type run struct {
		label string
		limit int
	}
	original := map[run][]string{}
	city := object{"subtitle": "City", "single_line_address": "San Francisco, California", "location": rows.SearchCenter}
	place, err := json.Marshal(object{"data": object{"city_street_search": object{"street_results": object{"edges": []object{{"node": city}}}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, variant := range []struct {
		name string
		rows []any
	}{
		{"source", edges}, {"city_first", append(local, other...)}, {"provider_city", edges},
	} {
		edges := variant.rows
		feed, err := json.Marshal(object{"data": object{"marketplace_search": object{"feed_units": object{"edges": edges, "page_info": object{"has_next_page": false}}}}})
		if err != nil {
			t.Fatal(err)
		}
		for _, center := range []struct {
			label string
			pt    Point
		}{{"competitor_city", rows.SearchCenter}, {"requested_point", rows.Origin}} {
			if variant.name == "provider_city" && center.label != "competitor_city" {
				continue
			}
			for _, limit := range []int{3, 10} {
				var calls atomic.Int32
				f := recordedSource(func(r *http.Request) []byte {
					var v object
					if r.ParseForm() != nil || json.Unmarshal([]byte(r.Form.Get("variables")), &v) != nil {
						return nil
					}
					switch r.Form.Get("fb_api_req_friendly_name") {
					case "MarketplaceCometLocationSearchQuery":
						return place
					case "CometMarketplaceSearchContentPaginationQuery":
						return feed
					}
					calls.Add(1)
					return details[text(v["targetId"])]
				})
				in := SearchInput{Query: "herman miller aeron", Radius: 2, RadiusUnit: "miles", Limit: limit}
				if variant.name == "provider_city" {
					in.Location = "San Francisco, CA"
				} else {
					in.Latitude, in.Longitude = &center.pt.Latitude, &center.pt.Longitude
				}
				res, err := NewFacebookProvider(f).Search(context.Background(), in)
				if err != nil {
					t.Fatal(err)
				}
				for _, l := range res.Listings {
					if l.DistanceKM == nil || *l.DistanceKM > 3.218688 {
						t.Fatal("out-of-radius listing")
					}
				}
				key := run{center.label, limit}
				var ids []string
				for _, l := range res.Listings {
					ids = append(ids, l.ID)
				}
				if variant.name == "source" {
					original[key] = ids
				}
				if variant.name == "provider_city" {
					wantCalls := map[int]int32{3: 3, 10: 14}
					if calls.Load() != wantCalls[limit] || !slices.Equal(ids, original[key]) {
						t.Errorf("unexpected detail count or changed matches for limit %d", limit)
					}
				}
				t.Logf("order=%s center=%s limit=%d scanned=%d details=%d outside=%d kept=%d identical=%t", variant.name, center.label, limit, res.CandidatesScanned, calls.Load(), res.OutsideRadius, len(res.Listings), slices.Equal(ids, original[key]))
			}
		}
	}
}
