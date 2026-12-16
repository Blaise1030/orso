import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { fileURLToPath } from "node:url";

const args = process.argv.slice(2);
const i = args.indexOf("--port");
const port = Number(i >= 0 ? args[i + 1] : process.env.PORT);
const origins = (process.env.ORSO_APP_ORIGINS || "").split(",").filter(Boolean);
const bridge =
  "<script>(() => {\nconst __orsoAppOrigins = " +
  JSON.stringify(origins) +
  ";\n" +
  fs.readFileSync(path.join(process.cwd(), "orso-bridge.js"), "utf8") +
  "\n})();</script>";

http
  .createServer((req, res) => {
    let p = decodeURIComponent(new URL(req.url, "http://x").pathname);
    if (p.endsWith("/")) p += "index.html";
    const file = path.join(process.cwd(), path.normalize(p));
    fs.readFile(file, (err, data) => {
      if (err) {
        // An HTML 404, as a dev server answers, so the bridge still reports the page.
        res.writeHead(404, { "content-type": "text/html; charset=utf-8" });
        res.end(bridge + "Not found");
        return;
      }
      const html = file.endsWith(".html");
      res.writeHead(200, { "content-type": (html ? "text/html" : "text/plain") + "; charset=utf-8" });
      res.end(html ? bridge + data : data);
    });
  })
  .listen(port, "127.0.0.1", () => {
    console.log("  ➜  Local:   http://127.0.0.1:" + port + "/");
  });
