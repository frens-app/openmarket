# Openmarket website

Run `pnpm install --frozen-lockfile` in `apps/web`, then `pnpm dev`. Run `pnpm build` before shipping. The build downloads Google Fonts.

## MCP launch

Use [openmarket.io/mcp](https://openmarket.io/mcp) for articles, search results and social posts. Give MCP clients `https://mcp.openmarket.io/mcp` over Streamable HTTP with no authentication. Opening the server endpoint directly in a browser can return 405.

The goal is to help someone find nearby public listings in an assistant they already use. Keep the free service, shared limits, read-only access and setup requirements visible. Explain that the default radius check uses approximate coordinates and fast mode allows city-only matches. Keep [the landing page](app/mcp/page.tsx), [guides](lib/guides.ts) and [llms.txt](public/llms.txt) aligned with the live tool descriptions.

### When the branch deploys

- [ ] Check that the landing page, ChatGPT, Claude and Codex guides, comparison and announcement return 200 on the public website. Inspect canonical URLs, social previews and links on mobile. Check that robots.txt and the CDN allow search crawlers including OAI-SearchBot.
- [ ] Verify the domain in Google Search Console and Bing Webmaster Tools. Submit [the sitemap](https://openmarket.io/sitemap.xml), inspect the MCP landing page and check the indexed canonical after crawling.
- [ ] Follow each setup guide in a fresh client. Verify both tools, run one read-only search, and open a listing. Add redacted setup screenshots where a step is hard to find.
- [ ] List the hosted server in relevant MCP directories. Link back to the setup page and check that the server URL in every listing ends in /mcp.

### SEO and generative search follow-up

- [ ] Record weekly impressions, clicks and landing pages for “Facebook Marketplace MCP”, “search Facebook Marketplace with ChatGPT” and “Facebook Marketplace without a login”. Check referrals in web analytics.
- [ ] Track successful URL or CLI snippet copies by client and page. Compare aggregate trends with successful searches, throttling and latency in MCP analytics. A copy only signals intent. Avoid collecting search text, addresses, clipboard contents or persistent identifiers.
- [ ] Monthly, run a fixed set of unbranded questions in fresh ChatGPT, Google and Perplexity sessions. Log the date, model or surface, citation URL and whether the answer gets setup, pricing and radius limits right.
- [ ] Use actual search queries to choose the next guide. Candidates include Cursor setup, read-only alternatives to a Marketplace API and searching without a Facebook account. Expand an existing page when it already answers the question.
- [ ] Recheck competitor pricing and permissions monthly. Keep undocumented behavior marked unknown. Test radius enforcement with the same inputs before publishing comparative accuracy or speed claims.

### Reproducing the Portland example

On December 19, 2026 UTC we called `search_listings` twice with `query="desk"`, `location="Portland, OR"`, `radius_unit="miles"`, `max_price=100`, `limit=10` and `strict_distance=true`. The radius was 5 then 1. The first call reached the result limit after 10 checks. The second reached the one-page limit after 24 checks and excluded 19 for distance. Wall-clock times of 10.6 and 12.2 seconds include network time. Each timing is a single observation.

Space repeat requests out and honor any retry interval. Record the filter summary, stop reason and observation time. For a future benchmark, sample multiple cities, categories and times of day, report errors and separate strict searches from fast searches. Keep seller identities and listing IDs out of published examples.
