// Tests for ci-select.mjs. Run: node --test .github/scripts/ci-select.test.mjs
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { select } from "./ci-select.mjs";

// A tiny repo: `review` uses `github`, `chat` is standalone; web `chat` uses web `preview`.
function fixture() {
  const root = mkdtempSync(join(tmpdir(), "ci-select-"));
  const files = {
    "Cargo.toml": [
      '[[test]]\nname = "health"\npath = "tests/health.rs"',
      '[[test]]\nname = "github"\npath = "tests/github/github.rs"',
      '[[test]]\nname = "review_flow"\npath = "tests/review/review_flow.rs"',
      '[[test]]\nname = "chat"\npath = "tests/chat/chat.rs"',
    ].join("\n\n"),
    "tests/health.rs": "",
    "tests/architecture.rs": "",
    "tests/github/github.rs": "use orso::github;",
    "tests/review/review_flow.rs": "use orso::http::reviews;",
    "tests/chat/chat.rs": "",
    "src/composition.rs": "",
    "src/github/mod.rs": "",
    "src/review/mod.rs": "use crate::github::client;",
    "src/chat/mod.rs": "",
    "src/changes/mod.rs": "state.events.emit(\n  crate::events::CHANGE_MERGED,\n  x,\n);",
    "src/cleanup/mod.rs": 'if event["type"] != crate::events::CHANGE_MERGED { continue; }',
    "src/http/mod.rs": "",
    "web/src/modules/preview/index.ts": "",
    "web/src/modules/chat/index.ts": "import { x } from '@/modules/preview';",
    "web/src/lib/utils.ts": "",
    "e2e/specs/smoke.spec.ts": "",
    "e2e/specs/chat/chat.spec.ts": "",
    "e2e/specs/review/review.spec.ts": "",
  };
  for (const [path, body] of Object.entries(files)) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), body);
  }
  return root;
}

test("a module change runs it and the modules that import it", () => {
  const out = select(["src/github/mod.rs"], fixture());
  assert.equal(out.rust_all, false);
  assert.equal(out.rust_lib_filters, "github:: review::");
  assert.equal(out.rust_test_targets, "architecture github health review_flow");
  assert.equal(out.e2e_specs, "specs/smoke.spec.ts specs/review/");
});

test("a leaf module runs only its own tests", () => {
  const out = select(["tests/chat/chat.rs"], fixture());
  assert.equal(out.rust_lib_filters, "chat::");
  assert.equal(out.rust_test_targets, "architecture chat health");
  assert.equal(out.e2e_specs, "specs/smoke.spec.ts specs/chat/");
});

test("a module that emits an event runs its subscribers' tests, not the other way round", () => {
  assert.equal(select(["src/changes/mod.rs"], fixture()).rust_lib_filters, "changes:: cleanup::");
  assert.equal(select(["src/cleanup/mod.rs"], fixture()).rust_lib_filters, "cleanup::");
});

test("shared Rust code runs everything", () => {
  for (const f of ["src/composition.rs", "src/http/mod.rs", "Cargo.lock", "tests/common/mod.rs"]) {
    const out = select([f], fixture());
    assert.equal(out.rust_all, true, f);
    assert.equal(out.e2e_all, true, f);
  }
});

test("a web module change hands its files to vitest and runs dependent e2e specs", () => {
  const out = select(["web/src/modules/preview/index.ts"], fixture());
  assert.equal(out.web_all, false);
  assert.equal(out.web_related, "src/modules/preview/index.ts");
  assert.equal(out.rust_lib_filters, "");
  assert.equal(out.e2e_specs, "specs/smoke.spec.ts specs/chat/");
});

test("shared web code runs every e2e spec; web config runs every web test", () => {
  assert.equal(select(["web/src/lib/utils.ts"], fixture()).e2e_all, true);
  assert.equal(select(["web/vite.config.ts"], fixture()).web_all, true);
  assert.equal(select(["packages/ui/src/ContextChip.vue"], fixture()).web_all, true);
  assert.equal(select(["web/src/modules/chat/gone.ts"], fixture()).web_all, true);
});

test("a spec change runs only that spec folder", () => {
  const out = select(["e2e/specs/review/review.spec.ts"], fixture());
  assert.equal(out.e2e_specs, "specs/smoke.spec.ts specs/review/");
  assert.equal(select(["e2e/playwright.config.ts"], fixture()).e2e_all, true);
});

test("the CI files themselves, or no diff, run everything", () => {
  for (const changed of [[".github/workflows/ci.yml"], [".github/scripts/ci-select.mjs"], "ALL"]) {
    const out = select(changed, fixture());
    assert.deepEqual([out.rust_all, out.web_all, out.e2e_all], [true, true, true]);
  }
});

test("a change to the Astro integration (the preview bridge) runs the preview tests and every e2e spec", () => {
  const root = fixture();
  const add = (path, body = "") => {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), body);
  };
  add("src/preview/mod.rs");
  add("tests/preview/pins.rs");
  add("e2e/specs/preview/canvas-comments.spec.ts");
  add(
    "Cargo.toml",
    '[[test]]\nname = "health"\npath = "tests/health.rs"\n\n[[test]]\nname = "pins"\npath = "tests/preview/pins.rs"',
  );

  const out = select(["packages/astro/src/bridge.js"], root);

  assert.equal(out.rust_all, false);
  assert.match(out.rust_lib_filters, /\bpreview::/);
  assert.match(out.rust_test_targets, /\bpins\b/);
  // Packages feed most flows, so every spec runs, the preview one included.
  assert.equal(out.e2e_all, true);
});
