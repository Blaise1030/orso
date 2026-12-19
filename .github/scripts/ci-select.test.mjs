// Tests for ci-select.mjs. Run: node --test .github/scripts/ci-select.test.mjs
import assert from "node:assert/strict";
import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { test } from "node:test";
import { select } from "./ci-select.mjs";

// A tiny repo. Go: `review` imports `github`, `server` imports every package, `chat` is a leaf.
// Web: `settings` imports web `github`, web `chat` imports web `preview`.
function fixture() {
  const root = mkdtempSync(join(tmpdir(), "ci-select-"));
  const files = {
    "wails/go.mod": "module example.com/orso/wails\n\ngo 1.27\n",
    "wails/main.go": "",
    "wails/github/client.go": "",
    "wails/review/review.go": "",
    "wails/chat/chat.go": "",
    "wails/changes/merge.go": "",
    "wails/platform/git.go": "",
    "wails/server/server.go": "",
    "wails/cmd/orso/main.go": "",
    "web/src/modules/preview/index.ts": "",
    "web/src/modules/chat/index.ts": "import { x } from '@/modules/preview';",
    "web/src/modules/github/index.ts": "",
    "web/src/modules/settings/index.ts": "import { y } from '@/modules/github';",
    "web/src/lib/utils.ts": "",
    "e2e/specs/smoke.spec.ts": "",
    "e2e/specs/chat/chat.spec.ts": "",
    "e2e/specs/review/review.spec.ts": "",
    "e2e/specs/settings/settings.spec.ts": "",
  };
  for (const [path, body] of Object.entries(files)) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), body);
  }
  return root;
}

// What `go list -e -f '{{.ImportPath}} {{join .Deps " "}}' ./...` prints for the fixture (std deps trimmed).
const W = "example.com/orso/wails";
const goList = () =>
  [
    `${W} fmt ${W}/server ${W}/github ${W}/review ${W}/chat ${W}/platform`,
    `${W}/changes ${W}/platform`,
    `${W}/chat ${W}/platform`,
    `${W}/cmd/orso ${W}/server ${W}/github ${W}/review ${W}/chat ${W}/platform`,
    `${W}/github net/http ${W}/platform`,
    `${W}/platform os`,
    `${W}/review ${W}/github ${W}/platform`,
    `${W}/server ${W}/github ${W}/review ${W}/chat ${W}/platform`,
  ].join("\n");

test("a Go module change runs go test and the specs of every module that depends on it", () => {
  const out = select(["wails/github/client.go"], fixture(), goList);
  assert.equal(out.go_test, true);
  assert.equal(out.e2e_all, false);
  // review: `go list -deps` shows it imports github. settings: its web module imports web github.
  assert.equal(out.e2e_specs, "specs/smoke.spec.ts specs/review/ specs/settings/");
});

test("a leaf Go module runs only its own specs, not those of the server that composes it", () => {
  const out = select(["wails/chat/chat.go"], fixture(), goList);
  assert.equal(out.go_test, true);
  assert.equal(out.e2e_specs, "specs/smoke.spec.ts specs/chat/");
});

test("a module that emits an event runs the specs of the modules that listen for it", () => {
  // review listens for changes' ChangeMerged without importing changes.
  assert.equal(select(["wails/changes/merge.go"], fixture(), goList).e2e_specs, "specs/smoke.spec.ts specs/review/");
});

test("preview runs review's specs: review frames deployments through preview's remote origin", () => {
  assert.match(select(["wails/preview/remote.go"], fixture(), goList).e2e_specs, /specs\/review\//);
});

test("shared Go code runs go test and every e2e spec", () => {
  const shared = ["wails/platform/git.go", "wails/server/server.go", "wails/cmd/orso/main.go", "wails/go.mod", "wails/main.go"];
  for (const f of [...shared, "wails/frontend/index.html", "wails/scripts/bundle.sh"]) {
    const out = select([f], fixture(), goList);
    assert.equal(out.go_test, true, f);
    assert.equal(out.e2e_all, true, f);
  }
});

test("a web module change hands its files to vitest and runs dependent e2e specs, not go test", () => {
  const out = select(["web/src/modules/preview/index.ts"], fixture(), goList);
  assert.equal(out.web_all, false);
  assert.equal(out.web_related, "src/modules/preview/index.ts");
  assert.equal(out.go_test, false);
  assert.equal(out.e2e_specs, "specs/smoke.spec.ts specs/chat/");
});

test("shared web code runs every e2e spec; web config runs every web test", () => {
  assert.equal(select(["web/src/lib/utils.ts"], fixture(), goList).e2e_all, true);
  assert.equal(select(["web/vite.config.ts"], fixture(), goList).web_all, true);
  assert.equal(select(["packages/ui/src/ContextChip.vue"], fixture(), goList).web_all, true);
  assert.equal(select(["web/src/modules/chat/gone.ts"], fixture(), goList).web_all, true);
});

test("a spec change runs only that spec folder", () => {
  const out = select(["e2e/specs/review/review.spec.ts"], fixture(), goList);
  assert.equal(out.e2e_specs, "specs/smoke.spec.ts specs/review/");
  assert.equal(select(["e2e/playwright.config.ts"], fixture(), goList).e2e_all, true);
});

test("the CI files themselves, or no diff, run everything", () => {
  for (const changed of [[".github/workflows/ci.yml"], [".github/scripts/ci-select.mjs"], "ALL"]) {
    const out = select(changed, fixture(), goList);
    assert.deepEqual([out.go_test, out.web_all, out.e2e_all], [true, true, true]);
  }
});

test("files the Go tests read run go test", () => {
  for (const f of ["packages/bridge/bridge.js", "templates/astro-starter/orso.yml", "templates/nextjs-starter/package.json", "templates/nuxt-starter/package.json", "templates/eleventy-starter/package.json", "templates/sveltekit-starter/package.json", "templates/react-router-starter/package.json", "templates/tanstack-start-starter/package.json", "agent-runtime.lock.json", "schemas/orso.json", "skills/vendor/vibesdk/SKILL.md"]) {
    assert.equal(select([f], fixture(), goList).go_test, true, f);
  }
  // Packages feed most flows, so every spec runs.
  assert.equal(select(["packages/bridge/bridge.js"], fixture(), goList).e2e_all, true);
});

test("a changed module runs its own specs even when go list doesn't show its package", () => {
  const out = select(["wails/chat/new.go"], fixture(), () => "");
  assert.equal(out.e2e_specs, "specs/smoke.spec.ts specs/chat/");
});

test("the real go list -deps finds dependents through a chain of imports", () => {
  // chat imports review, which imports github: chat never imports github itself. No web modules.
  const root = mkdtempSync(join(tmpdir(), "ci-select-go-"));
  const files = {
    "wails/go.mod": "module example.com/orso/wails\n\ngo 1.21\n",
    "wails/github/github.go": "package github\n\nfunc Login() {}\n",
    "wails/review/review.go": 'package review\n\nimport "example.com/orso/wails/github"\n\nfunc Open() { github.Login() }\n',
    "wails/chat/chat.go": 'package chat\n\nimport "example.com/orso/wails/review"\n\nfunc Send() { review.Open() }\n',
    "e2e/specs/smoke.spec.ts": "",
    "e2e/specs/chat/chat.spec.ts": "",
    "e2e/specs/review/review.spec.ts": "",
  };
  for (const [path, body] of Object.entries(files)) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), body);
  }
  assert.equal(select(["wails/github/github.go"], root).e2e_specs, "specs/smoke.spec.ts specs/chat/ specs/review/");
});
