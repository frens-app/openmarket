package marketplace

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
)

// Distinguish points attached to products from buyLocation, map centers,
// place selectors and unrelated page metadata. Store no listing content.
type cardCoverage struct {
	cards, points, descriptions, cities, distance map[string]bool
	pairs, batchInputs                            int
}

var marketplaceOperation = regexp.MustCompile(`^(?:Comet)?Marketplace[A-Za-z0-9]{1,90}Query$`)

func coverageOf(t *testing.T, data []byte, html bool) cardCoverage {
	t.Helper()
	c := cardCoverage{
		cards: map[string]bool{}, points: map[string]bool{}, descriptions: map[string]bool{},
		cities: map[string]bool{}, distance: map[string]bool{},
	}
	var visit func(any)
	visit = func(v any) {
		switch o := v.(type) {
		case []any:
			for _, child := range o {
				visit(child)
			}
		case object:
			if name := text(o["queryName"]); marketplaceOperation.MatchString(name) && validID(text(o["queryID"])) {
				t.Logf("page operation=%s document=%s", name, text(o["queryID"]))
			}
			if number(o["latitude"]) != nil && number(o["longitude"]) != nil {
				c.pairs++
			}
			for _, k := range []string{"listingIDs", "listingIds", "listing_ids", "targetIds", "targetIDs", "product_item_ids", "marketplace_listing_ids"} {
				if _, ok := o[k]; ok {
					c.batchInputs++
				}
			}
			id := text(o["id"])
			if text(o["__typename"]) == "MarketplaceFeedGeneralListingObject" {
				// The product catalog ID can differ from the Marketplace ID.
				id = text(get(o, "listing", "id"))
			} else if o["marketplace_listing_title"] == nil && o["__isMarketplaceListingRenderable"] == nil {
				id = ""
			}
			if validID(id) {
				c.cards[id] = true
				if text(get(o, "location", "reverse_geocode", "city_page", "display_name")) != "" || text(get(o, "location_text", "text")) != "" {
					c.cities[id] = true
				}
				for _, field := range []string{"redacted_description", "description", "listing_description", "marketplace_listing_description"} {
					if text(o[field]) != "" || text(get(o, field, "text")) != "" {
						c.descriptions[id] = true
					}
				}
				for _, source := range []any{o, o["location"], o["coordinates"], o["map_location"], o["data"], o["listing"]} {
					m, _ := source.(object)
					if number(m["latitude"]) != nil && number(m["longitude"]) != nil || number(m["lat"]) != nil && number(m["lng"]) != nil {
						c.points[id] = true
					}
					for _, k := range []string{"distance", "distance_in_meters", "distance_meters", "distance_in_km", "distance_text"} {
						if m[k] != nil {
							c.distance[id] = true
						}
					}
				}
			}
			for _, child := range o {
				visit(child)
			}
		}
	}
	if html {
		// Read preloaded payloads and JSON-LD separately from the rendered text.
		markers := regexp.MustCompile(`"expectedPreloaders":\s*|\["RelayPrefetchedStreamCache","next"|(?i:<script[^>]+type="application/ld\+json"[^>]*>)`)
		for _, span := range markers.FindAllIndex(data, -1) {
			start := span[1]
			if data[span[0]] == '[' {
				start = span[0]
			}
			var val any
			if err := json.NewDecoder(bytes.NewReader(data[start:])).Decode(&val); err != nil {
				t.Fatal("unreadable embedded payload")
			}
			visit(val)
		}
	} else {
		d := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(bytes.TrimSpace(data), []byte("for (;;);"))))
		for {
			var frame object
			err := d.Decode(&frame)
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal("invalid GraphQL frame")
			}
			if frame["error"] != nil || len(array(frame["errors"])) != 0 {
				for _, value := range array(frame["errors"]) {
					e, _ := value.(object)
					if code := number(e["code"]); code != nil {
						t.Logf("upstream code=%.0f", *code)
					}
				}
				t.Fatal("source error or invalid response")
			}
			visit(frame)
		}
	}
	names := regexp.MustCompile(`\b[A-Za-z0-9]*Marketplace[A-Za-z0-9]*Query\b`).FindAllString(string(data), -1)
	slices.Sort(names)
	t.Logf("cards=%d point=%d description=%d city=%d distance=%d all_pairs=%d multi_id_keys=%d query_names=%s", len(c.cards), len(c.points), len(c.descriptions), len(c.cities), len(c.distance), c.pairs, c.batchInputs, strings.Join(slices.Compact(names), ","))
	// Cross-check keys across the entire response, including sections outside
	// Relay payloads. Counts alone do not attribute a field to a listing.
	counts := map[string]int{}
	keys := regexp.MustCompile(`(?i)"(lat|lng|[a-z_]{0,40}(?:latitude|longitude|distance|geopoint|coordinates|description|listing_?ids|target_?ids|product_item_ids)[a-z_]{0,40})"\s*:`)
	for _, match := range keys.FindAllSubmatch(data, -1) {
		counts[string(match[1])]++
	}
	var fields []string
	for key, count := range counts {
		fields = append(fields, fmt.Sprintf("%s=%d", key, count))
	}
	slices.Sort(fields)
	t.Logf("whole response fields: %s", strings.Join(fields, ","))
	return c
}

