# The orso daemon and Mac app (`wails/`)

The Go daemon, one package per module, plus the Mac app (a Wails window). Layers and rules: [docs/conventions/architecture.md](../docs/conventions/architecture.md); `architecture_test.go` enforces them.

- `platform/` is shared code (auth and the Host check, the error envelope, events, prefs, the login-shell `PATH`, git). It imports no other orso package, and it is the only package that starts git.
- Each module is a package (`changes/`, `chat/`, `content/`, …) with its `*_test.go` next to each file. Packages declare the narrow interfaces they need; they do not import each other's implementations. Each mounts its routes with `Register(mux, …)` in `http.go`.
- The composers build and wire everything: `server/` builds the real implementations, adapts them to each package's interfaces (`adapters.go`), mounts every route behind the Host check and token auth, and serves `WS /ws/events` and the embedded app shell. `server/routes_test.go` checks every route is served. `server/managedgit.go` decides which git the daemon runs (`platform.SetGitBin`), downloads managed git at start on a Mac, and publishes `git.ready`.
- `cmd/orso` is the CLI (`orso serve|ctl|init|git-shim`); `cmd/orso/wire.go` plugs in `server`.
- `main.go` is the Mac app: it runs `server` in-process on `127.0.0.1:7800` and opens the window on `frontend/index.html`, which hands off to `/desktop?t=<token>`. `daemon.go` marks pages `data-desktop="macos"` (the `orso_desktop` cookie) and replaces the PWA service worker there; `trafficlights_darwin.go` centres the traffic lights in the app's top bar. The binary also answers `ctl` and `git-shim`, since chat agents run it as `$ORSO_HOOK_EXE`.
- The web app, template, integration, skills and schema are embedded by `go generate ./static` (after `pnpm -C web build`).
- Run: `just wails` (window) or `just wails -headless -addr 127.0.0.1:7810`. CLI: `just build` writes `target/go/orso` (stamped with `package.json`'s version through `-X github.com/Blaise1030/orso/wails/platform.Version=…`; without it the binary reports `dev`). Test: `cd wails && go vet ./... && gofmt -l . && go test -count=1 ./...`.
