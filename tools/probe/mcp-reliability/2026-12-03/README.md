# Signed-out retrieval experiment — December 3, 2026

The tested Railway browser did not fix Facebook access. Local direct HTTP and
local fresh-browser requests returned listings; both methods failed from a
fresh Railway diagnostic instance. This supports an environment/egress-related
restriction, but does not prove the exact IP-reputation mechanism or establish
that every Railway region or every residential connection behaves the same way.

## Measured comparison

Fixed direct query: `desk`, center `(37.7793, -122.419)`, radius 5 km, first page
up to 24 candidates. These are individual measurements, not percentiles.

| Environment and request | Result | Duration |
| --- | --- | --- |
| Local Go, production search code | 15 listings, no listing coordinates | 776 ms |
| Local clean Chrome, Marketplace search page | 15 listing links / 15 embedded listings, no listing coordinates | 2,720 ms |
| Local clean Chrome, coordinate-controlled GraphQL search | 15 listings, no listing coordinates | 765 ms |
| Railway Go, production search code | HTTP 200; GraphQL 1675004, `Rate limit exceeded` | 362 ms |
| Railway clean Chromium, Marketplace search page | Redirected to `/login/`; zero listing links or embedded listings | 3,139 ms |
| Railway clean Chromium, coordinate-controlled GraphQL search | HTTP 200; GraphQL 1675004, `Rate limit exceeded` | 40 ms |

Both browser contexts were newly created, with no imported profile and no
`c_user` or `xs` authentication cookie. Facebook issued anonymous cookies;
only cookie names were retained. Browser sessions were closed at the end.
No login, stealth plugins, residential proxy, purchases or seller contact.

Go and browser were tested on the same machine within each environment, with
65 seconds between the direct request and browser test. Local macOS Chrome
and Railway Linux Chromium are not identical operating-system/browser builds.
The browser search-page URL is city-level; its radius was not asserted to be
enforced. Only the explicit GraphQL searches use the fixed coordinate/radius
payload. Access success does not establish accurate radius filtering or recall.

The earlier deployed MCP had also rejected searches. A new temporary service
reproduced that failure on its first diagnostic search. This was not a load
test: there is no measured requests-per-minute threshold. The `PASS` from the
opt-in Go diagnostic means it recorded its observation, not that Facebook
returned successful search results.

Evidence: `local-results.json`, `railway-results.json`. Raw listing text,
photos, cookie values, session tokens and full HTML are not retained.

## Location batching

The browser's initial embedded search data and both successful search responses
contained zero listing coordinates. No additional search GraphQL operation was
observed during the initial browser page load; this is not an exhaustive search
for other persisted operations or payload variants.

Two IDs from the successful local search were tested with the core detail
operation `MarketplacePDPContainerQuery`, document `38856723643971385`:

- Individual control 1: matching target ID and usable coordinates, 1,470 ms.
- Individual control 2: matching target ID and usable coordinates, 1,138 ms.
- One `/api/graphqlbatch/` request containing the same core document for those
  two IDs: HTTP 200, error **1675002**, `Incorrect Query`, `The query provided
  was invalid.`, zero matching targets, 82 ms.

There was no retry after rejection. This establishes that the tested envelope
failed even when both component requests worked. It does not prove batching is
impossible or rule out another supported persisted operation. Parallel separate
requests remain the working method; they are not transport-level batching.

## Competitor evidence

Source snapshots were read from the already-cloned repositories used in the
competitor audit. Exact commits, file links, and relevant line numbers are in
`competitor-source-evidence.json`. No hosted service's private implementation
or production proxy configuration was inspected.

| Product | Public evidence | What it establishes |
| --- | --- | --- |
| [Secondhand MCP](https://github.com/jlsookiki/secondhand-mcp/blob/d94d4a90839020c132ea570f1f7c5969bed7ee2c/src/marketplaces/facebook/transport.ts) | `SMARTPROXY_URL` creates an Undici `ProxyAgent`, used by Facebook GraphQL and HTML search-page requests. Search implementation has an HTML fallback and a 90-second cache. | Proxy support exists in inspected source. It does not prove the hosted service enables it. Its separate Puppeteer helper is used elsewhere; it is not evidence Facebook search always uses a browser. |
| [MaxAI Facebook Marketplace MCP](https://github.com/maxaiassistant77/facebook-marketplace-mcp/blob/8808be39731d8f24472f541aecf0317d4304dfcf/src/marketplaces/facebook.ts) | Same optional `SMARTPROXY_URL` / `ProxyAgent` path on Facebook requests, documented in a code comment as a residential-proxy response to datacenter limits. | Direct source evidence of the option; not a measured proxy success rate. |
| [memo23 on Apify](https://apify.com/memo23/facebook-marketplace-scraper-ppe) | Recommends Apify Residential and provides a US residential-proxy example; exposes delays, concurrency, retries and optional cookies. Details/precise location are per-listing enrichment. | Vendor-documented deployment strategy, not an independently benchmarked service. |
| [curious_coder on Apify](https://apify.com/curious_coder/facebook-marketplace) | Says proxies are managed internally; user chooses country. Documents how proxy country and login state affect results. | Vendor-documented managed-proxy strategy; proxy type and reliability are not independently verified. |
| [coregent on Apify](https://apify.com/coregent/facebook-marketplace-scraper) | Says residential is required on Apify because datacenter requests hit login redirects and rate-limited data queries. | Vendor claim closely matches our observed failure pattern; small public adoption means it is supporting evidence, not authoritative proof. |
| [jdcodes1 MCP](https://github.com/jdcodes1/facebook-marketplace-mcp) | Requires an active Facebook login in Chrome and reuses its cookies for GraphQL. Documents a three-requests-per-minute limiter. | A different authenticated operating model; not a solution demonstrated for our signed-out requirement. |

## Decision

Keep the current Railway MCP API and adapter contract. The most informative
next deployment experiment is a signed-out retrieval worker on the user's local
network, or a small controlled test through a reputable residential proxy.
Neither was configured in this test. Local success is encouraging evidence,
not a guarantee of ongoing reliability or production capacity.

Use the existing cache and bounded fan-out for coordinates. A database or
batching does not address the initial search's rejection. Continue respecting
explicit cooldowns. No evidence here justifies treating missing coordinates as
inside-radius or returning an access error as an empty successful search.

## Reproduction and cleanup

`probe.mjs` launches a fresh browser using `puppeteer-core`; set `CHROME_PATH`
and optionally `PUPPETEER_MODULE` to installed dependencies. `GO_PROBE` points
to a compiled test binary from `apps/mcp/internal/marketplace`, compiled with:

```sh
cd apps/mcp
go test -c -o /tmp/openmarket-search-probe ./internal/marketplace
```

The Go diagnostic is opt-in via `MCP_DIAGNOSTIC=1`, runs one search and records
safe error metadata. `TEST_BATCH=1` enables the bounded two-ID location probe
only after successful browser search. It was enabled only locally.

The Dockerfile expects an isolated build context containing the MCP module's
`go.mod`, `go.sum`, `internal/`, and this probe directory as `probe/`. It contains
no application API key, Facebook credentials or workspace secrets.

Temporary Railway service: `mcp-retrieval-probe`,
`9a64da9d-466e-43c6-bd7b-835c4a3f3152`; deployment
`f96d0b2e-6710-4673-9678-2f0aa7316520`. The test service was removed after saving
results. The production MCP service was not redeployed or reconfigured.
