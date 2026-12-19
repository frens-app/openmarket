"use client";

import { useState } from "react";

export function Connect({ endpoint }: { endpoint: string }) {
  const choices = [
    { name: "Server URL", value: endpoint, help: "Paste this URL into your assistant’s MCP settings. Choose Streamable HTTP and no authentication." },
    { name: "Claude Code", value: "claude mcp add --transport http openmarket " + endpoint, help: "Run this command in your project directory. Open Claude Code and use /mcp to check the connection." },
    { name: "Codex", value: "codex mcp add openmarket --url " + endpoint, help: "Run this command in your terminal, then open a new Codex session and use /mcp to check the connection." },
  ];
  const [selected, select] = useState(0);
  const current = choices[selected];
  return (
    <div>
      <div className="flex flex-wrap gap-2">
        {choices.map(({ name }, i) => (
          <button key={name} aria-pressed={selected === i} onClick={() => select(i)}
            className="cursor-pointer rounded-full border border-white/15 px-2 py-2 text-sm sm:px-4 font-semibold text-gray-300 hover:border-accent aria-pressed:border-accent/40 aria-pressed:bg-accent/10 aria-pressed:text-accent">
            {name}
          </button>
        ))}
      </div>
      <Snippet value={current.value} />
      <p className="text-sm leading-6 text-gray-300">{current.help}</p>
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
  const label = value.startsWith("https://") ? "Copy URL" : "Copy command";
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
