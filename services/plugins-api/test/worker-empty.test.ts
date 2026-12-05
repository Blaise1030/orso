/// <reference types="@cloudflare/vitest-pool-workers/types" />
import { env } from "cloudflare:test";
import { expect, inject, test, vi } from "vitest";

vi.mock("../src/generated/signed.ts", () => ({
  CATALOG_JSON: inject("emptyCatalogJson"),
  CATALOG_SIG: inject("emptyCatalogSig"),
}));

const b64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));

test("an empty catalog is served as a valid signed document", async () => {
  const { default: worker } = await import("../src/index.ts");
  const get = (p: string) => worker.fetch(new Request(`https://p.example${p}`), env as unknown as { ASSETS: Fetcher });

  const res = await get("/v1/catalog");
  expect(res.status).toBe(200);
  const body = await res.text();
  expect(body).toBe(inject("emptyCatalogJson"));
  const doc = JSON.parse(body);
  expect(doc.schema).toBe(1);
  expect(doc.entries).toEqual([]);

  const sigRes = await get("/v1/catalog.sig");
  expect(sigRes.status).toBe(200);
  const key = await crypto.subtle.importKey("raw", b64(inject("publicKey")), { name: "Ed25519" }, false, ["verify"]);
  const ok = await crypto.subtle.verify(
    "Ed25519", key, b64((await sigRes.text()).trim()), new TextEncoder().encode(body),
  );
  expect(ok).toBe(true);
});
