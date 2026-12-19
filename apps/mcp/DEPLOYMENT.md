# Openmarket MCP deployment history

## Public release changes

The new build accepts anonymous calls on every hostname. Verify the provider's
proxy spending cap before deploying. See [rollout instructions](README.md#deployment-and-operations).
The December 17 and earlier measurements used private builds with a bearer key.

## December 19, 2026 — DataImpulse comparison on local MCP servers

Used two loopback-only processes from the same local build with analytics
disabled. Each received its own proxy URL through `FACEBOOK_PROXY_URL`.
The test-only Premium value matched the corresponding Railway setting.
No production routing changes were made. The build included the local
request comparison diagnostics. The test used the same 25-mile San
Francisco plant search, fast mode and limit of ten throughout.

The two plans alternated in a fixed order with at least 75 seconds between
calls and more than 150 seconds between calls on each plan. All eight
searches resolved the origin offline and sent one listing-page request
over a fresh connection. None used cached results or hit a local cooldown.
Times below cover the MCP tool call, excluding initialization and discovery.

| UTC | Plan | Client time | Proxy socket bytes | Outcome |
| --- | --- | ---: | ---: | --- |
| 05:47:26 | Premium | 3.507 s | 21671 | 10 city-only matches |
| 05:48:44 | Standard | 2.107 s | 21800 | 10 city-only matches |
| 05:50:01 | Premium | 2.454 s | 21384 | 10 city-only matches |
| 05:51:17 | Standard | 0.833 s | 12124 | GraphQL 1675004 |
| 05:52:35 | Premium | 2.673 s | 21745 | 10 city-only matches |
| 05:53:51 | Standard | 0.734 s | 12201 | GraphQL 1675004 |
| 05:55:09 | Premium | 2.125 s | 21801 | 10 city-only matches |
| 05:56:25 | Standard | 1.135 s | 12129 | GraphQL 1675004 |

Premium succeeded on 4/4 calls (median 2.564 s), Standard on 1/4 (2.107 s).
All three rejections were HTTP 200 with a Facebook GraphQL rate-limit code
for a request body previously accepted on Standard. This test measured
retrieval only. It did not evaluate relevance or verify individual distances.
With 86,601 bytes on Premium at $5/GB and 58,254 bytes on Standard at
$1/GB, the estimated total bandwidth cost was under $0.001. These figures
use decimal GB and local byte counters, which may differ from invoiced usage.
Four observations per plan on one host and query are insufficient to
estimate long-run reliability or attribute the difference to IP reputation.

## December 19, 2026 — production fast search throttle

At 05:17:23 UTC on `7a321d4`, the only recorded fast search failed after a
successful location lookup. The page request returned HTTP 200 with GraphQL
rate-limit code `1675004`. The app had no active cooldown and started its
60-second backoff on this response. Railway measured 1.149 s at the edge.
The app does not log search terms, so the match to the client report is
based on the timing, mode and outcome.

At 05:19:38 UTC, one controlled replay of the reported search succeeded on
`309ba27` after the cooldown and a deployment. The intervening seller rating
change did not alter search request pacing. Both revisions used the proxy.

| Measurement | Failed request | Controlled replay |
| --- | ---: | ---: |
| Place lookup | 1,076 ms | 1,405 ms |
| Listing search | 47 ms | 1,594 ms |
| Search reused connection | Yes | Yes |
| Listing detail requests | 0 | 0 |
| Proxy socket bytes for both operations | 17,382 | 25,745 |
| MCP server response | 1,132 ms | 3,270 ms |

The replay returned four city-only matches from 20 cards in 3.42 s at the
client. Thirteen were excluded by city bounds. Three matches included the
requested species epithet in the title or description. No item distances
were verified. The two runs cannot establish a cause for the rate limit,
which proxy exit was used, or the effect of changing connection reuse.

### Reducing requests before a listing search

The failed listing operation began about 2 ms after the location response.
The previous pacer measured the 500 ms interval between starts, so the
1,076 ms lookup used the entire interval. This observation alone cannot
establish why Facebook rejected the search. The smoke marker is read after
the MCP response and only labels metrics.

For supported US city and state pairs, use the embedded USGS point and send
only the listing operation. San Francisco resolves to 37.775, -122.419444.
All 26,917 indexed points passed the local lookup and city bounds tests.
Equivalent US city spellings share a search cache key. When a Facebook
place lookup is still necessary, reserve a full interval after its success.
Keep shared upstream cooldowns and avoid automatic retries. Compare
`origin_resolver` on completed and failed searches to measure the change.

At 05:26:28 UTC on production revision `e373fb8`, a fresh fast-mode
replay resolved San Francisco locally (`origin_resolver=usgs`) and made
one Facebook request. The listing page succeeded in 2,440 ms, with 18,931
proxy socket bytes. MCP response time was 2,582 ms and the client observed
2,807 ms. Of 15 candidates, nine were city-only matches and three of those
mentioned the species epithet. This verifies the single-request path. A
single successful run cannot determine the change in throttle rate.

### Controlled comparison of normal and smoke requests

At 05:31:11 UTC on the same revision, the next unmarked fast search
used USGS and made one Facebook call on a fresh connection. Facebook
returned HTTP 200 with GraphQL rate-limit code 1675004 in 967 ms. The
tool took 970 ms and the edge measured 976 ms. No local cooldown was
active. The preceding Facebook request was 283 seconds earlier. This
failure required neither a preceding location call nor connection reuse.
The displayed retry delay is the service's minimum backoff. These logs
cannot establish when Facebook will next accept the request.

Before the controlled comparison, across five public deployments from
December 18 at 22:17 UTC through December 19 at 05:31 UTC, all four
unmarked searches and one of eight fresh smoke searches were throttled.
An unmarked search does not identify a client. One other smoke call hit
the result cache and was excluded. A local HTTP regression test compares
the encoded outgoing request from both modes with the same arguments and
cold caches, with both success and GraphQL throttle responses. The headers
and request bodies were identical before transport.

The following production checks on `e373fb8` each used a fresh MCP
initialization, initialized notification, tool discovery, then a single
25-mile fast-mode search with the same plant query, city and limit of ten.
Each trial started at least 75 seconds after the preceding one completed.
Exclude the **two unmarked diagnostic calls** below from organic usage
counts. No client identifiers or raw listing data were collected.

| UTC on Dec 19 | Smoke marker | Search time at client | Returned | Mentioned species epithet |
| --- | --- | ---: | ---: | ---: |
| 05:35:41 | No | 1.332 s | 10 | 0 |
| 05:36:59 | Yes | 2.039 s | 9 | 3 |
| 05:38:16 | No | 1.708 s | 9 | 3 |
| 05:39:48 | Yes | 1.655 s | Throttled | N/A |

All four reached the listing operation once on fresh connections with
offline city resolution. All returned matches were city-only. The last
trial reproduced the reported error with HTTP 200 and GraphQL code
1675004 after 1,373 ms, about 92 seconds after the preceding success.
There were no intervening upstream calls recorded on this deployment.
The run stopped on rejection. Neither the smoke label, a reused connection,
nor the presence of a ChatGPT session is necessary for the failure. The
logs do not identify which upstream quota or proxy exit was involved.

## December 18, 2026 — signed-out seller rating check

A local search returned 15 San Francisco desk listings. We checked the first
three eligible listings using the existing signed-out detail operation, with
15 seconds between requests. One of three had an explicitly public seller
rating and count. The other two yielded no publishable seller statistics.
One additional comparison with the logged-out seller trust display option
enabled yielded no public figures for the second listing. Keep the existing
request variables and read optional public statistics from the normal detail
response. No extra lookup is needed in the service.

The check recorded field presence and transfer size without seller identity,
listing IDs or rating values. This small sample shows availability can vary.
It does not estimate overall coverage.

## December 18, 2026 — local distance mode tests

One fresh local MCP process ran `scripts/smoke.py --fast` against signed-out
Facebook through the configured residential proxy. Calls were spaced 15 seconds
apart. The timings include resolving each origin. Byte counts are differences
between consecutive process totals, excluding the direct Census geocoder call.

| Request | Client time | Facebook calls | Proxy bytes | Result |
| --- | ---: | ---: | ---: | --- |
| Desk, Inner Sunset, 5 km | 2.023 s | 2 | 26,359 | Three city-only matches |
| Bicycle, SF City Hall address, 10 miles | 1.181 s | 1 | 15,295 | Three city-only matches |
| Separate `get_listing` for one desk | 1.768 s | 2 | 111,576 | Published point, distance in miles and five photos |

Neither search fetched individual listings. Both stopped after three matches.
These are single observations on a branch. A comparison with strict mode
would require matched searches under similar conditions.

We also replayed the city labels and published distances for 14 listings
from the December 3 San Francisco audit. We evaluated each label as if the
point were missing, then compared the decision with the saved distance from
the same origin. This isolates the geographic filter before result limits.

| Radius in miles | Accepted by city | Inside by point | Accepted by both |
| ---: | ---: | ---: | ---: |
| 2 | 9 | 1 | 1 |
| 5 | 9 | 9 | 9 |
| 10 | 11 | 9 | 9 |
| 25 | 13 | 13 | 13 |

At two miles eight of the nine city matches fell outside the circle by
published point. Keep `strict_distance` enabled for firm limits. This small
sample cannot establish an accuracy rate for other searches or locations.

## Connection reuse and search throttling

December 18, 2026, production revision `1ac3de5`. Between 22:32 and 22:35 UTC,
three consecutive search-page operations returned HTTP 200 with a GraphQL
throttling signal. The second and third followed 72 and 87 seconds later.
All reached the upstream service. None reached listing verification. The
production log omitted numeric error codes and connection reuse at the time,
so it cannot establish why the provider throttled those particular calls.
Only the third request was a controlled reproduction. We do not log user queries.

A later local page-only test through the same proxy configuration succeeded.
The unchanged production service then completed a controlled 25-mile San
Francisco plant search at 22:40 UTC. One page and 13 detail reads took
14.15 seconds from the client and transferred 1,395,328 socket bytes. Seven
listings passed the radius check. Only three mentioned the requested species
epithet in their title or description. The other four passed the shared
keyword test. Treat relevance and retrieval failures separately.

We also measured three pairs of small HTTPS requests with the Go proxy
transport against the IP check in [DataImpulse's protocol examples](https://docs.dataimpulse.com/proxies/protocols).
Each pair began on a new connection. Requests were spaced 15 seconds apart.
Only route equality was compared in memory. No addresses were recorded.

| Transport | Socket bytes per request | Client time in ms |
| --- | --- | --- |
| New connection | 6,140 / 6,142 / 6,162 | 2,067 / 525 / 792 |
| Reused connection | 190 / 192 / 190 | 419 / 130 / 401 |

Each pair shared an exit address. The three pairs differed. This verifies
connection reuse on the test service only. It does not establish that the
failed searches used the same exit or that switching exits improves results.
The observed mean difference was 5,957 bytes per extra connection. Applying
that estimate to 13 additional connections would add about 77 KB (5.6%) to
the measured search. The real handshake and billed traffic can differ.
Keep connection pooling and existing pacing while measuring the failure
rate for each operation and connection type.

## December 18, 2026 — HTTP/2 receive window tests

[Bandwidth findings and reproducible local replay](BANDWIDTH.md) cover two
direct comparisons, two incomplete proxy runs and 40 local test pairs.
An 8 KiB receive window plus closing early saved 86.6% on one direct
detail. Tests also demonstrate missed errors and location corrections.
This remains a test-only experiment.

## December 18, 2026 — description and location bandwidth experiment

Local direct tests only. No Railway deployment or proxy bill was involved.
The signed-out San Francisco desk feed returned 15 listings, zero descriptions
and zero coordinate pairs. One complete response for a single detail contained
16,119 bytes of GraphQL data and 430,643 bytes of extensions before compression.
Most of the extensions were web resources and module metadata.

Three reads of the same item returned identical IDs, descriptions and points.
Sizes are from sequential requests on a warm connection. Socket counts include
both directions and TLS. Each encoding was sampled once.

| Compression | Response body bytes | Socket bytes |
| --- | ---: | ---: |
| gzip | 112,633 | 119,926 |
| Brotli | 99,442 | 106,275 |
| Zstandard | 102,195 | 109,539 |

Brotli saved 11.4% at the socket in this comparison. In a separate gzip
comparison, omitting optional web and timing form fields increased the body
from 112,791 to 183,568 bytes. The branch keeps the original form fields.

The updated provider returned two results for `desk` within 50 km of San
Francisco Civic Center in 2,978 ms. Both had descriptions and validated
approximate points. It made one search and two Brotli detail requests.
The immediate repeat took under 1 ms and made no new requests. This small
sample does not establish average savings, accuracy or production latency.

### Batch access

The [previous two-ID test](../../tools/probe/mcp-reliability/2026-12-03/README.md)
was rejected. We did not replay rejected requests. No usable signed-out
multi-item operation was verified. [Graph API batching](https://developers.facebook.com/docs/graph-api/batch-requests/)
combines supported Graph API calls. [Marketplace partner batches](https://developers.facebook.com/docs/marketplace/partnerships/itemAPI)
manage a partner's own catalog. [Content Library Marketplace search](https://developers.facebook.com/documentation/meta-content-library/content-library-api/guides/fb-marketplace)
offers field selection under [research access conditions](https://developers.facebook.com/documentation/meta-content-library/get-access).
None documents anonymous batch lookup of public Marketplace item IDs for this service.

## December 17, 2026 — local location and filtering tests

These are branch tests. The Railway measurements below predate this change.
The local mock feed mixed 14 items, including unavailable, irrelevant and
over-budget listings. The service inspected 12, excluded eight before location
checks, used two feed points and requested two details. Two of those four
points were outside the radius. It returned the two matches and stopped.

The signed-out local `desk` search near San Francisco Civic Center returned 15
listings and zero points. All 15 passed the keyword, availability and shipping
checks in this sample. There was no price constraint. A compressed search
response was 7,596 bytes. Two compressed detail responses were 112,460 and
112,704 bytes. In memory, parsing the matching target ID and location consumed
6,536 and 6,646 compressed bytes, respectively.

We then measured one listing twice over a warm direct HTTP/2 connection.
Both responses yielded the same point. The client socket counter includes
requests, responses and TLS overhead in both directions.

| Read strategy | Bytes at completion | Bytes after another second |
| --- | ---: | ---: |
| Full response | 119,278 | Unmeasured |
| Close on matching ID and point | 76,642 | 119,882 |

Data continued arriving after close. This pair showed no bandwidth savings
from early close. It also cannot establish proxy billing or typical latency.
Production keeps full decoding so later errors and patches are honored.
The earlier [batch attempt](../../tools/probe/mcp-reliability/2026-12-03/README.md)
failed. No smaller location-only operation has been verified.

For an opt-in direct check from `apps/mcp`, run
`MCP_LOCATION_PROBE=1 go test ./internal/marketplace -run '^TestLocationProbe$' -count=1 -v`.
Use `MCP_LOCATION_PROBE=compare` to compare a full read with early close
on the same listing. Either mode makes one feed request and at most two
detail requests. The probe uses the default HTTP transport without
`FACEBOOK_PROXY_URL` and logs aggregate measurements only.

## December 17, 2026 — DataImpulse trial on Railway

The [Railway deployment](https://railway.com/project/89a3d084-cf52-4059-8a62-f47c1926c883/service/cece0944-29f9-46fa-bb3c-56c476a82b8d?id=f390aff2-fbdd-47cd-8e33-b1eb22add7f7)
passed its health check. Both signed-out searches and one listing detail lookup
worked through the configured proxy at https://mcp-production-ab462864.up.railway.app/mcp.
The endpoint requires the existing MCP bearer key. Only the Facebook client
uses `FACEBOOK_PROXY_URL`. Both secrets live in Railway service variables.

The December 17 run of `scripts/smoke.py` requested up to three listings per
query. Times include the round trip from the test client to Railway.

| Tool call | Outcome | Time | Proxy traffic |
| --- | --- | ---: | ---: |
| Desk, San Francisco city center, 5 km | Inspected 6, excluded 1 outside, returned 3, farthest 1.93 km | 6.103 s | 746,203 bytes |
| Bicycle, Inner Sunset coordinates, 2 miles | Inspected 15, excluded 13 outside, returned 2, farthest 1.75 mi | 12.782 s | 1,813,025 bytes |
| Immediate bicycle repeat | Identical cached result, no upstream requests | 0.156 s | 0 bytes |
| Desk detail after search | ID matched, location present, 2 photo URLs, core cached | 0.272 s | 5,318 bytes |

The script verified the requested origins, radius conversion and distances
from all five published points. Facebook supplies approximate locations.
The bicycle search stopped at the first source page, so more matches may exist.
The final run logged 25 successful upstream requests, including 21 core
detail lookups. Two cold searches cannot establish sustained reliability.
The proxy counter measures both directions at the socket, including TLS.
At an assumed $1 per decimal GB, the two cold searches average about $1.28
per 1,000 searches at this mix. Provider billing may differ.

During the first rollout, Facebook returned error 1675012 for the fractional
kilometer radius. The same diagnostic query succeeded after rounding up to
4 km for candidate retrieval. The service still enforces the requested
3.218688 km cutoff on those candidates. A regression test covers a point
inside 4 km but beyond two miles. Go race tests and vet passed.

## Historical baseline — December 3, 2026

Direct requests from Railway received Facebook rate-limit errors during the
initial deployment. The same code retrieved public listings locally.

- Endpoint: https://mcp-production-ab462864.up.railway.app/mcp
- Health: https://mcp-production-ab462864.up.railway.app/health
- Railway project: `openmarket` (`89a3d084-cf52-4059-8a62-f47c1926c883`)
- Environment: `production`
- Separate service: `mcp` (`cece0944-29f9-46fa-bb3c-56c476a82b8d`)
- Final code deployment: `7effbff1-b016-44f3-90bd-44b030fcca91` — SUCCESS
- Region: `us-east4-eqdc4a`, one replica
- Authentication: bearer key stored in Railway's MCP_API_KEY and the ignored,
  mode-0600 local `.env.local`. No Facebook credentials.
- Database: none. Existing `api` and Postgres were not modified.

## Measured results

These are individual smoke checks, not latency percentiles or a load test.

| Check | Outcome |
| --- | --- |
| Local anonymous city search, desk, San Francisco, 5 km, limit 3 | 3 listings / 3 inspected, 3.721 seconds |
| Local control with final code | 3 listings / 3 inspected, 3.336 seconds |
| Immediate repeat of same local search | Under 1 ms, in-memory hit |
| Local detail/photos after search enrichment | 104 ms and 175 ms in the two runs; 2 photos |
| Railway initialization and tools/list | Passed; Streamable HTTP protocol 2025-11-25, both tools discoverable |
| Railway process health check | Passed |
| Final Railway city resolution | HTTP 200, successful, 800 ms |
| Final Railway listing search | HTTP 200 containing a recognized GraphQL rate-limit error, 63 ms upstream |
| Final end-to-end Railway search tool call | Error in 1.292 seconds; no successful listings claimed |

Earlier Railway coordinate and city attempts also produced throttling errors.
The final log distinguishes the GraphQL rate limit from an HTTP 403 or 429:
HTTP status alone would have mislabeled it as a successful fetch. The service
starts a cooldown and returns an MCP tool error rather than pretending there
are no listings.

Pinning `Accept-Language` to English made the source city classification work
from Railway. It did not resolve the listing-search rate limit. The local
control used the same final code and succeeded without cookies or login. This
is evidence of an environment-dependent access problem; it does not prove a
specific IP reputation mechanism or that a residential worker will always work.

## Validation and next decision

`go test -race ./...` and `go vet ./...` passed. Tests cover city/coordinate
validation, unit conversion, strict radius rejection, missing locations,
cross-query coordinate reuse, malformed source responses, wrong listing IDs,
403 versus 429, cooldown behavior, MCP schemas and tool errors, bearer auth,
and browser Origin checks.

Source coverage remains limited to 24 candidates per search and approximate
published locations. The live local check returned only three candidates and
had no outside-radius exclusions; synthetic tests exercise exclusions. No
claim of exhaustive recall, exact pickup distance, or production load capacity
has been established.

Keep the Railway MCP endpoint and adapter contract. Before inviting alpha users,
resolve the retrieval access path. A separately tested signed-out retrieval
worker is a possible next experiment; no Mac Mini worker, residential proxy,
login session, database, or fallback browser was configured in this pass.

The deployment used an isolated upload containing only this service's code,
with credentials excluded. It is a CLI deployment, not a configured GitHub
continuous deployment pipeline. `.railway/railway.ts` manages only this MCP
service through a named partial; run a plan before future configuration applies.

## Follow-up: signed-out browser and batching test

The [December 3 reliability experiment](../../tools/probe/mcp-reliability/2026-12-03/README.md)
confirmed exact source error **1675004: Rate limit exceeded** on a fresh Railway
instance. A fresh signed-out browser on that instance redirected to login; its
GraphQL search returned the same error. Local Go and clean-browser controls
each returned 15 listings. A two-listing core/location batch was rejected with
1675002 even though both individual detail requests succeeded.

The diagnostic service was temporary and removed. No browser, proxy or local
retrieval worker has been added to the production MCP.
