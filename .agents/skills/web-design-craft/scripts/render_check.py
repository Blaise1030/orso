#!/usr/bin/env python3
"""Render a page at phone, tablet and desktop widths, take screenshots, and run
mechanical checks that are easy to miss by eye.

Usage:
    python3 render_check.py <file.html | http://localhost:port/path> [--out DIR]
        [--widths 375,768,1280] [--no-dark] [--chrome /path/to/chrome]

Needs Python Playwright (`pip install playwright && playwright install chromium`).
If a Playwright Chromium is missing it falls back to an installed Chrome via
--chrome or the usual install paths.

What it reports per viewport (and writes to <out>/report.json):
  - horizontal overflow (scrollWidth vs viewport) and the elements causing it
  - uncaught page errors and console errors
  - document basics: lang, title, h1 count, skipped heading levels
  - images without alt, or without width/height/aspect-ratio
  - interactive targets smaller than 24x24 CSS px
  - text smaller than 12px
  - fonts that were declared but failed to load (system fallback rendering)
  - slop tells visible in computed styles: gradient text, `transition: all`,
    one-sided accent stripes on rounded boxes, uppercase letter-spaced kickers
    directly above headings, overused reflex font families (Geist included,
    the shadcn preset default)
  - Tailwind hygiene: stock palette classes (bg-indigo-600...) and space-x/y-*
    utilities in the rendered DOM, where semantic tokens and gap-* belong
Screenshots: <out>/shot-<width>-<scheme>.png (full page).

Findings are prompts for a human or reviewer look, not verdicts: the brief can
ask for any style this flags.
"""
import argparse, json, pathlib, sys

CHECK_JS = r"""
() => {
  const vw = document.documentElement.clientWidth;
  const out = {};
  const label = el => {
    let s = el.tagName.toLowerCase();
    if (el.id) s += '#' + el.id;
    const c = (el.getAttribute('class') || '').trim().split(/\s+/).filter(Boolean).slice(0, 2);
    if (c.length) s += '.' + c.join('.');
    return s;
  };
  const inScroller = el => {
    for (let a = el.parentElement; a && a !== document.body; a = a.parentElement)
      if (/auto|scroll|hidden|clip/.test(getComputedStyle(a).overflowX)) return true;
    return false;
  };
  const visible = el => {
    const r = el.getBoundingClientRect(), cs = getComputedStyle(el);
    return r.width > 0 && r.height > 0 && cs.visibility !== 'hidden' && cs.display !== 'none';
  };
  const all = [...document.querySelectorAll('body *')];

  out.scrollWidth = document.documentElement.scrollWidth;
  out.viewport = vw;
  out.overflowing = all.filter(e => e.getBoundingClientRect().right > vw + 1 && !inScroller(e))
    .map(label).slice(0, 10);

  out.lang = document.documentElement.getAttribute('lang') || null;
  out.title = document.title || null;
  const hs = [...document.querySelectorAll('h1,h2,h3,h4,h5,h6')].filter(visible);
  out.h1Count = hs.filter(h => h.tagName === 'H1').length;
  out.skippedHeadings = [];
  let prev = 0;
  for (const h of hs) {
    const lvl = +h.tagName[1];
    if (prev && lvl > prev + 1) out.skippedHeadings.push(`h${prev} -> h${lvl}: "${h.textContent.trim().slice(0, 40)}"`);
    prev = lvl;
  }

  out.imagesMissingAlt = [...document.images].filter(i => !i.hasAttribute('alt')).map(i => i.currentSrc || i.src).slice(0, 10);
  out.imagesUnsized = [...document.images].filter(i => {
    const cs = getComputedStyle(i);
    return !(i.hasAttribute('width') && i.hasAttribute('height')) && cs.aspectRatio === 'auto';
  }).map(i => i.currentSrc || i.src).slice(0, 10);

  const interactive = [...document.querySelectorAll('a[href], button, input:not([type=hidden]), select, textarea, [role=button], summary')].filter(visible);
  out.smallTargets = interactive.filter(e => {
    const r = e.getBoundingClientRect();
    const inline = e.tagName === 'A' && getComputedStyle(e).display === 'inline';
    return !inline && (r.width < 24 || r.height < 24);
  }).map(e => `${label(e)} ${Math.round(e.getBoundingClientRect().width)}x${Math.round(e.getBoundingClientRect().height)}`).slice(0, 12);
  out.unnamedButtons = interactive.filter(e => (e.tagName === 'BUTTON' || e.getAttribute('role') === 'button')
    && !(e.textContent.trim() || e.getAttribute('aria-label') || e.getAttribute('aria-labelledby') || e.title)).map(label).slice(0, 10);

  const textEls = all.filter(e => visible(e) && [...e.childNodes].some(n => n.nodeType === 3 && n.textContent.trim()));
  out.tinyText = textEls.filter(e => parseFloat(getComputedStyle(e).fontSize) < 12)
    .map(e => `${label(e)} ${getComputedStyle(e).fontSize}`).slice(0, 10);

  const declared = new Set(), failed = new Set();
  document.fonts.forEach(f => { const fam = f.family.replace(/["']/g, ''); declared.add(fam); if (f.status === 'error') failed.add(fam); });
  out.fontsDeclared = [...declared];
  out.fontsFailed = [...failed];
  const used = new Set(textEls.map(e => getComputedStyle(e).fontFamily.split(',')[0].replace(/["']/g, '').trim()));
  out.fontsUsedFirst = [...used].slice(0, 12);

  const slop = [];
  const reflex = /^(inter|inter variable|roboto|geist|geist variable|geist sans|plus jakarta sans|space grotesk|fraunces|poppins|montserrat)$/i;
  for (const f of used) if (reflex.test(f)) slop.push(`reflex font family: ${f}`);
  for (const e of all) {
    if (!visible(e)) continue;
    const cs = getComputedStyle(e);
    if ((cs.backgroundClip === 'text' || cs.webkitBackgroundClip === 'text') && /gradient/.test(cs.backgroundImage)) slop.push(`gradient text: ${label(e)}`);
    if (/(^|,\s*)all\b/.test(cs.transitionProperty) && parseFloat(cs.transitionDuration) > 0) slop.push(`transition: all on ${label(e)}`);
    const bl = parseFloat(cs.borderLeftWidth), br = parseFloat(cs.borderRightWidth), bt = parseFloat(cs.borderTopWidth);
    if (bl >= 3 && br === 0 && bt === 0 && parseFloat(cs.borderTopRightRadius) > 0) slop.push(`side stripe on rounded box: ${label(e)}`);
    const next = e.nextElementSibling;
    if (next && /^H[1-3]$/.test(next.tagName) && cs.textTransform === 'uppercase' && parseFloat(cs.letterSpacing) > 0.5
        && parseFloat(cs.fontSize) < parseFloat(getComputedStyle(next).fontSize) * 0.6 && e.textContent.trim().length < 40)
      slop.push(`kicker/eyebrow above heading: "${e.textContent.trim()}"`);
  }
  out.slopTells = [...new Set(slop)].slice(0, 20);

  // Tailwind / shadcn hygiene: stock palette classes and space-* utilities in the rendered DOM.
  const palette = /(?:^|:)(?:bg|text|border|ring|outline|fill|stroke|from|via|to|decoration|divide|shadow|accent|caret)-(?:slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}(?:\/\d+)?$/;
  const stock = new Set(), spaceUtils = new Set();
  for (const e of all) {
    const cls = typeof e.className === 'string' ? e.className : (e.getAttribute('class') || '');
    for (const c of cls.split(/\s+/)) {
      if (palette.test(c)) stock.add(c);
      if (/(?:^|:)space-[xy]-/.test(c)) spaceUtils.add(c);
    }
  }
  out.tailwindStockPalette = [...stock].slice(0, 15);
  out.tailwindSpaceUtilities = [...spaceUtils].slice(0, 10);
  return out;
}
"""

