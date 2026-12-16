import { ref } from "vue";
import type { SetupStatus } from "@/core/types";
import { enableFreshSetup } from "@/app/freshSetup";

const DISMISSED_KEY = "cms:setup-dismissed";

/** Longest the shell waits for the first setup status before opening anyway. */
export const SETUP_WAIT_MS = 8000;

/**
 * Required first-run pieces still missing: a GitHub sign-in, a chat-ready assistant, and the
 * site builder when the daemon reports one. The GitHub CLI and a system git aren't required.
 */
export function setupIncomplete(s: SetupStatus): boolean {
  return (
    !s.githubSignedIn ||
    !s.providers.some((p) => p.chatReady) ||
    // Older daemons do not report the site builder; do not block on its absence.
    (s.node != null && s.node.phase !== "ready" && s.node.phase !== "updateAvailable")
  );
}

/**
 * Which onboarding step to open: the first unfinished one, in the order GitHub (1), site
 * builder (2), assistant (3). With everything done it opens on the last step.
 */
export function onboardingStartStep(s: { githubSignedIn: boolean; siteReady: boolean }): 1 | 2 | 3 {
  if (!s.githubSignedIn) return 1;
  if (!s.siteReady) return 2;
  return 3;
}

/**
 * Onboarding opened on purpose (Settings → "Setup guide"), even when setup is
 * complete or was skipped. Leaving onboarding (Skip setup / Start building) clears it.
 */
export const onboardingOpen = ref(false);

/** In a dev build, the setup guide also starts in fresh setup (see `freshSetup.ts`). */
export function openOnboarding() {
  onboardingOpen.value = true;
  enableFreshSetup(true);
}

export function closeOnboarding() {
  onboardingOpen.value = false;
  enableFreshSetup(false);
}

export function setupDismissed(): boolean {
  try {
    return localStorage.getItem(DISMISSED_KEY) === "1";
  } catch {
    return false;
  }
}

export function dismissSetup() {
  try {
    localStorage.setItem(DISMISSED_KEY, "1");
  } catch {
    /* storage blocked: the check shows again next time unless the daemon flag sticks */
  }
}
