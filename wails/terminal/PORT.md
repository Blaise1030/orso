# terminal: port status (src/terminal) — security path, Platform reviews

| Rust | Go | Status |
|---|---|---|
| ALLOWED / is_allowed | `Allowed`, `IsAllowed` | ported, same list word for word |
| script / write_script / run (Terminal app) | `Script`, `writeScript`, `Launcher.Run` | ported; `Launcher` satisfies `settings.Terminal` |
| pty.rs PtySession (start, input, resize, drop kills) | pty.go `Session` (`Start`, `Input`, `Resize`, `Close`) | ported without cgo: /dev/ptmx + ioctls (pty_darwin.go, pty_linux.go) |
| `WS /ws/terminal?command=&cols=&rows=` | http.go `Register(mux, origin)` | ported on golang.org/x/net/websocket (existing dep) |

Wiring (not done): `terminal.Register(mux, cfg.Origin)` behind `platform.RequireAuth`; pass
`terminal.DefaultLauncher()` as `settings.Setup.Terminal`.

## Tests
Rust tests in scope: 9 (mod.rs 5, pty.rs 4). Ported and passing: 9.
Extras: `TestLauncherRefusesCommandsOffTheList`, `TestWSRoute` (refusal before upgrade, Origin 403,
output + exit frame over a real socket).

## Shortcuts / differences
- Builds on darwin and linux only (pty ioctls, Setsid, Kill). A Windows build of the app must
  leave this package out. shortcut: add a stub file when Windows is a target.
- `Close` sends SIGHUP to the command's process group (portable-pty signals only the child pid).
- Exit code is null when a signal ended the command (as documented in Rust; portable-pty itself reports 1).
- `cols`/`rows` that are not u16 are 400 BADREQ (axum's Query rejection is also 400).

## Managed git (403d4989)

`xcode-select --install` is no longer allowed; the PTY line puts managed git's launcher
folder first on PATH (`platform.WithPathFirst`). Tests: managedgit_test.go (the three Rust tests).
