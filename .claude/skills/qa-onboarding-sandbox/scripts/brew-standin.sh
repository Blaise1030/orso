#!/bin/sh
# TEST STAND-IN for Homebrew, not real brew. The QA sandbox hides /opt/homebrew, so the wizard's
# `brew install gh` step would fail; this installs GitHub's own release into $HOME/.local/bin
# instead. Say so in any report or video that shows it.
[ "$1" = "install" ] && [ "$2" = "gh" ] || { echo "brew (test stand-in): only 'brew install gh' is supported"; exit 1; }
set -e
echo "==> Fetching downloads for: gh"
tag=$(/usr/bin/curl -fsSL https://api.github.com/repos/cli/cli/releases/latest | /usr/bin/sed -n 's/.*"tag_name": *"v\([^"]*\)".*/\1/p' | head -1)
echo "==> Downloading https://github.com/cli/cli/releases/download/v$tag/gh_${tag}_macOS_arm64.zip"
tmp=$(mktemp -d)
/usr/bin/curl -fsSL -o "$tmp/gh.zip" "https://github.com/cli/cli/releases/download/v$tag/gh_${tag}_macOS_arm64.zip"
echo "==> Installing gh $tag"
/usr/bin/unzip -q "$tmp/gh.zip" -d "$tmp"
mkdir -p "$HOME/.local/bin"
cp "$tmp"/gh_*/bin/gh "$HOME/.local/bin/gh"
chmod +x "$HOME/.local/bin/gh"
echo "🍺  $HOME/.local/bin/gh: installed (gh $tag)"
