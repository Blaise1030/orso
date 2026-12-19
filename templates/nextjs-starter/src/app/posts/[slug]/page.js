import { marked } from "marked";
import { notFound } from "next/navigation";
import { getPost, getPosts } from "../../../lib/posts.js";

export function generateStaticParams() {
  return getPosts().map(({ slug }) => ({ slug }));
}

export async function generateMetadata({ params }) {
  return { title: getPost((await params).slug)?.title };
}

export default async function Post({ params }) {
  const post = getPost((await params).slug);
  if (!post) notFound();
  return (
    <article>
      <h1>{post.title}</h1>
      <time dateTime={post.date}>{post.date}</time>
      <div className="prose" dangerouslySetInnerHTML={{ __html: marked.parse(post.body) }} />
    </article>
  );
}
