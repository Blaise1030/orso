/** The Content tab: entries, fields, media, languages, and how orso.yml shapes them. */
import fs from "node:fs";
import path from "node:path";

import { startChange } from "../fixtures/daemon";
import { openEntryTab, unfold } from "../fixtures/orso";
import { clear, git, openEntry, parts, PHOTO, previewShows, publish, shot, test } from "./stage";

/** Replace part of the staged orso.yml and publish it. */
function settings(env: { projectDir: string } & Parameters<typeof publish>[0], change: (yml: string) => string, files: Record<string, string> = {}) {
  const yml = fs.readFileSync(path.join(env.projectDir, "orso.yml"), "utf8");
  publish(env, { "orso.yml": change(yml), ...files }, "Describe the content");
}

test("editing an entry", async ({ stage }) => {
  const { page } = stage;
  const { part, done } = parts(page);
  const field = (name: string) => page.getByTestId(`field-wrap-${name}`);
  await openEntry(stage, "journal", "first-frost");
  await part("fields", () => shot(page, "edit-blog-posts-and-collections/fields", { of: page.getByTestId("content-fields"), height: 420 }));
  await part("image field", async () => {
    await shot(page, "add-images/image-field", { of: [field("cover"), field("coverAlt")], solo: true });
  });
  await part("choices", () => shot(page, "define-content-structures/choices-and-references", { of: [field("author"), field("topics")], solo: true }));
  await part("component", async () => {
    await shot(page, "orso-yml-components/component-in-form", { of: field("seo"), solo: true });
  });
  await part("body", async () => {
    await openEntryTab(page, "Content");
    await page.getByTestId("body-rich").waitFor();
    await shot(page, "edit-blog-posts-and-collections/content-entry", { height: 540 });
  });
  await part("slash menu", async () => {
    await page.getByText("before you set out").click();
    await page.keyboard.press("Meta+ArrowDown");
    await page.keyboard.press("Enter");
    await page.keyboard.type("/");
    await shot(page, "edit-blog-posts-and-collections/add-a-block", { of: [page.getByTestId("slash-menu").getByRole("option").first(), page.getByTestId("slash-menu").getByRole("option").nth(9), page.getByText("before you set out")], pad: 24 });
    await page.keyboard.type("Image");
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog");
    await dialog.waitFor();
    await shot(page, "add-images/add-image-dialog", { of: dialog });
    await page.getByTestId("image-file").setInputFiles(PHOTO);
    await page.getByTestId("image-alt").fill("The ridge at first light, seen from the hut");
    await shot(page, "add-images/alt-text", { of: dialog });
    await page.getByTestId("image-cancel").click();
  });
  await part("beside", async () => {
    await openEntry(stage, "journal", "first-frost");
    await page.getByTestId("content-split-preview").click();
    await page.getByTestId("content-split-frame").locator("iframe").contentFrame().getByText("First frost").first().waitFor();
    await shot(page, "make-collections-editable/preview-beside-the-editor");
  });
  done();
});

test("entry list, validation and new entries", async ({ stage }) => {
  const { page, env } = stage;
  const { part, done } = parts(page);
  await startChange(env, "New journal post");
  await openEntry(stage, "journal", "first-frost");
  const list = page.getByTestId("content-collections-sidebar");
  await part("collection", () => shot(page, "define-content-structures/collections", { of: list, pad: 0, height: 580 }));
  await part("delete", () => shot(page, "edit-blog-posts-and-collections/create-or-delete", { height: 480, mark: page.getByTestId("content-delete") }));
  await part("filter", async () => {
    await page.getByTestId("content-filter-menu").click();
    await page.getByRole("menu").waitFor();
    await shot(page, "orso-yml-content/sort-and-filter", { of: [page.getByTestId("content-filter-menu"), page.getByRole("menu")] });
    await page.keyboard.press("Escape");
  });
  await part("tree", async () => {
    await unfold(page.locator('[data-collection-name="guides"]'));
    await page.getByText("planning", { exact: false }).first().click();
    await shot(page, "define-content-structures/folders-as-a-tree", { of: list, pad: 0, height: 580 });
  });
  await part("validation", async () => {
    await openEntry(stage, "journal", "first-frost");
    await page.getByTestId("field-title").fill("");
    await page.getByTestId("content-save").click();
    await page.getByTestId("content-field-errors").or(page.getByTestId("content-save-error")).first().waitFor();
    await shot(page, "define-content-structures/check-what-writers-enter", { of: page.getByTestId("field-wrap-title"), pad: 80 });
  });
  await part("list file", async () => {
    await openEntry(stage, "team", "team");
    await shot(page, "define-content-structures/a-list-in-one-file", { of: page.getByTestId("content-form"), pad: 0, height: 440 });
  });
  await part("read-only", async () => {
    await openEntry(stage, "legal", "privacy");
    await shot(page, "define-content-structures/read-only-field", { of: page.getByTestId("content-fields"), pad: 16 });
  });
  done();
});

