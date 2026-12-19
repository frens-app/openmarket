import { Snippet } from "../connect";
import { endpoint, mcpMetadata, SetupGuide } from "../shared";

export const metadata = mcpMetadata(
  "/mcp/claude", "Search Facebook Marketplace with Claude and Claude Code",
  "Add Openmarket to Claude as a custom connector or use one Claude Code command to search local Facebook Marketplace listings without a Facebook login.",
);

export default function ClaudeGuide() {
  return (
    <SetupGuide client="Claude">
      <h2>In Claude on the web or desktop</h2>
      <ol className="list-decimal space-y-3 pl-6 leading-7 text-gray-300">
        <li>Open Connectors in Claude. Select <strong>Add</strong>, then <strong>Add custom connector</strong>.</li>
        <li>Paste the server URL above, including the final <code>/mcp</code>, and continue.</li>
        <li>Check the name is Openmarket. Choose <strong>No sign-in</strong> and select Add.</li>
        <li>Enable Openmarket in a new conversation.</li>
      </ol>
      <p>If the option is missing on a managed account, ask a workspace owner to add the connector.
        See <a href="https://support.claude.com/en/articles/11175166-get-started-with-custom-connectors-using-remote-mcp">Anthropic’s connector instructions</a>.</p>
      <h2>In Claude Code</h2>
      <p>Run this in the project directory where you want to use Openmarket.</p>
      <Snippet value={`claude mcp add --transport http openmarket ${endpoint}`} />
      <p>Start Claude Code there and enter <code>/mcp</code> to check the connection.
        If Openmarket is missing, check the directory and run <code>claude mcp list</code> in
        your terminal. See the <a href="https://code.claude.com/docs/en/mcp">Claude Code MCP guide</a> for scope options.</p>
    </SetupGuide>
  );
}
