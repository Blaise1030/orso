import { createRootRoute, HeadContent, Outlet, Scripts } from "@tanstack/react-router";
import css from "../styles.css?url";

// The layout every page shares: <head>, header and footer.
export const Route = createRootRoute({
  head: () => ({
    meta: [{ charSet: "utf-8" }, { name: "viewport", content: "width=device-width, initial-scale=1" }, { title: "Starter" }],
    links: [{ rel: "stylesheet", href: css }],
  }),
  component: Layout,
});

function Layout() {
  return (
    // Orso's preview styles <html> before React hydrates; this keeps React from reporting it.
    <html lang="en" suppressHydrationWarning>
      <head>
        <HeadContent />
      </head>
      <body>
        <header>
          <a href="/" className="brand">
            Starter
          </a>
          <nav>
            <a href="/posts/">Posts</a>
          </nav>
        </header>
        <main>
          <Outlet />
        </main>
        <footer>Made with TanStack Start and Orso.</footer>
        <Scripts />
      </body>
    </html>
  );
}
