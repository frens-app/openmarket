# Openmarket MCP

A separate, signed-out marketplace search service. Runs on Railway without a
Postgres instance, account sessions, browser profiles or dependencies on the
Openmarket account backend. Facebook is the only enabled marketplace today.

See [deployment status and measured results](DEPLOYMENT.md) for the signed-out
Railway tests and the comparison with direct requests.

## Why we're building this

We want to learn whether people come back for local shopping searches and
recommend Openmarket to others. A useful first interaction should be as simple
as asking an agent, “Find a used bike under $300 within two miles of me.”
If the agent lacks a search center, it should ask for a city or a point the
user chooses. Results should show the center used, approximate distances,
prices, listing links and any limits on coverage. Keep radius filtering free.

**Public access.** Connect a Streamable HTTP client to `/mcp` with
authentication set to **None**. The planned public URL is
`https://mcp.openmarket.io/mcp`. Both read-only tools accept anonymous calls.
Facebook retrieval stays signed out. Remove any alpha bearer header from
existing client configurations.

- **Make the first search free.** Once someone enables the connector in their
  agent, ordinary searches and listing details should work without an Openmarket
  account, API key, Facebook login, wallet or checkout. Respect the host's
  consent prompts.
- **Make it easy to find and recommend.** Offer one stable remote MCP URL,
  short setup instructions for Claude, ChatGPT and other compatible clients,
  and an indexable page with example prompts and honest radius limitations.
  Pursue directories where eligible. Publishing a URL alone does not make an
  agent discover or enable a tool.
- **Subsidize learning within a fixed budget.** Set a hard spending limit with
  the proxy provider before deploying and enable low-balance alerts there.
  The service limits concurrent work and paces upstream requests. Shared
  agent hosts can send many users through one IP, so avoid treating an IP as
  a person. A proxy failure produces a tool error without retrying directly.
- **Measure usefulness and cost together.** Track successful searches, failures,
  radius exclusions, cache hits, latency and proxy bytes per successful search,
  including traffic spent on failures. Use voluntary feedback or aggregate
  client metrics for repeat use and referrals. Avoid logging queries or precise
  locations. Revisit the budget using provider bills and observed demand.
