package marketplace

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"hash/maphash"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/andybalholm/brotli"
)

type object = map[string]any

// Request shapes come from Openmarket's anonymous iOS clients, not a signed-in
// browser. Keep these configurable because Facebook rotates operation IDs.
type FacebookConfig struct {
	SearchDocumentID, DetailDocumentID, MediaDocumentID, LocationDocumentID string
	RequestInterval                                                         time.Duration
	ProxyURL                                                                *url.URL
}

func DefaultFacebookConfig() FacebookConfig {
	return FacebookConfig{SearchDocumentID: "27212616558440397", DetailDocumentID: "38856723643971385", MediaDocumentID: "10059604367394414", LocationDocumentID: "5585904654783609", RequestInterval: 500 * time.Millisecond}
}

type Facebook struct {
	client                    *http.Client
	endpoint                  string
	config                    FacebookConfig
	logger                    *slog.Logger
	mu                        sync.Mutex
	nextRequest, blockedUntil time.Time
	blockedCode               string
	core                      *cache[Listing]
	media                     *cache[[]string]
	places                    *cache[Origin]
	searchSeed                maphash.Seed
	recentSearchOK            *cache[time.Time]
	proxyBytes                atomic.Int64
}

func NewFacebook(config FacebookConfig, logger *slog.Logger) *Facebook {
	f := &Facebook{
		client:   &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		endpoint: "https://www.facebook.com/api/graphql/", config: config, logger: logger,
		searchSeed: maphash.MakeSeed(), recentSearchOK: newCache[time.Time](10*time.Minute, 128),
		core: newCache[Listing](60*time.Second, 512), media: newCache[[]string](60*time.Second, 256), places: newCache[Origin](24*time.Hour, 256),
	}
	if config.ProxyURL != nil {
		f.client.Transport = proxyTransport(config.ProxyURL, &f.proxyBytes)
	}
	return f
}

// Caller holds f.mu. Recheck the actual deadline after a queued wait too.
func (f *Facebook) cooldownLocked(now time.Time) error {
	if remaining := f.blockedUntil.Sub(now); remaining > 0 {
		return &SourceError{f.blockedCode, int(math.Ceil(remaining.Seconds()))}
	}
	return nil
}

func (f *Facebook) wait(ctx context.Context) error {
	f.mu.Lock()
	now := time.Now()
	if err := f.cooldownLocked(now); err != nil {
		f.mu.Unlock()
		return err
	}
	start := f.nextRequest
	if start.Before(now) {
		start = now
	}
	if start.Sub(now) > max(5*time.Second, f.config.RequestInterval) {
		f.mu.Unlock()
		return &SourceError{"capacity_exceeded", 5}
	}
	f.nextRequest = start.Add(f.config.RequestInterval)
	f.mu.Unlock()
	timer := time.NewTimer(time.Until(start))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cooldownLocked(time.Now())
}

func (f *Facebook) block(code string, seconds int) error {
	if seconds < 60 {
		seconds = 60
	}
	if seconds > 3600 {
		seconds = 3600
	}
	f.mu.Lock()
	until := time.Now().Add(time.Duration(seconds) * time.Second)
	if until.After(f.blockedUntil) {
		f.blockedUntil = until
		f.blockedCode = code
	}
	remaining := int(math.Ceil(time.Until(f.blockedUntil).Seconds()))
	f.mu.Unlock()
	return &SourceError{code, remaining}
}

