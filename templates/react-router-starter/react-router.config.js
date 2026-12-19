import fs from "node:fs";

// A static site: every page is built to HTML in build/client/, one per post.
export default {
  ssr: false,
  prerender: () => ["/", "/posts/", ...fs.readdirSync("src/content/posts").map((f) => `/posts/${f.replace(/\.md$/, "")}/`)],
};
