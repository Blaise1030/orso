// Runs on the server only, so the posts and marked never ship to the browser.
import { error } from "@sveltejs/kit";
import { marked } from "marked";
import { getPost } from "../../../lib/posts.js";

export function load({ params }) {
  const post = getPost(params.slug);
  if (!post) error(404, "No such post");
  return { title: post.title, date: post.date, html: marked.parse(post.body) };
}
