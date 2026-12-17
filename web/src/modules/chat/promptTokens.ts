// The composer's text is a plain string (drafts, the queue and sending stay strings). A badge
// in it is its reference text wrapped in two private-use characters, so it can sit anywhere in
// the sentence and is sent in place, as the reference text alone.
import { segmentReferences } from "./references";

const OPEN = "\uE000";
const CLOSE = "\uE001";
const TOKEN = /\uE000([^\uE000\uE001]*)\uE001/g;

export type PromptPart = { kind: "text"; text: string } | { kind: "reference"; full: string };

/** A badge for `full` (a picked element or editor selection's reference text), as composer text. */
export const referenceToken = (full: string) => `${OPEN}${full.replace(/[\uE000\uE001]/g, "")}${CLOSE}`;

/** The composer text as runs of plain text and badges, in order. */
export function promptParts(text: string): PromptPart[] {
  const out: PromptPart[] = [];
  let last = 0;
  for (const m of text.matchAll(TOKEN)) {
    if (m.index > last) out.push({ kind: "text", text: text.slice(last, m.index) });
    out.push({ kind: "reference", full: m[1]! });
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push({ kind: "text", text: text.slice(last) });
  return out;
}

/** What is sent: each badge becomes its reference text, where it sits. */
export const expandReferences = (text: string) => text.replace(TOKEN, "$1");

/** Whether the composer text holds a badge. */
export const hasReference = (text: string) => text.search(TOKEN) >= 0;

/** The badge's label and icon, read from its reference text. */
export function referenceBadge(full: string): { label: string; icon: string } {
  const seg = segmentReferences(full).find((s) => s.kind === "element");
  return seg?.kind === "element" ? { label: seg.label, icon: seg.icon } : { label: "element", icon: "i-hugeicons-cursor-pointer-01" };
}

/** The text with badges as their short labels: the queue preview and chat title. */
export const promptPreview = (text: string) => text.replace(TOKEN, (_, full: string) => referenceBadge(full).label);

/** Give the badge for `from` new reference text (its screenshot arrived); others stay as they are. */
export const replaceReferenceToken = (text: string, from: string, to: string) =>
  text.split(referenceToken(from)).join(referenceToken(to));
