# Go port of the orso daemon (`wails/`)

The Rust daemon (`src/`) ported to Go, one package per module, plus a Wails desktop shell.

- Each module is a package (`changes/`, `chat/`, `content/`, …) with its tests and a `PORT.md`. Packages declare the narrow interfaces they need; they do not import each other's implementations.
- `server/` is the composition (src/composition.rs, state.rs, http/mod.rs, lib.rs serve_until): it builds the real implementations, adapts them to each package's interfaces (`adapters.go`), mounts every route behind the Host check and token auth, serves `WS /ws/events` and the embedded app shell. `server/routes_test.go` checks every route of `src/http/mod.rs` is served. `server/managedgit.go` decides which git the daemon runs (`platform.SetGitBin`), downloads managed git at start on a Mac, and publishes `git.ready`.
- `cmd/orso` is the CLI (`orso serve|ctl|init|git-shim`); `cmd/orso/wire.go` plugs in `server`.
- `main.go` is the desktop app: it runs `server` in-process on `127.0.0.1:7800` and opens the window on `frontend/index.html`, which hands off to `/desktop?t=<token>`. `daemon.go` marks pages `data-desktop="macos"` (the `orso_desktop` cookie) and replaces the PWA service worker there; `trafficlights_darwin.go` centres the traffic lights in the app's top bar. The binary also answers `ctl` and `git-shim`, since chat agents run it as `$ORSO_HOOK_EXE`.
- The web app, template, integration, skills and schema are embedded by `go generate ./static` (after `pnpm -C web build`).
- Run: `just wails` (window) or `just wails -headless -addr 127.0.0.1:7810`. CLI: `go build -ldflags "-X github.com/Blaise1030/orso/wails/platform.Version=$(node -p "require('../package.json').version")" -o ../target/go/orso ./cmd/orso` (without the flag it reports `dev`). Test: `cd wails && go vet ./... && go test -count=1 ./...`.
