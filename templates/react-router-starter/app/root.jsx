import { Links, Meta, Outlet, Scripts, ScrollRestoration } from "react-router";
import "./app.css";

// The page around every route: <head>, header, footer.
export function Layout({ children }) {
  return (
    // Orso's preview styles <html> before React hydrates; this keeps React from reporting it.
    <html lang="en" suppressHydrationWarning>
      <head>
        <meta charSet="utf-8" />
        <meta name="viewport" content="width=device-width, initial-scale=1" />
        <Meta />
        <Links />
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
        <main>{children}</main>
        <footer>Made with React Router and Orso.</footer>
        <ScrollRestoration />
        <Scripts />
      </body>
    </html>
  );
}

export default function App() {
  return <Outlet />;
}
