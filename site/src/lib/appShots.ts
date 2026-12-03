import { getImage } from "astro:assets";
import type { ImageMetadata } from "astro";
import type { AppShotData, AppShotSource } from "./appShotTypes";

export type { AppShotData } from "./appShotTypes";

// Landing shots are captured by hand into src/assets/app/<id>-light.png / -dark.png at 3200x1800
// (see docs/superpowers/specs/2026-12-03-landing-page-redesign-design.md). e2e/scripts/landing-shots.mjs
// still produces the older ids.
const files = import.meta.glob<ImageMetadata>("../assets/app/*.png", { eager: true, import: "default" });
// Clips the script recorded for some shots, served as-is from public/app/.
const clips = new Set(
  Object.keys(import.meta.glob("../../public/app/*.webm")).map((path) => path.split("/").pop()!),
);

const WIDTHS = [640, 960, 1280, 1600, 2400];

function file(id: string, scheme: "light" | "dark"): ImageMetadata {
  const image = files[`../assets/app/${id}-${scheme}.png`];
  if (!image) throw new Error(`Missing app shot ${id}-${scheme}.png — capture it into src/assets/app/`);
  return image;
}

/** True only when both the light and dark PNG of a shot exist. */
export function hasAppShot(id: string): boolean {
  return `../assets/app/${id}-light.png` in files && `../assets/app/${id}-dark.png` in files;
}

async function variant(image: ImageMetadata): Promise<AppShotSource> {
  const widths = WIDTHS.filter((w) => w <= image.width);
  const result = await getImage({ src: image, format: "webp", quality: 82, widths });
  return { src: result.src, srcSet: result.srcSet.attribute };
}

/** Resolve an app shot pair (and its clip, if any) to optimized, URLs. */
export async function appShot(id: string): Promise<AppShotData> {
  const lightFile = file(id, "light");
  const [light, dark] = await Promise.all([variant(lightFile), variant(file(id, "dark"))]);
  const hasVideo = clips.has(`${id}-light.webm`) && clips.has(`${id}-dark.webm`);
  return {
    id,
    // Intrinsic size in CSS pixels (shots are captured at deviceScaleFactor 2).
    width: Math.round(lightFile.width / 2),
    height: Math.round(lightFile.height / 2),
    light,
    dark,
    ...(hasVideo ? { video: { light: `/app/${id}-light.webm`, dark: `/app/${id}-dark.webm` } } : {}),
  };
}

export const appShots = (ids: readonly string[]) => Promise.all(ids.map(appShot));
