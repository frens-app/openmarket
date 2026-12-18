# Signed-out Marketplace field coverage

December 18, 2026. The goal is to replace individual detail reads with a
single page containing listing IDs, approximate coordinates and descriptions.
Each usable point must belong to the listing being returned. The buyer's
location, a place selected on the map and a city label cannot prove that an
item falls within the requested radius.

## Direct search and detail comparison

We used a signed-out HTTP client with no cookie jar and no residential proxy.
The first run made five reads with at least 15 seconds between them. The query
was `desk` within 5 km of San Francisco Civic Center. The comparison used our
client for every operation, so it measures query shapes rather than the
performance of competitors' hosted services.

| Search operation | Cards | City labels | Listing points | Descriptions | Compressed body |
| --- | ---: | ---: | ---: | ---: | ---: |
| Openmarket pagination | 15 | 15 | 0 | 0 | 6,929 B |
| [Secondhand search](https://github.com/jlsookiki/secondhand-mcp/blob/d94d4a90839020c132ea570f1f7c5969bed7ee2c/src/marketplaces/facebook/queries.ts#L50-L99) with local pickup settings | 15 | 15 | 0 | 0 | 7,217 B |

Neither feed exposed a recognized per-item distance field. The alternate
search adds buyer location, topic variables and disables deferred noncritical
fields. Both used Brotli. The first request opened the HTTP/2 connection,
so the feed table compares body sizes only.

Three full detail queries used the same first listing and a warm HTTP/2
connection. All returned the same ID, nonempty description, coordinate pair,
title, formatted price and availability. Each returned a single GraphQL record.

| Detail query | Data bytes decoded | Extension bytes decoded | Brotli body | Socket bytes | Time |
| --- | ---: | ---: | ---: | ---: | ---: |
| Openmarket | 9,593 | 430,731 | 98,092 | 104,833 | 1,029 ms |
| [Secondhand](https://github.com/jlsookiki/secondhand-mcp/blob/d94d4a90839020c132ea570f1f7c5969bed7ee2c/src/marketplaces/facebook/queries.ts#L121-L141) | 18,254 | 430,864 | 99,553 | 105,434 | 1,245 ms |
| [Fetchaller](https://github.com/Averyy/fetchaller-mcp/blob/83b38d015933ee16944e77e386641041556e87f1/src/fetchaller/facebook_marketplace/graphql.py#L279-L304) | 18,209 | 430,864 | 99,733 | 105,750 | 1,100 ms |

Socket bytes cover both directions below TLS with one second to settle.
These are single comparisons. The sub-1% differences do not establish a
winner. All three detail shapes carried roughly the same amount of web
metadata. Keep the existing detail query. [Early close](BANDWIDTH.md) can
miss a correction to the point or a rate-limit error.

## Other multi-listing surfaces

All four additional signed-out GraphQL operations succeeded directly.
We checked every response record, including incremental Browse data. The
Search inputs requested `desk` within 5 km. Browse requested general
recommendations within 65 km. Both were centered on San Francisco Civic
Center. Browse tests field availability only and has no keyword constraint.

| Operation | Document | Records | Cards | City labels | Points | Descriptions | Brotli body |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: |
| MarketplaceCometBrowseFeedLightPaginationQuery | `28036163469355579` | 8 | 26 | 26 | 0 | 0 | 10,498 B |
| CometMarketplaceSearchContentContainerQuery | `29067770479589887` | 1 | 15 | 15 | 0 | 0 | 7,406 B |
| MarketplaceCometBrowseFeedLightContainerQuery | `28969242982750426` | 8 | 26 | 26 | 0 | 0 | 10,512 B |
| [Older search document](https://github.com/Averyy/fetchaller-mcp/blob/83b38d015933ee16944e77e386641041556e87f1/src/fetchaller/facebook_marketplace/graphql.py#L103-L108) | `7111939778879383` | 1 | 15 | 15 | 0 | 0 | 6,729 B |

The two earlier pagination document IDs were `27212616558440397` and
`27517490627932547`. Across all six feeds there were 112 card observations,
including possible repeats. All 112 had city labels. Zero had recognized
listing points, descriptions or distances. The last four responses also
contained no recognized coordinate, description, distance or multi-ID keys
in a scan of the complete JSON. We found no evidence of those values
being supplied separately from the cards in later frames.

An independent GET of the public San Francisco desk search page returned
HTTP 200 and 571,008 decoded bytes but no extractable cards. We stopped
that run. It gives no evidence about available inventory. The GraphQL
tests above ran separately after the cooldown.

The [saved Ottawa fixtures](https://github.com/Averyy/fetchaller-mcp/tree/83b38d015933ee16944e77e386641041556e87f1/tests/fixtures/facebook_marketplace)
contained 15 search cards and 26 Browse cards, with city labels for all.
Each page carried two coordinate pairs in page-level metadata. None was
attached to an item. The search page used
`CometMarketplaceSearchContentContainerQuery`. The Browse page used
`MarketplaceCometBrowseFeedLightContainerQuery`. A general listing tile
can contain both a product catalog ID and a Marketplace ID. Count it once by
the nested listing ID to avoid double-counting.

## Batch candidates

- Our [two-ID control](../../tools/probe/mcp-reliability/2026-12-03/README.md#location-batching)
  returned zero usable targets with error 1675002. Both items worked
  individually. The [earlier investigation](../../tools/probe/detail_graphql/combined-results-2026-10-02.json)
  also saw same-document and mixed-document batches rejected. No rejected
  request was repeated in this investigation.
- [Memo23](https://apify.com/memo23/facebook-marketplace-status-check)
  accepts a list of IDs and describes one GraphQL request per listing.
  [Alpha Scraper](https://apify.com/alpha-scraper/facebook-marketplace-scraper/api/openapi)
  explicitly describes one extra request per listing for coordinates and
  descriptions. A single client call can still require many upstream reads.
- [Meta Content Library](https://developers.facebook.com/documentation/meta-content-library/content-library-api/guides/fb-marketplace)
  can select fields across Marketplace search results. [Eligibility and review](https://developers.facebook.com/documentation/meta-content-library/get-access)
  restrict this to approved researchers. It cannot serve the signed-out public MCP.

Keep per-listing verification for strict radius searches. Revisit batching
when a signed-out page actually requests several listing IDs together or
ships item-specific coordinates in a feed. Validate any candidate against
individual reads for the same IDs, including complete descriptions, both
coordinate values and all trailing errors. A city label alone is insufficient.

## Local performance checks

The branch negotiates Brotli and gzip on search as well as detail. Offline
recompression of the same 43,660-byte Ottawa JSON fixture produced 6,581
bytes with gzip and 6,125 with Brotli at level 4. At level 6 the sizes were
6,361 and 5,848. The 7–8% difference applies only to this feed body using
local encoders. It does not predict Facebook's compression levels or proxy bills.

A single successful JSON record can be validated without constructing
the resource tree in memory. The new decoder takes this path only for a
complete document with data and no errors or patches. Other responses go
through the existing streaming decoder. On a synthetic 442 KB response
with 2,048 resource objects, median decode time fell from 2.34 ms to 1.64 ms
and allocations from 2.55 MB to 12.6 KB per decode (three 600 ms trials
per version on an Apple M4 Max). This excludes reading, decompression and
network costs. It saves no transfer bytes.

## Reproduction

From `apps/mcp`, use the [offline replay](../../tools/probe/mcp-competition/2026-12-18/README.md#offline-reproduction)
for the archived pages. Benchmark the synthetic response with
`go test ./internal/marketplace -run '^$' -bench '^BenchmarkGraphEnvelope$' -benchmem -count=3 -benchtime=600ms`.

The opt-in live tests are separate runs. Set `MCP_OPERATION_PROBE=direct`
for `TestOperationProbe` or `MCP_PAGE_PROBE=direct` for `TestPageProbe`.
Run only the selected test using `go test ./internal/marketplace -run '^TestName$' -count=1 -v`.
Each uses at most five reads with at least 15 seconds between them and
shares the ten-minute local cooldown. The tests log aggregate measurements
and public operation metadata. They do not save listing contents.
