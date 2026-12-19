import { createFileRoute } from "@tanstack/react-router";
import { getPost } from "../../posts.js";

export const Route = createFileRoute("/posts/$slug")({
  loader: ({ params }) => getPost({ data: params.slug }),
  head: ({ loaderData }) => ({ meta: [{ title: loaderData?.title ?? "No such post" }] }),
  component: Post,
});

function Post() {
  const post = Route.useLoaderData();
  return (
    <article>
      <h1>{post.title}</h1>
      <time dateTime={post.date}>{post.date}</time>
      <div className="prose" dangerouslySetInnerHTML={{ __html: post.html }} />
    </article>
  );
}
