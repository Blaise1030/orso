import Link from "next/link";
import "./globals.css";

export const metadata = {
  title: "Starter",
  description: "A minimal Next.js site, editable in Orso.",
};

export default function Layout({ children }) {
  return (
    // Orso's preview styles <html> before React hydrates; without this, the dev overlay reports it.
    <html lang="en" suppressHydrationWarning>
      <body>
        <header>
          <Link href="/" className="brand">
            Starter
          </Link>
          <nav>
            <Link href="/posts/">Posts</Link>
          </nav>
        </header>
        <main>{children}</main>
        <footer>Made with Next.js and Orso.</footer>
      </body>
    </html>
  );
}
