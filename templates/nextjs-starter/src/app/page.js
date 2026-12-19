import Link from "next/link";

export default function Home() {
  return (
    <>
      <h1>Starter</h1>
      <p className="lead">A small Next.js site. Edit this page in src/app/page.js, or write posts in Orso.</p>
      <p>
        <Link href="/posts/" className="button">
          Read the posts
        </Link>
      </p>
    </>
  );
}
