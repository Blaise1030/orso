import { defineCollection } from "astro:content";
import { glob } from "astro/loaders";
import { z } from "astro/zod";
import { translatedLocales } from "./i18n/locales";
import { collectionsWithTranslations } from "./lib/translatedFiles";

/**
 * The site's content collections, as plain Astro collections. Orso's editor reads its content
 * model (fields, lists, previews) from `orso.yml` at the repo root; keep the two in step when
 * adding a collection or changing a field.
 */

/** A `YYYY-MM-DD` string that is a real calendar date. */
const isoDate = () =>
  z
    .string()
    .regex(/^\d{4}-\d{2}-\d{2}$/, "Use YYYY-MM-DD")
    .refine((value) => {
      const date = new Date(`${value}T00:00:00Z`);
      return Number.isFinite(date.getTime()) && date.toISOString().slice(0, 10) === value;
    }, "Use a valid calendar date");

/** The English Markdown files of `name` (`src/content/<name>/en/*.md`). */
const english = (name: string) => glob({ base: `./src/content/${name}/en`, pattern: "*.md" });

/** Blog posts, routed at `/blog/{id}/`. `categories` and `relatedPosts` list entry ids. */
const blog = defineCollection({
  loader: english("blog"),
  schema: ({ image }) =>
    z
      .object({
        title: z.string(),
        description: z.string(),
        pubDate: isoDate(),
        coverImage: image().optional(),
        coverAlt: z.string().optional(),
        categories: z.array(z.string()).default([]),
        tags: z.array(z.string()).default([]),
        relatedPosts: z.array(z.string()).default([]),
      })
      .superRefine((post, ctx) => {
        if (post.coverImage && !post.coverAlt?.trim()) {
          ctx.addIssue({ code: "custom", path: ["coverAlt"], message: "Describe the cover image" });
        }
      }),
});

/** Blog categories, routed at `/blog/categories/{id}/`. */
const blogCategories = defineCollection({
  loader: english("blogCategories"),
  schema: z.object({
    title: z.string(),
    description: z.string().optional(),
  }),
});

/** Help articles, routed at `/help/{id}/`. `category` is a `helpCategories` entry id. */
const helpDocs = defineCollection({
  loader: english("helpDocs"),
  schema: z.object({
    title: z.string(),
    description: z.string(),
    category: z.string(),
    order: z.number().default(0),
    status: z.enum(["published", "draft"]).default("published"),
  }),
});

/** Help categories, the groups on the Help home. Routed at `/help/category/{id}/`. */
const helpCategories = defineCollection({
  loader: english("helpCategories"),
  schema: z.object({
    title: z.string(),
    description: z.string().optional(),
    order: z.number().default(0),
    status: z.enum(["published", "draft"]).default("published"),
    publishedDate: isoDate().optional(),
  }),
});

/** The privacy policy and terms, each served at `/{id}/` by a page of the same name. */
const legal = defineCollection({
  loader: english("legal"),
  schema: z.object({
    title: z.string(),
    description: z.string(),
    updated: isoDate(),
  }),
});

/**
 * Translations of the English collections, written by Crowdin into sibling locale folders
 * (`src/content/blog/zh/*.md`). Orso only ever edits English and Crowdin owns every translation.
 *
 * Only the text fields are read from a translation (see src/lib/localized.ts); dates,
 * categories and images always come from the English file. The schema is loose on purpose, so
 * a translator's slip in a locked field can't break the build. A collection with no translated
 * files yet isn't defined at all, so the build doesn't warn about empty folders. orso.yml lists
 * only the English folders, so the editor never sees them.
 */
const folders = translatedLocales.length === 1 ? translatedLocales[0] : `{${translatedLocales.join(",")}}`;
const translations = (name: string) =>
  defineCollection({
    loader: glob({
      base: `./src/content/${name}`,
      pattern: `${folders}/*.md`,
      // "zh/introducing-orso": locale, then the English entry id.
      generateId: ({ entry }) => entry.replace(/\.md$/, ""),
    }),
    schema: z
      .object({
        title: z.string().optional(),
        description: z.string().optional(),
        coverAlt: z.string().optional(),
      })
      .passthrough(),
  });

export const collections = {
  blog,
  blogCategories,
  helpDocs,
  helpCategories,
  legal,
  ...Object.fromEntries(collectionsWithTranslations().map((name) => [`${name}I18n`, translations(name)])),
};
