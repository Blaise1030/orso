import type { Device } from "@/components/ui/browser-frame";
import type { TimelineItem } from "@/core/types";
import { htmlComments } from "./markdownText";

/**
 * A screenshot comment pinned to the area it was left on. The daemon writes each one into its
 * review as a hidden `<!-- orso:pin {…} -->` line (see `wails/review/shots.go`), with the area in
 * the page's own CSS px; this reads them back.
 */
export interface ReviewPin {
  /** `{timeline index}-{n}`: unique in the conversation. */
  id: string;
  /** Numbered across the conversation, oldest first. */
  label: string;
  side: "change" | "live";
  path: string;
  device: Device;
  x: number;
  y: number;
  width: number;
  height: number;
  /** "author: first line of the note". */
  title: string;
  /** Index of its review in the timeline. */
  review: number;
}

const PREFIX = "orso:pin ";
const DEVICES: Device[] = ["desktop", "tablet", "mobile"];
const px = (v: unknown) => (typeof v === "number" && Number.isFinite(v) && v >= 0 ? v : null);

/** Each item's heading, `### {n}. {title}`, by number. */
function headings(body: string): Map<number, string> {
  const out = new Map<number, string>();
  for (const m of body.matchAll(/^### (\d+)\. (.*)$/gm)) out.set(Number(m[1]), m[2]!.trim());
  return out;
}

/** Every pin in the conversation's reviews, oldest first; ones it can't read are skipped. */
export function reviewPins(items: TimelineItem[]): ReviewPin[] {
  const pins: ReviewPin[] = [];
  items.forEach((item, index) => {
    if (item.kind !== "review" || !item.body) return;
    const titles = headings(item.body);
    for (const comment of htmlComments(item.body)) {
      const text = comment.trim();
      if (!text.startsWith(PREFIX)) continue;
      let raw: Record<string, unknown>;
      try {
        raw = JSON.parse(text.slice(PREFIX.length));
      } catch {
        continue;
      }
      const n = raw.n;
      const device = typeof raw.viewport === "string" ? (raw.viewport.split(" ")[0] as Device) : null;
      const [x, y, width, height] = [px(raw.x), px(raw.y), px(raw.w), px(raw.h)];
      if (
        typeof n !== "number" ||
        (raw.side !== "change" && raw.side !== "live") ||
        typeof raw.path !== "string" ||
        !device ||
        !DEVICES.includes(device) ||
        x === null ||
        y === null ||
        !width ||
        !height
      ) {
        continue;
      }
      const heading = titles.get(n);
      pins.push({
        id: `${index}-${n}`,
        label: String(pins.length + 1),
        side: raw.side,
        path: raw.path,
        device,
        x,
        y,
        width,
        height,
        title: heading ? `${item.author}: ${heading}` : item.author,
        review: index,
      });
    }
  });
  return pins;
}