func (f *Facebook) graph(ctx context.Context, operation, document string, variables object) (root object, err error) {
	started := time.Now()
	statusCode, graphCode := 0, 0
	var cooldown bool
	var searchKey string
	var upstreamRetry int
	var reused atomic.Pointer[bool]
	defer func() {
		code := "ok"
		conn := reused.Load()
		if err != nil {
			code = ErrorCode(err)
			err = &requestFailure{cause: err, operation: operation, status: statusCode, graphCode: graphCode, cooldown: cooldown, reused: conn}
		}
		attrs := []slog.Attr{
			slog.String("operation", operation), slog.String("outcome", code),
			slog.Int("http_status", statusCode), slog.Bool("cooldown_hit", cooldown),
			slog.Int64("duration_ms", time.Since(started).Milliseconds()), slog.Int64("proxy_bytes_total", f.proxyBytes.Load()),
		}
		if graphCode > 0 {
			attrs = append(attrs, slog.Int("graphql_error_code", graphCode))
		}
		if upstreamRetry > 0 {
			attrs = append(attrs, slog.Int("upstream_retry_after_seconds", upstreamRetry))
		}
		if searchKey != "" && statusCode > 0 {
			// Only report whether this same form received a successful
			// GraphQL response recently. Never persist or emit the key.
			previous, found := f.recentSearchOK.lookup(searchKey)
			attrs = append(attrs, slog.Bool("same_search_recently_ok", found))
			if found {
				attrs = append(attrs, slog.Int("prior_success_age_seconds", int(time.Since(previous).Seconds())))
			}
			if err == nil {
				now := time.Now()
				f.recentSearchOK.observe(searchKey, now, now)
			}
		}
		if conn != nil {
			attrs = append(attrs, slog.Bool("connection_reused", *conn))
		}
		f.logger.LogAttrs(ctx, slog.LevelInfo, "facebook_request", attrs...)
	}()
	if err = f.wait(ctx); err != nil {
		cooldown = ErrorCode(err) == "upstream_throttled" || ErrorCode(err) == "upstream_access_denied"
		return nil, err
	}
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(info httptrace.GotConnInfo) {
		// Retain only a boolean, never the underlying connection or peer.
		flag := info.Reused
		reused.Store(&flag)
	}})
	b, err := json.Marshal(variables)
	if err != nil {
		return nil, err
	}
	form := url.Values{"__user": {"0"}, "av": {"0"}, "__a": {"1"}, "__comet_req": {"15"}, "fb_api_caller_class": {"RelayModern"}, "fb_api_req_friendly_name": {operation}, "server_timestamps": {"true"}, "doc_id": {document}, "variables": {string(b)}}
	encoded := form.Encode()
	if operation == "CometMarketplaceSearchContentPaginationQuery" {
		searchKey = strconv.FormatUint(maphash.String(f.searchSeed, encoded), 16)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.endpoint, strings.NewReader(encoded))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if operation == "MarketplacePDPContainerQuery" || operation == "CometMarketplaceSearchContentPaginationQuery" {
		// Explicit negotiation disables net/http's automatic gzip decoding.
		req.Header.Set("Accept-Encoding", "br, gzip")
	}
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	req.Header.Set("User-Agent", "OpenMarket/0.0.1 (iOS)")
	resp, err := f.client.Do(req)
	if err != nil {
		var proxyErr *SourceError
		if errors.As(err, &proxyErr) {
			return nil, proxyErr
		}
		return nil, &SourceError{"upstream_unavailable", 10}
	}
	defer resp.Body.Close()
	statusCode = resp.StatusCode
	if hint := resp.Header.Get("Retry-After"); hint != "" {
		if date, parseErr := http.ParseTime(hint); parseErr == nil {
			upstreamRetry = int(math.Ceil(time.Until(date).Seconds()))
		} else if seconds, parseErr := strconv.Atoi(hint); parseErr == nil {
			upstreamRetry = seconds
		}
	}
	if resp.StatusCode == 403 || resp.StatusCode == 429 {
		code := "upstream_throttled"
		if resp.StatusCode == 403 {
			code = "upstream_access_denied"
		}
		return nil, f.block(code, upstreamRetry)
	}
	if resp.StatusCode != 200 {
		return nil, &SourceError{"upstream_unavailable", 10}
	}
	data, err := readGraphBody(resp)
	if err != nil {
		return nil, err
	}
	root, err = decodeGraphWithCode(data, &graphCode)
	if ErrorCode(err) == "upstream_throttled" {
		return nil, f.block("upstream_throttled", upstreamRetry)
	}
	return root, err
}

func readGraphBody(resp *http.Response) ([]byte, error) {
	var body io.Reader = resp.Body
	switch strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))) {
	case "", "identity":
	case "br":
		body = brotli.NewReader(body)
	case "gzip":
		z, err := gzip.NewReader(body)
		if err != nil {
			return nil, &SourceError{"upstream_invalid_response", 0}
		}
		defer z.Close()
		body = z
	default:
		return nil, &SourceError{"upstream_invalid_response", 0}
	}
	// Limit decoded bytes even for highly compressible responses.
	data, err := io.ReadAll(io.LimitReader(body, 5_000_001))
	if err != nil {
		return nil, &SourceError{"upstream_unavailable", 10}
	}
	if len(data) > 5_000_000 {
		return nil, &SourceError{"upstream_invalid_response", 0}
	}
	return data, nil
}

