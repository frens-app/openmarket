# Openmarket versus public Marketplace MCPs

December 18, 2026 · source review and offline replay

**Implemented in Openmarket** — Detect contradictory empty feeds, skip
seller-marked sold listings and preserve validated details on gallery failures.
City searches now prioritize same-city cards before checking distances.
Coordinate searches keep source order. No reviewed code demonstrated a signed-out multi-ID query
returning both descriptions and coordinates or a cheaper verified equivalent.

## What we measured

We compared the working copy on `codex/openmarket-mcp` (070fa35 plus local
compression and description changes) with 12 public repository snapshots.
The links below pin the files reviewed. We read code and package contents.
We did not execute third-party code, call Marketplace, use the proxy, test
hosted services or measure competitor traffic during this investigation.
Repository visibility alone does not grant a license to reuse its code.

**Same 14 Aeron cards, two origins.** We took the [December 3 Secondhand
sample](../2026-12-03/audit.json), restored the original card order by ID,
and replayed the previously collected points through the actual Go provider
with a mock HTTP transport. We supplied title, availability and delivery
metadata, with no price constraint. The provider had to request each point
from the mock detail handler. Each trial started with cold caches.

| Two-mile center | Requested limit | In-radius results returned | Detail calls in original order | Calls checking SF-labeled cards first |
| --- | ---: | ---: | ---: | ---: |
| Secondhand city center | 3 | 3 | 7 | 3 |
| Secondhand city center | 10 | 9 | 14 | 14 |
| Original user point | 3 | 1 | 14 | 14 |
| Original user point | 10 | 1 | 14 | 14 |

Secondhand returned all 14. Five were outside its own center's circle.
That center was 2.93 miles from the requested point, where 13 were outside.
The distinction matters even if a tool can resolve the city perfectly.
All four pairs returned identical IDs in identical order. A city label was
only used for ordering. No neighboring town was excluded. Moving SF cards
first saved 4 of 7 detail calls in one trial and none in the other three.
It could change which matches make the limit in other cities. This tests
filtering the same candidates. Live recall and actual pickup addresses are unknown.

**After implementation.** The [provider replay](replay-after.txt) passed the
original card order and labels to a city search with a mocked city resolver.
It reproduced the 7 to 3 reduction in detail calls for limit 3 and the 14
calls for limit 10. Both returned identical IDs in the same order as the
baseline. Counts exclude city resolution and the initial search request.

