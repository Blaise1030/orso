import type { MediaConfig } from "@/core/types";

/**
 * The project file a stored media URL points at (`/uploads/a.png` with
 * `{ input: public/uploads, output: /uploads }` → `public/uploads/a.png`), or null when `src` is
 * not under the library's `output` or would leave its folder.
 */
export function mediaAssetPath(media: MediaConfig | null | undefined, src: string): string | null {
  if (!media || !src) return null;
  const prefix = `${media.output}/`;
  if (!src.startsWith(prefix)) return null;
  let rest: string;
  // A malformed escape (`100%.png`) is left alone: no display rewrite.
  try { rest = decodeURI(src.slice(prefix.length).split(/[?#]/)[0]!); } catch { return null; }
  const parts = rest.split("/");
  if (!rest || parts.some(part => part === "" || part === "." || part === "..")) return null;
  return `${media.input}/${parts.join("/")}`;
}
