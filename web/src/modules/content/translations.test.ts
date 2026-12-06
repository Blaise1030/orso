// @vitest-environment happy-dom
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { flushPromises } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { createFakeDaemon, type FakeDaemon } from "@/test/fakeDaemon";
import { ApiError } from "@/core/api";
import type { ContentEntry } from "@/core/types";
const h = vi.hoisted(() => ({ daemon: null as unknown as FakeDaemon }));
vi.mock("@/core/daemon", () => ({ useDaemon: () => h.daemon }));
import { useContentStore } from "./store";
import { localeItems } from "./translations";

const translations = [{ locale: "en", exists: true }, { locale: "fr", exists: true }, { locale: "de", exists: false }];
const base = { collection: "pages", id: "about", kind: "markdown" as const, body: "B", branch: "content/t", translations };
const en: ContentEntry = { ...base, path: "content/pages/about.md", source: "EN", fields: { title: "About us" }, hash: "h-en", locale: "en" };
const fr: ContentEntry = { ...base, path: "content/pages/about.fr.md", source: "FR", fields: { title: "À propos" }, hash: "h-fr", locale: "fr" };
const de: ContentEntry = { ...en, path: "content/pages/about.de.md", locale: "de", translations: translations.map(t => ({ ...t, exists: true })) };
const catalog = [{ name: "pages", kind: "markdown", editable: true, reason: null, fields: { type: "object", properties: { title: { type: "string" } } }, i18n: { default: "en", locales: ["en", "fr", "de"] } }];

let contentEntry: ReturnType<typeof vi.fn>;
let createContentTranslation: ReturnType<typeof vi.fn>;
let updateContentEntry: ReturnType<typeof vi.fn>;
beforeEach(() => {
  contentEntry = vi.fn(async (_p: string, _c: string, _id: string, locale?: string) => (locale === "fr" ? fr : en));
  createContentTranslation = vi.fn(async () => de);
  updateContentEntry = vi.fn(async () => ({ ...fr, fields: { title: "Nouveau" }, hash: "h-fr2" }));
  h.daemon = createFakeDaemon({
    listContentCollections: async () => catalog, listContentEntries: async () => [en],
    contentEntry, createContentTranslation, updateContentEntry,
  });
  setActivePinia(createPinia());
});

afterEach(() => { vi.unstubAllGlobals(); });

async function opened() {
  const store = useContentStore();
  await store.open("p"); await store.selectCollection("pages"); await store.selectEntry("about");
  return store;
}

it("switching language opens that language's file of the same entry", async () => {
  const store = await opened();
  await store.switchLocale("fr");
  expect(contentEntry).toHaveBeenLastCalledWith("p", "pages", "about", "fr");
  expect(store.entry?.path).toBe("content/pages/about.fr.md");
  expect(store.draftFields).toEqual({ title: "À propos" });
});

// Author edits of localized vs shared values are covered in FrontmatterForm.test.ts; this
// checks that a fields-scheme language switch keeps the in-memory draft (no refetch).
it("fields scheme keeps one draft and only changes the editing language", async () => {
  const fieldsEntry: ContentEntry = {
    collection: "products",
    id: "mug",
    kind: "markdown",
    body: "",
    branch: "content/t",
    path: "content/products/mug.md",
    source: "SRC",
    hash: "h-mug",
    locale: "en",
    fields: { title: { en: "Red mug" }, price: 12 },
    translations: [{ locale: "en", exists: true }, { locale: "fr", exists: true }],
  };
  contentEntry.mockResolvedValue(fieldsEntry);
  h.daemon = createFakeDaemon({
    listContentCollections: async () => [{
      name: "products", kind: "markdown", editable: true, reason: null,
      fields: { type: "object", properties: { title: { type: "string", localized: true }, price: { type: "number" } } },
      i18n: { default: "en", locales: ["en", "fr"], scheme: "fields" },
    }],
    listContentEntries: async () => [fieldsEntry],
    contentEntry, createContentTranslation, updateContentEntry,
  });
  setActivePinia(createPinia());
  const store = useContentStore();
  await store.open("p"); await store.selectCollection("products"); await store.selectEntry("mug");
  store.draftFields = { title: { en: "Red mug", fr: "Mug rouge" }, price: 12 };
  contentEntry.mockClear();
  await store.switchLocale("fr");
  expect(contentEntry).not.toHaveBeenCalled();
  expect(store.entry?.locale).toBe("fr");
  expect(store.entry?.path).toBe("content/products/mug.md");
  expect(store.draftFields).toEqual({ title: { en: "Red mug", fr: "Mug rouge" }, price: 12 });
  // After save the server returns the default locale; the editor keeps FR.
  updateContentEntry.mockResolvedValueOnce({ ...fieldsEntry, locale: "en", hash: "h2" });
  await store.saveDraft();
  expect(updateContentEntry).toHaveBeenCalled();
  expect(updateContentEntry.mock.calls.at(-1)![0]).not.toHaveProperty("locale");
  expect(store.entry?.locale).toBe("fr");
});

