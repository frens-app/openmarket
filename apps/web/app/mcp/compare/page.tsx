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
    access: "Remote URL. No account, API key, Facebook login, or extension.",
    tools: "Read-only search by radius and price, listing details, and original links.",
  },
  {
    name: "Secondhand MCP (cloud)",
    setup: "https://secondhandmcp.com/setup/claude",
    pricing: "https://secondhandmcp.com/pricing",
    cost: "5 searches a month free. Pro starts at $4.99/month.",
    access: "Remote connector. Sign in to Secondhand MCP with email or Google.",
    tools: "Search across resale sites. Pro adds descriptions, photos, and distances to top results.",
  },
  {
    name: "Spottable",
    setup: "https://spottableapp.com/mcp/",
    pricing: "https://spottableapp.com/mcp/",
    cost: "Free trials. Starter costs $4.99/month.",
    access: "Remote server with Spottable OAuth sign-in. No Facebook login.",
    tools: "Search, listing photos, local price comparisons, and draft messages.",
  },
  {
    name: "Reduck",
    setup: "https://reduck.ai/use-cases/facebook-marketplace-mcp",
    pricing: "https://reduck.ai/pricing",
    cost: "Free Starter includes up to 100 script runs. Paid plans start at $20/month.",
    access: "Remote server with OAuth, a Chrome extension, and a signed-in Facebook session.",
    tools: "Search, seller profiles, sending messages, and publishing listings with confirmation.",
  },
];

export default function ComparePage() {
  return (
    <article className="mx-auto max-w-6xl px-5 py-16">
      <Link href="/mcp" className="text-accent">← Openmarket MCP</Link>
      <h1 className="mt-6 max-w-3xl font-display text-4xl font-bold tracking-tight sm:text-6xl">
        Facebook Marketplace MCP servers compared
      </h1>
      <p className="mt-5 max-w-2xl text-lg leading-8 text-gray-300">
        Start with what you want your agent to do. Finding a nearby desk takes
        read-only access. Sending a seller a message requires access to your account.
      </p>
      <div className="mt-10 overflow-x-auto rounded-2xl border border-white/10">
        <table className="w-full min-w-[760px] table-fixed text-left leading-6">
          <caption className="sr-only">Hosted Facebook Marketplace MCP services, December 2026</caption>
          <thead className="bg-white/5">
            <tr>{["Service", "Price (USD)", "Setup and sign-in", "Capabilities"].map(label => (
              <th key={label} scope="col" className="p-5">{label}</th>
            ))}</tr>
          </thead>
          <tbody>
            {servers.map(server => (
              <tr key={server.name} className="border-t border-white/10 align-top text-gray-300 first:bg-accent/5">
                <th scope="row" className="p-5">
                  <a className="text-accent hover:underline" href={server.setup}>{server.name}</a>
                </th>
                <td className="p-5">{server.cost} <a className="block text-accent hover:underline" href={server.pricing}>Plan details</a></td>
                <td className="p-5">{server.access}</td>
                <td className="p-5">{server.tools}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <p className="mt-4 max-w-3xl text-sm leading-6 text-gray-400">
        We build Openmarket. We checked the linked provider pages on December 18, 2026.
        This comparison covers hosted services and excludes the cost of your AI client.
        Providers count searches, credits, and script runs differently.
      </p>
      <div className="prose-guide max-w-3xl">
        <h2>Which server fits your search?</h2>
        <p>For a quick local search without another login, try Openmarket in{" "}
          <Link href="/mcp/claude">Claude</Link> or <Link href="/mcp/codex">Codex</Link>.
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
