import Link from "next/link";
import { mcpMetadata } from "../shared";

export const metadata = mcpMetadata(
  "/mcp/compare", "Facebook Marketplace MCP servers compared",
  "Compare Openmarket, Secondhand MCP, Spottable, and Reduck by price, login requirements, browser setup, and what each agent can do on Facebook Marketplace.",
);

const servers = [
  {
    name: "Openmarket",
    setup: "/mcp#connect",
    pricing: "/mcp#how-it-works",
    cost: "Free with shared capacity limits",
    account: "None",
    facebook: "No",
    extension: "No",
    strict: "Yes, by default",
    descriptions: "Yes, via get_listing",
  },
  {
    name: "Secondhand MCP (cloud)",
    setup: "https://secondhandmcp.com/setup/claude",
    pricing: "https://secondhandmcp.com/pricing",
    cost: "5 searches a month free. Pro starts at $4.99/month.",
    account: "Email or Google",
    facebook: "No",
    extension: "No",
    strict: "Unknown",
    descriptions: "Yes, Pro adds them to top search results",
  },
  {
    name: "Spottable",
    setup: "https://spottableapp.com/mcp/",
    pricing: "https://spottableapp.com/mcp/",
    cost: "Free trials. Starter costs $4.99/month.",
    account: "Spottable OAuth",
    facebook: "No",
    extension: "No",
    strict: "Unknown",
    descriptions: "Yes, via get_listing",
  },
  {
    name: "Reduck",
    setup: "https://reduck.ai/use-cases/facebook-marketplace-mcp",
    pricing: "https://reduck.ai/pricing",
    cost: "Free Starter includes up to 100 script runs. Paid plans start at $20/month.",
    account: "Reduck OAuth",
    facebook: "Yes",
    extension: "Chrome",
    strict: "Unknown",
    descriptions: "Yes, via get_marketplace_listing",
  },
];

const features = [
  ["Service sign-in", "account"],
  ["Facebook login required", "facebook"],
  ["Browser extension required", "extension"],
  ["Checks each result against your radius", "strict"],
  ["Listing descriptions", "descriptions"],
] as const;

export default function ComparePage() {
  return (
    <article className="mx-auto max-w-6xl px-5 py-16">
      <Link href="/mcp" className="text-accent">← Openmarket MCP</Link>
      <h1 className="mt-6 max-w-3xl font-display text-4xl font-bold tracking-tight sm:text-6xl">
        Facebook Marketplace MCP servers compared
      </h1>
      <p className="mt-5 max-w-2xl text-lg leading-8 text-gray-300">
        Want to search without creating another account? Openmarket lets you search public
        listings and read descriptions without an API key, Facebook login or browser extension.
        If you want to message sellers through your agent, compare the account access required below.
      </p>
      <div className="mt-10 overflow-x-auto rounded-2xl border border-white/10">
        <table className="w-full min-w-[850px] table-fixed text-left text-sm leading-6">
          <caption className="sr-only">Hosted Facebook Marketplace MCP services, December 2026</caption>
          <thead className="bg-white/5">
            <tr>
              <th scope="col" className="sticky left-0 w-36 bg-panel p-4">Feature</th>
              {servers.map(server => (
                <th key={server.name} scope="col" className="p-4">
                  <a className="text-accent hover:underline" href={server.setup}>{server.name}</a>
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            <tr className="border-t border-white/10 align-top">
              <th scope="row" className="sticky left-0 bg-panel p-4">Price (USD)</th>
              {servers.map(server => (
                <td key={server.name} className="p-4 text-gray-300 first-of-type:bg-accent/5">
                  {server.cost} <a className="text-accent hover:underline" href={server.pricing}>Plan details</a>
                </td>
              ))}
            </tr>
            {features.map(([label, key]) => (
              <tr key={key} className="border-t border-white/10 align-top">
                <th scope="row" className="sticky left-0 bg-panel p-4">{label}</th>
                {servers.map(server => (
                  <td key={server.name} className="break-words p-4 text-gray-300 first-of-type:bg-accent/5">{server[key]}</td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="mt-4 max-w-3xl text-sm leading-6 text-gray-400">
        We build Openmarket. We reviewed the linked provider pages on December 19, 2026.
        This comparison covers hosted services and excludes the cost of your AI client.
        Providers count searches, credits and script runs differently.
      </p>
      <p className="mt-3 max-w-3xl text-sm leading-6 text-gray-400">
        A radius check means keeping only listings with published coordinates inside the requested
        circle. “Unknown” means we couldn’t confirm that behavior from the linked documentation.
        Openmarket’s optional fast mode allows city-only matches outside the radius.{" "}
        <Link href="/guides/introducing-openmarket-mcp" className="text-accent hover:underline">See our one-mile test.</Link>
      </p>
      <div className="prose-guide max-w-3xl">
        <h2>Which server fits your search?</h2>
        <p>For a quick local search without another login, try Openmarket in{" "}
          <Link href="/mcp/chatgpt">ChatGPT</Link>, <Link href="/mcp/claude">Claude</Link> or <Link href="/mcp/codex">Codex</Link>.
          You’ll open the listing yourself to contact the seller.</p>
        <p>For a search across several resale sites, look at{" "}
          <a href="https://secondhandmcp.com/">Secondhand MCP</a>. For a built-in assessment
          of a listing’s asking price, consider Spottable. If you want your agent
          to post an item or send a message through your Facebook account, Reduck
          offers those actions through its browser extension.</p>
      </div>
    </article>
  );
}
