import { createFileRoute } from "@tanstack/react-router";

export const Route = createFileRoute("/")({ component: Home });

function Home() {
  return (
    <>
      <h1>Starter</h1>
      <p className="lead">A small TanStack Start site. Edit this page in src/routes/index.jsx, or write posts in Orso.</p>
      <p>
        <a href="/posts/" className="button">
          Read the posts
        </a>
      </p>
    </>
  );
}
