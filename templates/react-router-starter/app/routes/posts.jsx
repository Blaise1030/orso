import { getPosts } from "../posts.server.js";

// Loaders run on the server (at build time for the static site), so the posts never ship to the browser.
export function loader() {
  return { posts: getPosts().map(({ slug, title, date }) => ({ slug, title, date })) };
}

export const meta = () => [{ title: "Posts" }];

export default function Posts({ loaderData }) {
  return (
    <>
      <h1>Posts</h1>
      <ul className="posts">
        {loaderData.posts.map((post) => (
          <li key={post.slug}>
            <a href={`/posts/${post.slug}/`}>{post.title}</a>
            <time dateTime={post.date}>{post.date}</time>
          </li>
        ))}
      </ul>
    </>
  );
}
