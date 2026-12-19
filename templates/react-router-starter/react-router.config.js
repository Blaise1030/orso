import fs from "node:fs";

const posts = () => fs.readdirSync("src/content/posts").filter((file) => file.endsWith(".md"));

// A static site: every page is built to HTML in build/client/, one per post.
export default {
  ssr: false,
  prerender: () => ["/", "/posts/", ...posts().map((file) => `/posts/${file.slice(0, -3)}/`)],
};
