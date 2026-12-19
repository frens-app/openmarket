import { Snippet } from "../connect";
import { endpoint, mcpMetadata, SetupGuide } from "../shared";

export const metadata = mcpMetadata(
  "/mcp/codex", "Search Facebook Marketplace with Codex",
  "Set up Openmarket in the Codex app or CLI to find nearby Facebook Marketplace listings by distance and price. Includes a sample search and connection checks.",
);

export default function CodexGuide() {
  return (
    <SetupGuide client="Codex">
      <h2>In the Codex app</h2>
      <ol className="list-decimal space-y-3 pl-6 leading-7 text-gray-300">
        <li>Open Settings, select <strong>MCP servers</strong>, then <strong>Add server</strong>.</li>
        <li>Name the server <code>openmarket</code> and select <strong>Streamable HTTP</strong>.</li>
        <li>Paste the URL above. Leave bearer token and custom header fields empty.</li>
        <li>Save, restart when prompted, and open a new thread.</li>
      </ol>
      <h2>In the Codex CLI</h2>
      <p>Run this once from your terminal.</p>
      <Snippet value={`codex mcp add openmarket --url ${endpoint}`} />
      <p>Run <code>codex mcp list</code> to check registration. Start a new Codex session
        and enter <code>/mcp</code> to inspect the available tools.</p>
      <h2>If the tools are missing</h2>
      <p>Check that the server is enabled and that its URL ends in <code>/mcp</code>.
        If your organization restricts MCP servers, check with your administrator.
        See <a href="https://developers.openai.com/codex/mcp/">OpenAI’s Codex MCP guide</a> for configuration options.</p>
    </SetupGuide>
  );
}