it("saves, reloads and refreshes a translation in its own language", async () => {
  const store = await opened();
  await store.switchLocale("fr");
  store.draftFields = { title: "Nouveau" };
  await store.saveDraft();
  expect(updateContentEntry).toHaveBeenCalledWith(expect.objectContaining({ id: "about", locale: "fr", hash: "h-fr" }));
  contentEntry.mockClear();
  await store.reload();
  expect(contentEntry).toHaveBeenCalledWith("p", "pages", "about", "fr");
  contentEntry.mockClear();
  await store.refresh();
  expect(contentEntry).toHaveBeenCalledWith("p", "pages", "about", "fr");
});

it("the default language is saved without a locale", async () => {
  const store = await opened();
  updateContentEntry.mockResolvedValueOnce({ ...en, hash: "h2" });
  store.draftFields = { title: "Changed" };
  await store.saveDraft();
  expect(updateContentEntry.mock.calls[0]![0]).not.toHaveProperty("locale");
});

it("keeps an unsaved draft when the writer cancels a language switch", async () => {
  const store = await opened();
  store.draftFields = { title: "Unsaved" };
  vi.stubGlobal("confirm", () => false);
  await store.switchLocale("fr");
  expect(contentEntry).not.toHaveBeenCalledWith("p", "pages", "about", "fr");
  expect(store.draftFields).toEqual({ title: "Unsaved" });
});

it("creates a missing translation from the default and opens it", async () => {
  const store = await opened();
  await store.createTranslation("de");
  expect(createContentTranslation).toHaveBeenCalledWith({ project: "p", collection: "pages", id: "about", locale: "de", branch: "content/t" });
  expect(store.entry?.path).toBe("content/pages/about.de.md");
  expect(store.entry?.locale).toBe("de");
});

it("on the live site, creating a translation asks for a change and resumes on it", async () => {
  const store = await opened();
  createContentTranslation.mockRejectedValueOnce(new ApiError("CHANGE_REQUIRED", "Start a change first", 409));
  await store.createTranslation("de");
  expect(store.needsChange).toBe(true);
  expect(store.entry?.path).toBe("content/pages/about.md");
  await store.resumeSave("content/new");
  await flushPromises();
  expect(createContentTranslation).toHaveBeenLastCalledWith(expect.objectContaining({ locale: "de", branch: "content/new" }));
  expect(store.entry?.locale).toBe("de");
});

it("labels each language with whether its file exists, current one first in place", () => {
  expect(localeItems(fr, catalog[0]!.i18n)).toEqual([
    { locale: "en", label: "EN", exists: true, current: false, isDefault: true },
    { locale: "fr", label: "FR", exists: true, current: true, isDefault: false },
    { locale: "de", label: "DE", exists: false, current: false, isDefault: false },
  ]);
  expect(localeItems({ ...en, translations: undefined }, catalog[0]!.i18n)).toEqual([]);
  // The default comes from the collection, wherever it is listed.
  expect(localeItems(fr, { default: "fr", locales: ["en", "fr", "de"] }).find(i => i.isDefault)?.locale).toBe("fr");
});
