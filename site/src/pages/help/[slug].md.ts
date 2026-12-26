import type { APIRoute } from "astro";
import { loadHelp, markdownOf, type Doc } from "../../lib/help";

export const prerender = true;

export async function getStaticPaths() {
  const { docs } = await loadHelp();
  return docs.map((doc) => ({ params: { slug: doc.id }, props: { doc } }));
}

/** A help article as Markdown, at its page's address with `.md` in place of the last slash. */
export const GET: APIRoute<{ doc: Doc }> = ({ props: { doc } }) =>
  new Response(`# ${doc.data.title}\n\n${doc.data.description}\n\n${markdownOf(doc)}\n`, { headers: { "Content-Type": "text/markdown; charset=utf-8" } });
