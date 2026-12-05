import { CATALOG_JSON, CATALOG_SIG } from "./generated/signed.ts";

const SKILL_PATH = /^\/v1\/skills\/([a-z0-9-]{1,40})\/([A-Za-z0-9._-]+\.tar\.gz)$/;

const notFound = () => new Response("not found", { status: 404 });

export default {
  async fetch(request: Request, env: { ASSETS: Fetcher }): Promise<Response> {
    if (request.method !== "GET" && request.method !== "HEAD") return notFound();
    const path = new URL(request.url).pathname;

    if (path === "/v1/catalog") {
      return new Response(CATALOG_JSON, {
        headers: { "content-type": "application/json; charset=utf-8", "cache-control": "public, max-age=3600" },
      });
    }
    if (path === "/v1/catalog.sig") {
      return new Response(CATALOG_SIG, {
        headers: { "content-type": "text/plain; charset=utf-8", "cache-control": "public, max-age=3600" },
      });
    }

    const m = SKILL_PATH.exec(path);
    if (m && !path.includes("..")) {
      const asset = await env.ASSETS.fetch(new Request(`https://assets.local/${m[1]}/${m[2]}`));
      if (asset.status !== 200) return notFound();
      return new Response(asset.body, {
        headers: { "content-type": "application/gzip", "cache-control": "public, max-age=31536000, immutable" },
      });
    }
    return notFound();
  },
};
