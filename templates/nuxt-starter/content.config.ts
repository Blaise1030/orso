import { fileURLToPath } from "node:url";
import { defineCollection, defineContentConfig, z } from "@nuxt/content";

// Posts are src/content/posts/*.md, the folder orso.yml's Posts collection edits. The folder is an
// absolute path: with a relative one, Nuxt Content doesn't reload a post edited while `nuxt dev` runs.
export default defineContentConfig({
  collections: {
    posts: defineCollection({
      type: "page",
      source: { cwd: fileURLToPath(new URL("src/content", import.meta.url)), include: "posts/*.md" },
      schema: z.object({ date: z.string() }),
    }),
  },
});
