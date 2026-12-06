import type { MediaConfig } from "@/core/types";

/** Normalize catalog `media` (one object or a list) into libraries. */
export function mediaLibraries(media: MediaConfig | MediaConfig[] | null | undefined): MediaConfig[] {
  if (!media) return [];
  return Array.isArray(media) ? media : [{ ...media, name: media.name || "default" }];
}

/** The library a field uses: omitted → first; a name → that one; `false` → none. */
export function libraryForField(
  media: MediaConfig | MediaConfig[] | null | undefined,
  choice: string | false | undefined,
): MediaConfig | null {
  const libs = mediaLibraries(media);
  if (choice === false || !libs.length) return null;
  if (typeof choice === "string") return libs.find(l => l.name === choice) ?? null;
  return libs[0] ?? null;
}

/**
 * The project file a stored media URL points at (`/uploads/a.png` with
 * `{ input: public/uploads, output: /uploads }` → `public/uploads/a.png`), or null when `src` is
 * not under any library's `output` or would leave its folder.
 */
export function mediaAssetPath(
  media: MediaConfig | MediaConfig[] | null | undefined,
  src: string,
): string | null {
  // Longest `output` wins so `/up` does not steal `/uploads/...`, and empty output is last.
  const libs = [...mediaLibraries(media)].sort(
    (a, b) => (b.output?.length ?? 0) - (a.output?.length ?? 0),
  );
  for (const lib of libs) {
    const path = oneLibraryPath(lib, src);
    if (path) return path;
  }
  return null;
}

function oneLibraryPath(media: MediaConfig, src: string): string | null {
  if (!src) return null;
  const prefix = `${media.output}/`;
  if (!src.startsWith(prefix)) return null;
  let rest: string;
  // A malformed escape (`100%.png`) is left alone: no display rewrite.
  try { rest = decodeURI(src.slice(prefix.length).split(/[?#]/)[0]!); } catch { return null; }
  const parts = rest.split("/");
  if (!rest || parts.some(part => part === "" || part === "." || part === "..")) return null;
  return `${media.input}/${parts.join("/")}`;
}
