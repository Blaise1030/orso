import Link from "next/link";
import { getPosts } from "../../lib/posts.js";

export const metadata = { title: "Posts" };

export default function Posts() {
  return (
    <>
      <h1>Posts</h1>
      <ul className="posts">
        {getPosts().map((post) => (
          <li key={post.slug}>
            <Link href={`/posts/${post.slug}/`}>{post.title}</Link>
            <time dateTime={post.date}>{post.date}</time>
          </li>
        ))}
      </ul>
    </>
  );
}