- **Defer monetization.** If sustained automation becomes expensive, test
  optional paid access for bulk searches or monitoring separately. Clients
  with an authorized spending budget could use [x402](https://developers.cloudflare.com/agents/tools/payments/x402/charge-for-mcp-tools/)
  or [Machine Payments Protocol](https://mpp.dev/guides/monetize-mcp-server).
  Keep standard search usable by clients without payment support.

**Distribution depends on data access.** Confirm permission for each source
before public rollout. [Meta requires prior permission for automated collection](https://about.fb.com/news/2021/04/how-we-combat-scraping/),
even for publicly visible data. Check each host's rules separately.
[OpenAI's plugin guidelines](https://developers.openai.com/plugins/plugin-guidelines)
exclude primarily unofficial connectors and restrict digital sales and upsells.
Do not assume directory approval for the current Facebook adapter.

## Tools and location contract

Streamable HTTP at `/mcp`, using the official MCP Go SDK. Two read-only tools:

### Choosing a location

For `search_listings`, provide `query`, a positive `radius` up to 500 km, and
one origin. `radius_unit` defaults to `km` and also accepts `miles`. Optional
filters include `min_price`, `max_price`, `limit` (default 5, maximum 10) and
`marketplace` (default `facebook`).

| Origin | Example |
| --- | --- |
| City center | `"location": "San Francisco, CA, United States"` |
| Neighborhood center | `"location": "Inner Sunset, San Francisco, CA"` |
| Coordinates | `"latitude": 37.7793, "longitude": -122.419` |
| US street address | `"address": "1 Dr Carlton B Goodlett Pl, San Francisco, CA 94102"` |

The response includes `origin` with the point used and its source. Include the
state for US cities, such as `San Francisco, CA`. The server resolves 26,917
qualified places locally using [USGS populated-place coordinates](https://www.usgs.gov/faqs/what-geographic-names-information-system-gnis)
checked against Census polygons. A fresh fast search then needs only one
Facebook request, the listing page. The city reference point can differ from
Facebook's center. For a tight radius, supply coordinates.

Bare city names, neighborhoods and places without an unambiguous local match
still use the Facebook place lookup. Include the parent city and region.
Ambiguous or unresolved locations return an error. Use coordinates if the
provider cannot resolve the place or the center looks wrong.

Only use `address` when the user wants to share that address with the
[US Census geocoder](https://geocoding.geo.census.gov/geocoder/Geocoding_Services_API.html).
The service sends the street address directly to Census over HTTPS and
uses the returned point for Marketplace. Address points are estimates based on
street ranges. The server returns the resolved city and state without the
street. Search cache keys are hashed. Analytics omit addresses and coordinates.
For international street addresses supply coordinates.

### Choosing distance accuracy

| `strict_distance` | Use when | What gets checked |
| --- | --- | --- |
| `true` or omitted | The user gives a firm travel radius | Require a published point within the radius. Fetch missing coordinates from listing details. |
| `false` | Browsing nearby inventory quickly | Use feed and cached points first. Allow nearby city labels for remaining items without fetching any listing details. |

For a strict search near a neighborhood, use

```json
{"query":"bicycle","location":"Inner Sunset, San Francisco, CA","radius":2,"radius_unit":"miles","strict_distance":true}
```

For fast browsing near a public address, use

```json
{"query":"desk","address":"1 Dr Carlton B Goodlett Pl, San Francisco, CA 94102","radius":25,"radius_unit":"miles","strict_distance":false}
```

In both modes a known point outside the radius excludes the listing, even
when its city matches. A checked match has `location_basis: "coordinates"`,
an unrounded `distance_km` and a `distance_estimate` such as `"6.9 miles"`.
Show this as an approximate straight-line distance. Actual pickup points
and driving distances may differ.

Fast results with `location_basis: "city"` have no distance. Label them as
unverified, even when the origin and city names agree. The offline US index
checks whether a bounding rectangle of the reported city intersects the
requested circle. It can include parts of a city outside the circle, and a
seller's city label may be wrong. Where no bounds are available, only a
matching resolved city label qualifies. Coordinates alone provide no city
name. For missing or unsupported labels use strict mode.

The embedded indexes use [2024 Census place boundaries](https://www.census.gov/geographies/mapping-files/2024/geo/carto-boundary-file.html)
and the November 2026 USGS GNIS release. To rebuild, download the
[Census ZIP](https://www2.census.gov/geo/tiger/GENZ2024/shp/cb_2024_us_place_500k.zip)
and [GNIS ZIP](https://prd-tnm.s3.amazonaws.com/StagedProducts/GeographicNames/Topical/PopulatedPlaces_National_Text.zip).
Run `python3 scripts/build_places.py cb_2024_us_place_500k.zip PopulatedPlaces_National_Text.zip`.
Both archives are checksum-pinned. The GNIS link rolls forward, so review
new releases before updating the pin. The generator requires a unique name
and state in both sources and a point inside the place polygon. The service
needs no geography download or database at runtime.

To check one promising result, call `get_listing` with its `listing_id` and
optional `marketplace`. Pass `latitude` and `longitude` from the search origin
and `distance_unit` (`km` by default or `miles`) to get a distance estimate
when a published point is available. A detail lookup does not enforce a radius.

### Public seller ratings

`get_listing` may include `listing.seller_rating` (out of 5) and
`listing.seller_rating_count` (ratings received as a seller). For example,
4.8 and 12 mean “4.8/5 from 12 seller ratings.” These fields come from the
same signed-out detail response. No profile lookup is made. Only an explicit
public seller rating flag qualifies. Buyer ratings and badges are never used.
An explicit count of zero has no average. A missing count means unknown.

The service excludes seller names, user IDs, profile links and avatars from
the profile data it returns. It also masks known seller names and user IDs in
listing titles and descriptions before caching. Sellers can write identifying
information in other forms or include it in photos, and the signed-out
response may omit the identity needed for masking. Treat free text and images
as potentially identifying. Seller ratings and counts stay out of analytics.

### Candidate filtering

Facebook accepts whole kilometers for candidate searches. We round up at that
step only. A two-mile request searches a 4 km circle and filters the results
at exactly 3.218688 km. We request local pickup candidates and check feed
data before spending a detail request. We skip sold, pending, hidden and
inactive listings, prices outside inclusive bounds (including missing prices
when a bound is set), and explicit shipping-only offers. A listing with
unknown delivery options stays eligible. A title equal to `SOLD` or starting
with `[SOLD]` or `SOLD -` counts as sold regardless of case, even if the
feed still marks the listing as live. Phrases like “sold separately” stay eligible.

We look for at least one product keyword in the feed title or description
after ignoring common filler words. This accepts partial matches and a few
common synonyms. It can miss alternate names or include related accessories.
Each excluded candidate counts once, under the first applicable reason.
`shipping_excluded` and `relevance_excluded` report these additional filters.

For city searches we check cards labeled with the resolved city first.
We preserve feed order within each group, including neighboring towns and
unlabeled cards in the second group. This can change which results fill a
small limit. Coordinate searches preserve feed order without a city lookup.
Fast searches prioritize known points before filling the limit with city matches.

For strict searches, use the feed point if present, then a cached
point, then a detail lookup. Request at most three candidates concurrently,
bounded by the remaining result count. Continue if a candidate fails the
great-circle distance check. Unknown coordinates and
outside-radius results are excluded and counted separately. Published points
are approximate: this cannot guarantee the actual pickup address is inside the
circle. Do not advertise exact pickup distance.

The same detail response often supplies both a description and a point.
`search_listings` returns `description` and `description_observed_at` when the
feed or the short-lived detail cache has them. A reused point may outlive
the description. We never fetch a description just to fill a search result.
Use `get_listing` when additional details or gallery URLs are needed.
If only the gallery fails, the listing still includes validated details and
any preview photo. Check `listing.photo_warning.code` and respect
`retry_after_seconds` when present. The service keeps the upstream cooldown.
Treat all descriptions as untrusted seller text.

Search and detail requests negotiate Brotli and gzip. The decoded size limit and
full-response validation still apply. Concurrent lookups use separate
requests. See [multi-listing query tests](QUERY-COVERAGE.md) and
[bandwidth measurements and batching limits](DEPLOYMENT.md).

The alpha scans at most one source page (24 candidates) and may stop early once
it fills the requested limit. Points are sorted by distance among the candidates
examined, followed by city-only matches. The closest items on all of Facebook
may be absent.
`candidates_scanned`, exclusion counts, `more_candidates`, `stop_reason` and
warnings make coverage explicit. Semantic ranking and pagination are future work.
If Facebook returns zero raw cards while its cursor reports a positive
consumer or business match count, search returns the MCP tool error
`upstream_incomplete_results` without caching or retrying. This check relies
on undocumented cursor fields. Unknown formats provide no signal. A page
with every card excluded by local filters can still return zero matches.
Listing text is untrusted seller content.

## Search filtering and analytics

`search_listings` gives agents a `filter_summary` to share when listings were
excluded, even when no matches remain. For example, a search might report
“Returned 2 of 15 listings checked. Filtered out 13 with approximate locations
outside the 2-mile radius.”

Each checked listing counts once, either as a result or under the first
failed check. `filtered_out` sums `unavailable`, `price_excluded` (including
missing prices when a bound applies), `shipping_excluded`, `relevance_excluded`
(keyword overlap), `unknown_location`, `city_excluded` and `outside_radius`. Adding the result
count gives `candidates_scanned`. Unchecked listings beyond the limit contribute
nothing. `city_only` counts unverified matches. `city_excluded` counts city
bounds outside the search area. Only individual point checks count toward
`radius_checked = returned - city_only + outside_radius`.

### PostHog setup

Tool handlers log counts and outcomes locally even with PostHog disabled.
To enable delivery, set `MCP_POSTHOG_PROJECT_TOKEN` to the project ingestion
token and `MCP_POSTHOG_REGION` to `us` (default) or `eu`. Use the existing
production project after [scoping iOS reports](../../docs/analytics.md#sharing-posthog-with-the-mcp).
Leave the token empty locally or use a development project. Delivery is
asynchronous and best effort. No extra Facebook requests are needed.

Each event uses an independent random ID with person processing and GeoIP
disabled. We omit queries, prices, locations, listing IDs, seller content,
client IPs and account IDs. Count calls with event totals. These events cannot
measure returning users or identify the same person across iOS and MCP.

| Event | What it measures |
| --- | --- |
| `mcp_search_completed` | Successful calls including zero matches. Carries `scanned`, `returned`, `filtered_out`, `radius_checked`, `strict_distance`, `city_only`, the seven reasons, `origin_type`, `price_filter_applied`, `more_candidates`, `stop_reason` and `search_reused`. |
| `mcp_search_failed` | Search handler errors with an outcome code. Excluded from result counts. |
| `mcp_listing_retrieved` | Successful detail calls, including partial photo galleries flagged in `outcome`. |
| `mcp_listing_failed` | Detail handler errors with an outcome code. |

All four carry `surface = mcp`, `marketplace`, `tool`, `outcome`, `duration_ms`,
`response_ms`, `response_status` and `is_smoke`. Filter to `is_smoke = false`
for usage. The smoke script marks
its requests with `X-OpenMarket-Smoke: 1`. This is a self-reported label.
Requests rejected before tool dispatch, including disallowed browser origins,
generate no event.

### Diagnosing throttling

For Facebook search calls, `origin_resolver` distinguishes `usgs` (local),
`census` (address), `coordinates` (user input), `facebook` (place lookup,
possibly cached) or `invalid`. Compare failures across fresh searches by
resolver. The smoke header only labels analytics after the response.

Failed tool events include `retry_after_seconds` when available. For failures in
the Facebook request path, look at `upstream_operation`, `cooldown_hit`,
`upstream_http_status`, `graphql_error_code` and `connection_reused`.
Fields without an observation are omitted. A local cooldown means this attempt
stopped before sending a request. A 200 response can still contain a GraphQL
rejection. Search, location and listing detail operations can fail independently.

Use Railway's `facebook_request` logs for the denominator, since several tool
calls can share a lookup. Group actual responses (`http_status > 0`) by
`operation` and `connection_reused`, then compare the fraction with
`outcome = upstream_throttled`. Track network failures separately.
Connection reuse describes the HTTP transport. It cannot identify an exit IP.
For listing searches with HTTP responses, `same_search_recently_ok` reports
whether the identical outgoing form had a successful GraphQL response in
the previous ten minutes in this process. If so, `prior_success_age_seconds`
gives its age. This compares source requests before local filtering. It
does not measure relevance or identify callers. The comparison uses a
bounded in-memory index of 128 entries with a per-process random seed.
Neither the key nor the request body goes to logs or analytics.
When a positive HTTP Retry-After hint is present, `upstream_retry_after_seconds`
reports it separately from the service cooldown. The service also uses
the hint for HTTP 200 responses carrying a GraphQL throttle, subject to
the existing minimum of 60 seconds and maximum of one hour.
See the [proxy experiment](DEPLOYMENT.md#connection-reuse-and-search-throttling).

### Search response time

Measure server latency with `response_ms`. The clock starts when the service
enters the `/mcp` handler and stops after flushing the HTTP response. It includes
reading and validating the request, the search, and encoding
and writing the result. The narrower `duration_ms` measures the tool handler
alone. Both timings go on the same event before analytics delivery. For legacy
batched calls, each tool shares the full HTTP response time.

In PostHog, chart the median and 95th percentile of `response_ms` for
`mcp_search_completed` with `is_smoke = false` and `response_status = flushed`.
Break down by `strict_distance` and `search_reused` so warm responses cannot mask slower fresh
searches. Show call volume alongside the percentiles. Track `mcp_search_failed`,
`response_status = canceled` and `response_status = flush_error` separately.

The server cannot confirm when the client received the last byte. For a
client-side comparison, `scripts/smoke.py` reports its own `duration_ms` from
sending each request through reading and decoding the reply, including network
and reverse-proxy time.

### Reporting search quality

For fresh searches, use `mcp_search_completed` with `is_smoke = false` and
`search_reused = false`. This removes cached responses and calls sharing an
in-flight search. Individual listing coordinates can still be reused.
Compare modes separately. For verified-radius reports use `strict_distance = true`.

| Question | Calculation |
| --- | --- |
| How often did we remove at least one out-of-radius listing? | Searches with `outside_radius > 0` divided by all fresh completed searches |
| What fraction of checked listings did we exclude? | `sum(filtered_out) / sum(scanned)` |
| What fraction of distance checks fell outside the radius? | `sum(outside_radius) / sum(radius_checked)` |

Skip ratios with a zero denominator. Report unknown locations, empty results
and failures separately. High exclusion rates alone cannot establish a
competitive advantage. Compare the same queries, origins, radii, filters
and result limits at similar times across providers. Independently verify
distances and report both in-radius precision and the number of relevant
matches returned, with missing coordinates disclosed.

## Retrieval and future marketplaces

Facebook requests reuse the cookie-free request shapes from
`apps/ios/Sources/Engine/AnonymousFeedClient.swift` and the anonymous detail
operations. This implementation uses direct HTTP, not a browser process. It
sends `__user=0` / `av=0`, uses no cookie jar or Facebook account, and
does not follow login redirects. There is no browser fallback yet.

`internal/marketplace.Provider` is the adapter boundary. Register future adapters
under names such as `ebay` or `vinted` in `cmd/mcp/main.go`. Listing IDs stay scoped
to their provider. Those adapters must define their own location and delivery
semantics; a shipping marketplace must not silently inherit Facebook's local
pickup guarantees. Unsupported marketplace names currently return an error.

No database is necessary for the experiment. Bounded in-memory caches hold:

| Data | TTL | Maximum entries |
| --- | --- | --- |
| Whole search | 30 seconds | 128 |
| Listing core | 60 seconds | 512 |
| Listing photos | 60 seconds | 256 |
| Approximate listing coordinates | 1 hour | 2,048 |
| Facebook city and neighborhood centers | 24 hours | 256 |

Concurrent identical cache lookups share work; failures are not cached.
Observation timestamps expose freshness. Search pages and standalone listing
views both seed the coordinate cache. Reusing a point preserves its original
expiry and does not extend the life of prices. Restarting loses all caches.
Add persistent storage only when measured reuse, saved searches, listing history
or cross-replica coordination justifies it; key records by `(marketplace, id)`.

## Run and validate

Go 1.26.2 or later:

```sh
go run ./cmd/mcp
```

`PORT` defaults to 8080. Connect locally at `http://localhost:8080/mcp`.
The server listens on all interfaces. Limit network access to the port if
you only want local callers. The server does not load env files automatically.
`.env.local` is ignored by git and excluded from the Docker image.

For proxied retrieval, set `DATAIMPULSE_PREMIUM_RESIDENTIAL_PROXY_URL` for
Premium or `FACEBOOK_PROXY_URL` for the default route. Use an HTTP or HTTPS proxy URL
with the login, password, hostname and port. Prefer an HTTPS proxy endpoint
when the provider supports it. HTTP sends proxy credentials in cleartext
before the TLS connection to Facebook starts. Percent-encode credentials as URL
components. Quote the whole value when using a shell. Only the Facebook client
uses this setting. It keeps TLS verification on and returns a tool error if
the configured proxy fails. Leaving both variables empty uses the default Go transport.
Use the same setting in Railway's MCP service variables. Keep real values out
of source control and Docker build contexts.

The MCP selects Premium at startup whenever its URL is nonempty. A malformed
selected URL prevents startup. Check `facebook_proxy_route` in Railway logs
for `dataimpulse_premium`, `default_proxy` or `direct`. To roll back, keep
`FACEBOOK_PROXY_URL` configured, clear the Premium variable and redeploy.
Failures and throttling never trigger switching routes or automatic retries.

To compare plans in isolation, set only the desired variable per MCP process.
Keep the same query, origin, filters, host and request spacing for both
plans. Use separate process caches, disable PostHog and mark test calls
with `X-OpenMarket-Smoke: 1`. Record aggregate timings, proxy byte deltas
and upstream outcomes without credentials, addresses or listing content.

```sh
go test -race ./...
go vet ./...
MCP_LIVE_TEST=1 go test ./internal/marketplace -run TestLiveFacebook -v -count=1
python3 scripts/smoke.py https://HOST/mcp
# In a separate run, check neighborhood and US address origins in fast mode.
python3 scripts/smoke.py https://HOST/mcp --fast
```

Prefer the [offline bandwidth replay](BANDWIDTH.md#reproduction) for repeated
experiments. Live Go tests share a ten-minute local cooldown. The location,
window, operation and page probes leave 15 seconds between requests. Keep live tests
separate from Railway smoke checks and stop on any source throttle.

The smoke script connects without credentials, performs protocol
initialization, tests city and coordinate searches, independently
recomputes distances, measures a repeated search and reads one listing's photos.
It prints timings and counts without listing content or credentials.

## Deployment and operations

Deploy only this directory to its own Railway service using the included
Dockerfile. Infrastructure settings live in `.railway/railway.ts`; the named
`openmarket-mcp` partial owns only this service. New Railway services no longer
read the legacy `railway.toml` format. Run `npm ci --prefix .railway`, then
`railway config plan --file .railway/railway.ts` before applying configuration.
**Before deployment**, verify the selected proxy and the spending cap on
that specific plan. The existing Railway hostname will accept anonymous calls as soon as
this build goes live, even before the custom domain resolves. The service
ignores any legacy `MCP_API_KEY`. Retire that variable after the private
release is no longer needed for rollback. The older build requires it.

Keep one replica initially because request pacing and caches are process-local.
No database, volume or Facebook secrets are needed. `/health` checks process
liveness without fetching Facebook. Browser requests with an `Origin` header
must have the same origin as the MCP endpoint. Native clients may omit it.

Two tool calls can run concurrently. Facebook requests start at least 500 ms
apart by default. After a remote place lookup succeeds, the dependent search
waits at least one full interval after the response. Searches have a 45-second
deadline and details 25 seconds. HTTP 403/429 or recognized GraphQL throttling starts a shared
cooldown. HTTP 403 is reported as access denied, distinct from HTTP 429 or a
recognized rate-limit error. Capacity errors and upstream errors remain distinguishable. JSON logs
record operation/tool names, durations and result counts, without queries,
coordinates, credentials or upstream bodies. The `proxy_bytes_total` field counts
bytes in both directions on the proxy connections, including TLS overhead.
Subtract consecutive totals to measure traffic during an isolated test. Totals
reset at process restart and can differ from the provider's billing meter.

`FACEBOOK_REQUEST_INTERVAL_MS` is configurable (100–10000 ms). Rotating source
operations can be updated using `FACEBOOK_SEARCH_DOCUMENT_ID`,
`FACEBOOK_DETAIL_DOCUMENT_ID`, `FACEBOOK_MEDIA_DOCUMENT_ID`, and
`FACEBOOK_LOCATION_DOCUMENT_ID`. These are undocumented source operations and
can change; protocol/radius tests do not guarantee future Facebook availability.

Environment overrides added in Railway should also be represented with `preserve()`
in `.railway/railway.ts` before the next IaC apply; that file manages MCP variables.
The original API and Postgres are deliberately outside its named partial.
