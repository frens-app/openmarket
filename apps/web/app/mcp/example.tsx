"use client";

import { useState } from "react";

const lamps = [
  { name: "Mushroom lamp", price: 45, distance: "0.8 mi", color: "#fb7130", bg: "#f4d5ac", shade: "M10 40a30 26 0 0 1 60 0Z", base: "M35 39h10l5 25H30Z" },
  { name: "Brass table lamp", price: 65, distance: "1.2 mi", color: "#ffe6ad", bg: "#93a9a1", shade: "M24 13h32l9 26H15Z", base: "M38 38h4v21l13 3v3H25v-3l13-3Z" },
  { name: "Blue desk lamp", price: 30, distance: "2.1 mi", color: "#4961c5", bg: "#c3d5ef", shade: "M12 38Q12 14 33 14T54 38Z", base: "M30 16V9h6v5h20v46h9v5H37v-5h15V18H36Z" },
];

export function Example() {
  const [cheap, setCheap] = useState(false);
  return (
    <section aria-label="Example conversation" className="rounded-[2rem] border border-white/15 bg-card p-5 shadow-2xl sm:p-7">
      <p className="mb-5 font-mono text-xs uppercase tracking-widest text-gray-400">Example conversation</p>
      <p className="ml-auto max-w-[90%] rounded-2xl rounded-br-sm bg-[#263b35] px-5 py-3 text-white">
        Find a table lamp {cheap ? "under $50" : "under $75"} within 3 miles of Portland, Oregon.
      </p>
      <div aria-live="polite">
        <p className="my-5 flex items-center gap-2 text-sm text-accent">
          <span aria-hidden>✓</span> {cheap ? "2" : "3"} matches on Facebook Marketplace
        </p>
        {lamps.filter(lamp => !cheap || lamp.price < 50).map(lamp => (
          <div key={lamp.name} className="flex items-center gap-3 border-t border-white/10 py-3">
            <svg aria-hidden viewBox="0 0 80 80" className="size-14 shrink-0 rounded-xl sm:size-16" style={{ background: lamp.bg }}>
              <ellipse cx="40" cy="65" rx="25" ry="3" opacity=".15" />
              <path d={lamp.base} fill={lamp.color} />
              <path d={lamp.base} opacity=".32" />
              <path d={lamp.shade} fill={lamp.color} />
              <path d={lamp.shade} fill="none" stroke="#000" strokeOpacity=".1" />
            </svg>
            <div className="grow">
              <p className="font-semibold">{lamp.name}</p>
              <p className="text-sm text-gray-400">{lamp.distance} away</p>
            </div>
            <span className="text-lg font-semibold">${lamp.price}</span>
          </div>
        ))}
      </div>
      <button className="mt-3 cursor-pointer rounded-full border border-accent/40 px-4 py-2 text-sm font-medium text-accent hover:bg-accent/10"
        onClick={() => setCheap(!cheap)}>
        {cheap ? "Show all under $75" : "Only show lamps under $50"} →
      </button>
    </section>
  );
}
