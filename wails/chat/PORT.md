# chat: port status (src/chat/)

Package `chat` holds the whole Rust module: ACP client (`acp.go`), chunks and SSE framing
(`chunk.go`), transcripts + durable batch (`transcript.go`), session records (`history.go`),
model lists (`models.go`), the agent manager (`manager.go`, which also has normalize.rs's
`toChunks`) and `/api/chat/*` (`http.go`, `Register(mux, Deps)`). Not wired into
`main.go`/`daemon.go` yet.

## Routes

| Route | Status |
|---|---|
| GET /api/chat/providers | ported (via `Agents.Providers`) |
| GET /api/chat/providers/{provider}/models | ported |
| GET /api/chat/{project} | ported |
| POST /api/chat/{project} | ported |
| POST /api/chat/{project}/attachments | ported (over-limit body is 400, axum gives 413) |
| GET /api/chat/{project}/attachments/{name} | ported |
| GET /api/chat/{project}/{chat} | ported |
| DELETE /api/chat/{project}/{chat} | ported; an active sync ends through `SyncChats.End` |
| POST /api/chat/{project}/{chat}/start | ported |
| POST /api/chat/{project}/{chat}/message | ported; sync turns call `SyncChats.WatchTurn` |
| POST /api/chat/{project}/{chat}/stop | ported |
| POST /api/chat/{project}/{chat}/approve | ported |
| GET /api/chat/{project}/{chat}/models | ported |
| POST /api/chat/{project}/{chat}/model | ported |
| GET /api/chat/{project}/{chat}/stream?after= | ported (SSE, keep-alive comment every 15 s) |

Go's mux rejects `…/attachments/{name}` next to `…/{chat}/models|stream` as overlapping, so one
`GET /api/chat/{project}/{chat}/{rest}` pattern dispatches them; a literal `attachments` wins, as in axum.

## Public functions

| Rust | Go | Status |
|---|---|---|
| state.rs wire_chat_turn_end | `WireTurnEnd` | ported |
| ChatManager::{start, ensure_started} | `Manager.Start` | ported (ensure_started is the same call) |
| send_message / _displayed / _hidden | `SendMessage*` | ported |
| draft_checkpoint_subject | `DraftCheckpointSubject` | ported |
| cancel, answer, models, set_model, forget | same names | ported |
| history, record, subscribe, is_live, any_live, is_running, any_running, generation, hook_token, token_matches, pending_permissions, set_auto_approve, set_on_turn_end | same names | ported |
| stop_project, shutdown | `StopProject`, `Shutdown` | ported |
| stream_notify / wait_for_stream_change | `streamWaiter` (unexported) | ported as a close-once channel |
| arm_model_gate / ModelGate | `ArmModelGate` / `*ModelGate` (`Close` = drop) | ported |
| transcript::{append, load, path, valid_*} | `AppendChunk`, `LoadTranscript`, `TranscriptPath`, `ValidChatID`, `ValidProjectID` | ported |
| history::{list, get, insert, update, remove, now_ms} | `ListRecords`, `GetRecord`, `InsertRecord`, `UpdateRecord`, `RemoveRecord`, `NowMs` | ported |
| models::list | `ListModels(id, command)` | ported |
| http::checkpoint_chunk | `CheckpointChunk(sha, summary, files, blocked)` | ported without the checkpoints `TurnOutcome` type |
| http::agent_env, acp_argv_for, acp_unavailable_reason, has_explicit_acp | `Agents` interface | blocked on the assistant port |
| acp::fake_agent* | `testdata/fake_agent.py` | test-only, copied verbatim |

## Interfaces declared here (for other ports to satisfy)
- `Agents` (src/assistant): `ACPArgv`, `UnavailableReason`, `Env`, `Providers`.
- `SyncChats` (src/changes/sync_chat): `End`, `WatchTurn`.
- `Deps.AutoApprove func(project) bool` (the project registry's `auto_approve`).
- `Manager.SetOnTurnEnd`: the daemon's turn-end wiring (state.rs) hooks checkpointing here.

## Tests
Rust tests in scope: 69 (acp 8, chunk 4, durable_batch 4, history 6, manager 17, models 9,
normalize 2, transcript 3, tests/chat 16). Ported and passing: 69. Also passes under `-race`.

Adapted, not 1:1:
- `wire_chunk_shares_one_build_across_broadcast_clones`: checks that two subscribers get the
  same `Data` slice from one `record`, since Go has no `Arc` or build counter.
- `drop_flushes_pending_delta`: Go has no `Drop`; it checks `flush`, which `liveChat.close` calls.
- `a_stream_ends_when_its_chat_is_deleted`: deletes through the route. Rust removes the record
  directly and relies on its lazy stream polling after the removal; a Go handler is already
  waiting, and a bare record removal ends it only on the 15 s keep-alive tick.
- `draft_checkpoint_subject_returns_commit_line_without_ui_or_hook`: draft timeout widened to
  20 s for that one test; the rest use the Rust test values (250 ms draft, 1.5 s busy budget).
- `providers_and_models_move_to_chat_paths`: the provider list comes from a fake `Agents`.

- `turn_end_appends_checkpoint_chunk`: runs through `WireTurnEnd` (turnend.go, the port of
  state.rs `wire_chat_turn_end`) on a git checkout.

Go-only extras: `TestToolCallDropsOnlyTheDiscriminator`, `TestACPClientPrefersOnceOptionsWhateverTheOrder`.

## Known differences (shortcut comments in code)
- Cursor project rule (`assistant::providers::write_cursor_rule`) is not written on start.
- `syncUnexpected` is copied from src/changes/sync_chat (wails/changes does not export it).
  The draft subject uses `checkpoints.CheckpointSubjectFromDraft`.
- `Provider` JSON carries only id/command/acp/displayName; the registry's other metadata comes
  with the assistant port.
- `sessions.json` reads leniently: a record missing a required field is kept, where serde would
  read the whole file as empty.
- Errors are `*platform.Error`: Rust `ChatError::Invalid` → BADREQ, `NotLive` → CONFLICT,
  `Failed` → AGENT_ERR (502, built locally since platform has no constructor).
- A lagged SSE subscriber (256 chunks behind) has its channel closed, ending the stream, like
  tokio's `Lagged`.

## Turn-end wiring
`WireTurnEnd(m, TurnEndDeps{Events, Projects, StateDir, SyncTurnEnd, PendingUpdate})`: the daemon
calls it once. `SyncTurnEnd` = changes `sync_chat::on_turn_end`, `PendingUpdate` = changes
`finish_pending_update` (both nil-able until the changes port exports them).

## Platform
Errors use `platform.AgentErr` (added for this port).

## Managed git (403d4989)

`ensureAgent` answers `git_not_ready` while managed git downloads, so no chat starts on a git
from PATH. `ORSO_REAL_GIT` comes from `Agents.Env`, which the server feeds the managed launcher
(`server.realGit`). Tests: `TestAChatDoesNotStartWhileManagedGitDownloads`; the ORSO_REAL_GIT
test is in `wails/server`. Not ported: `a_started_chat_runs_with_the_managed_git_launcher_as_its_real_git`
(the env is built by the assistant port, tested there and in the server).

## Default branch (26d8cc42)

`requireChange` refuses the default branch (`platform.DefaultBranch`) rather than `main`.
