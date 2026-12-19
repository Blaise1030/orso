import path from "node:path";

// Every post uses the one layout and is shown at /posts/<file name>/, as Orso's preview expects
// (11ty's own page.fileSlug would drop a leading date, as in 2026-01-01-post.md).
export default {
  layout: "layout.njk",
  permalink: (data) => `/posts/${path.parse(data.page.inputPath).name}/`,
};
