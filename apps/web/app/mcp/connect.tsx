"use client";

import { useState } from "react";

type Connection = {
  name: string;
  value: string;
  help: string;
  app?: { settings: string; label: string; guide: string };
};

export function Connect({ endpoint }: { endpoint: string }) {
  const choices: Connection[] = [
    { name: "For your agent", value: endpoint, help: "Paste this link into your agent’s MCP settings." },
    {
      name: "ChatGPT", value: endpoint,
      help: "Select +, then Add custom MCP server. Paste the link, name it Openmarket, and install it.",
      app: {
        settings: "https://chatgpt.com/plugins",
        label: "Open ChatGPT Plugins",
        guide: "/mcp/chatgpt",
      },
    },
    {
      name: "Claude", value: endpoint,
      help: "Select Add, then Add custom connector. Paste the link and follow the prompts.",
      app: {
        settings: "https://claude.ai/customize/connectors",
        label: "Open Claude Connectors",
        guide: "/mcp/claude",
      },
    },
    {
      name: "Gemini", value: endpoint,
      help: "On the web, paste the link under Custom apps and select Next. Requires an eligible US personal account.",
      app: {
        settings: "https://gemini.google.com/apps",
        label: "Open Gemini Connected Apps",
        guide: "https://support.google.com/gemini/answer/17209137",
      },
    },
    { name: "Claude Code", value: "claude mcp add --transport http openmarket " + endpoint, help: "Run this command in your project directory. Open Claude Code and use /mcp to check the connection." },
    { name: "Codex", value: "codex mcp add openmarket --url " + endpoint, help: "Run this command in your terminal, then open a new Codex session and use /mcp to check the connection." },
  ];
  const [selected, select] = useState(0);
  const current = choices[selected];
  return (
    <div className="@container">
      <div role="group" aria-label="Choose your agent"
        className="grid grid-cols-[auto_auto_auto] gap-1.5 @min-[540px]:grid-cols-[repeat(6,auto)]">
        {choices.map(({ name }, i) => (
          <button type="button" key={name} aria-pressed={selected === i} onClick={() => select(i)}
            className="cursor-pointer rounded-full border border-white/15 whitespace-nowrap px-1 py-2 text-xs @min-[340px]:text-sm font-semibold text-gray-300 hover:border-accent aria-pressed:border-accent/40 aria-pressed:bg-accent/10 aria-pressed:text-accent">
            {name}
          </button>
        ))}
      </div>
      <Snippet key={current.name} value={current.value} />
      <p className="text-sm leading-6 text-gray-300" aria-live="polite">
        {current.help}
      </p>
      {current.app && (
        <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-sm font-semibold">
          <a className="text-accent hover:underline" href={current.app.settings} target="_blank" rel="noopener noreferrer">
            {current.app.label} ↗
          </a>
          <a aria-label={`${current.name} setup guide`}
            className="text-gray-300 underline underline-offset-4 hover:text-white" href={current.app.guide}>
            Setup guide
          </a>
        </div>
      )}
    </div>
  );
}

export function Snippet({ value }: { value: string }) {
  return (
    <div className="my-3 flex flex-col gap-3 rounded-2xl border border-white/20 bg-card p-3 sm:flex-row sm:items-center sm:pl-5">
      <code className="min-w-0 flex-1 break-all text-center text-sm text-white select-all sm:text-left">{value}</code>
      <Copy key={value} value={value} />
    </div>
  );
}

function Copy({ value }: { value: string }) {
  const label = value.startsWith("https://") ? "Copy link" : "Copy command";
  const [status, setStatus] = useState(label);
  return (
    <button type="button" aria-live="polite"
      className="shrink-0 cursor-pointer rounded-xl bg-accent px-4 py-2 font-semibold text-on-accent hover:bg-accent-soft"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
          setStatus("Copied!");
        } catch {
          setStatus("Select and copy manually");
        }
        setTimeout(() => setStatus(label), 2500);
      }}>
      {status}
    </button>
  );
}
