/**
 * Landscape art used as painted backdrops behind the product previews.
 * Files live in `public/paintings/`; sources and licences are listed in `public/paintings/CREDITS.md`.
 */
const classics = {
  danube: {
    file: "altdorfer-danube.webp",
    width: 1200,
    height: 750,
    title: "Danube Landscape with Wörth Castle",
    artist: "Albrecht Altdorfer",
    date: "c. 1528–30",
  },
  bridge: {
    file: "altdorfer-bridge.webp",
    width: 1200,
    height: 750,
    title: "Landscape with a Footbridge",
    artist: "Albrecht Altdorfer",
    date: "1516",
  },
  toledo: {
    file: "elgreco-toledo.webp",
    width: 1200,
    height: 750,
    title: "View of Toledo",
    artist: "El Greco",
    date: "c. 1598–99",
  },
  alps: {
    file: "verhaecht-alps.webp",
    width: 1200,
    height: 593,
    title: "Alpine Landscape",
    artist: "Tobias Verhaecht",
    date: "c. 1600",
  },
  rocks: {
    file: "valckenborch-rocks.webp",
    width: 1200,
    height: 680,
    title: "Mountainous Landscape",
    artist: "Lucas van Valckenborch",
    date: "1582",
  },
} as const;

export const paintings = {
  ...classics,
  meadow: {
    file: "wildflower-meadow.webp",
    width: 1920,
    height: 1440,
    title: "Wildflower Meadow",
    artist: "Orso",
    date: "2026",
  },
  cedar: {
    file: "cedar-pass.webp",
    width: 1440,
    height: 960,
    title: "Cedar Pass",
    artist: "Orso",
    date: "2026",
  },
  amber: {
    file: "amber-valley.webp",
    width: 1200,
    height: 960,
    title: "Amber Valley",
    artist: "Orso",
    date: "2026",
  },
  inlet: {
    file: "moonlit-inlet.webp",
    width: 1200,
    height: 960,
    title: "Moonlit Inlet",
    artist: "Orso",
    date: "2026",
  },
  daybreak: {
    file: "alpine-daybreak.webp",
    width: 1920,
    height: 1080,
    title: "Alpine Daybreak",
    artist: "Orso",
    date: "2026",
  },
  dusk: {
    file: "hilltown-dusk.webp",
    width: 1920,
    height: 1080,
    title: "Hilltown at Dusk",
    artist: "Orso",
    date: "2026",
  },
} as const;

export type PaintingId = keyof typeof paintings;

/** Picks a stable painting for a seed (e.g. a post id), so each card keeps the same backdrop. */
export const paintingFor = (seed: string): PaintingId => {
  const ids = Object.keys(classics) as PaintingId[];
  // FNV-1a: small, stable hash.
  const n = [...seed].reduce((hash, char) => Math.imul(hash ^ char.charCodeAt(0), 16777619) >>> 0, 2166136261);
  return ids[n % ids.length];
};

/** URL of a painting in `public/paintings/`. */
export const paintingUrl = (id: PaintingId) => `/paintings/${paintings[id].file}`;

/** Intrinsic size of a painting, for `width`/`height` attributes. */
export const paintingSize = (id: PaintingId) => {
  const { width, height } = paintings[id];
  return { width, height };
};

/** Smaller copies of the hero painting, so a phone does not download the 1920 px file. */
const paintingWidths: Partial<Record<PaintingId, readonly number[]>> = {
  daybreak: [640, 960, 1280, 1920],
};

/** `srcset` for a painting that has smaller copies; otherwise `undefined`. */
export const paintingSrcSet = (id: PaintingId) => {
  const widths = paintingWidths[id];
  if (!widths) return undefined;
  const file = paintings[id].file.replace(/\.webp$/, "");
  return widths
    .map((width) => (width === paintings[id].width ? `${paintingUrl(id)} ${width}w` : `/paintings/${file}-${width}.webp ${width}w`))
    .join(", ");
};
