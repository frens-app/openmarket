import { mcpMetadata, SetupGuide } from "../shared";

export const metadata = mcpMetadata(
  "/mcp/chatgpt", "How to search Facebook Marketplace with ChatGPT",
  "Connect Openmarket to ChatGPT on the web, try a local search, and check distances and seller descriptions without a Facebook account or API key.",
);

export default function ChatGPTGuide() {
  return (
    <SetupGuide client="ChatGPT">
      <h2>Can I use Openmarket in ChatGPT?</h2>
      <p>Use ChatGPT on the web with an account that can add a custom MCP server.
        If your workspace already offers Openmarket, install it from Plugins and
        skip to the search below. If you can’t add servers, ask your workspace
        admin or check <a href="https://help.openai.com/en/articles/12584461-connecting-custom-mcp-servers-in-chatgpt">OpenAI’s access requirements</a>.</p>
      <h2>Connect Openmarket to ChatGPT</h2>
      <ol>
        <li>Open <strong>Plugins</strong> in ChatGPT. Select <strong>+</strong>, then <strong>Add custom MCP server</strong>.
          In the older Apps interface, look for <strong>Settings → Apps → Create</strong>.</li>
        <li>Enter <strong>Openmarket</strong> as the name. Paste the URL above into
          <strong>Server URL</strong>, including the final <code>/mcp</code>.</li>
        <li>Choose <strong>No authentication</strong>. If asked for a transport, use <strong>Streamable HTTP</strong>.</li>
        <li>Review the connection warning and tools. If you agree, choose <strong>Create as a plugin</strong>,
          then install Openmarket from your plugins.</li>
        <li>Start a chat, type <strong>@</strong> and select <strong>Openmarket</strong>.</li>
      </ol>
      <p>Openmarket receives the search terms and location your assistant sends.
        A neighborhood and city work if you’d prefer to keep your street address private.</p>
      <h2>How do I know the connection worked?</h2>
      <p>Check that ChatGPT lists both <code>search_listings</code> and <code>get_listing</code>.
        Opening the server URL in a browser can show “Method Not Allowed” because the
        endpoint expects MCP requests. Paste the URL in the server settings instead.</p>
      <p>If you see <code>upstream_throttled</code>, the search couldn’t finish.
        Wait for the indicated retry interval before asking again. An empty list
        from a completed search means the listings checked didn’t match your filters.</p>
      <p>See <a href="https://developers.openai.com/api/docs/guides/custom-mcp-server">OpenAI’s custom MCP server guide</a> for more setup help.</p>
    </SetupGuide>
  );
}
