import { error } from "@sveltejs/kit";
import { marked } from "marked";
import { getPost } from "../../../lib/posts.js";

export function load({ params }) {
  const post = getPost(params.slug);
  if (!post) error(404, "No such post");
  return { post, html: marked.parse(post.body) };
}
