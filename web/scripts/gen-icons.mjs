// Regenerates the PWA icons from the cube in ../public/icons/favicon.svg.
// Run: node scripts/gen-icons.mjs   (needs `rsvg-convert`, e.g. `brew install librsvg`)
// Writes icon-192/512, maskable-512 and apple-touch-icon PNGs plus the orso-logo/orso-mark SVGs:
// the cube (its dark-theme colours) inside the middle 62.5% of a #0f0f12 square, so Android's mask keeps it whole.
// Also writes wails/build/app-icon.svg and app-icon-nightly.svg, the desktop app icons' sources; rebuild
// wails/build/icon.icns and icon-nightly.icns from them by hand (render the iconset sizes with `rsvg-convert`, then `iconutil -c icns`).
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

const icons = path.resolve(import.meta.dirname, "../public/icons");
const desktopIcons = path.resolve(import.meta.dirname, "../../wails/build");
const favicon = readFileSync(path.join(icons, "favicon.svg"), "utf8");
const viewBox = /viewBox="([^"]+)"/.exec(favicon)?.[1];
const cube = /<\/style>([\s\S]*)<\/svg>/.exec(favicon)?.[1]?.trim();
if (!viewBox || !cube) throw new Error("favicon.svg has no cube");

// The favicon follows the browser theme; an app icon sits on a dark tile, so use its dark values.
const colours = ".body{fill:#f5f5f5;stroke:#f5f5f5}.edge{stroke:#0a0a0a}.ink{fill:#0a0a0a;stroke:#0a0a0a}";
const square = (rx) => `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 512 512" width="512" height="512">
  <rect width="512" height="512"${rx ? ` rx="${rx}"` : ""} fill="#0f0f12"/>
  <svg x="96" y="96" width="320" height="320" viewBox="${viewBox}"><style>${colours}</style>${cube}</svg>
</svg>
`;

// Rounded for places that show the SVG as-is; full-bleed for PNGs the OS masks itself.
for (const name of ["orso-logo.svg", "orso-mark.svg"]) writeFileSync(path.join(icons, name), square(113));

// The nightly build's tile, so the two apps are told apart in the Dock.
const nightly = `
    <linearGradient id="night" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#7c5cff"/>
      <stop offset="1" stop-color="#2a1a78"/>
    </linearGradient>`;

// macOS draws no mask of its own: the tile is an 824 px rounded square inside a 1024 px canvas, with a shadow,
// as Apple's icon grid has it. The cube fills the same 62.5% of the tile as on the other icons.
const desktop = (tile) => `<svg xmlns="http://www.w3.org/2000/svg" width="1024" height="1024" viewBox="0 0 1024 1024">
  <defs>
    <filter id="shadow" x="-20%" y="-20%" width="140%" height="140%">
      <feDropShadow dx="0" dy="10" stdDeviation="14" flood-color="#000" flood-opacity="0.28"/>
    </filter>
    <linearGradient id="rim" x1="0" y1="0" x2="0" y2="1">
      <stop offset="0" stop-color="#ffffff" stop-opacity="0.18"/>
      <stop offset="0.5" stop-color="#ffffff" stop-opacity="0"/>
    </linearGradient>${tile.startsWith("url") ? nightly : ""}
  </defs>
  <g filter="url(#shadow)"><rect x="100" y="100" width="824" height="824" rx="186" fill="${tile}"/></g>
  <rect x="101.5" y="101.5" width="821" height="821" rx="184.5" fill="none" stroke="url(#rim)" stroke-width="3"/>
  <svg x="254.5" y="254.5" width="515" height="515" viewBox="${viewBox}"><style>${colours}</style>${cube}</svg>
</svg>
`;
writeFileSync(path.join(desktopIcons, "app-icon.svg"), desktop("#0f0f12"));
writeFileSync(path.join(desktopIcons, "app-icon-nightly.svg"), desktop("url(#night)"));

const tmp = mkdtempSync(path.join(tmpdir(), "orso-icons-"));
const source = path.join(tmp, "icon.svg");
writeFileSync(source, square(0));
for (const [name, size] of [["icon-192.png", 192], ["icon-512.png", 512], ["maskable-512.png", 512], ["apple-touch-icon.png", 180]]) {
  execFileSync("rsvg-convert", ["-w", String(size), "-h", String(size), source, "-o", path.join(icons, name)]);
}
rmSync(tmp, { recursive: true });
console.log("icons written to", icons);
