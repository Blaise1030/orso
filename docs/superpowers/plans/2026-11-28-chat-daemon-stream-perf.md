# Chat Daemon Stream Performance Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Cut daemon cost while tokens stream (batched durable writes, one SSE serialization per chunk, push wake for idle streams) and cut reconnect cost (resume `after=` cursor), without changing `UiChunk` JSON, route paths, the error envelope, or WS turn/permission events.

**Architecture:** Keep eager in-memory history + broadcast for live subscribers; move sync JSONL off the hot path via a per-`LiveChat` durable queue flushed on boundaries; broadcast prebuilt SSE frame bytes once; replace the 100 ms idle poll with a per-chat notify; add an additive `after` query on the existing stream URL and teach the web EventSource client to pass it on reconnect.

**Tech Stack:** Rust (tokio broadcast/Notify, axum SSE), existing `UiChunk` / `sse_frame`, Vue `stream.ts` EventSource client. No new crates unless a test already uses them.

**Spec:** [chat daemon stream perf design](/Users/blaise/Developer/cms/docs/superpowers/specs/2026-11-28-chat-daemon-stream-perf-design.md)

## Global Constraints

- Files: primarily `src/chat/` and `src/http/chat.rs`; B1 may touch `web/src/modules/chat/stream.ts` (+ tests) and the `ChatPanel.vue` URL/skip wiring only as needed for `after=`.
- No change to `UiChunk` serde shape, existing route paths, `{error:{code,message}}`, or WS `chat.turn` / `chat.permission`.
- SSE `data:` payload for a given chunk must stay byte-identical to today's `sse_frame` output.
- Durability for hot deltas is turn-boundary (and other flush triggers), not per-token — accepted in the spec.
- Verify per task with the named `cargo test` / `pnpm` command; after structural edits also `cargo test --test architecture`.
- Do not commit unless the user asks in-session (repo rule overrides plan-template commit steps; stage files and report instead).

## Review Focus

- A `permission` or `error` arriving while a durable batch is open — must flush before/with that chunk so disk never lags a boundary the UI already showed.
- `LiveChat` drop / process exit with a non-empty durable queue — queue must flush or those deltas are lost beyond the accepted mid-turn crash case.
- Two SSE subscribers on one live turn — serialize/`sse_frame` once per chunk, both receive identical frames.
- Stream opened before the chat is `Live` — attaches on notify without requiring N×100 ms sleeps; terminal sync still ends without spinning.
- Reconnect with `after=k` then lag — stream ends; next connect with a new `after` must not duplicate applied chunks in the panel when the client uses B1.

---

### Task 1: Batched durable appends (A1)

**Files:**
- Modify: `src/chat/transcript.rs` (add `append_batch`)
- Modify: `src/chat/manager.rs` (`LiveChat::record`, flush on drop / boundary)
- Test: `src/chat/transcript.rs` (existing `#[cfg(test)]`) and/or new tests in `src/chat/manager.rs` / a small `src/chat/durable_batch.rs` if extraction keeps `manager.rs` sane

**Interfaces:**
- Consumes: `transcript::append`, `UiChunk`, `LiveChat::{history, tx, state_dir, project_id, chat_id}`.
- Produces: `transcript::append_batch(state_dir, project_id, chat_id, chunks: &[UiChunk]) -> io::Result<()>` — one `WRITE_LOCK`, one open, N lines; `fn is_durable_immediate(chunk: &UiChunk) -> bool` true for `UserText | Permission | TurnEnd | Error | SyncStatus | Checkpoint` (and any non-delta kind not listed as batched); batched kinds: `TextDelta`, `ThoughtDelta`, `ToolCall`, `ToolCallUpdate`, `Plan`, `Unknown`. Flush also when pending bytes ≥ 65536 or pending age ≥ 50 ms (tokio timer or check-on-record with `Instant`). `LiveChat::drop` / process teardown flushes pending.

- [x] **Step 1: Write failing tests** — N `TextDelta`s then `TurnEnd`: disk file gains deltas only after the end (or one batch containing them + end); a `Permission` mid-stream forces a flush including the permission line; dropping a `LiveChat` with a pending delta writes it; in-memory `history` / broadcast still see each delta immediately (subscribe receives without waiting for flush).
- [x] **Step 2: Run** — `cargo test --lib chat::` — expected FAIL on new assertions.
- [x] **Step 3: Implement** `append_batch` + per-`LiveChat` pending queue; `record` pushes history + send first, then durable path (immediate vs queue); arm flush timer when queue becomes non-empty.
- [x] **Step 4: Run** — `cargo test --lib chat::` and `cargo test --test chat` — expected PASS; SSE order unchanged.

### Task 2: Shared prebuilt SSE payload (A2)

**Files:**
- Modify: `src/chat/chunk.rs` (`sse_frame`, optional `SsePayload` type)
- Modify: `src/chat/manager.rs` (broadcast item type)
- Modify: `src/http/chat.rs` (`chunk_event`, `StreamState` rx type)

**Interfaces:**
- Consumes: Task 1 `LiveChat::record` order (history then fanout).
- Produces: Broadcast of a type that carries a prebuilt frame, e.g. `Arc<SseBytes>` where `SseBytes` holds the `data: …\n\n` string (or the stripped `data` axum wants) built once via `sse_frame`; `chunk_event` uses the shared string (no second `serde_json::to_string`). Replay may still call `sse_frame` per chunk unless cheap to cache.

