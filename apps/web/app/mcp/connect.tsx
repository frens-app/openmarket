"use client";

import { useState } from "react";

export function Connect({ endpoint }: { endpoint: string }) {
  const choices = [
    { name: "Server URL", value: endpoint, help: "Add a remote MCP server named Openmarket in your assistant’s settings. Paste the URL, choose Streamable HTTP and set authentication to None." },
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
            className="cursor-pointer rounded-full border border-white/15 px-4 py-2 text-sm font-semibold text-gray-300 hover:border-accent aria-pressed:border-accent/40 aria-pressed:bg-accent/10 aria-pressed:text-accent">
            {name}
          </button>
        ))}
      </div>
      <Snippet value={current.value} />
      <p className="leading-7 text-gray-400">{current.help}</p>
    </div>
  );
}

export function Snippet({ value }: { value: string }) {
  return (
    <div className="my-5 flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-white/15 bg-ink p-3 sm:pl-5">
      <code className="min-w-0 flex-auto break-all text-sm text-white select-all">{value}</code>
      <Copy key={value} value={value} />
    </div>
  );
}

function Copy({ value }: { value: string }) {
  const [status, setStatus] = useState("Copy");
  return (
    <button type="button" aria-live="polite"
      className="cursor-pointer rounded-xl bg-accent px-5 py-2 font-semibold text-on-accent hover:bg-accent-soft"
      onClick={async () => {
        try {
          await navigator.clipboard.writeText(value);
          setStatus("Copied!");
        } catch {
          setStatus("Select and copy manually");
        }
        setTimeout(() => setStatus("Copy"), 2500);
      }}>
      {status}
    </button>
  );
}
