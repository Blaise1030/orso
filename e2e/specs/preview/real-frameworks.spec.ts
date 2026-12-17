import fs from "node:fs";
import path from "node:path";

import { startorso } from "../../fixtures/daemon";
import { openCanvas, pickHeading } from "../../fixtures/fakeFrameworkSite";
import { expect, test } from "../../fixtures/orso";

// Opt-in: installs and runs the real frameworks, which needs the network and minutes.
test.skip(!process.env.ORSO_E2E_REAL_FRAMEWORKS, "set ORSO_E2E_REAL_FRAMEWORKS=1 to run the real Next.js and Nuxt apps");

const write = (dir: string, files: Record<string, string>) => {
  for (const [name, text] of Object.entries(files)) {
    fs.mkdirSync(path.dirname(path.join(dir, name)), { recursive: true });
    fs.writeFileSync(path.join(dir, name), text);
  }
};
const json = (v: unknown) => JSON.stringify(v, null, 2) + "\n";
const IGNORE = "node_modules/\n.next/\n.nuxt/\n.output/\npackage-lock.json\n";

const sites: Record<string, Record<string, string>> = {
  next: {
    "package.json": json({
      name: "site",
      private: true,
      scripts: { dev: "next dev" },
      dependencies: { next: "latest", react: "latest", "react-dom": "latest" },
    }),
    "app/layout.js": "export default function Root({ children }) { return <html lang=\"en\"><body>{children}</body></html>; }\n",
    // A client component: `data-hydrated` appears only once Next's dev JS has loaded and run.
    "app/page.js":
      '"use client";\nimport { useEffect, useState } from "react";\nexport default function Page() {\n  const [on, setOn] = useState(false);\n  useEffect(() => setOn(true), []);\n  return <h1 data-hydrated={on ? "yes" : undefined}>Hello from Next</h1>;\n}\n',
  },
  nuxt: {
    "package.json": json({ name: "site", private: true, scripts: { dev: "nuxt dev" }, dependencies: { nuxt: "latest" } }),
    "nuxt.config.ts": "export default defineNuxtConfig({ compatibilityDate: '2025-01-01', devtools: { enabled: false } });\n",
    "app.vue":
      '<script setup>\nconst on = ref(false);\nonMounted(() => (on.value = true));\n</script>\n<template><h1 :data-hydrated="on ? \'yes\' : undefined">Hello from Nuxt</h1></template>\n',
  },
};

for (const [name, files] of Object.entries(sites)) {
  test(`real ${name}: the preview loads through orso, the picker works and no dev request is blocked`, async ({ page }) => {
    // No `dev` in orso.yml and a real install: orso picks the flags from package.json.
    const env = await startorso({
      seed: (dir) => write(dir, { ...files, "orso.yml": "{}\n", ".gitignore": IGNORE }),
    });
    const problems: string[] = [];
    page.on("console", (m) => /Blocked cross-origin|WebSocket connection .* failed/i.test(m.text()) && problems.push(m.text()));
    const devRequest = /_next\/|_nuxt\/|__nextjs|_nuxt_icon|hmr/i;
    page.on("requestfailed", (r) => devRequest.test(r.url()) && problems.push(`failed ${r.url()}`));
    // A blocked dev request (Next.js `allowedDevOrigins`) is a 403 answer, not a network failure.
    page.on("response", (r) => devRequest.test(r.url()) && r.status() >= 400 && problems.push(`${r.status()} ${r.url()}`));
    try {
      await openCanvas(page, env, env.projectId);
      // npm install and the first compile are slow: this one step gets the long wait.
      await expect(page.frameLocator("[data-testid='board-iframe-desktop']").locator("h1").first()).toContainText(
        `Hello from ${name === "next" ? "Next" : "Nuxt"}`,
        { timeout: 240_000 },
      );
      // The page hydrated: the framework's dev JS loaded through orso's origin.
      await expect(page.frameLocator("[data-testid='board-iframe-desktop']").locator("h1[data-hydrated='yes']")).toBeVisible();
      expect(await pickHeading(page)).toBe(1);
      expect(problems).toEqual([]);
    } finally {
      await env.stop();
    }
  });
}
