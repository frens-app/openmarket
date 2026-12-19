import Link from "next/link";
import { JsonLd } from "@/components/ui";
import { SITE } from "@/lib/site";
import { Connect } from "./connect";
import { Example } from "./example";
import { endpoint, mcpMetadata } from "./shared";

const title = "Free Facebook Marketplace MCP Server for AI Agents";
const description =
  "Connect your AI assistant to Openmarket MCP to search nearby Facebook Marketplace listings by distance and price. Free with usage limits. No API key required.";
const url = SITE.url + "/mcp";

export const metadata = mcpMetadata("/mcp", title, description);

export default function McpPage() {
  return (
    <article className="bg-[radial-gradient(ellipse_at_68%_12%,rgba(47,208,138,0.13),transparent_43%)]">
      <JsonLd data={{
        "@context": "https://schema.org",
        "@type": "Service",
        name: "Openmarket MCP",
        description,
        url,
        provider: { "@type": "Organization", name: SITE.name, url: SITE.url },
        availableChannel: { "@type": "ServiceChannel", serviceUrl: endpoint },
      }} />
      <div className="mx-auto grid max-w-6xl items-center gap-10 px-5 py-12 lg:grid-cols-[1.15fr_1fr] lg:gap-16 lg:py-20">
        <div>
          <p className="font-mono text-sm uppercase tracking-widest text-accent">Openmarket MCP</p>
          <h1 className="mt-5 font-display text-5xl font-bold leading-[1.03] tracking-tight sm:text-6xl lg:text-[4.25rem]">
            Give your AI agent access to <span className="text-accent">Facebook Marketplace.</span>
          </h1>
          <p className="mt-6 max-w-md text-xl leading-8 text-gray-300">
            Connect ChatGPT, Claude, Codex, or another MCP client to search nearby listings, compare prices, and read seller descriptions.
          </p>
          <a href="#connect" className="mt-8 inline-block rounded-xl bg-accent px-6 py-4 text-lg font-semibold text-on-accent hover:bg-accent-soft">
            Connect your agent ↓
          </a>
          <p className="mt-4 text-sm text-gray-400">Free with usage limits · Read-only · No API key</p>
        </div>
        <Example />
      </div>
      <section className="mx-auto max-w-6xl px-5 pb-14">
        <h2 className="font-display text-2xl font-bold">One connection, no extra accounts</h2>
        <ul className="mt-5 grid gap-x-6 gap-y-3 sm:grid-cols-2 lg:grid-cols-3">
          {[
            "Free with usage limits",
            "No Facebook account",
            "No API key",
            "No browser extension",
            "No local server to maintain",
            "Works with compatible remote MCP clients",
          ].map((benefit) => (
            <li key={benefit} className="flex gap-2 text-gray-200">
              <span aria-hidden className="text-accent">✓</span>{benefit}
            </li>
          ))}
        </ul>
        <p className="mt-6 leading-7 text-gray-400">
          Use Claude, Claude Code, Codex, Cursor, or ChatGPT where your plan and
          workspace allow custom remote MCP servers without authentication.
        </p>
      </section>
      <section id="connect" className="scroll-mt-16 border-y border-white/10 bg-card">
        <div className="mx-auto grid max-w-6xl gap-7 px-5 py-12 lg:grid-cols-[1fr_2fr] lg:py-16">
          <div>
            <h2 className="font-display text-3xl font-bold">Connect Openmarket</h2>
            <p className="mt-3 max-w-xs leading-7 text-gray-400">Use the server URL in a compatible assistant or choose a terminal command.</p>
          </div>
          <Connect endpoint={endpoint} />
        </div>
      </section>
      <nav aria-label="MCP guides" className="mx-auto grid max-w-6xl gap-4 px-5 pt-12 sm:grid-cols-2 lg:grid-cols-4">
        {[
          ["chatgpt", "Connect ChatGPT", "ChatGPT on the web"],
          ["claude", "Connect Claude", "Claude apps and Claude Code"],
          ["codex", "Connect Codex", "Codex app and command line"],
          ["compare", "Compare MCP servers", "Pricing, sign-in, and tools"],
        ].map(([slug, label, detail]) => (
          <Link key={slug} href={`/mcp/${slug}`} className="rounded-2xl border border-white/10 bg-card p-5 hover:border-accent">
            <span className="font-display text-xl font-bold text-accent">{label} →</span>
            <span className="mt-2 block text-gray-400">{detail}</span>
          </Link>
        ))}
      </nav>
      <section className="mx-auto max-w-3xl px-5 pt-16">
        <h2 className="font-display text-3xl font-bold">How close are the results?</h2>
        <p className="mt-4 leading-7 text-gray-300">
          By default, Openmarket checks each listing’s approximate coordinates against your radius.
          In a one-mile search for desks in Portland, Oregon, that check ruled out 19 of 24 listings.
          Fast mode can include city-only matches outside your radius.
        </p>
        <Link className="mt-4 inline-block text-accent hover:underline" href="/guides/introducing-openmarket-mcp">
          See the Portland search results →
        </Link>
      </section>
      <section className="mx-auto max-w-3xl px-5 py-16">
        <h2 id="how-it-works" className="mb-6 scroll-mt-24 font-display text-3xl font-bold">How it works</h2>
        {[
          ["Can Claude search Facebook Marketplace?", "Yes. Add Openmarket as a custom connector in Claude or as an HTTP server in Claude Code. Ask Claude to find public listings within your budget and check the descriptions for details like dimensions."],
          ["Can ChatGPT search Facebook Marketplace?", "Yes, if your account supports custom MCP servers. Install Openmarket in ChatGPT on the web and select it with @ in a chat. Ask for nearby listings with prices and original links."],
          ["Do I need a Facebook login or browser cookies?", "No. Openmarket searches public Facebook Marketplace listings while signed out. You never need to share your Facebook password, cookies, or browser session with Openmarket."],
          ["Can my agent message sellers or buy an item?", "No. Openmarket is read-only. Your agent can draft a question about an item, but you open the original listing to contact the seller or make an offer."],
          ["Which tools does Openmarket MCP provide?", "Openmarket exposes two read-only tools through the Model Context Protocol (MCP). search_listings finds public Facebook Marketplace listings by keyword, radius, and optional price range. get_listing takes a listing ID and retrieves details like the seller’s description. Open the listing link to message the seller or make an offer."],
          ["Can I search Facebook Marketplace within a specific radius?", "Yes. Choose a radius in miles or kilometers around a city center, neighborhood, US street address, or coordinates. By default, Openmarket only returns listings with a published location inside your radius. Distances are straight-line estimates from approximate locations. Confirm pickup details before traveling."],
          ["What changes in fast mode?", "With strict_distance set to false, Openmarket can return listings based on the city alone. These can be outside your radius and have no distance estimate. Keep strict distance on if the mileage matters."],
          ["Does Openmarket search every listing?", "Each search checks up to 24 candidates on one page and returns up to 10 results. Ask your assistant for the filter summary to see how many it checked and why it excluded listings."],
          [
            "Why is it free?",
            "We want as many people and AI agents as possible to be able to search Facebook Marketplace. We’d like to bring that same access to other shopping sites, too. We’ve put a lot of work into keeping each search inexpensive so we can cover the cost ourselves. If it ever costs more than we can afford, we’ll revisit how we pay for it. For now, our goal is to keep access free for everyone.",
          ],
          ["Is Openmarket a free Facebook Marketplace MCP server?", "Yes. Search and listing details are free. Openmarket limits how many requests it handles at once. If your agent hits a capacity limit, wait before trying again."],
        ].map(([question, answer]) => (
          <details key={question} className="faq-item border-t border-white/10">
            <summary>{question}</summary>
            <p>{answer}</p>
          </details>
        ))}
      </section>
    </article>
  );
}
