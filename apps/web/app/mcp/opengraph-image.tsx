import { readFile } from "node:fs/promises";
import { join } from "node:path";
import { ImageResponse } from "next/og";

export const alt = "Openmarket MCP · Search Facebook Marketplace with your AI assistant";
export const size = { width: 1200, height: 630 };
export const contentType = "image/png";

export default async function McpImage() {
  const logo = await readFile(join(process.cwd(), "public/logo.png"));
  return new ImageResponse(
    <div style={{
      display: "flex", flexDirection: "column", justifyContent: "space-between",
      width: "100%", height: "100%", padding: "72px 80px", color: "white",
      background: "linear-gradient(120deg, #05060a 35%, #093e33 100%)",
    }}>
      <div style={{ display: "flex", alignItems: "center", fontSize: 36, gap: 18 }}>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img src={`data:image/png;base64,${logo.toString("base64")}`} alt=""
          width={64} height={64} style={{ borderRadius: 16 }} />
        Openmarket MCP
      </div>
      <div style={{ display: "flex", flexDirection: "column", fontSize: 72, fontWeight: 700, lineHeight: 1.15, letterSpacing: -2 }}>
        <div>Search Facebook Marketplace</div>
        <div style={{ color: "#2fd08a" }}>with your AI assistant</div>
      </div>
      <div style={{ display: "flex", fontSize: 30, color: "#d1d5db" }}>
        Free with usage limits · No Facebook login · No API key
      </div>
    </div>,
    size,
  );
}
