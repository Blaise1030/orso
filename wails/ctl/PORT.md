# ctl: Rust → Go port status

Source: `src/ctl.rs` (`orso ctl`, the client side). Tests: its `#[cfg(test)]` units plus the two
CLI tests in `tests/ctl.rs` (ported in `wails/cmd/orso`, they run the binary).

The server routes `/api/ctl/*` are `src/http/ctl.rs` (`preview_status_value`,
`change_status_value`, hook-token check, refresh events, screenshot capture). They are not part of
this package; the other 8 tests in `tests/ctl.rs` belong to that port.

## Public functions

| Rust | Go | Status |
|---|---|---|
| `CtlCommand` (6 subcommands, `route`) | `Commands`, `IsCommand` (the route is the subcommand name) | ported |
| `request_for` | `RequestFor(cmd, base, project, token) (url, body)` | ported |
| `run`, `run_with` | `Run(cmd) int`, `RunWith(cmd, lookup, stdout, stderr) int` | ported |
| `call`, `send` (10 s timeout, `{message} ({status})`, `cannot reach orso: …`) | `call`, `send` | ported |
| `NOT_IN_SESSION`, `SCREENSHOT_NOTE` | `NotInSession`, `ScreenshotNote` | ported |

## Tests: 7 of 7 units ported (`ctl_test.go`)

request_targets_the_ctl_route_with_project_and_token, run_succeeds_on_a_json_answer,
screenshot_prints_path_size_and_the_same_note_every_time, screenshot_failure_has_no_note,
other_commands_print_the_daemons_answer_as_is, run_fails_when_the_daemon_refuses,
run_without_session_env_fails_and_sends_nothing. Go-only: `TestNoteReplacesInPlaceAndNonJSONIsNull`.

## Known differences

- Pretty output is `json.Indent` of the daemon's bytes (key order kept, like serde's
  `preserve_order`), not a re-serialisation: string escapes and number spellings are printed as the
  daemon sent them (serde would print `"é"` as `é` and `1e2` as `100.0`). The daemon is ours and
  sends plain JSON, so the output is the same in practice.
- The error status reads `403 Forbidden` from `http.StatusText`, as reqwest's `StatusCode` display.
