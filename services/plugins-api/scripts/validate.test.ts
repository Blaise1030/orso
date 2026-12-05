import assert from "node:assert/strict";
import { createHash } from "node:crypto";
import { mkdtempSync, mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { fileURLToPath } from "node:url";
import type { EnvVar, SourceEntry } from "../src/catalog-types.ts";
import { validateCatalog } from "./validate.ts";

const skillsDir = join(dirname(fileURLToPath(import.meta.url)), "../test/fixtures/skills");
const sha = createHash("sha256")
  .update(readFileSync(join(skillsDir, "resend/skill-1.0.0.tar.gz")))
  .digest("hex");

function valid(): SourceEntry {
  return {
    id: "resend",
    name: "Resend",
    category: "email",
    summary: "Send transactional email.",
    when_to_suggest: "The site needs a contact form.",
    logo: "data:image/svg+xml,%3Csvg xmlns=%27http://www.w3.org/2000/svg%27/%3E",
    partner: { referral_url: "https://resend.com/?ref=orso", disclosure: "Orso earns a referral fee." },
    skill: { file: "skill-1.0.0.tar.gz", sha256: sha },
    mcp: {
      transport: "stdio",
      package: "resend-mcp@1.4.2",
      env: [{ name: "RESEND_KEY", label: "API key", secret: true }],
    },
    min_app_version: "1.2.3",
  };
}

function errorsFor(mutate: (e: SourceEntry) => void, dir = skillsDir): string[] {
  const e = valid();
  mutate(e);
  return validateCatalog([e], dir);
}

function stdio(e: SourceEntry, pkg: string) {
  e.mcp = { transport: "stdio", package: pkg, env: [] };
}

test("valid entry has no errors", () => {
  assert.deepEqual(validateCatalog([valid()], skillsDir), []);
});

test("errors are prefixed with the entry id", () => {
  const errs = errorsFor((e) => (e.min_app_version = "1.2"));
  assert.ok(errs.length > 0 && errs.every((m) => m.startsWith("resend:")));
});

test("rejects a malformed id", () => {
  const errs = errorsFor((e) => (e.id = "Resend!"));
  assert.ok(errs.some((m) => m.includes("id must match") || m.includes('id "Resend!" must match')));
});

test("rejects an id of 41 chars", () => {
  const id = "a".repeat(41);
  const errs = errorsFor((e) => (e.id = id));
  assert.deepEqual(errs.map((m) => m.includes(`id "${id}" must match`)), [true]);
});

test("an invalid id yields only the id error and never touches the filesystem", () => {
  const errs = errorsFor((e) => (e.id = "../.."));
  assert.equal(errs.length, 1);
  assert.ok(errs[0].includes('id "../.." must match'));
});

test("accepts a leading hyphen and a 40 char id", () => {
  const errs = errorsFor((e) => (e.id = "-" + "a".repeat(39)));
  assert.ok(!errs.some((m) => m.includes("must match")));
});

test("rejects an unknown category", () => {
  const errs = errorsFor((e) => ((e as { category: string }).category = "payments"));
  assert.ok(errs.some((m) => m.includes("category")));
});

test("stdio package must be pinned to an exact version", () => {
  for (const bad of ["resend-mcp@latest", "resend-mcp@^1.4.2", "resend-mcp"]) {
    const errs = errorsFor((e) => stdio(e, bad));
    assert.ok(errs.some((m) => m.includes("pinned")), bad);
  }
  for (const good of ["@scope/pkg@1.4.2", "resend-mcp@1.4.2-beta.1"]) {
    assert.deepEqual(errorsFor((e) => stdio(e, good)), [], good);
  }
});

test("http transport needs an https url", () => {
  const noUrl = errorsFor((e) => {
    e.mcp = { transport: "http", env: [] } as unknown as SourceEntry["mcp"];
  });
  assert.ok(noUrl.some((m) => m.includes("requires an https url")));
  const insecure = errorsFor((e) => {
    e.mcp = { transport: "http", url: "http://mcp.example.com", env: [] };
  });
  assert.ok(insecure.some((m) => m.includes("requires an https url")));
  const ok = errorsFor((e) => {
    e.mcp = { transport: "http", url: "https://mcp.example.com", env: [] };
  });
  assert.deepEqual(ok, []);
});

test("transport fields are exclusive", () => {
  const httpPkg = errorsFor((e) => {
    e.mcp = { transport: "http", url: "https://mcp.example.com", package: "x@1.0.0", env: [] } as unknown as SourceEntry["mcp"];
  });
  assert.ok(httpPkg.some((m) => m.includes("must not have a package")));
  const stdioUrl = errorsFor((e) => {
    e.mcp = { transport: "stdio", package: "resend-mcp@1.4.2", url: "https://x.com", env: [] } as unknown as SourceEntry["mcp"];
  });
  assert.ok(stdioUrl.some((m) => m.includes("must not have a url")));
  const noPkg = errorsFor((e) => {
    e.mcp = { transport: "stdio", env: [] } as unknown as SourceEntry["mcp"];
  });
  assert.ok(noPkg.some((m) => m.includes("pinned")));
});

test("referral_url must be https", () => {
  const errs = errorsFor((e) => (e.partner = { referral_url: "http://resend.com", disclosure: "x" }));
  assert.ok(errs.some((m) => m.includes("https")));
});

test("referral_url requires a disclosure", () => {
  const errs = errorsFor((e) => (e.partner = { referral_url: "https://resend.com", disclosure: "" }));
  assert.ok(errs.some((m) => m.includes("disclosure")));
});

test("partner may be null", () => {
  assert.deepEqual(errorsFor((e) => (e.partner = null)), []);
});

test("skill file must exist", () => {
  const errs = errorsFor((e) => (e.skill.file = "missing.tar.gz"));
  assert.ok(errs.some((m) => m.includes("not found")));
});

test("sha256 must match the file", () => {
  const errs = errorsFor((e) => (e.skill.sha256 = "0".repeat(64)));
  assert.ok(errs.some((m) => m.includes("sha256")));
});

test("skill file name is restricted", () => {
  assert.ok(errorsFor((e) => (e.skill.file = "../x.tar.gz")).some((m) => m.includes("skill.file")));
  assert.ok(errorsFor((e) => (e.skill.file = "skill.zip")).some((m) => m.includes("skill.file")));
});

test("tarball over 5 MB is rejected", () => {
  const dir = mkdtempSync(join(tmpdir(), "plugins-api-"));
  mkdirSync(join(dir, "resend"));
  const big = Buffer.alloc(5 * 1024 * 1024 + 1, 1);
  writeFileSync(join(dir, "resend/skill-1.0.0.tar.gz"), big);
  const errs = errorsFor((e) => (e.skill.sha256 = createHash("sha256").update(big).digest("hex")), dir);
  assert.ok(errs.some((m) => m.includes("5 MB")));
});

test("duplicate ids are rejected", () => {
  const errs = validateCatalog([valid(), valid()], skillsDir);
  assert.ok(errs.some((m) => m.includes("duplicate")));
});

test("min_app_version must be semver", () => {
  const errs = errorsFor((e) => (e.min_app_version = "1.2"));
  assert.ok(errs.some((m) => m.includes("min_app_version")));
});

test("env names must be upper snake case", () => {
  const errs = errorsFor((e) => {
    e.mcp = { transport: "stdio", package: "resend-mcp@1.4.2", env: [{ name: "resend_key", label: "Key", secret: true }] };
  });
  assert.ok(errs.some((m) => m.includes('env name "resend_key"')));
});

test("name, summary and when_to_suggest must be non-empty strings", () => {
  for (const field of ["name", "summary", "when_to_suggest"] as const) {
    for (const bad of ["", "   ", undefined, 3]) {
      const errs = errorsFor((e) => ((e as Record<string, unknown>)[field] = bad));
      assert.ok(errs.some((m) => m.includes(`${field} must be a non-empty string`)), `${field}=${String(bad)}`);
    }
  }
});

test("env entries need a non-empty label and a boolean secret", () => {
  const noLabel = errorsFor((e) => {
    e.mcp = { transport: "stdio", package: "resend-mcp@1.4.2", env: [{ name: "RESEND_KEY", label: " ", secret: true }] };
  });
  assert.ok(noLabel.some((m) => m.includes('env "RESEND_KEY" needs a non-empty label')));
  const badSecret = errorsFor((e) => {
    e.mcp = {
      transport: "stdio",
      package: "resend-mcp@1.4.2",
      env: [{ name: "RESEND_KEY", label: "Key", secret: "yes" } as unknown as EnvVar],
    };
  });
  assert.ok(badSecret.some((m) => m.includes('env "RESEND_KEY" secret must be true or false')));
});

test("unknown entry keys are rejected", () => {
  const errs = errorsFor((e) => ((e as Record<string, unknown>).min_app_verison = "1.2.3"));
  assert.ok(errs.some((m) => m.includes('unknown entry key "min_app_verison"')));
});

test("unknown partner keys are rejected, so a referral_url typo is not featured-only", () => {
  const errs = errorsFor((e) => {
    e.partner = { referal_url: "https://resend.com/?ref=orso", disclosure: "x" } as unknown as SourceEntry["partner"];
  });
  assert.ok(errs.some((m) => m.includes('unknown partner key "referal_url"')));
});

test("logo must be a data:image/ URI", () => {
  for (const bad of ["https://resend.com/logo.svg", "resend.svg", ""]) {
    const errs = errorsFor((e) => (e.logo = bad));
    assert.ok(errs.some((m) => m.includes("logo must be a data:image/ URI")), bad);
  }
});
