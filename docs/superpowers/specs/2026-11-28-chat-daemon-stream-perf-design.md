# Chat daemon stream performance — design

Status: written spec approved 2026-11-28 (approach 2, sequenced A→B);
implementation plan at
`docs/superpowers/plans/2026-11-28-chat-daemon-stream-perf.md`.
Scope: Rust daemon chat stream path (`src/chat/`, `src/http/chat.rs`) and,
only if needed for resume, the web EventSource open URL in
`web/src/modules/chat/stream.ts`. No `UiChunk` JSON shape change, no route
path change for existing verbs, no `{error:{code,message}}` envelope change,
no WS `chat.turn` / `chat.permission` contract change.

## Intent

Bring orso's daemon chat streaming toward the performance seams verified in
[t3code](https://github.com/pingdotgg/t3code): project/serialize once for all
subscribers, keep high-frequency deltas off the synchronous durable path, and
make catch-up cheap on reconnect — without changing what clients decode.

Success is measurable on the daemon under a streaming turn:

- Phase A: durable appends/sec drop sharply while tokens fly; SSE frame
  serialization runs once per chunk regardless of subscriber count; idle
  streams attach without a fixed 100 ms poll.
- Phase B: reconnect/open with a resume cursor does not re-send chunks the
  client already applied; lag still recovers by reconnect (existing contract).

## Current state (orso, verified 2026-11-28)

- One ACP child per `(project, chat)` in `ChatManager`; `ensure_started`
  reuses `Live` / waits on `Starting` (process reuse already good enough).
- `LiveChat::record` order today: sync `transcript::append` (global
  `WRITE_LOCK`) → `history.push(clone)` → `broadcast::Sender::send`.
- SSE `GET /api/chat/{project}/{chat}/stream` clones full history on
  subscribe, then live `recv`. If nothing is live, the handler sleeps 100 ms
  and retries subscribe.
- Coarse WS `EventBus` emits turn/permission only — token deltas stay on SSE.
- Web client: `createChatStream` EventSource; UI already frame-batches
  (world-class chat, frontend-only).

Gaps vs the t3code-style seams we want:

| Seam | Orso today |
|---|---|
| Hot deltas off durable path | Every `text_delta` / tool update hits sync disk |
| Project-once shared fanout | Shared broadcast of `UiChunk`, but each SSE write calls `sse_frame` (serialize) per subscriber |
| Push readiness | Idle stream polls 100 ms |
| Cheap resume | Full `history.clone()` + full replay on every subscribe |

## Non-goals

- Side-channel hub that omits hot deltas from the transcript entirely
  (t3code `CommandOutputHub` analogue) — deferred; dual paths / contracts.
- Changing ACP spawn/reuse beyond what A3 needs for waiters.
- Raising broadcast capacity or changing lag→reconnect semantics.
- Frontend render/cache work (already covered by world-class chat).

## Design

### Phase A1 — Batched durable appends

**Where:** `LiveChat::record` / `transcript` (new batching helper colocated
with `transcript.rs` or inside `LiveChat`).

**Behaviour:**

- In-memory `history` and broadcast stay **eager** (subscribers never wait
  on disk).
- High-frequency chunk kinds (`text_delta`, and tool-progress updates that
  today append every tick) are queued for durable write.
- Flush the queue to JSONL when any of: `turn_end`, `permission`,
  `checkpoint`, `error`, `user_text`, `sync_status`, live chat drop /
  process exit, explicit `ChatManager` shutdown, or a time/byte budget
  (suggested: 50 ms or 64 KiB — exact constants in the plan).
- `transcript::append` may gain `append_batch` writing N lines under one
  `WRITE_LOCK` hold and one open/seek path.

**Crash semantics (accepted):** a daemon kill mid-turn can lose unflushed
deltas on disk. Live subscribers are unaffected. On next load,
`transcript::load` already seals an open turn with `turn_end` /
`cancelled`; that behaviour remains. Document that durability for hot
deltas is turn-boundary, not per-token.

**Tests:** unit tests that N `text_delta`s produce one disk batch until
`turn_end`; a `permission` mid-stream flushes immediately; drop of
`LiveChat` flushes. Integration: existing chat stream tests still see the
same SSE order and JSON.

### Phase A2 — Shared prebuilt SSE payload

**Where:** `src/chat/chunk.rs` (`sse_frame`), broadcast type, `src/http/chat.rs`
`chunk_event`.

**Behaviour:**

- On record (after history push), build the SSE frame string **once** and
  broadcast an `Arc`-backed payload (either `Arc<str>` of the frame, or a
  small struct `{ chunk: UiChunk, frame: Arc<str> }` if handlers still need
  the typed chunk for filtering — prefer broadcasting whatever
  `chunk_event` needs so HTTP does not re-serialize).
- Wire bytes must remain byte-identical to today's `sse_frame` output for
  the same `UiChunk` (existing `sse_frame_is_a_data_event` style tests
  extend to “two subscribers → one `to_string`”).
- Replay path may precompute frames lazily or serialize on send as today;
  A2's win is the **live** fanout. B1 can share the same frame cache if
  cheap.

**Tests:** count of `serde_json::to_string` / frame builds under 1 chunk ×
N subscribers is 1; integration stream JSON unchanged.

### Phase A3 — Notify waiters instead of 100 ms poll

**Where:** `ChatManager` + `stream_chat` idle branch in `src/http/chat.rs`.

**Behaviour:**

- When a chat becomes `Live` (or reaches a terminal “never will produce”
  state already covered by `stream_is_final`), wake waiters via
  `tokio::sync::Notify` / watch channel keyed by `(project, chat)` (or a
  single manager-level notify that waiters re-check).
- Idle stream loop: `notified().await` (with a long safety timeout, e.g.
  keep-alive aligned), then `subscribe` again — no fixed 100 ms sleep.
- Preserve: final chats still end the stream; lag/closed still end and
  rely on client reconnect.

**Tests:** unit or http test that a stream opened before `Live` attaches
promptly when `ensure_started` completes, without requiring 100 ms
multiples; final sync still ends without spinning.

### Phase B1 — Resume cursor on subscribe

**Where:** `ChatManager::subscribe`, `stream_chat` query string,
`web/src/modules/chat/stream.ts` EventSource URL.

**Behaviour:**

- Optional query `after=<n>` on the existing stream route: skip the first
  `n` replay chunks (same counter the handler already tracks as `seen`).
- When absent, behaviour is identical to today (full replay).
- Client: after applying chunks, remember count; on reconnect pass
  `after=seen`. First open stays `after` omitted (or `0`).
- Lagged broadcast still ends the stream; client reconnects with `after`
  so catch-up is “missing suffix” not “entire history” when the process
  is still live and history still holds those chunks. If history was
  compacted or the chat restarted empty, `after` beyond length yields
  empty replay + live (client must tolerate and may reset — specify:
  if `after > history.len()` while live, treat as `after = history.len()`
  and continue live only; if not live, load file and skip `min(after,
  len)`).

**Contract:** additive query param only; old clients ignore and keep full
replay. Response event shape unchanged.

**Tests:** integration with two connects, second with `after=k` does not
re-receive the first `k` events; `after` omitted matches baseline;
`after` past end does not error with 4xx.

## Sequencing and rollout

1. A1 (durable batch) — highest impact under stream load.
2. A2 (shared SSE bytes) — multi-subscriber CPU.
3. A3 (notify) — idle attach latency.
4. B1 (resume cursor) — reconnect/reopen cost; may land with a thin web
   `stream.ts` change.

Each phase is independently reviewable and shippable; later phases must
not require reverting earlier ones. Prefer feature flags only if a phase
cannot prove safety in tests; default is ship-on-green with no flag.

## Verification

- Unit: `cargo test --lib` focusing `chat::` / new batching module.
- Architecture: `cargo test --test architecture` after any layer move.
- Integration: `cargo test --test chat` (and any stream-specific tests
  under `tests/`) — assert wire JSON and ordering unchanged for A\*;
  assert skip behaviour for B1.
- Manual smoke (after implementation): stream a long reply with the panel
  open; kill/reopen the EventSource (or toggle network); confirm no
  duplicate tokens in the UI when B1 is on, and no loading regression
  against the world-class chat cache.

## Open points resolved in this spec

- Crash mid-turn durability: **turn-boundary**, not per-token (A1).
- Approach 3 (side-channel hub): **out of scope**.
- Wire / envelope / WS contracts: **frozen**.
- Process reuse: **keep as-is**; not a phase.