func decodeGraph(data []byte) (object, error) {
	var code int
	return decodeGraphWithCode(data, &code)
}

func decodeGraphWithCode(data []byte, graphCode *int) (object, error) {
	data = bytes.TrimSpace(data)
	data = bytes.TrimPrefix(data, []byte("for (;;);"))
	// A single successful record is common. Unmarshal validates the entire
	// document without buffering a second copy or allocating the web resource
	// tree in extensions. Any extra record, error or patch takes the full path.
	var single struct {
		Data   object `json:"data"`
		Path   []any  `json:"path"`
		Error  any    `json:"error"`
		Errors []any  `json:"errors"`
	}
	if err := json.Unmarshal(data, &single); err == nil && single.Data != nil && single.Path == nil && single.Error == nil && len(single.Errors) == 0 {
		return single.Data, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	root := object{}
	seen := false
	for {
		var record object
		err := decoder.Decode(&record)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, &SourceError{"upstream_invalid_response", 0}
		}
		if record["error"] != nil || len(array(record["errors"])) > 0 {
			code, throttled := graphFailure(record)
			*graphCode = code
			if throttled {
				return nil, &SourceError{"upstream_throttled", 60}
			}
			return nil, &SourceError{"upstream_invalid_response", 0}
		}
		body, ok := record["data"].(map[string]any)
		if !ok {
			if get(record, "extensions", "is_final") == true {
				continue
			}
			return nil, &SourceError{"upstream_invalid_response", 0}
		}
		if path, ok := record["path"].([]any); ok {
			// Detail responses may stream fields beneath the requested target.
			if len(path) < 3 || path[0] != "viewer" || path[1] != "marketplace_product_details_page" || path[2] != "target" {
				return nil, &SourceError{"upstream_invalid_response", 0}
			}
			if err := patch(root, path, body); err != nil {
				return nil, err
			}
		} else {
			merge(root, body)
			seen = true
		}
	}
	if !seen {
		return nil, &SourceError{"upstream_invalid_response", 0}
	}
	return root, nil
}

func patch(root object, path []any, body object) error {
	if len(path) == 0 {
		merge(root, body)
		return nil
	}
	key, ok := path[0].(string)
	if !ok {
		return &SourceError{"upstream_invalid_response", 0}
	}
	child, ok := root[key].(map[string]any)
	if !ok {
		if root[key] != nil {
			return &SourceError{"upstream_invalid_response", 0}
		}
		child = object{}
		root[key] = child
	}
	return patch(child, path[1:], body)
}

