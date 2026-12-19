export const meta = () => [{ title: "Starter" }];

export default function Home() {
  return (
    <>
      <h1>Starter</h1>
      <p className="lead">A small React Router site. Edit this page in app/routes/home.jsx, or write posts in Orso.</p>
      <p>
        <a href="/posts/" className="button">
          Read the posts
        </a>
      </p>
    </>
  );
}
