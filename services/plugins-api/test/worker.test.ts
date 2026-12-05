/// <reference types="@cloudflare/vitest-pool-workers/types" />
import { SELF } from "cloudflare:test";
import { expect, inject, test } from "vitest";
import { catalog } from "./fixtures/catalog.ts";

const b64 = (s: string) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
const hex = (buf: ArrayBuffer) =>
  [...new Uint8Array(buf)].map((b) => b.toString(16).padStart(2, "0")).join("");
const get = (path: string, init?: RequestInit) => SELF.fetch(`https://p.example${path}`, init);

test("GET /v1/catalog serves the signed bytes verbatim", async () => {
  const res = await get("/v1/catalog");
  expect(res.status).toBe(200);
  expect(res.headers.get("content-type")).toMatch(/^application\/json/);
  expect(res.headers.get("cache-control")).toBe("public, max-age=3600");
  const body = await res.text();
  expect(body).toBe(inject("catalogJson"));
  // The fixture build, served through vitest.config.ts's alias, not a stale src/generated/.
  expect(JSON.parse(body).entries.map((e: { id: string }) => e.id)).toEqual(["resend"]);
});

test("GET /v1/catalog.sig verifies against the catalog", async () => {
  const body = await (await get("/v1/catalog")).arrayBuffer();
  const res = await get("/v1/catalog.sig");
  expect(res.status).toBe(200);
  expect(res.headers.get("content-type")).toMatch(/^text\/plain/);
  const sig = b64((await res.text()).trim());
  const key = await crypto.subtle.importKey("raw", b64(inject("publicKey")), { name: "Ed25519" }, false, ["verify"]);
  expect(await crypto.subtle.verify("Ed25519", key, sig, body)).toBe(true);
});

test("serves the skill tarball", async () => {
  const res = await get("/v1/skills/resend/skill-1.0.0.tar.gz");
  expect(res.status).toBe(200);
  expect(res.headers.get("content-type")).toBe("application/gzip");
  expect(res.headers.get("cache-control")).toBe("public, max-age=31536000, immutable");
  const digest = hex(await crypto.subtle.digest("SHA-256", await res.arrayBuffer()));
  expect(digest).toBe(catalog[0]!.skill!.sha256);
});

test.each([
  "/v1/skills/resend/skill-9.9.9.tar.gz",
  "/v1/skills/nope/skill-1.0.0.tar.gz",
  "/v1/skills/RESEND/skill-1.0.0.tar.gz",
  "/v1/skills/resend/SKILL.md",
  "/v1/skills/%2e%2e/skill-1.0.0.tar.gz",
  "/v1/skills/resend/..%2f..%2fwrangler.toml",
  "/v1/skills/resend/.gitkeep",
  "/",
  "/v1/catalog/",
  "/v1",
])("GET %s is 404", async (path) => {
  expect((await get(path)).status).toBe(404);
});

test("POST /v1/catalog is 404", async () => {
  expect((await get("/v1/catalog", { method: "POST" })).status).toBe(404);
});

test("HEAD /v1/catalog is 200 with no body", async () => {
  const res = await get("/v1/catalog", { method: "HEAD" });
  expect(res.status).toBe(200);
  expect(await res.text()).toBe("");
});
