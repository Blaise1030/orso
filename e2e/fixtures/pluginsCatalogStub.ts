import { createHash, generateKeyPairSync, sign } from "node:crypto";
import fs from "node:fs";
import http from "node:http";
import type { AddressInfo } from "node:net";
import path from "node:path";

import { repoRoot } from "./daemon";

const SKILL_TARBALL = "services/plugins-api/test/fixtures/skills/resend/skill-1.0.0.tar.gz";

export type PluginsCatalogStub = {
  /** Full catalog URL for `ORSO_PLUGINS_CATALOG_URL`; the signature is served at `<url>.sig`. */
  catalogUrl: string;
  /** Raw 32-byte ed25519 public key, standard base64, for `ORSO_PLUGINS_PUBLIC_KEY`. */
  publicKey: string;
  /** The daemon environment that points at this stub. */
  env: Record<string, string>;
  close: () => Promise<void>;
};

/** A local signed partner-plugin catalog (one entry, `resend`) with a new key pair per run. */
export async function startPluginsCatalogStub(): Promise<PluginsCatalogStub> {
  const { publicKey, privateKey } = generateKeyPairSync("ed25519");
  const x = publicKey.export({ format: "jwk" }).x as string;
  const publicKeyB64 = Buffer.from(x, "base64url").toString("base64");
  const tarball = fs.readFileSync(path.join(repoRoot(), SKILL_TARBALL));

  let origin = "";
  const body = () =>
    Buffer.from(
      JSON.stringify({
        schema: 1,
        generated_at: new Date().toISOString(),
        entries: [
          {
            id: "resend",
            name: "Resend",
            category: "email",
            summary: "Send transactional email.",
            when_to_suggest: "The site needs a contact form.",
            logo: "data:image/svg+xml,%3Csvg xmlns=%27http://www.w3.org/2000/svg%27/%3E",
            partner: { referral_url: "https://resend.com/?ref=orso", disclosure: "Orso earns a referral fee." },
            skill: {
              url: `${origin}/v1/skills/resend/skill-1.0.0.tar.gz`,
              sha256: createHash("sha256").update(tarball).digest("hex"),
            },
            min_app_version: "0.0.0",
          },
        ],
      }),
    );
  // Sign the exact bytes served, so both routes must answer from one buffer.
  const catalogBody = { current: Buffer.alloc(0) };

  const server = http.createServer((req, res) => {
    const url = req.url ?? "";
    if (url === "/v1/catalog") {
      res.writeHead(200, { "content-type": "application/json" }).end(catalogBody.current);
    } else if (url === "/v1/catalog.sig") {
      res
        .writeHead(200, { "content-type": "text/plain" })
        .end(sign(null, catalogBody.current, privateKey).toString("base64"));
    } else if (url === "/v1/skills/resend/skill-1.0.0.tar.gz") {
      res.writeHead(200, { "content-type": "application/gzip" }).end(tarball);
    } else {
      res.writeHead(404).end();
    }
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  origin = `http://127.0.0.1:${(server.address() as AddressInfo).port}`;
  catalogBody.current = body();

  const catalogUrl = `${origin}/v1/catalog`;
  return {
    catalogUrl,
    publicKey: publicKeyB64,
    env: { ORSO_PLUGINS_CATALOG_URL: catalogUrl, ORSO_PLUGINS_PUBLIC_KEY: publicKeyB64 },
    close: () =>
      new Promise<void>((resolve) => {
        server.close(() => resolve());
        server.closeAllConnections();
      }),
  };
}