test("history and saving", async ({ stage }) => {
  const { page, env } = stage;
  const { part, done } = parts(page);
  await startChange(env, "First frost post");
  const file = path.join(env.projectDir, "content/journal/first-frost.md");
  for (const [from, to, message] of [
    ["What to pack when the mornings turn white.", "What to pack for a frosty morning.", "Shorten the summary"],
    ["A flask, because the hut is shut until March", "A flask of something hot", "Reword the flask line"],
  ] as const) {
    fs.writeFileSync(file, fs.readFileSync(file, "utf8").replace(from, to));
    git(env.projectDir, "commit", "-qam", message);
  }
  await openEntry(stage, "journal", "first-frost");
  await part("history", async () => {
    await openEntryTab(page, "History");
    await page.getByTestId("history-version").nth(1).click();
    await page.getByTestId("version-diff").waitFor();
    await shot(page, "history-and-restoring/entry-history", { height: 460 });
  });
  await part("save", async () => {
    await openEntryTab(page, "Form");
    await page.getByTestId("field-title").fill("First frost on the Cedar Pass");
    await page.getByTestId("content-save").waitFor();
    await shot(page, "edit-your-first-page/save-an-edit", { mark: page.getByTestId("content-save") });
  });
  done();
});

test("media folder", async ({ stage }) => {
  const { page, env } = stage;
  const { part, done } = parts(page);
  settings(env, (yml) => yml.replace("    rename: safe\n", "    rename: safe\n  - name: docs\n    label: Documents\n    input: public/docs\n    output: /docs\n    categories: [document]\n")
    .replace("      - { name: featured,", "      - { name: brochure, label: Route map, type: file, required: false, options: { media: docs } }\n      - { name: featured,"),
  { "public/docs/cedar-pass-route.pdf": "%PDF-1.1\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n" });
  await startChange(env, "New photos");
  await stage.open("content");
  await part("library", async () => {
    await page.getByTestId("content-media").click();
    await page.getByTestId("media-file").first().waitFor();
    await clear(page);
    await page.waitForTimeout(1200);
    await shot(page, "media/browse-the-media-folder", { height: 580 });
  });
  await part("file field", async () => {
    await openEntry(stage, "journal", "first-frost");
    const brochure = page.getByTestId("field-wrap-brochure");
    await shot(page, "orso-yml-media/file-field", { of: brochure, solo: true });
  });
  await part("choose existing", async () => {
    await openEntry(stage, "journal", "spring-timetable");
    await page.getByTestId("field-wrap-cover").getByText("Choose existing").first().click();
    await page.getByRole("dialog").waitFor();
    await page.waitForTimeout(1000);
    await shot(page, "media/reuse-a-file", { of: page.getByRole("dialog") });
  });
  done();
});

test("languages", async ({ stage }) => {
  const { page, env } = stage;
  const { part, done } = parts(page);
  settings(env, (yml) => `i18n:\n  default: en\n  locales: [en, fr, de]\n${yml}`.replace("    path: content/walks\n", "    path: content/walks\n    i18n: true\n")
    .replace("content:\n  - name: journal", `content:
  - name: products
    label: Shop
    path: content/products
    pattern: "*.md"
    i18n: { scheme: fields }
    fields:
      - { name: title, type: string, localized: true }
      - { name: price, type: number }
  - name: journal`), {
    "content/walks/cedar-pass.fr.md": "---\ntitle: Le col des cèdres\ndistance: 11\nlevel: moderate\nphoto: /uploads/cedar-pass.jpg\n---\n\nUne montée régulière sous les cèdres.\n",
    "content/products/mug.md": "---\ntitle:\n  en: Enamel mug\n  fr: Mug émaillé\n  de: Emaillebecher\nprice: 14\n---\n",
  });
  await startChange(env, "Translations");
  await part("menu", async () => {
    await openEntry(stage, "walks", "cedar-pass");
    await page.getByTestId("content-locale-menu").click();
    await page.getByTestId("content-locale-de").waitFor();
    await shot(page, "translate-content/language-menu", { of: [page.getByTestId("content-locale-menu"), page.getByRole("menu"), page.getByTestId("field-wrap-title")], pad: 60 });
  });
  await part("french", async () => {
    await page.getByTestId("content-locale-fr").click();
    await page.getByTestId("field-title").and(page.locator('[value], input')).first().waitFor();
    await page.waitForTimeout(1000);
    await shot(page, "translate-content/a-translation");
  });
  await part("one file", async () => {
    await openEntry(stage, "products", "mug");
    await page.getByTestId("content-locale-menu").click();
    await shot(page, "translate-content/fields-in-one-file", { of: [page.getByTestId("content-locale-menu"), page.getByRole("menu"), page.getByTestId("content-fields")], pad: 60 });
  });
  done();
});

