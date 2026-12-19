import type { Metadata } from "next";
import Link from "next/link";
import { SITE } from "@/lib/site";
import { Snippet } from "./connect";

export const endpoint = "https://mcp.openmarket.io/mcp";

export function mcpMetadata(path: string, title: string, description: string): Metadata {
  const url = SITE.url + path;
  const images = [{
    url: "/mcp/opengraph-image",
    width: 1200, height: 630,
    alt: "Openmarket MCP · Search Facebook Marketplace with your AI assistant",
  }];
  return {
    title, description,
    alternates: { canonical: url },
    openGraph: { type: "website", url, title, description, images },
    twitter: { card: "summary_large_image", title, description, images },
  };
}

export function SetupGuide({ client, children }: {
  client: string;
  children: React.ReactNode;
}) {
  return (
    <article className="mx-auto max-w-3xl px-5 py-16">
      <Link href="/mcp" className="text-accent">← Openmarket MCP</Link>
      <h1 className="mt-6 font-display text-4xl font-bold tracking-tight sm:text-5xl">
        How to search Facebook Marketplace with {client}
      </h1>
      <p className="mt-5 text-lg leading-8 text-gray-300">
        Connect {client} to Openmarket to search public listings and read item descriptions.
        Openmarket is free with usage limits and needs no Facebook login or API key.
      </p>
      <Snippet value={endpoint} />
      <div className="prose-guide">
        {children}
        <h2>Try a search</h2>
        <p className="rounded-2xl border border-accent/25 bg-accent/5 p-5">
          “Use Openmarket to find desks for $100 or less within 5 miles of Portland,
          Oregon. Show the asking prices, distances, and links. Check the descriptions
          for desks up to 42 inches wide. List any missing measurements separately.”
        </p>
        <p>Approve the read-only tools when prompted. Look for <code>search_listings</code> for
          the search and <code>get_listing</code> for item details. If the search works but
          returns no matches, try a wider radius. A city search starts at the city center,
          and listing locations are approximate. By default, Openmarket checks each
          listing’s published location against your radius. Fast browsing can include
          city-only matches outside it.</p>
        <p><Link href="/mcp/compare">Compare Facebook Marketplace MCP servers →</Link></p>
      </div>
    </article>
  );
}
