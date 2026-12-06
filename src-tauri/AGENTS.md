# Desktop shell (Tauri)

Wraps the daemon as a sidecar and loads its UI in a window. `src/main.rs` + `src/snapshot.rs`. Verify: `just desktop-dev` (manual) / `pnpm -C src-tauri tauri build`. Do not change daemon ports without updating the shell's daemon-port env.

## Autonomous workflow
1. Smallest change that satisfies the request; reproduce/verify with the command named above.
2. Never commit/push/PR unless asked in this session.