const FIELDS = `
      - { name: title, type: string }
      - { name: summary, type: text }
      - { name: price, type: number }
      - { name: featured, type: boolean }
      - { name: date, type: date, required: true }
      - { name: layout, type: literal, values: [post] }
      - { name: size, type: enum, values: [small, medium, large] }
      - { name: tags, type: select, values: [news, guide, release], multiple: true }
      - name: links
        type: array
        max: 3
        items:
          type: object
          fields:
            - { name: label, type: string }
            - { name: url, type: string }
      - name: seo
        type: object
        fields:
          - { name: title, type: string }
          - { name: description, type: text }
      - name: hero
        type: union
        discriminator: kind
        blocks:
          - name: image
            fields:
              - { name: src, type: string }
              - { name: alt, type: string }
          - name: video
            fields:
              - { name: url, type: string }
      - { name: author, type: reference, collection: authors }
      - { name: cover, type: image }
      - name: sections
        type: block
        blocks:
          - name: hero
            label: Hero
            fields:
              - { name: heading, type: string }
          - name: quote
            label: Quote
            fields:
              - { name: text, type: text }
              - { name: author, type: string }
      - { name: css, type: code, language: css }
      - { name: accent, type: color }
      - { name: brochure, type: file, required: false }
      - { name: id, type: uuid }
      - name: faq
        label: FAQ
        type: object
        list:
          collapsible:
            summary: "{index}. {fields.question}"
        fields:
          - { name: question, type: string }
          - { name: answer, type: text }
`;
const SAMPLE = `---
title: Cedar Pass in winter
summary: |-
  A steady climb through old cedars.
  Bring gloves.
price: 24
featured: true
date: "2026-11-18"
layout: post
size: medium
tags: [news, guide]
links:
  - label: Route map
    url: /maps/cedar-pass
seo:
  title: Cedar Pass winter walk
  description: A guided 11 km walk with lunch at the hut.
hero:
  kind: image
  src: /uploads/cedar-pass.jpg
  alt: Cedars below the pass
author: maya-lind
cover: /uploads/cedar-pass.jpg
sections:
  - type: hero
    heading: Walk with us this winter
  - type: quote
    text: The best day of our year.
    author: Priya
css: |-
  .hero {
    color: #2f6b4f;
  }
accent: "#2f6b4f"
id: 3f0e8f5e-5c0b-4c39-9d2b-6a8f7c1d2e90
faq:
  - question: Do I need boots?
    answer: Yes, with a good grip.
  - question: Is lunch included?
    answer: Soup and bread at the hut.
---
`;

test("every field type", async ({ stage }) => {
  const { page, env } = stage;
  const { part, done } = parts(page);
  settings(env, (yml) => `${yml}  - name: samples
    label: Samples
    path: content/samples
    pattern: "*.md"
    fields:${FIELDS}`, { "content/samples/cedar-pass.md": SAMPLE });
  await startChange(env, "Field types");
  await openEntry(stage, "samples", "cedar-pass");
  for (const [key, name] of Object.entries({
    title: "string", summary: "text", price: "number", featured: "boolean", date: "date", layout: "literal", size: "enum", tags: "select",
    links: "array", seo: "object", hero: "union", author: "reference", cover: "image", sections: "block", css: "code", accent: "color", brochure: "file", id: "uuid", faq: "lists",
  })) {
    await part(name, async () => {
      await shot(page, `orso-yml-fields/${name}`, { of: page.getByTestId(`field-wrap-${key}`), pad: 16, solo: true });
    });
  }
  done();
});