def launch(p, chrome):
    try:
        return p.chromium.launch(executable_path=chrome) if chrome else p.chromium.launch()
    except Exception:
        for path in ["/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
                     "/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser",
                     "C:/Program Files/Google/Chrome/Application/chrome.exe"]:
            if pathlib.Path(path).exists():
                return p.chromium.launch(executable_path=path)
        raise

def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("target")
    ap.add_argument("--out", default="render-check")
    ap.add_argument("--widths", default="375,768,1280")
    ap.add_argument("--no-dark", action="store_true", help="skip the dark-scheme pass")
    ap.add_argument("--chrome", default=None)
    a = ap.parse_args()
    try:
        from playwright.sync_api import sync_playwright
    except ImportError:
        sys.exit("Playwright is not installed: pip install playwright && playwright install chromium")
    url = a.target if "://" in a.target else pathlib.Path(a.target).resolve().as_uri()
    out = pathlib.Path(a.out); out.mkdir(parents=True, exist_ok=True)
    widths = [int(w) for w in a.widths.split(",")]
    passes = [(w, "light") for w in widths] + ([] if a.no_dark else [(max(widths), "dark"), (min(widths), "dark")])
    report = {"target": url, "viewports": []}
    with sync_playwright() as p:
        b = launch(p, a.chrome)
        for w, scheme in passes:
            pg = b.new_page(viewport={"width": w, "height": 900}, color_scheme=scheme)
            errors, console = [], []
            pg.on("pageerror", lambda e: errors.append(str(e)))
            pg.on("console", lambda m: console.append(m.text) if m.type == "error" else None)
            pg.goto(url, wait_until="networkidle")
            pg.evaluate("document.fonts.ready")
            pg.wait_for_timeout(800)
            r = pg.evaluate(CHECK_JS)
            shot = out / f"shot-{w}-{scheme}.png"
            pg.screenshot(path=str(shot), full_page=True)
            r.update(width=w, scheme=scheme, screenshot=str(shot), pageErrors=errors, consoleErrors=console[:10])
            report["viewports"].append(r)
            pg.close()
        b.close()
    (out / "report.json").write_text(json.dumps(report, indent=2))
    for r in report["viewports"]:
        flags = []
        if r["scrollWidth"] > r["viewport"]: flags.append(f"OVERFLOW {r['scrollWidth']}>{r['viewport']}: {r['overflowing']}")
        for k in ["pageErrors", "consoleErrors", "skippedHeadings", "imagesMissingAlt", "imagesUnsized",
                  "smallTargets", "unnamedButtons", "tinyText", "fontsFailed", "slopTells",
                  "tailwindStockPalette", "tailwindSpaceUtilities"]:
            if r.get(k): flags.append(f"{k}: {r[k]}")
        if r["h1Count"] != 1: flags.append(f"h1Count: {r['h1Count']}")
        if not r["lang"]: flags.append("missing <html lang>")
        if not r["title"]: flags.append("missing <title>")
        print(f"[{r['width']} {r['scheme']}] {'OK' if not flags else ''}")
        for f in flags: print("   -", f)
    print(f"screenshots and report.json in {out.resolve()}")

if __name__ == "__main__":
    main()
