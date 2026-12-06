import { describe, expect, it } from "vitest";
import type { TimelineItem } from "@/core/types";
import { reviewPins } from "./pins";

const pin = (o: Record<string, unknown>) => `<!-- orso:pin ${JSON.stringify(o)} -->`;
const review = (author: string, body: string | null): TimelineItem => ({
  kind: "review",
  author,
  at: "2026-12-05T10:00:00Z",
  verdict: "commented",
  body,
});

describe("reviewPins", () => {
  it("reads each review's pinned areas, numbered across the conversation, titled by their heading", () => {
    const first = [
      "Two things.",
      "### 1. Hero is cut off",
      "Page: `/pricing` (change, mobile 390px)",
      pin({ n: 1, path: "/pricing", side: "change", viewport: "mobile 390px", x: 10, y: 1800, w: 300, h: 120 }),
      "### 2. Old copy",
      "Page: `/` (live, desktop)",
      pin({ n: 2, path: "/", side: "live", viewport: "desktop", x: 0, y: 0, w: 50, h: 40 }),
    ].join("\n\n");
    const second = ["### 1. Logo", pin({ n: 1, path: "/", side: "change", viewport: "tablet 768px", x: 1, y: 2, w: 3, h: 4 })].join("\n\n");
    const items: TimelineItem[] = [
      review("ada", first),
      { kind: "comment", id: 1, author: "bo", at: "2026-12-05T11:00:00Z", body: pin({ n: 1, path: "/", side: "change", viewport: "desktop", x: 0, y: 0, w: 9, h: 9 }), url: "u" },
      review("bo", null),
      review("cy", second),
    ];
    expect(reviewPins(items)).toEqual([
      { id: "0-1", label: "1", side: "change", path: "/pricing", device: "mobile", x: 10, y: 1800, width: 300, height: 120, title: "ada: Hero is cut off", review: 0 },
      { id: "0-2", label: "2", side: "live", path: "/", device: "desktop", x: 0, y: 0, width: 50, height: 40, title: "ada: Old copy", review: 0 },
      { id: "3-1", label: "3", side: "change", path: "/", device: "tablet", x: 1, y: 2, width: 3, height: 4, title: "cy: Logo", review: 3 },
    ]);
  });

  it("skips pins it can't read, and ignores markers inside code", () => {
    const body = [
      "<!-- orso:pin {not json} -->",
      pin({ n: 1, path: "/", side: "sideways", viewport: "desktop", x: 0, y: 0, w: 1, h: 1 }),
      pin({ n: 2, path: "/", side: "change", viewport: "watch 200px", x: 0, y: 0, w: 1, h: 1 }),
      pin({ n: 3, path: "/", side: "change", viewport: "desktop", x: -1, y: 0, w: 1, h: 1 }),
      "```",
      pin({ n: 4, path: "/", side: "change", viewport: "desktop", x: 0, y: 0, w: 1, h: 1 }),
      "```",
    ].join("\n");
    expect(reviewPins([review("ada", body)])).toEqual([]);
  });
});
