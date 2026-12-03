import { appShot, hasAppShot, type AppShotData } from "./appShots";

export type LandingShotId =
  | "hero-workspace"
  | "task-new"
  | "task-edit"
  | "task-review"
  | "task-publish"
  | "changes-diff";

/**
 * Existing shots shown until the real landing shot is captured by hand.
 * Delete STAND_INS (and the fallback in landingShot) once all six real shots
 * are in src/assets/app/ as <id>-light.png and <id>-dark.png.
 */
export const STAND_INS: Record<LandingShotId, string> = {
  "hero-workspace": "hero-content",
  "task-new": "how-drafts",
  "task-edit": "how-agent",
  "task-review": "how-review",
  "task-publish": "hero-publish",
  "changes-diff": "hero-history",
};

/** A landing shot, or its stand-in pair when light and dark are not both there yet. */
export const landingShot = (id: LandingShotId): Promise<AppShotData> =>
  appShot(hasAppShot(id) ? id : STAND_INS[id]);
