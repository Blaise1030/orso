#!/usr/bin/env node
/**
 * Demo kit designer: a local wizard to style the demo overlay (cursor, clicks, zoom, captions)
 * with a live preview, saving the result as a theme file that demo-kit.ts loads.
 *
 *   node wizard.mjs [theme-file]      # default: ./demo-theme.json (relative to where you run it)
 *   node wizard.mjs --no-open ...     # don't open a browser
 *   PORT=7811 node wizard.mjs         # fixed port (default: any free port)
 *
 * Listens on 127.0.0.1 only, and only writes to the one theme file it was started with.
 */
import { execFile } from "node:child_process";
import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";

const DIR = path.dirname(fileURLToPath(import.meta.url));
const args = process.argv.slice(2);
const noOpen = args.includes("--no-open");
const out = path.resolve(args.find((a) => !a.startsWith("--")) ?? "demo-theme.json");

const FILES = {
  "/": ["wizard.html", "text/html; charset=utf-8"],
  "/preview.html": ["preview.html", "text/html; charset=utf-8"],
  "/overlay.js": ["overlay.js", "text/javascript; charset=utf-8"],
};

const server = http.createServer((req, res) => {
  const url = new URL(req.url ?? "/", "http://localhost");
  const send = (status, body, type = "text/plain; charset=utf-8") => {
    res.writeHead(status, { "content-type": type, "cache-control": "no-store" });
    res.end(body);
  };

  if (req.method === "GET" && FILES[url.pathname]) {
    const [file, type] = FILES[url.pathname];
    return send(200, fs.readFileSync(path.join(DIR, file)), type);
  }
  if (url.pathname === "/api/theme" && req.method === "GET") {
    const theme = fs.existsSync(out) ? JSON.parse(fs.readFileSync(out, "utf8")) : null;
    return send(200, JSON.stringify({ path: out, theme }), "application/json");
  }
  if (url.pathname === "/api/theme" && req.method === "POST") {
    // Only our own page may write: another site open in the browser can't POST here.
    const self = `http://${req.headers.host}`;
    if (req.headers.origin !== self) return send(403, "forbidden origin");
    let body = "";
    req.setEncoding("utf8");
    req.on("data", (chunk) => {
      body += chunk;
      if (body.length > 64_000) req.destroy();
    });
    req.on("end", () => {
      let theme;
      try {
        theme = JSON.parse(body);
        if (typeof theme !== "object" || theme === null || Array.isArray(theme)) throw new Error("not an object");
      } catch (e) {
        return send(400, `invalid theme: ${e.message}`);
      }
      fs.mkdirSync(path.dirname(out), { recursive: true });
      fs.writeFileSync(out, JSON.stringify(theme, null, 2) + "\n");
      console.log(`✓ saved ${out}`);
      send(200, "ok");
    });
    return;
  }
  send(404, "not found");
});

server.listen(Number(process.env.PORT ?? 0), "127.0.0.1", () => {
  const { port } = /** @type {import("node:net").AddressInfo} */ (server.address());
  const url = `http://127.0.0.1:${port}/`;
  console.log(`Demo kit designer: ${url}\nTheme file: ${out}\nCtrl+C to stop.`);
  if (!noOpen) {
    const opener = process.platform === "darwin" ? "open" : process.platform === "win32" ? "explorer" : "xdg-open";
    execFile(opener, [url], () => {});
  }
});
