#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$repo_root"

src="packages/astro/src"

# `integrations/orso/` is generated: replace it whole so files removed from the package do not
# linger. Only the marketing site still vendors it; the starter template carries no integration.
for dest in site/integrations/orso; do
  rm -rf "$dest"
  mkdir -p "$dest"
  # Readable integration sources only — do not vendor minified panel UI into user projects.
  while IFS= read -r -d '' file; do
    rel="${file#$src/}"
    mkdir -p "$dest/$(dirname "$rel")"
    cp "$file" "$dest/$rel"
  done < <(find "$src" -type f -name '*.js' ! -path '*/panel/*' -print0)
done
