// The staged site's dev server: renders content/ with orso's bridge in every page.
import fs from "node:fs";
import http from "node:http";
import path from "node:path";

const port = Number(process.argv[process.argv.indexOf("--port") + 1]);
const origins = (process.env.ORSO_APP_ORIGINS || "").split(",").filter(Boolean);
const bridge = `<script>(() => {\nconst __orsoAppOrigins = ${JSON.stringify(origins)};\n${fs.readFileSync("orso-bridge.js", "utf8")}\n})();</script>`;
const json = (file) => JSON.parse(fs.readFileSync(file, "utf8"));
const esc = (text) => String(text).replace(/&/g, "&amp;").replace(/</g, "&lt;");

function entry(file) {
  const [, head, body] = fs.readFileSync(file, "utf8").match(/^---\n([\s\S]*?)\n---\n?([\s\S]*)$/);
  const data = Object.fromEntries([...head.matchAll(/^(\w+): *(.*)$/gm)].map(([, key, value]) => [key, value.replace(/^["']|["']$/g, "")]));
  return { id: path.basename(file, ".md"), body, ...data };
}
const all = (name) => fs.readdirSync(`content/${name}`).filter((f) => f.endsWith(".md")).map((f) => entry(`content/${name}/${f}`));
const inline = (text) => esc(text)
  .replace(/!\[([^\]]*)\]\(([^)]*)\)/g, '<img alt="$1" src="$2">')
  .replace(/\*\*(.+?)\*\*/g, "<strong>$1</strong>")
  .replace(/\[([^\]]*)\]\(([^)]*)\)/g, '<a href="$2">$1</a>');
const markdown = (text) => text.trim().split(/\n{2,}/).map((block) => {
  if (block.startsWith("## ")) return `<h2>${inline(block.slice(3))}</h2>`;
  if (/^[-*] /.test(block)) return `<ul>${block.split("\n").map((l) => `<li>${inline(l.slice(2))}</li>`).join("")}</ul>`;
  if (block.startsWith("> ")) return `<blockquote>${inline(block.slice(2))}</blockquote>`;
  return `<p>${inline(block)}</p>`;
}).join("");

const css = `*{box-sizing:border-box}body{margin:0;background:#f7f5ef;color:#24312b;font:17px/1.6 "Avenir Next",system-ui,sans-serif}
header{display:flex;gap:28px;align-items:center;padding:20px 40px;border-bottom:1px solid #dcd8cb}header b{font:600 20px Georgia,serif;margin-right:auto}
a{color:#2f6b4f}header a{color:inherit;text-decoration:none}main{max-width:960px;margin:0 auto;padding:44px 40px}
h1{font:500 46px/1.1 Georgia,serif;margin:0 0 18px;max-width:17ch}h2{font:500 26px Georgia,serif;margin:36px 0 10px}
.intro{font-size:19px;color:#5d6b63;max-width:52ch}.button{display:inline-block;margin-top:12px;background:#2f6b4f;color:#fff;padding:12px 22px;border-radius:8px;text-decoration:none}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(220px,1fr));gap:22px;margin-top:20px}.card img,.cover{width:100%;border-radius:10px;aspect-ratio:16/10;object-fit:cover;display:block}
.card b{display:block;margin-top:10px}.card span{color:#5d6b63;font-size:15px}article{max-width:640px}blockquote{margin:22px 0;padding-left:18px;border-left:3px solid #2f6b4f;font-style:italic}`;
const layout = (title, body) => `<!doctype html><html lang="en"><head>${bridge}<meta charset="utf-8"><meta name="viewport" content="width=device-width"><title>${esc(title)} | Northway Walks</title><style>${css}</style></head><body>
<header><b>Northway Walks</b><a href="/">Home</a><a href="/walks/">Walks</a><a href="/journal/">Journal</a></header><main>${body}</main></body></html>`;
const card = (href, photo, title, note) => `<a class="card" href="${href}" style="color:inherit;text-decoration:none"><img alt="" src="${photo}"><b>${esc(title)}</b><span>${esc(note)}</span></a>`;
const walks = () => `<div class="grid">${all("walks").map((w) => card("/walks/", w.photo, w.title, `${w.distance} km, ${w.level}`)).join("")}</div>`;

function page(url) {
  if (url === "/") {
    const home = json("content/home.json");
    return layout("Home", `<section id="hero"><h1>${esc(home.headline)}</h1><p class="intro">${esc(home.intro)}</p><a class="button" href="/walks/">${esc(home.button)}</a></section><h2>This month</h2>${walks()}`);
  }
  if (url === "/walks/") return layout("Walks", `<h1>Walks</h1>${walks()}`);
  if (url === "/journal/") return layout("Journal", `<h1>Journal</h1><div class="grid">${all("journal").sort((a, b) => b.date.localeCompare(a.date)).map((p) => card(`/journal/${p.id}/`, p.cover, p.title, p.date)).join("")}</div>`);
  const post = url.match(/^\/journal\/([\w-]+)\/$/)?.[1];
  if (!post || !fs.existsSync(`content/journal/${post}.md`)) return null;
  const p = entry(`content/journal/${post}.md`);
  return layout(p.title, `<article><h1>${esc(p.title)}</h1><p class="intro">${esc(p.summary)}</p>${p.cover ? `<img class="cover" alt="${esc(p.coverAlt ?? "")}" src="${p.cover}">` : ""}${markdown(p.body)}</article>`);
}

http.createServer((req, res) => {
  const url = decodeURIComponent(new URL(req.url, "http://x").pathname);
  const file = path.join("public", path.normalize(url));
  if (url !== "/" && fs.existsSync(file) && fs.statSync(file).isFile()) {
    const type = { ".jpg": "image/jpeg", ".png": "image/png", ".webp": "image/webp" }[path.extname(file)] ?? "application/octet-stream";
    return void res.writeHead(200, { "content-type": type }).end(fs.readFileSync(file));
  }
  const html = page(url);
  res.writeHead(html ? 200 : 404, { "content-type": "text/html; charset=utf-8" }).end(html ?? layout("Not found", "<h1>Not found</h1>"));
}).listen(port, "127.0.0.1", () => console.log(`  ➜  Local:   http://127.0.0.1:${port}/`));
