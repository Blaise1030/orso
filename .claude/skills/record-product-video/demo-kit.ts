/**
 * demo-kit — make a Playwright video read like a product demo: a visible cursor that glides
 * between targets, a ripple on every click, smooth zoom/pan onto the part that matters, and an
 * optional caption pill. No dependencies beyond @playwright/test.
 *
 *   const demo = new Demo(page, { theme: loadTheme("demo-theme.json") }); // theme optional
 *   await demo.click(page.getByRole("button", { name: "New task" }));
 *   await demo.zoomTo(page.getByRole("dialog"));
 *   await demo.type(page.getByLabel("Title"), "Launch week");
 *   await demo.zoomOut();
 *
 * Design the look with the wizard (`node wizard.mjs`), which saves demo-theme.json.
 *
 * How it works: the overlay (overlay.js) is drawn in the top document via page.evaluate, so it
 * survives navigation (each action re-installs it and re-applies state) and moves over iframes.
 * Zoom is a CSS transform on <html>, so the zoomed UI re-renders crisp instead of being upscaled
 * in post, and the cursor (also inside <html>) scales with the scene. Positions are kept here in
 * "scene" coordinates (the page before zoom); the real mouse moves in viewport coordinates so
 * hover and click hit-testing match what the video shows.
 */
import fs from "node:fs";

import type { Locator, Page } from "@playwright/test";

import { installOverlay, mergeTheme, zoomFor, type Theme } from "./overlay.js";

export type { Theme };
export type Rect = { x: number; y: number; width: number; height: number };
type Target = Locator | Rect | { x: number; y: number };

/** Read a theme saved by the wizard; missing keys (or a missing file) fall back to the defaults. */
export function loadTheme(file = "demo-theme.json"): Theme {
  return mergeTheme(fs.existsSync(file) ? JSON.parse(fs.readFileSync(file, "utf8")) : {});
}

export class Demo {
  private x: number;
  private y: number;
  private scale = 1;
  private tx = 0;
  private ty = 0;
  private readonly page: Page;
  readonly theme: Theme;

  constructor(page: Page, opts: { theme?: Partial<Theme>; start?: { x: number; y: number } } = {}) {
    this.page = page;
    this.theme = mergeTheme(opts.theme);
    const vp = page.viewportSize() ?? { width: 1280, height: 720 };
    this.x = opts.start?.x ?? vp.width * 0.62;
    this.y = opts.start?.y ?? vp.height * 0.72;
  }

  /** Glide the cursor to the centre of `target`, then move the real mouse there (hover states). */
  async moveTo(target: Target, { duration = this.theme.motion.move } = {}): Promise<void> {
    const p = await this.scenePoint(target);
    await this.sync();
    await this.page.evaluate(([x, y, d]) => (window as any).__demo.move(x, y, d), [p.x, p.y, duration] as const);
    this.x = p.x;
    this.y = p.y;
    await this.page.waitForTimeout(duration);
    const v = this.toViewport(p);
    await this.page.mouse.move(v.x, v.y);
  }

  /** Move to `target`, press with a ripple, and click it for real. */
  async click(target: Target, { duration = this.theme.motion.move, settle = 180 } = {}): Promise<void> {
    await this.moveTo(target, { duration });
    await this.page.waitForTimeout(settle);
    await this.page.evaluate(() => (window as any).__demo.press());
    await this.page.mouse.down();
    await this.page.waitForTimeout(90);
    await this.page.mouse.up();
    await this.page.waitForTimeout(350);
  }

  /** Click into a field and type at human speed. */
  async type(target: Target, text: string, { delay = this.theme.typing.delay } = {}): Promise<void> {
    await this.click(target);
    await this.page.keyboard.type(text, { delay });
  }

  /**
   * Zoom so `target` (plus `padding` px around it) fills the frame, capped at `scale`. Calling it
   * again while zoomed pans to the new target.
   */
  async zoomTo(
    target: Target,
    { scale = this.theme.zoom.scale, padding = this.theme.zoom.padding, duration = this.theme.zoom.duration } = {},
  ): Promise<void> {
    const z = zoomFor(await this.sceneRect(target), this.page.viewportSize()!, scale, padding);
    this.scale = z.scale;
    this.tx = z.tx;
    this.ty = z.ty;
    await this.applyZoom(duration);
  }

  async zoomOut({ duration = this.theme.zoom.duration } = {}): Promise<void> {
    this.scale = 1;
    this.tx = 0;
    this.ty = 0;
    await this.applyZoom(duration);
  }

  /** Show a caption pill (top or bottom, per the theme); `null` hides it. */
  async caption(text: string | null): Promise<void> {
    await this.sync();
    await this.page.evaluate((t) => (window as any).__demo.caption(t), text);
  }

  async hide(): Promise<void> {
    await this.sync();
    await this.page.evaluate(() => (window as any).__demo.cursorVisible(false));
  }

  async pause(ms = 800): Promise<void> {
    await this.page.waitForTimeout(ms);
  }

  // --- internals -------------------------------------------------------------------------------

  private async applyZoom(duration: number): Promise<void> {
    await this.sync();
    await this.page.evaluate(
      ([s, tx, ty, d]) => (window as any).__demo.zoom(s, tx, ty, d),
      [this.scale, this.tx, this.ty, duration] as const,
    );
    await this.page.waitForTimeout(duration + 50);
    // Keep the real mouse under the drawn cursor, which moved with the scene.
    const v = this.toViewport({ x: this.x, y: this.y });
    await this.page.mouse.move(v.x, v.y);
  }

  private toViewport(p: { x: number; y: number }) {
    return { x: p.x * this.scale + this.tx, y: p.y * this.scale + this.ty };
  }

  private toScene(p: { x: number; y: number }) {
    return { x: (p.x - this.tx) / this.scale, y: (p.y - this.ty) / this.scale };
  }

  /** A target's box in scene coordinates. Locator boxes come back in (zoomed) viewport space. */
  private async sceneRect(target: Target): Promise<Rect> {
    if ("boundingBox" in target) {
      await target.waitFor({ state: "visible" });
      await target.scrollIntoViewIfNeeded();
      const b = (await target.boundingBox())!;
      const a = this.toScene(b);
      return { ...a, width: b.width / this.scale, height: b.height / this.scale };
    }
    return "width" in target ? target : { ...target, width: 0, height: 0 };
  }

  private async scenePoint(target: Target) {
    const r = await this.sceneRect(target);
    return { x: r.x + r.width / 2, y: r.y + r.height / 2 };
  }

  /** Install the overlay if this document doesn't have it yet (first use or after navigation). */
  private async sync(): Promise<void> {
    await this.page.evaluate(installOverlay, [this.x, this.y, this.scale, this.tx, this.ty, this.theme] as const);
  }
}