func TestPageCoverage(t *testing.T) {
	c := coverageOf(t, []byte(`"expectedPreloaders":[{"variables":{"buyLocation":{"latitude":1,"longitude":2}}}]
["RelayPrefetchedStreamCache","next",[],["fixture",{"data":[{"id":"1","marketplace_listing_title":"Desk","location":{"latitude":3,"longitude":4}},{"id":"2","marketplace_listing_title":"Chair","redacted_description":{"text":"Oak"}}]}]]`), true)
	if len(c.cards) != 2 || len(c.points) != 1 || !c.points["1"] || len(c.descriptions) != 1 || !c.descriptions["2"] || c.pairs != 2 {
		t.Fatal("misattributed field")
	}
}

// Start with our existing public, signed-out search and Browse variable
// sets. Adapt only the inputs observed on the other two public surfaces.
type feedOperation struct {
	Document  string `json:"doc_id"`
	Operation string
	Variables object
}

func feedComparisons(t *testing.T) []feedOperation {
	t.Helper()
	read := func(name string) feedOperation {
		raw, err := os.ReadFile("../../../../tools/probe/anonymous_graphql/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var op feedOperation
		if err := json.Unmarshal(raw, &op); err != nil {
			t.Fatal(err)
		}
		return op
	}
	search, browse, firstBrowse := read("search"), read("browse"), read("browse")
	if search.Operation != "CometMarketplaceSearchContentPaginationQuery" || browse.Operation != "MarketplaceCometBrowseFeedLightPaginationQuery" {
		t.Fatal("unexpected saved operations")
	}
	search.Operation, search.Document = "CometMarketplaceSearchContentContainerQuery", "29067770479589887"
	v := search.Variables
	v["buyLocation"], v["contextual_data"] = browse.Variables["buyLocation"], nil
	v["savedSearchID"], v["savedSearchQuery"] = nil, "desk"
	v["shouldDeferNonCritical"], v["shouldIncludePopularSearches"] = false, true
	v["topicPageParams"] = object{"location_id": "sanfrancisco", "url": nil}
	get(v, "params", "bqf").(object)["callsite"] = "COMMERCE_MKTPLACE_SEO_USERS"
	get(v, "params", "custom_request_params").(object)["job_filters"] = nil
	get(v, "params", "browse_request_params").(object)["filter_radius_km"] = 5
	firstBrowse.Operation, firstBrowse.Document = "MarketplaceCometBrowseFeedLightContainerQuery", "28969242982750426"
	v = firstBrowse.Variables
	for _, k := range []string{"includePDPRelevantListings", "pdpListingId", "refinement"} {
		delete(v, k)
	}
	v["shouldFetchRecentSearches"], v["shouldFetchShopYourStyle"] = false, false
	v["__relay_internal__pv__MarketplacePDPShouldShowLowerPriceItemsrelayprovider"] = false
	legacy := feedOperation{Operation: search.Operation, Document: "7111939778879383", Variables: object{"count": 24, "params": object{
		"bqf": object{"query": "desk", "callsite": "COMMERCE_MKTPLACE_WWW"},
		"browse_request_params": object{
			"commerce_enable_local_pickup": true, "commerce_enable_shipping": true,
			"commerce_search_and_rp_available": true, "commerce_search_and_rp_ctime_days": nil,
			"filter_location_latitude": 37.7793, "filter_location_longitude": -122.419,
			"filter_radius_km": 5, "filter_price_lower_bound": 0, "filter_price_upper_bound": 214748364700,
		},
		"custom_request_params": object{"surface": "SEARCH", "search_vertical": "C2C"}}}}
	return []feedOperation{browse, search, firstBrowse, legacy}
}

// Four distinct GraphQL reads. Stop on the first error. No HTML, proxy,
// authentication, retries, custom GraphQL documents or rejected batches.
func TestPageProbe(t *testing.T) {
	if os.Getenv("MCP_PAGE_PROBE") != "direct" {
		t.Skip("opt-in multi-listing coverage probe")
	}
	ops := feedComparisons(t)
	startLiveProbe(t)
	f := NewFacebook(DefaultFacebookConfig(), quietLogger())
	tr := meteredDirectTransport(f)
	defer tr.CloseIdleConnections()
	m := &operationMeter{windowTransport: &windowTransport{tr: tr}}
	f.client.Transport = m
	for i, op := range ops {
		if i > 0 {
			time.Sleep(probeGap)
		}
		t.Logf("operation=%s document=%s", op.Operation, op.Document)
		before, start := f.proxyBytes.Load(), time.Now()
		_, err := f.graph(t.Context(), op.Operation, op.Document, op.Variables)
		// Browse streams incremental records with paths unsupported by the
		// production detail merger. coverageOf checks every frame for errors.
		if err != nil && ErrorCode(err) != "upstream_invalid_response" {
			t.Fatal(err)
		}
		data := m.report(t, op.Operation, f, before, start)
		c := coverageOf(t, data, false)
		if len(c.cards) == 0 {
			t.Fatal("no readable cards, stopping")
		}
	}
}
