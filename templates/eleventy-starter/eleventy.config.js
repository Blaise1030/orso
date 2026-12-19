export default function (eleventyConfig) {
  eleventyConfig.addPassthroughCopy("src/style.css");
  // The posts, newest first: every Markdown file in src/content/posts/.
  eleventyConfig.addCollection("posts", (collections) =>
    collections.getFilteredByGlob("src/content/posts/*.md").reverse(),
  );
  eleventyConfig.addFilter("day", (date) => date.toISOString().slice(0, 10));
  // Orso proxies the preview to the port it picked: fail rather than move to another one.
  // Reload a saved page in full: an in-place update (domDiff) drops what orso adds to the preview.
  eleventyConfig.setServerOptions({ portReassignmentRetryCount: 0, domDiff: false });
}

export const config = {
  dir: { input: "src" },
  // Posts are plain Markdown: `{{` in a post is text, not a template tag.
  markdownTemplateEngine: false,
};