**Two different Ottawa feeds.** The [Fetchaller fixtures](https://github.com/Averyy/fetchaller-mcp/blob/83b38d015933ee16944e77e386641041556e87f1/tests/fixtures/facebook_marketplace)
both report 15 consumer matches in the cursor. Our provider reads all 15
cards from the populated fixture, with cities but zero descriptions and zero
points. For the empty one the baseline returned success, no rows and
`source_page_limit`. The updated provider returns `upstream_incomplete_results`
when the raw edges are empty and a recognized positive count contradicts
them. The cursor is undocumented. Unknown formats and local exclusions
do not trigger this signal. No automatic retry or HTML fallback is used.

## Source findings

| Implementation | What the public code actually does | Takeaway |
| --- | --- | --- |
| [Secondhand](https://github.com/jlsookiki/secondhand-mcp/blob/d94d4a90839020c132ea570f1f7c5969bed7ee2c/src/marketplaces/facebook/index.ts#L45-L85) | Converts a location to a city and passes radius upstream. Its [distance check](https://github.com/jlsookiki/secondhand-mcp/blob/d94d4a90839020c132ea570f1f7c5969bed7ee2c/src/marketplaces/facebook/locations.ts#L96-L112) selects a matching city page. [Per-item details](https://github.com/jlsookiki/secondhand-mcp/blob/d94d4a90839020c132ea570f1f7c5969bed7ee2c/src/marketplaces/facebook/details.ts#L8-L32) split photos and info, and preserve partial results. | Keep strict listing checks. If photos fail, return validated details with explicit photo status while honoring the cooldown. Its [sold-title check](https://github.com/jlsookiki/secondhand-mcp/blob/d94d4a90839020c132ea570f1f7c5969bed7ee2c/src/marketplaces/facebook/parse.ts#L96-L115) catches explicit seller labels missing from structured flags. |
| [Fetchaller](https://github.com/Averyy/fetchaller-mcp/blob/83b38d015933ee16944e77e386641041556e87f1/src/fetchaller/facebook_marketplace/graphql.py#L174-L210) | Detects cursor/row contradictions. Its [detail flow](https://github.com/Averyy/fetchaller-mcp/blob/83b38d015933ee16944e77e386641041556e87f1/src/fetchaller/facebook_marketplace/listing.py#L114-L162) uses a separate gallery call. [Saved detail responses](https://github.com/Averyy/fetchaller-mcp/blob/83b38d015933ee16944e77e386641041556e87f1/tests/test_facebook_marketplace_graphql.py#L1-L11) explicitly omit fields including map position. | Add the incomplete-feed signal. Small fixture sizes do not establish network savings. |
| [Jacobobber marketplace-search-mcp](https://github.com/Jacobobber/marketplace-search-mcp/blob/8cf5e0a2683a427acbcf9801157128c8939aa495/src/server.js#L57-L113) | Browser-backed metro search. Optional capped deeper checks, early stop and checked/skipped counts. [Required keywords](https://github.com/Jacobobber/marketplace-search-mcp/blob/8cf5e0a2683a427acbcf9801157128c8939aa495/src/server.js#L234-L285) can wait for description text. | Expose actual detail fetch counts, coordinate cache hits and coverage. Our keyword filter can reject a match mentioned only in description. |
| [jdcodes1](https://github.com/jdcodes1/facebook-marketplace-mcp/blob/30fd6d15d1933ecd4bd351729fcdd17a82dae2b9/src/tools/search.ts#L4-L75) | Chrome session. Accepts latitude, longitude and radius. [Parsed cards](https://github.com/jdcodes1/facebook-marketplace-mcp/blob/30fd6d15d1933ecd4bd351729fcdd17a82dae2b9/src/facebook/parser.ts#L19-L52) contain location text. The search handler formats them directly. | Coordinate input alone does not verify each listing. |
| [MaxAI](https://github.com/maxaiassistant77/facebook-marketplace-mcp/blob/8808be39731d8f24472f541aecf0317d4304dfcf/src/marketplaces/facebook.ts#L60-L176) | Fixed 16 km feed parameter, separate per-ID detail and gallery calls. | No arbitrary radius parity in this path. |
| [Atlas OSS](https://github.com/ethanashi/atlas-oss/blob/b2d2893574f5be87cfbda95bd59141811e0c7a42/scripts/local_browser_fetch.mjs#L615-L686) | Normalizes location text and available descriptions. [Concurrent search sharing](https://github.com/ethanashi/atlas-oss/blob/b2d2893574f5be87cfbda95bd59141811e0c7a42/vinted_platform/sites.py#L2649-L2687) collapses identical in-flight calls. | We already coalesce identical misses. Consider broader city text parsing for ordering. |
| [Carl](https://github.com/altendky/carl/blob/7d8ef9d42b78819408b0ad2f2592fa4e0b8adf3a/src/carl/mcp_server.py#L416-L440) | Retained evidence and optional travel estimates, including [driving distance filters](https://github.com/altendky/carl/blob/7d8ef9d42b78819408b0ad2f2592fa4e0b8adf3a/src/carl/core/travel.py#L68-L103). Separately [budgets MCP output bytes](https://github.com/altendky/carl/blob/7d8ef9d42b78819408b0ad2f2592fa4e0b8adf3a/src/carl/io/mcp_response_budget.py#L37-L70). | Compact results and drill-down save context. Trimming returned text does not lower Facebook transfer costs. |
| [fjvalencian](https://github.com/fjvalencian/marketplace-mcp/blob/b47f23ba4bb7812488e20e76255080e9c2d38228/src/tools/search.ts#L29-L60) | Adds listing condition, cursor paging, price scaling, sorting and [placeholder-price heuristics](https://github.com/fjvalencian/marketplace-mcp/blob/b47f23ba4bb7812488e20e76255080e9c2d38228/src/tools/search.ts#L62-L111). | Test pagination on explicit request. Flag suspect prices without hiding genuine free items. |
| [Sniffr](https://github.com/Sniffr/facebook-mcp/blob/8ac5722d828e0ccd1b778360085032c4ee68f895/server.py#L667-L740) | Uses a Facebook session, offers age and sort controls, and delegates to [facebook-gql-scraper](https://github.com/Sniffr/facebook-mcp/blob/8ac5722d828e0ccd1b778360085032c4ee68f895/requirements.txt). | The inspected [PyPI wheel](https://pypi.org/project/facebook-gql-scraper/0.10.0/) separates paginated search, one-item details and media. No demonstrated multi-ID win. |
| [Edmond0511](https://github.com/Edmond0511/fb-marketplace-mcp/blob/790c13c75d8414b2b8755dae53b82afdde668a39/src/server.ts#L13-L21) | Only ping and get-listing are registered in the MCP server, despite search adapter code. [Details](https://github.com/Edmond0511/fb-marketplace-mcp/blob/790c13c75d8414b2b8755dae53b82afdde668a39/src/adapters/facebook/client.ts#L100-L110) request info and media concurrently. | Check actual tool registration. Concurrent requests still use separate bodies. |
| [WilliamAxelC](https://github.com/WilliamAxelC/facebook-marketplace-mcp/blob/fd3c4b535797a63c006b2bc885ac9780be4824df/src/client/facebook-client.ts#L175-L200) | Can return fixture data on blocked searches. [Enabled by default](https://github.com/WilliamAxelC/facebook-marketplace-mcp/blob/fd3c4b535797a63c006b2bc885ac9780be4824df/src/index.ts#L57) in the inspected entry point. | Keep failures visible and never report synthetic stock as live. |
| [Spottable](https://github.com/dannolan/spottable-mcp/blob/73fa473297aa924bcf7b8a9bac886fea63e66de1/server.json) | Published remote connector manifest and README only. | Backend behavior and costs unknown. |

### Release and transport caveats

The [npm Secondhand 0.8.0 release](https://www.npmjs.com/package/secondhand-mcp/v/0.8.0)
has [28 fewer commits than the reviewed main snapshot](https://github.com/jlsookiki/secondhand-mcp/compare/3a974e4acdb0c7fa523520e1de4b54f1585d8088...d94d4a90839020c132ea570f1f7c5969bed7ee2c).
The npm tarball passed its registry integrity check and still separates
listing information and photos. The sold-title heuristic is a source-branch
observation. The earlier benchmark pinned the same Secondhand source commit
as this review. Its median of 2.02 seconds across seven cold searches omitted
the per-listing verification work. No direct latency ranking follows.

[Secondhand](https://github.com/jlsookiki/secondhand-mcp/blob/d94d4a90839020c132ea570f1f7c5969bed7ee2c/src/marketplaces/facebook/queries.ts#L1-L8),
[Edmond0511](https://github.com/Edmond0511/fb-marketplace-mcp/blob/790c13c75d8414b2b8755dae53b82afdde668a39/src/adapters/facebook/queries.ts#L1-L9) and
[Fetchaller](https://github.com/Averyy/fetchaller-mcp/blob/83b38d015933ee16944e77e386641041556e87f1/src/fetchaller/facebook_marketplace/graphql.py#L103-L108)
provide two distinct persisted detail operation IDs different from ours.
They are leads, not evidence of smaller payloads or current availability.
An authorized comparison would require the same ID, point and complete
description, plus settled socket bytes on both sides. Avoid drawing
conclusions from source file sizes or client-side field selection.

## Offline reproduction

The replay also checks listing fields against the archived Ottawa search
and Browse pages. See the [query comparisons](../../../../apps/mcp/QUERY-COVERAGE.md)
for results and the separate direct tests.

With the Go dependencies already cached, pass a checkout of
[Fetchaller at the reviewed commit](https://github.com/Averyy/fetchaller-mcp/tree/83b38d015933ee16944e77e386641041556e87f1)
to `python3 replay.py /path/to/fetchaller-mcp` from this directory.
[The harness](replay_test.go) intercepts all upstream HTTP. The radius
replay uses the ignored local December 3 files and skips if unavailable.
The [baseline](replay.txt) and [updated aggregate output](replay-after.txt)
exclude addresses and listing IDs. The harness checks both Ottawa responses
and, when the local sample is present, checks city-search detail counts and
result IDs against the original ordering.

With the original local files available, `python3 expansion.py` measures ID
overlap when the same search expands from 2 to 10 miles. Overlap was 11/14
for Aeron, 11/15 for standing desk and 14/15 for stroller. For Aeron the
model enumerates all eight possible radius outcomes for three previously
unseen IDs. At limit five the existing coordinate cache saves two to four
detail calls under the model. Prioritizing cached IDs could displace up
to two new results, so the production ordering remains unchanged.