func merge(dst, src object) {
	for k, v := range src {
		if child, ok := v.(map[string]any); ok {
			if old, ok := dst[k].(map[string]any); ok {
				merge(old, child)
				continue
			}
		}
		dst[k] = v
	}
}
func get(o object, keys ...string) any {
	var v any = o
	for _, k := range keys {
		m, ok := v.(map[string]any)
		if !ok {
			return nil
		}
		v = m[k]
	}
	return v
}
func text(v any) string { s, _ := v.(string); return s }
func array(v any) []any { a, _ := v.([]any); return a }
func number(v any) *float64 {
	var n float64
	switch v := v.(type) {
	case float64:
		n = v
	case string:
		var err error
		n, err = strconv.ParseFloat(v, 64)
		if err != nil {
			return nil
		}
	default:
		return nil
	}
	if math.IsNaN(n) || math.IsInf(n, 0) {
		return nil
	}
	return &n
}
func validID(id string) bool {
	if len(id) < 1 || len(id) > 32 {
		return false
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (f *Facebook) Resolve(ctx context.Context, location string) (Origin, error) {
	return f.places.get(ctx, strings.ToLower(location), func(ctx context.Context) (Origin, error) {
		// Facebook's place lookup expects full state names, not US abbreviations.
		parts := cityParts(location)
		root, err := f.graph(ctx, "MarketplaceCometLocationSearchQuery", f.config.LocationDocumentID, object{"params": object{"caller": "MARKETPLACE", "page_category": []string{"CITY", "SUBCITY", "NEIGHBORHOOD", "POSTAL_CODE"}, "query": strings.Join(parts, ",")}})
		if err != nil {
			return Origin{}, err
		}
		edges, ok := get(root, "city_street_search", "street_results", "edges").([]any)
		if !ok {
			return Origin{}, &SourceError{"upstream_invalid_response", 0}
		}
		var matches []Origin

		for _, edge := range edges {
			e, _ := edge.(map[string]any)
			n, _ := get(e, "node").(map[string]any)
			lat, lon := number(get(n, "location", "latitude")), number(get(n, "location", "longitude"))
			if lat != nil && lon != nil && (Point{*lat, *lon}).Valid() {
				if origin, ok := matchPlace(parts, text(n["single_line_address"]), text(n["subtitle"]), Point{*lat, *lon}); ok {
					matches = append(matches, origin)
				}
			}
		}
		if len(matches) == 1 {
			// The normal pacer spaces request starts. A slow place lookup
			// could otherwise be followed immediately by its listing search.
			// Reserve a full interval after the response, only on a cache miss.
			f.mu.Lock()
			if earliest := time.Now().Add(f.config.RequestInterval); earliest.After(f.nextRequest) {
				f.nextRequest = earliest
			}
			f.mu.Unlock()
			return matches[0], nil
		}
		if len(matches) > 1 {
			return Origin{}, fmt.Errorf("ambiguous_location: include state/country or supply explicit latitude and longitude")
		}
		return Origin{}, fmt.Errorf("location_not_found: include a city and region for neighborhoods, or supply coordinates")
	})
}

func cityParts(location string) []string {
	parts := strings.Split(location, ",")
	for i := 1; i < len(parts) && i <= 2; i++ {
		if full := usStates[strings.ToUpper(strings.TrimSpace(parts[i]))]; full != "" {
			parts[i] = " " + full
			break
		}
	}
	return parts
}

// Fail closed when Facebook substitutes a similarly named city or ignores a
// qualifier. US responses omit the country but include a full state name.
func matchesCity(query []string, address string) bool {
	parts := strings.Split(strings.ToLower(address), ",")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	if len(parts) == 0 || !strings.EqualFold(strings.TrimSpace(query[0]), parts[0]) {
		return false
	}
	for _, qualifier := range query[1:] {
		q := strings.ToLower(strings.TrimSpace(qualifier))
		if q == "" {
			return false
		}
		found := false
		for _, part := range parts[1:] {
			if q == part {
				found = true
			}
		}
		if !found && (q == "united states" || q == "usa" || q == "us") {
			for _, state := range usStates {
				for _, part := range parts[1:] {
					if strings.EqualFold(state, part) {
						found = true
					}
				}
			}
		}
		if !found {
			return false
		}
	}
	return true
}

var usStates = func() map[string]string {
	m := map[string]string{
		"AS": "American Samoa", "GU": "Guam", "MP": "Northern Mariana Islands",
		"PR": "Puerto Rico", "VI": "United States Virgin Islands",
	}
	for _, entry := range strings.Split("AL=Alabama|AK=Alaska|AZ=Arizona|AR=Arkansas|CA=California|CO=Colorado|CT=Connecticut|DE=Delaware|DC=District of Columbia|FL=Florida|GA=Georgia|HI=Hawaii|ID=Idaho|IL=Illinois|IN=Indiana|IA=Iowa|KS=Kansas|KY=Kentucky|LA=Louisiana|ME=Maine|MD=Maryland|MA=Massachusetts|MI=Michigan|MN=Minnesota|MS=Mississippi|MO=Missouri|MT=Montana|NE=Nebraska|NV=Nevada|NH=New Hampshire|NJ=New Jersey|NM=New Mexico|NY=New York|NC=North Carolina|ND=North Dakota|OH=Ohio|OK=Oklahoma|OR=Oregon|PA=Pennsylvania|RI=Rhode Island|SC=South Carolina|SD=South Dakota|TN=Tennessee|TX=Texas|UT=Utah|VT=Vermont|VA=Virginia|WA=Washington|WV=West Virginia|WI=Wisconsin|WY=Wyoming", "|") {
		p := strings.SplitN(entry, "=", 2)
		m[p[0]] = p[1]
	}
	return m
}()

type candidatePage struct {
	Listings []Listing
	More     bool
}

func (f *Facebook) SearchPage(ctx context.Context, input SearchInput, origin Origin) (candidatePage, error) {
	minPrice, maxPrice := float64(0), float64(214748364700)
	if input.MinPrice != nil {
		minPrice = *input.MinPrice * 100
	}
	if input.MaxPrice != nil {
		maxPrice = *input.MaxPrice * 100
	}
	// The feed accepts only whole kilometers. Cover the full requested circle
	// here and apply the exact distance cutoff after getting listing locations.
	variables := object{"count": 24, "cursor": nil, "scale": 2, "__relay_internal__pv__GHLShouldChangeMarketplaceSponsoredDataFieldNamerelayprovider": false,
		"params": object{"bqf": object{"callsite": "COMMERCE_MKTPLACE_WWW", "query": input.Query},
			"browse_request_params": object{"commerce_enable_local_pickup": true, "commerce_enable_shipping": false, "commerce_search_and_rp_available": true, "commerce_search_and_rp_category_id": []string{}, "commerce_search_and_rp_condition": nil, "commerce_search_and_rp_ctime_days": nil, "filter_location_latitude": origin.Latitude, "filter_location_longitude": origin.Longitude, "filter_price_lower_bound": minPrice, "filter_price_upper_bound": maxPrice, "filter_radius_km": int(math.Ceil(input.RadiusKM()))},
			"custom_request_params": object{"browse_context": nil, "contextual_filters": []any{}, "referral_code": nil, "referral_ui_component": nil, "saved_search_strid": nil, "search_vertical": "C2C", "seo_url": nil, "serp_landing_settings": object{"virtual_category_id": ""}, "surface": "SEARCH", "virtual_contextual_filters": []any{}}}}
	root, err := f.graph(ctx, "CometMarketplaceSearchContentPaginationQuery", f.config.SearchDocumentID, variables)
	if err != nil {
		return candidatePage{}, err
	}
	feed, ok := get(root, "marketplace_search", "feed_units").(map[string]any)
	if !ok {
		return candidatePage{}, &SourceError{"upstream_invalid_response", 0}
	}
	edges, ok := feed["edges"].([]any)
	if !ok {
		return candidatePage{}, &SourceError{"upstream_invalid_response", 0}
	}
	more, ok := get(feed, "page_info", "has_next_page").(bool)
	if !ok {
		return candidatePage{}, &SourceError{"upstream_invalid_response", 0}
	}
	// Only compare the cursor to the raw page. Local filters can legitimately
	// remove every listing from a populated response.
	if len(edges) == 0 && cursorReportsMatches(text(get(feed, "page_info", "end_cursor"))) {
		return candidatePage{}, &SourceError{"upstream_incomplete_results", 0}
	}
	page := candidatePage{More: more}
	seen := map[string]bool{}
	for _, edge := range edges {
		e, _ := edge.(map[string]any)
		node, _ := get(e, "node").(map[string]any)
		if text(node["__typename"]) == "MarketplaceFeedAdStory" || text(node["__typename"]) == "MarketplaceSearchFeedNoResults" {
			continue
		}
		listing, ok := node["listing"].(map[string]any)
		if !ok {
			return candidatePage{}, &SourceError{"upstream_invalid_response", 0}
		}
		l, err := parseListing(listing)
		if err != nil {
			return candidatePage{}, err
		}
		if !seen[l.ID] {
			page.Listings = append(page.Listings, l)
			seen[l.ID] = true
		}
	}
	return page, nil
}

// The cursor is undocumented. Ignore unfamiliar formats and count only
// positive integer values in the known consumer and business blocks.
func cursorReportsMatches(cursor string) bool {
	var blocks map[string]json.RawMessage
	if json.Unmarshal([]byte(cursor), &blocks) != nil {
		return false
	}
	for _, key := range []string{"c2c", "b2c"} {
		var fields map[string]json.RawMessage
		var count int64
		if json.Unmarshal(blocks[key], &fields) == nil && json.Unmarshal(fields["it"], &count) == nil && count > 0 {
			return true
		}
	}
	return false
}

func soldTitle(title string) bool {
	s := strings.ToUpper(strings.TrimSpace(title))
	return s == "SOLD" || strings.HasPrefix(s, "[SOLD]") || strings.HasPrefix(s, "SOLD -")
}

func parseListing(o object) (Listing, error) {
	id, title := text(o["id"]), text(o["marketplace_listing_title"])
	if !validID(id) || title == "" {
		return Listing{}, &SourceError{"upstream_invalid_response", 0}
	}
	l := Listing{ID: id, URL: "https://www.facebook.com/marketplace/item/" + id + "/", Title: title, Price: text(get(o, "listing_price", "formatted_amount")), PriceAmount: number(get(o, "listing_price", "amount")), Currency: text(get(o, "listing_price", "currency")), City: text(get(o, "location_text", "text")), Description: text(get(o, "redacted_description", "text")), Availability: "unknown", ObservedAt: time.Now().UTC()}
	// Strip known profile identifiers if repeated in seller-written copy.
	// Never attach the source seller object to a listing or its cache.
	if seller, ok := o["marketplace_listing_seller"].(object); ok {
		l.Title = redactSellerText(l.Title, seller)
		l.Description = redactSellerText(l.Description, seller)
	}
	if l.Description != "" {
		t := l.ObservedAt
		l.DescriptionObservedAt = &t
	}
	if l.City == "" {
		l.City = text(get(o, "location", "reverse_geocode", "city_page", "display_name"))
	}
	if l.City == "" {
		l.City = text(get(o, "location", "reverse_geocode", "city"))
	}
	if o["is_sold"] == false || o["is_live"] == true {
		l.Availability = "available"
	}
	if o["is_sold"] == true || soldTitle(title) {
		l.Availability = "sold"
	} else if o["is_pending"] == true {
		l.Availability = "pending"
	} else if o["is_live"] == false || o["is_hidden"] == true {
		l.Availability = "unavailable"
	}
	lat, lon := number(get(o, "location", "latitude")), number(get(o, "location", "longitude"))
	if lat != nil && lon != nil && (Point{*lat, *lon}).Valid() {
		l.Location = &Point{*lat, *lon}
		t := l.ObservedAt
		l.LocationObservedAt = &t
	}
	if uri := safeImage(text(get(o, "primary_listing_photo", "image", "uri"))); uri != "" {
		l.Photos = []string{uri}
	}
	for _, v := range array(o["delivery_types"]) {
		if s := text(v); s != "" {
			l.DeliveryTypes = append(l.DeliveryTypes, s)
		}
	}
	for _, v := range array(o["attribute_data"]) {
		a, _ := v.(map[string]any)
		if strings.EqualFold(text(a["attribute_name"]), "Condition") {
			l.Condition = text(a["label"])
		}
	}
	return l, nil
}

func redactSellerText(s string, seller object) string {
	if s == "" {
		return s
	}
	if id := text(seller["id"]); id != "" {
		s = strings.ReplaceAll(s, id, "[redacted]")
	}
	if name := strings.TrimSpace(text(seller["name"])); name != "" {
		parts := strings.Fields(name)
		for i, part := range parts {
			parts[i] = regexp.QuoteMeta(part)
		}
		expr := strings.Join(parts, "\\s+")
		// Avoid masking short names such as "Al" inside product words.
		// Go's regexp word boundaries apply only to ASCII word characters.
		if len(parts) == 1 && syntax.IsWordChar(rune(name[0])) && syntax.IsWordChar(rune(name[len(name)-1])) {
			expr = "\\b" + expr + "\\b"
		}
		pattern, err := regexp.Compile("(?i)" + expr)
		if err != nil {
			return "[redacted]"
		}
		s = pattern.ReplaceAllLiteralString(s, "[redacted]")
	}
	return s
}

func safeImage(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" || u.User != nil {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if strings.HasSuffix(host, ".fbcdn.net") || strings.HasSuffix(host, ".fbsbx.com") {
		return s
	}
	return ""
}

// Facebook can include numbers for private ratings. Require an explicit
// public flag and use only the seller role, never combined buyer/seller stats.
func publicSellerRating(target object) (*float64, *int) {
	ratings, _ := get(target, "marketplace_listing_seller", "marketplace_ratings_stats_by_role_v2").(object)
	if ratings["seller_ratings_are_private"] != false {
		return nil, nil
	}
	stats, _ := ratings["seller_stats"].(object)
	count := number(stats["five_star_total_rating_count_by_role"])
	if count == nil || *count < 0 || *count > math.MaxInt32 || *count != math.Trunc(*count) {
		return nil, nil
	}
	n := int(*count)
	score := number(stats["five_star_ratings_average"])
	if n == 0 || score == nil || *score < 1 || *score > 5 {
		return nil, &n
	}
	return score, &n
}

func (f *Facebook) Core(ctx context.Context, id string) (Listing, error) {
	if !validID(id) {
		return Listing{}, fmt.Errorf("invalid_listing_id: supply the numeric ID returned by search")
	}
	return f.core.get(ctx, id, func(ctx context.Context) (Listing, error) {
		var variables object
		if err := json.Unmarshal([]byte(coreVariables), &variables); err != nil {
			return Listing{}, err
		}
		variables["targetId"] = id
		root, err := f.graph(ctx, "MarketplacePDPContainerQuery", f.config.DetailDocumentID, variables)
		if err != nil {
			return Listing{}, err
		}
		page, ok := get(root, "viewer", "marketplace_product_details_page").(map[string]any)
		if !ok {
			return Listing{}, &SourceError{"upstream_invalid_response", 0}
		}
		raw, present := page["target"]
		if !present {
			return Listing{}, &SourceError{"upstream_invalid_response", 0}
		}
		if raw == nil {
			return Listing{}, &SourceError{"listing_unavailable", 0}
		}
		target, ok := raw.(map[string]any)
		if !ok {
			return Listing{}, &SourceError{"upstream_invalid_response", 0}
		}
		if text(target["id"]) != id {
			return Listing{}, &SourceError{"upstream_invalid_response", 0}
		}
		listing, err := parseListing(target)
		if err != nil {
			return Listing{}, err
		}
		listing.SellerRating, listing.SellerRatingCount = publicSellerRating(target)
		return listing, nil
	})
}

func (f *Facebook) Photos(ctx context.Context, id string) ([]string, error) {
	return f.media.get(ctx, id, func(ctx context.Context) ([]string, error) {
		root, err := f.graph(ctx, "MarketplacePDPC2CMediaViewerWithImagesQuery", f.config.MediaDocumentID, object{"targetId": id})
		if err != nil {
			return nil, err
		}
		target, _ := get(root, "viewer", "marketplace_product_details_page", "target").(map[string]any)
		if text(target["id"]) != id {
			return nil, &SourceError{"upstream_invalid_response", 0}
		}
		photos, ok := target["listing_photos"].([]any)
		if !ok {
			return nil, &SourceError{"upstream_invalid_response", 0}
		}
		result := []string{}
		for _, v := range photos {
			p, _ := v.(map[string]any)
			if uri := safeImage(text(get(p, "image", "uri"))); uri != "" {
				result = append(result, uri)
			}
		}
		return result, nil
	})
}

const coreVariables = `{"feedbackSource":56,"feedLocation":"MARKETPLACE_MEGAMALL","referralSurfaceString":null,"scale":3,"useDefaultActor":false,"__relay_internal__pv__MarketplacePDPCometSimilarListingsrelayprovider":false,"__relay_internal__pv__MarketplacePDPShouldShowRelatedSearchesrelayprovider":true,"__relay_internal__pv__MarketplacePDPShouldShowLoggedOutSellerTrustrelayprovider":false,"__relay_internal__pv__ShouldUpdateMarketplaceBoostListingBoostedStatusrelayprovider":false,"__relay_internal__pv__CometUFIShareActionMigrationrelayprovider":true,"__relay_internal__pv__GHLShouldChangeSponsoredDataFieldNamerelayprovider":true,"__relay_internal__pv__GHLShouldChangeAdIdFieldNamerelayprovider":true,"__relay_internal__pv__CometUFI_dedicated_comment_routable_dialog_gkrelayprovider":true,"__relay_internal__pv__CometUFICommentAutoTranslationTyperelayprovider":"AUTO_TRANSLATE","__relay_internal__pv__CometUFICommentAvatarStickerAnimatedImagerelayprovider":false,"__relay_internal__pv__CometUFICommentActionLinksRewriteEnabledrelayprovider":true,"__relay_internal__pv__IsWorkUserrelayprovider":false,"__relay_internal__pv__CometUFIReactionsEnableShortNamerelayprovider":false,"__relay_internal__pv__CometUFISingleLineUFIrelayprovider":true,"__relay_internal__pv__MarketplacePDPShouldShowBSGRecommendationsrelayprovider":false,"__relay_internal__pv__MarketplacePDPJobShouldShowSharedGroupsSectionrelayprovider":false,"__relay_internal__pv__MarketplacePDPJobIsShareToGroupsEnabledOnCometrelayprovider":false}`
