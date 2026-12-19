import { getPosts } from "../../lib/posts.js";

// Runs on the server only, so the posts' Markdown never ships to the browser.
export function load() {
  return { posts: getPosts().map(({ slug, title, date }) => ({ slug, title, date })) };
}