- [x] **Step 1: Write failing test** — one recorded chunk, two subscribers: assert frame build count is 1 (hook via test-only counter on `sse_frame`, or compare `Arc::ptr_eq` on broadcast payloads). Assert frame text equals today's `sse_frame` for the same chunk.
- [x] **Step 2: Run** — `cargo test --lib chat::chunk` / manager tests — expected FAIL.
- [x] **Step 3: Implement** shared payload on send path; update HTTP to consume it.
- [x] **Step 4: Run** — `cargo test --lib chat::` and `cargo test --test chat` — expected PASS.

### Task 3: Notify waiters (A3)

**Files:**
- Modify: `src/chat/manager.rs` (publish notify when a chat becomes `Live` or is forgotten / terminal for waiters)
- Modify: `src/http/chat.rs` (idle branch of `stream_chat`)

**Interfaces:**
- Consumes: existing `subscribe` / `stream_is_final`.
- Produces: `ChatManager::wait_for_live(project, chat) -> impl Future` (or `notified()` handle) woken when `Live` appears or the chat becomes final; `stream_chat` idle loop awaits that instead of `sleep(100ms)`. Keep a long safety timeout (≥ keep-alive scale, e.g. 15–30 s) then re-check `stream_is_final` / subscribe so a missed notify cannot hang forever.

- [x] **Step 1: Write failing test** — open stream path logic (unit or http) with no live chat, then mark live within ≪100 ms; waiter observes subscribe without needing multiple 100 ms ticks. Terminal sync with no live still ends.
- [x] **Step 2: Run** — expected FAIL (still sleeping / no notify).
- [x] **Step 3: Implement notify registration + idle await.
- [x] **Step 4: Run** — `cargo test --lib chat::` and `cargo test --test chat` (+ `sync_chat` if idle/final covered there) — expected PASS.

### Task 4: Resume cursor `after=` (B1)

**Files:**
- Modify: `src/chat/manager.rs` (`subscribe` skip prefix — or skip in `stream_chat` only)
- Modify: `src/http/chat.rs` (`stream_chat` query `after: Option<usize>`)
- Modify: `web/src/modules/chat/stream.ts` (`buildChatStreamUrl` + reconnect `after`)
- Modify: `web/src/modules/chat/stream.test.ts`
- Modify: `web/src/modules/chat/ChatPanel.vue` only if URL/skip wiring must pass applied count

**Interfaces:**
- Consumes: existing stream route; `seen` counter semantics already in `StreamState`.
- Produces: optional query `after=<n>` — skip first `n` replay chunks; if `after > history.len()` while live, behave as `after = history.len()` then live only; if not live, load file and skip `min(after, len)`. Omitted `after` = full replay. Web: `buildChatStreamUrl(..., after?: number)`; `createChatStream` tracks applied chunk count, passes `after` on reconnect, and must not `onReset`+full client skip when the daemon already omitted the prefix (reconnect applies only new chunks; keep `onReset` only when intentionally rebuilding — prefer: on reconnect set URL `after=applied` and do not call `onReset` if using server resume).

- [x] **Step 1: Write failing Rust test** — record k chunks, stream with `after=k` yields no replay of those k; omit `after` yields all; `after` past end does not 4xx.
- [x] **Step 2: Write failing web test** — `buildChatStreamUrl` includes `after` when provided; reconnect factory called with URL containing updated `after`.
- [x] **Step 3: Run** — `cargo test --test chat` / lib + `pnpm -C web test -- stream.test.ts` — expected FAIL.
- [x] **Step 4: Implement** query parsing + skip; wire client count + URL.
- [x] **Step 5: Run** — `cargo test --test chat`, `cargo test --lib chat::`, `pnpm -C web test -- stream.test.ts ChatPanel.test.ts` — expected PASS.

### Task 5: Full verification

**Files:** none (verification only).

- [x] **Step 1:** `cargo test --lib chat::` — PASS.
- [x] **Step 2:** `cargo test --test chat` and `cargo test --test sync_chat` — PASS.
- [x] **Step 3:** `cargo test --test architecture` — PASS.
- [x] **Step 4:** `pnpm -C web test -- src/modules/chat` — PASS (no regressions from B1).
- [x] **Step 5:** Manual smoke — long stream with panel open; force EventSource error/reconnect; confirm no duplicate tokens with B1 and no durable-path spin (optional: watch transcript mtime / strace only if diagnosing).

## Self-review (plan author)

- Spec A1–A3 + B1 each have a task; side-channel hub stays out.
- Flush triggers and batched kinds listed in Task 1 Interfaces; constants 50 ms / 64 KiB from spec.
- Broadcast payload type is introduced in Task 2 and consumed by HTTP in the same task.
- Review Focus items mapped to Tasks 1 (permission/drop), 2 (two subscribers), 3 (idle/final), 4 (reconnect after lag).

## Execution ledger (native, 2026-11-28)

- Task 1–4 implemented in place on `main` (unrelated chat WIP present).
- Verified: `cargo test --lib chat::` 70 ok; `--test chat` 16; `--test sync_chat` 34; `--test architecture` 5; `pnpm -C web test -- src/modules/chat` 1415 ok.
