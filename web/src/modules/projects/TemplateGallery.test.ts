// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import type { Project, Template } from "@/core/types";

const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
vi.mock("@/lib/toast", () => ({ toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() } }));

import UPageCard from "@nuxt/ui/components/PageCard.vue";
import TemplateGallery from "./TemplateGallery.vue";

// Not the daemon's real order: the gallery must follow the response, not sort or hard-code.
const TEMPLATES: Template[] = [
  { id: "nextjs-starter", name: "Next.js", description: "A Next.js site.", framework: "next" },
  { id: "astro-starter", name: "Astro", description: "A blog-ready Astro site.", framework: "astro" },
  { id: "eleventy-starter", name: "11ty", description: "An 11ty site.", framework: "eleventy" },
];

const created: Project = { id: "landing", name: "Landing", port: 4000, devserver: "starting", autoApprove: false, repo: null };
let api: { templates: ReturnType<typeof vi.fn>; createProject: ReturnType<typeof vi.fn> };
let w: VueWrapper | undefined;

async function mountGallery(templates = TEMPLATES) {
  api = {
    templates: vi.fn(async () => ({ templates })),
    createProject: vi.fn(async () => created),
  };
  h.daemon = createFakeDaemon(api);
  setActivePinia(createPinia());
  w = mount(TemplateGallery, { attachTo: document.body });
  await flushPromises();
  return w;
}

function card(g: VueWrapper, id: string) {
  const c = g.find<HTMLElement>(`[data-testid='template-${id}']`);
  expect(c.exists(), `card ${id}`).toBe(true);
  return c;
}

const dialogTitle = () => document.body.querySelector("[role='dialog'] h2")?.textContent?.trim();

async function createSite(name: string) {
  const input = document.body.querySelector<HTMLInputElement>("input[aria-label='Project name']")!;
  input.value = name;
  input.dispatchEvent(new Event("input"));
  await flushPromises();
  document.body.querySelector("form")!.dispatchEvent(new Event("submit", { cancelable: true }));
  await flushPromises();
}

afterEach(() => {
  w?.unmount();
  w = undefined;
});

describe("TemplateGallery", () => {
  it("shows each framework's logo as the card's thumbnail, and a generic icon for an unknown one", async () => {
    TEMPLATES.push(
      { id: "tanstack-start-starter", name: "TanStack Start", description: "A TanStack Start site.", framework: "tanstack" },
      { id: "mystery-starter", name: "Mystery", description: "?", framework: "mystery" },
    );
    try {
      const g = await mountGallery();
      const logo = (id: string) => card(g, id).find("[data-testid='template-logo']").attributes("data-logo");
      expect(logo("nextjs-starter")).toBe("i-simple-icons-nextdotjs");
      expect(logo("astro-starter")).toBe("i-simple-icons-astro");
      expect(logo("eleventy-starter")).toBe("i-simple-icons-eleventy");
      expect(logo("tanstack-start-starter")).toBe("i-simple-icons-tanstack");
      expect(logo("mystery-starter")).toBe("i-hugeicons-frameworks");
      // The logo is the only icon on a card: no leading icon above the title.
      for (const id of ["nextjs-starter", "astro-starter", "eleventy-starter", "mystery-starter"]) {
        expect(card(g, id).findAll("svg, .iconify, [class*='i-']").length, id).toBe(1);
      }
    } finally {
      TEMPLATES.splice(-2);
    }
  });

  // F1.1
  it("shows one card per template from GET /api/templates, in the response's order", async () => {
    const g = await mountGallery();
    expect(api.templates).toHaveBeenCalledOnce();
    const cards = g.findAll("button");
    expect(cards.map((c) => c.attributes("data-testid"))).toEqual([
      "template-nextjs-starter",
      "template-astro-starter",
      "template-eleventy-starter",
    ]);
    expect(cards[0]!.text()).toContain("Next.js");
    expect(cards[1]!.text()).toContain("Astro");
    expect(cards[1]!.text()).toContain("A blog-ready Astro site.");
  });

  // F1.2
  it("opens the New project dialog naming the clicked template, and creates from it", async () => {
    const g = await mountGallery();
    expect(dialogTitle()).toBeUndefined();
    await card(g, "nextjs-starter").trigger("click");
    await flushPromises();
    expect(dialogTitle()).toBe("New Next.js site");
    await createSite("Landing");
    expect(api.createProject).toHaveBeenCalledWith("Landing", "nextjs-starter");
    expect(g.emitted("created")).toEqual([[created]]);
  });

  // F1.3
  it("opens the same dialog when Enter is pressed on a focused card", async () => {
    const g = await mountGallery();
    const eleventy = card(g, "eleventy-starter");
    eleventy.element.focus();
    expect(document.activeElement).toBe(eleventy.element);
    await eleventy.trigger("keydown", { key: "Enter" });
    await flushPromises();
    expect(dialogTitle()).toBe("New 11ty site");
  });

  // F1.1: each card carries its framework's icon; an unmapped framework gets the generic one.
  it("gives the Nuxt card its framework icon", async () => {
    const nuxt = { id: "nuxt-starter", name: "Nuxt", description: "A Nuxt site.", framework: "nuxt" };
    const g = await mountGallery([...TEMPLATES, nuxt]);
    const icons = g.findAllComponents(UPageCard).map((c) => c.props("icon"));
    expect(icons.at(-1)).toBe("i-hugeicons-mountain");
  });
});
