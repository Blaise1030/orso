import { createFileRoute } from "@tanstack/react-router";
import { getPosts } from "../../posts.js";

export const Route = createFileRoute("/posts/")({
  loader: () => getPosts(),
  head: () => ({ meta: [{ title: "Posts" }] }),
  component: Posts,
});

function Posts() {
  const posts = Route.useLoaderData();
  return (
    <>
      <h1>Posts</h1>
      <ul className="posts">
        {posts.map((post) => (
          <li key={post.slug}>
            <a href={`/posts/${post.slug}/`}>{post.title}</a>
            <time dateTime={post.date}>{post.date}</time>
          </li>
        ))}
      </ul>
    </>
  );
}
