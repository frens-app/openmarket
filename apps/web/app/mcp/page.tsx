import Link from "next/link";
import { JsonLd } from "@/components/ui";
import { SITE } from "@/lib/site";
import { Connect } from "./connect";
import { Example } from "./example";
import { endpoint, mcpMetadata } from "./shared";

const title = "Free Facebook Marketplace MCP Server";
const description =
  "Search nearby Facebook Marketplace listings with ChatGPT, Claude, or Gemini. Compare prices and check distances with Openmarket. No Facebook login or API key required.";
const url = SITE.url + "/mcp";

export const metadata = mcpMetadata("/mcp", title, description);

const questions = [
  {
    question: "Is Openmarket MCP free?",
    answer: "Yes. Openmarket covers the cost of searches and listing lookups. We limit how many requests can run at once. If the service is busy, wait for the suggested retry time. Your AI assistant may require a paid plan to connect custom tools.",
  },
  {
    question: "Do I need a Facebook account?",
    answer: "No. You can search public listings and read descriptions without a Facebook or Openmarket account. You don’t need a browser extension or cookies. Facebook may ask you to sign in to contact a seller.",
  },
  {
    question: "Can ChatGPT search Facebook Marketplace?",
    answer: "Yes, if your account supports custom MCP connections. Add Openmarket in ChatGPT on the web, then type @ in a chat and select Openmarket. Try asking for a specific item, budget, and neighborhood.",
  },
  {
    question: "Can Claude search Facebook Marketplace?",
    answer: "Yes. Add Openmarket as a custom connector in Claude and enable it in your conversation. You can also use the Claude Code command at the top of this page.",
  },
  {
    question: "Can I use Openmarket with Gemini?",
    answer: "If your account has Custom apps, add Openmarket in Connected Apps on the Gemini website. You can then use it on the web or in the mobile app. Google currently limits this feature to eligible personal accounts in the US.",
  },
  {
    question: "Can my assistant message sellers or make an offer?",
    answer: "Openmarket is read-only. Your assistant can draft a message, but you’ll need to open the original Facebook Marketplace listing to send it, make an offer, or arrange pickup.",
  },
  {
    question: "Why did I get only a few results?",
    answer: "Openmarket checks up to 24 listings on one page and returns up to 10. Some may fall outside your radius or budget, or lack a location we can check. Ask your assistant for the filter summary before widening your search.",
  },
  {
    question: "What changes in fast mode?",
    answer: "Fast mode can include listings matched by city alone. Those listings may be outside your radius and won’t have a distance estimate. Keep the default strict distance setting if you have a firm travel limit.",
  },
];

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
      <JsonLd data={{
        "@context": "https://schema.org",
        "@type": "FAQPage",
        mainEntity: questions.map(({ question, answer }) => ({
          "@type": "Question",
          name: question,
          acceptedAnswer: { "@type": "Answer", text: answer },
        })),
      }} />
      <div className="mx-auto grid max-w-6xl items-center gap-10 px-5 py-8 max-[360px]:pt-4 sm:py-12 lg:grid-cols-[1.15fr_1fr] lg:gap-16 lg:py-16">
        <div className="min-w-0">
          <p className="font-mono text-xs uppercase tracking-widest text-accent sm:text-sm">Openmarket MCP</p>
          <h1 className="mt-4 max-[360px]:mt-2 text-balance font-display text-4xl font-bold leading-[1.03] tracking-tight min-[370px]:text-[2.625rem] sm:text-6xl lg:text-[4rem]">
            Free <span className="text-accent">Facebook Marketplace</span> <span className="whitespace-nowrap">MCP Server</span>
          </h1>
          <p className="mt-4 max-w-lg text-base leading-6 text-gray-300 sm:text-lg sm:leading-7">
            Search nearby listings with ChatGPT, Claude, or Gemini.
            Compare prices, check distances, and read seller descriptions.
          </p>
          <section id="connect" aria-label="Connect Openmarket" className="mt-4 scroll-mt-20 sm:mt-6">
            <Connect endpoint={endpoint} />
          </section>
          <p className="mt-3 text-sm text-gray-400">No Facebook login or API key required. Usage limits apply.</p>
        </div>
        <Example />
      </div>

      <div className="mx-auto max-w-6xl px-5">
        <nav aria-label="MCP guides" className="flex flex-wrap items-center gap-x-6 gap-y-3 border-y border-white/10 py-5 text-sm font-semibold">
          <span className="w-full text-gray-300 sm:w-auto">Setup guides</span>
          <Link href="/mcp/chatgpt" className="text-accent hover:underline">ChatGPT</Link>
          <Link href="/mcp/claude" className="text-accent hover:underline">Claude &amp; Claude Code</Link>
          <a href="https://support.google.com/gemini/answer/17209137" className="text-accent hover:underline">Gemini ↗</a>
          <Link href="/mcp/codex" className="text-accent hover:underline">Codex</Link>
          <Link href="/mcp/compare" className="text-accent hover:underline lg:ml-auto">Compare MCP servers →</Link>
        </nav>

        <section className="py-12 sm:py-16">
          <h2 className="font-display text-3xl font-bold tracking-tight sm:text-4xl">What can you ask Openmarket?</h2>
          <p className="mt-4 max-w-2xl leading-7 text-gray-300">
            Openmarket connects your assistant to public Facebook Marketplace listings through
            the Model Context Protocol (MCP). You can use both read-only tools in the same conversation.
          </p>
          <div className="mt-8 grid gap-8 md:grid-cols-2 lg:gap-16">
            <div>
              <h3 className="font-display text-xl font-bold">Find listings nearby</h3>
              <blockquote className="my-4 border-l-2 border-accent pl-4 text-lg leading-7">
                “Find desks for $100 or less within one mile of the city center in Portland, Oregon.
                Show me the closest ones first, with prices and links.”
              </blockquote>
              <p className="leading-7 text-gray-300">
                Your assistant uses <code className="text-sm text-accent">search_listings</code> to
                filter by keyword, location, radius, and optional price range. Ask for a summary
                to see how many listings were excluded and why.
              </p>
            </div>
            <div>
              <h3 className="font-display text-xl font-bold">Check which ones fit</h3>
              <blockquote className="my-4 border-l-2 border-accent pl-4 text-lg leading-7">
                “Which of those desks are 42 inches wide or less? Skip desk converters
                and list any desks with missing measurements separately.”
              </blockquote>
              <p className="leading-7 text-gray-300">
                With <code className="text-sm text-accent">get_listing</code>, your assistant looks up
                a listing by ID to check its description, photos, and availability. It can also
                report the seller’s rating and review count when public.
              </p>
            </div>
          </div>
        </section>

        <section id="how-it-works" className="grid scroll-mt-20 items-center gap-8 rounded-3xl border border-white/10 bg-card p-6 sm:p-9 md:grid-cols-2 lg:gap-16">
          <div>
            <h2 className="font-display text-3xl font-bold tracking-tight">How close are the results?</h2>
            <p className="mt-4 leading-7 text-gray-300">
              Set a radius in miles or kilometers around a city center, neighborhood, US street
              address, or coordinates. By default, Openmarket keeps only listings whose published
              location falls inside that circle.
            </p>
            <p className="mt-3 leading-7 text-gray-300">
              Distances are straight-line estimates based on approximate locations.
              Confirm the pickup spot with the seller before you travel.
            </p>
          </div>
          <figure>
            <figcaption className="font-semibold text-gray-300">Desks within one mile of central Portland, Oregon</figcaption>
            <p className="mt-3 font-display text-3xl font-bold"><span className="text-accent">5 of 24</span> inside the radius</p>
            <div className="my-4 flex h-8 gap-1" aria-hidden="true">
              {Array.from({ length: 24 }, (_, i) => (
                <span key={i} className={`flex-1 rounded-sm ${i < 5 ? "bg-accent" : "bg-white/20"}`} />
              ))}
            </div>
            <p className="text-sm leading-6 text-gray-300">
              In one search on December 19, 2026, Openmarket excluded 19 listings for distance.
              Two of the five nearby results were desk converters.
            </p>
            <Link className="mt-4 inline-block font-semibold text-accent hover:underline" href="/guides/introducing-openmarket-mcp">
              See how the five-mile search compared →
            </Link>
          </figure>
        </section>
      </div>

      <section className="mx-auto max-w-3xl px-5 py-16">
        <h2 id="faq" className="mb-6 scroll-mt-24 font-display text-3xl font-bold tracking-tight">Frequently asked questions</h2>
        {questions.map(({ question, answer }) => (
          <details key={question} className="faq-item border-t border-white/10">
            <summary><h3>{question}</h3></summary>
            <p>{answer}</p>
          </details>
        ))}
        <Link className="mt-6 inline-block font-semibold text-accent hover:underline" href="#connect">Connect your assistant ↑</Link>
      </section>
    </article>
  );
}
