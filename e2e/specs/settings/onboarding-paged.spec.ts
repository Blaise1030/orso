// Onboarding shows one step at a time in two columns: moving between steps fades (none under
// reduced motion), focus lands on the new step's heading, and a Back button returns.
import { expect, test, type Page } from "@playwright/test";

import { startorso, type orsoEnv } from "../../fixtures/daemon";

let orso: orsoEnv;
test.beforeEach(async () => {
  // Signed out of GitHub, site builder missing; the stub assistant is already chat-ready.
  orso = await startorso({ setup: { gitServeMs: 0, nodeServeMs: 0 } });
});
test.afterEach(async () => {
  await orso.stop();
});

type Fade = { step: string; property: string; ms: number };

/** Clicks `testid` and returns the transitions and animations it starts on a step's own element in the next 450 ms. */
function fadesAfterClicking(page: Page, testid: string): Promise<Fade[]> {
  return page.evaluate(async (id) => {
    const seen = new Map<Animation, { step: string; property: string; ms: number }>();
    const before = new Set(document.getAnimations()); // a fade still ending isn't this click's
    document.querySelector<HTMLElement>(`[data-testid='${id}']`)!.click();
    const until = performance.now() + 450;
    while (performance.now() < until) {
      for (const a of document.getAnimations()) {
        const target = (a.effect as KeyframeEffect | null)?.target as HTMLElement | null;
        if (!target?.matches("[data-step]") || seen.has(a) || before.has(a)) continue;
        const property = (a as CSSTransition).transitionProperty ?? (a as CSSAnimation).animationName;
        seen.set(a, { step: target.dataset.testid ?? "", property, ms: Number(a.effect!.getTiming().duration) });
      }
      await new Promise(requestAnimationFrame);
    }
    return [...seen.values()];
  }, testid);
}

test("shows one step at a time, fades between them, focuses the heading and goes back", async ({ page }) => {
  await page.goto(`${orso.origin}/?t=${orso.token}`);

  const github = page.getByTestId("onboarding-step-github");
  await expect(github).toHaveAttribute("data-active", "true");
  await expect(page.locator("[data-step]")).toHaveCount(1);
  await expect(page.getByTestId("onboarding-dot-1")).toHaveAttribute("aria-current", "step");
  await expect(page.getByRole("button", { name: "Back" })).toHaveCount(0);

  await page.getByTestId("onboarding-github-sign-in-button").click();
  const site = page.getByTestId("onboarding-step-site");
  await expect(site).toHaveAttribute("data-active", "true");
  await expect(page.locator("[data-step]")).toHaveCount(1);
  await expect(site.getByRole("heading")).toBeFocused();

  // Back fades the site step out, then the welcome in: opacity only, 150-200 ms, no slide.
  const fades = await fadesAfterClicking(page, "onboarding-back");
  expect(fades.map((f) => f.step)).toEqual(["onboarding-step-site", "onboarding-step-github"]);
  for (const fade of fades) {
    expect(fade.property).toBe("opacity");
    expect(fade.ms).toBeGreaterThanOrEqual(150);
    expect(fade.ms).toBeLessThanOrEqual(200);
  }
  await expect(github).toHaveAttribute("data-active", "true");
  await expect(page.locator("[data-step]")).toHaveCount(1);
  await expect(github.getByRole("heading")).toBeFocused();
  await expect(page.getByRole("button", { name: "Back" })).toHaveCount(0);

  // Under reduced motion the step swaps without a fade, and without a blank moment in between.
  await page.emulateMedia({ reducedMotion: "reduce" });
  expect(await fadesAfterClicking(page, "onboarding-github-continue")).toEqual([]);
  await expect(site).toHaveAttribute("data-active", "true");
  await expect(site.getByRole("heading")).toBeFocused();
  const shownAfterThreeFrames = await page.evaluate(async () => {
    document.querySelector<HTMLElement>("[data-testid='onboarding-back']")!.click();
    for (let i = 0; i < 3; i++) await new Promise(requestAnimationFrame);
    return document.querySelector("[data-step]")?.getAttribute("data-testid") ?? null;
  });
  expect(shownAfterThreeFrames).toBe("onboarding-step-github");
  await expect(github.getByRole("heading")).toBeFocused();
});
