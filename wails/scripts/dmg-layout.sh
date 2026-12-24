#!/usr/bin/env bash
# Regenerate wails/build/dmg/template.dmg: the install window's look (background.html, icon positions,
# window size) on an otherwise empty disk image. It is committed and bundle.sh puts the app inside; run
# this by hand after changing the design. A template, not loose files: Finder finds the background only
# on the very volume the layout was made on.
# Needs site/ and e2e/ installed (fonts, Playwright's Chromium) and python3 with network access for pip.
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
dir=$root/wails/build/dmg
tmp=$(mktemp -d)
mnt="/Volumes/Install Orso"
[ ! -e "$mnt" ] || { echo "dmg-layout.sh: eject \"Install Orso\" first" >&2; exit 1; }
trap '[ -z "${mounted:-}" ] || hdiutil detach -quiet "$mnt"; rm -rf "$tmp"' EXIT

# 1x and 2x in one TIFF, so it is sharp on Retina screens.
(cd "$root/e2e" && node -e '
  const { chromium } = require("@playwright/test");
  (async () => {
    const [html, out] = process.argv.slice(1);
    const browser = await chromium.launch();
    for (const scale of [1, 2]) {
      const page = await browser.newPage({ viewport: { width: 640, height: 480 }, deviceScaleFactor: scale });
      await page.goto("file://" + html);
      await page.evaluate(() => document.fonts.ready);
      await page.screenshot({ path: `${out}/${scale}.png` });
    }
    await browser.close();
  })().catch((e) => { console.error(e); process.exit(1); });
' "$dir/background.html" "$tmp")
sips -s dpiWidth 144 -s dpiHeight 144 "$tmp/2.png" >/dev/null
tiffutil -cathidpicheck "$tmp/1.png" "$tmp/2.png" -out "$tmp/background.tiff"

# Room for the app to grow; the empty space compresses away.
hdiutil create -quiet -size 300m -fs HFS+ -volname "Install Orso" "$tmp/layout.dmg"
hdiutil attach -quiet -nobrowse "$tmp/layout.dmg"
mounted=1
mkdir "$mnt/.background"
cp "$tmp/background.tiff" "$mnt/.background/"
ln -s /Applications "$mnt/Applications"
python3 -m venv "$tmp/venv"
"$tmp/venv/bin/pip" install -q --disable-pip-version-check ds_store==1.3.1 mac_alias==2.2.2
"$tmp/venv/bin/python" - "$mnt" <<'PY'
import os, sys
from ds_store import DSStore
from mac_alias import Alias, Bookmark
mnt = sys.argv[1]
background = os.path.join(mnt, ".background/background.tiff")
with DSStore.open(os.path.join(mnt, ".DS_Store"), "w+") as d:
    d["."]["vSrn"] = ("long", 1)
    d["."]["bwsp"] = {
        "WindowBounds": "{{240, 240}, {640, 432}}",
        "ShowToolbar": False, "ShowStatusBar": False, "ShowPathbar": False, "ShowTabView": False,
        "ShowSidebar": False, "ContainerShowSidebar": False, "SidebarWidth": 0,
    }
    d["."]["icvp"] = {
        "viewOptionsVersion": 1, "arrangeBy": "none", "iconSize": 128.0, "textSize": 13.0,
        "gridSpacing": 100.0, "gridOffsetX": 0.0, "gridOffsetY": 0.0, "labelOnBottom": True,
        "showIconPreview": True, "showItemInfo": False, "backgroundType": 2,
        "backgroundImageAlias": Alias.for_file(background).to_bytes(),
        "backgroundColorRed": 1.0, "backgroundColorGreen": 1.0, "backgroundColorBlue": 1.0,
    }
    d["."]["pBBk"] = Bookmark.for_file(background) # What newer Finders read instead of the alias.
    for app in ("orso.app", "orso nightly.app"): # bundle.sh puts in one of them
        d[app]["Iloc"] = (175, 230)
    d["Applications"]["Iloc"] = (465, 230)
PY
hdiutil detach -quiet "$mnt"
mounted=
hdiutil convert -quiet "$tmp/layout.dmg" -format UDZO -ov -o "$dir/template.dmg"
