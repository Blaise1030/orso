import { marked } from "marked";
import { data } from "react-router";
import { getPost } from "../posts.server.js";

// Runs on the server only, so the post's Markdown and marked never ship to the browser.
export function loader({ params }) {
  const post = getPost(params.slug);
  if (!post) throw data("No such post", { status: 404 });
  return { title: post.title, date: post.date, html: marked.parse(post.body) };
}

export const meta = ({ loaderData }) => [{ title: loaderData?.title ?? "No such post" }];

export default function Post({ loaderData }) {
  return (
    <article>
      <h1>{loaderData.title}</h1>
      <time dateTime={loaderData.date}>{loaderData.date}</time>
      <div className="prose" dangerouslySetInnerHTML={{ __html: loaderData.html }} />
    </article>
  );
}
