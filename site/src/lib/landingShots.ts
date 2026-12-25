import { appShot, type AppShotData } from "./appShots";

/**
 * Except for the landing-preview and studio-preview pairs (staged by hand on a pottery site), captures come from a staged local demo
 * (`just landing-shots`, see e2e/landing/capture.spec.ts), in light and dark, and
 * the clips from the same run land in public/app/.
 */
export const LANDING_SHOTS = [
  "landing-preview",
  "hero-workspace",
  "studio-preview",
  "task-new",
  "task-edit",
  "review-inbox",
  "review-conversation",
  "review-changes",
  "task-publish",
  "task-merged",
  "repo-diff",
  "setup-projects",
] as const;

export type LandingShotId = (typeof LANDING_SHOTS)[number];

export const landingShot = (id: LandingShotId): Promise<AppShotData> => appShot(id);
