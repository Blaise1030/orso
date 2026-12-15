set shell := ["zsh", "-cu"]

# Stamps every Go build with package.json's version (wails/platform/version.go). The shell reads it
# when a recipe runs, so `just --list` doesn't need node.
go_ldflags := "-X github.com/Blaise1030/orso/wails/platform.Version=$(node -p \"require('" + justfile_directory() + "/package.json').version\")"

default:
    @just --list

# Install web, orso-astro package and template dependencies
setup:
    pnpm -C web install --frozen-lockfile
    npm --prefix packages/astro ci
    npm --prefix templates/astro-starter ci

# Daemon (API on :7800) + Vite dev server (HMR, proxies /api /ws /preview to the daemon).
# The daemon's ready link points at Vite (:5173), not :7800, which serves the embedded
# `web/dist` build and never hot-reloads. Ctrl-C stops both.
dev:
    cd wails && go generate ./static
    trap 'trap - INT TERM EXIT; kill 0' INT TERM EXIT; \
    go -C wails run -ldflags "{{go_ldflags}}" ./cmd/orso serve --ui-url http://localhost:5173 & \
    pnpm -C web dev & \
    wait

# Build the SPA (+ PWA service worker, checked), then the Go daemon that embeds it, as target/go/orso
# (the binary e2e runs). Stamped with package.json's version.
build:
    pnpm -C web install --frozen-lockfile
    pnpm -C web build
    cd wails && go generate ./static && go build -ldflags "{{go_ldflags}}" -o ../target/go/orso ./cmd/orso

# Everything: web build first (the daemon embeds web/dist), then Go (the content tests' fake
# dev server runs packages/astro, so its deps come first), web unit tests, orso-astro, template
test:
    pnpm -C web install --frozen-lockfile
    pnpm -C web build
    npm --prefix packages/astro ci
    npm --prefix templates/astro-starter ci
    npm --prefix services/plugins-api ci
    cd wails && go generate ./static && go test ./...
    pnpm -C web test
    npm --prefix packages/astro test
    npm --prefix templates/astro-starter test
    npm --prefix services/plugins-api test

# Only the tests this change affects, as the selector picks them (docs/conventions/testing.md#which-tests-are-picked).
# Includes uncommitted changes. `just test-affected origin/main --e2e` adds the affected e2e specs.
test-affected *args:
    node .github/scripts/test-affected.mjs {{args}}

# Copy `packages/astro/src` runtime files into the template integrations/orso copy.
sync-orso-integration:
    ./scripts/sync-orso-integration.sh

# The whole Playwright suite (the release checklist runs it). Rebuilds the daemon first so the
# current `web/dist` is embedded.
e2e: build
    pnpm -C e2e install
    pnpm -C e2e exec playwright install chromium
    pnpm -C e2e test
    pnpm -C e2e e2e

# Re-capture the landing page's screenshots, slideshows and clips from a staged local demo
# (needs ffmpeg). SCHEMES=dark or ONLY=task-new,hero-workspace narrow it.
landing-shots: build
    pnpm -C e2e install
    pnpm -C e2e exec playwright test -c landing/playwright.config.ts

# Measure INP of the key flows on the staged demo and write docs/perf/<date>-inp.md.
inp: build
    pnpm -C e2e exec playwright test -c perf/playwright.config.ts


# Desktop app (Tauri): a window that runs the daemon and loads its UI; quitting stops the daemon.
desktop-dev:
    pnpm -C src-tauri install --frozen-lockfile
    pnpm -C src-tauri tauri dev

# Bundle orso.app + .dmg (builds the release daemon as the sidecar first)
desktop-build:
    pnpm -C src-tauri install --frozen-lockfile
    pnpm -C src-tauri tauri build

# Needs `pnpm -C web build`; `go generate ./static` embeds it. `-headless` runs only the daemon.
# Wails desktop shell on the Go daemon (wails/server, in-process, :7800).
wails *args:
    cd wails && go generate ./static && CGO_LDFLAGS="-framework UniformTypeIdentifiers" go run -tags desktop,production -ldflags "{{go_ldflags}}" . {{args}}

# Wails desktop app as orso.app and a DMG (icon, Info.plist, ad-hoc signed), under target/wails/.
# Target: aarch64-apple-darwin or x86_64-apple-darwin; defaults to this Mac's.
wails-build target="":
    ./wails/scripts/bundle.sh {{target}}
