import Link from "next/link";
import "./globals.css";

export const metadata = {
  title: "Starter",
  description: "A minimal Next.js site, editable in Orso.",
};

export default function Layout({ children }) {
  return (
    <html lang="en">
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
