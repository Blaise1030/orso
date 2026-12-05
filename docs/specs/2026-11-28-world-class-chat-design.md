# World-class chat — design

Status: approved in chat 2026-11-28, pending written-spec review.
Scope: `web/src/modules/chat/` only. No daemon, route, wire-type, or
`{error:{code,message}}` envelope changes.

## Intent

Bring orso's chat panel to the performance and feel standard set by
[t3code](https://github.com/pingdotgg/t3code) and t3.chat: render from local
state instantly, sync in the background, never drop a frame while streaming,
never lose a draft. Success is measurable: streaming renders bounded to frame
rate, reopening a visited chat shows its transcript with no loading state,
switching chats preserves each chat's draft, and the mounted message count
stays bounded however long the chat grows.

## What the references do (verified 2026-11-28)

### t3code (`pingdotgg/t3code`, `apps/web/`)

- `components/chat/optimisticUserMessages.ts` — optimistic user messages live
  in a separate layer; on server ack they leave the optimistic list in the
  same render, so a message never flickers or duplicates. Blob attachment
  previews hand off until the server's copies load.
- `@legendapp/list` (LegendList) virtualizes the timeline; only visible rows
  mount regardless of thread length.
- `components/ChatMarkdown.tsx` is `memo`-ized; settled messages do not
  re-parse while a later message streams.
- Thread open loads 85% less data (PR #24899): opening a thread does not load
  provider config. Composer drafts persist per thread, debounced 300ms
  (PR #497), instead of writing storage per keystroke.

### t3.chat

- Local-first arc: Dexie/IndexedDB first, then a Convex sync engine with
  optimistic updates and paginated queries. The transferable principle is
  stale-while-revalidate: show local data immediately, reconcile in the
  background, no spinner for data already held.

## Current state (orso, `web/src/modules/chat/`)

Already sound:

- `chunks.ts` `createTranscript()` folds chunks incrementally; a live stream
  does not re-walk history.
- `stream.ts` `createChatStream()` deduplicates the daemon's replay on first
  open (`skipOnFirstOpen`) and resets cleanly on reconnect.
- `ChatPanel.vue` has an optimistic user bubble, per-chat queued sends
  (`store.ts`), permission cards, checkpoint rows, and a 10-message
  load-earlier window (`firstVisibleMessage`).

Gaps against the references:

1. **Unbatched rendering.** `applyChunk` calls `publishTranscript()` per SSE
   chunk (`ChatPanel.vue`); each call clones the message array and the last
   message, triggering a Vue render plus markdown re-parse per token.
2. **No transcript cache.** `loadChat` clears `messages` and shows
   "Loading chat…" on every open, even for a chat rendered seconds ago.
3. **Unbounded DOM growth.** Load-earlier prepends 10 at a time with no
   upper bound; a long chat eventually mounts every message.
4. **Drafts not per-chat.** One shared `input` ref; switching chats loses
   typed text.
5. **Settled messages recompute.** `groupSteps()` and markdown parsing in
   `ChatMessage.vue` re-run whenever the parent re-renders a message whose
   parts did not change.
6. **No message actions.** No copy, edit-and-resend, or inline retry on
   rendered messages (retry exists only on error cards).

## Design

### 1. Frame-batched stream rendering

Add a batcher between the stream and transcript publication in
`ChatPanel.vue` (new colocated module `streamBatch.ts` with its own test):

- `applyChunk` still folds each chunk into the transcript immediately
  (state is always current), but publication is scheduled, not synchronous.
- A flush publishes at most once per animation frame via
  `requestAnimationFrame`; if frames stall, a 50ms timer fallback flushes
  anyway so text never waits on a throttled rAF (background tab).
- Terminal chunks (`turn_end`, `permission`, errors) flush immediately —
  state transitions never wait a frame.
- On stream close/unmount, any pending flush is cancelled.

No chunk handling, ordering, or dedup logic changes; only *when*
`publishTranscript()` runs.

### 2. Local-first transcript cache

Extend `store.ts` (Pinia chat store):

- `transcriptCache: Map<cacheKey, { chunks: UiChunk[]; savedAt: number }>`
  keyed `${projectId}/${chatId}`, holding the chunk log last rendered for
  that chat. Bounded to the 8 most recently used chats (LRU eviction);
  chunk logs are already held in memory by `ChatPanel`, so this moves
  ownership, it does not duplicate large data across many chats.
- `ChatPanel.loadChat` first paints from cache when present (no
  `loadingChat` state, no empty list), then fetches history and rebuilds
  via the existing `setTranscript` — stale-while-revalidate. The existing
  stream reconnect (`skipOnFirstOpen`) already tolerates the rebuild.
- Cache writes happen on `setTranscript` and on stream `turn_end`.
- Cache is session-only (in memory). No IndexedDB, no new dependency;
  cross-restart persistence is explicitly out of scope (see Non-goals).

### 3. Two-ended windowed rendering

In `ChatPanel.vue` + `ChatTranscript.vue`:

- Keep the existing load-earlier window (10 at a time) and Nuxt UI's
  `UChatMessages`; add a render cap: at most 60 messages mounted.
- When load-earlier would exceed the cap, the window advances from the
  bottom (the newest messages drop out of the mounted set, not the
  transcript). The window becomes an explicit `[windowStart, windowEnd)`
  slice replacing today's `firstVisibleMessage`-only slice. While
  `windowEnd < messages.length`, ChatPanel renders a "Show latest" button
  above the composer (`data-testid="chat-jump-latest"`) that resets the
  window to the last 60 messages; `UChatMessages`' own scroll-to-bottom
  button keeps handling scroll within the mounted set.
- Scroll anchoring on prepend stays as implemented in `ChatTranscript`
  (`prepended` branch preserves `scrollTop`); trimming from the bottom
  only happens while the user is scrolled up reading history, so the
  anchored content does not move.
- Streaming always mounts the tail: if the live message would fall outside
  the window, the window snaps to include it (existing `sent`/`atBottom`
  behaviour in `ChatTranscript` is preserved).

### 4. Memoized settled messages

In `ChatMessage.vue`:

- Compute `groupSteps(parts)` and the markdown source for a message once
  per parts identity: cache the grouped result in a module-level
  `WeakMap<UIMessage, MessageGroup[]>` keyed by the message object.
  `publishTranscript` already clones only the last (streaming) message, so
  settled messages keep object identity and hit the cache; the streaming
  message misses and recomputes, as today.
- No rendering output changes; this is a pure performance cache. The
  WeakMap lets evicted/GC'd messages release their groups.

### 5. Per-chat drafts

In `store.ts` + `ChatPanel.vue` + `ChatComposer.vue` (prop surface only):

- `drafts: Record<projectId, Record<chatId, string>>` in the chat store.
  The composer's text binds to the active chat's draft.
- Persist drafts with the existing `@orso/utils` `readPref`/`writePref`
  helpers, debounced 300ms (t3code PR #497's interval), key
  `orso.chat.draft.<projectId>.<chatId>`. Drafts are small; localStorage
  via prefs is proportionate.
- Sending clears that chat's draft (existing `submit` already clears the
  input; it now clears the keyed draft). Switching chats saves the
  outgoing draft and restores the incoming one, including for a new-chat
  draft (keyed by its draft ID from `store.newChat`).
- Attachments and references stay panel-local and are not persisted —
  they carry daemon file paths that may not survive a restart.

### 6. Message actions and composer polish

In `ChatMessage.vue` + `ChatComposer.vue`, using existing Nuxt UI
primitives (`UButton`, `UTooltip`, `UDropdownMenu`) only:

- User messages: hover/focus-revealed actions — Copy (message text to
  clipboard, `data-testid="chat-message-copy"`), Edit & resend (loads the
  text into the composer draft for that chat and focuses it; sending goes
  through the existing `send` path — no transcript mutation, no daemon
  change).
- Assistant messages: Copy (concatenated text parts). Error cards keep
  their existing retry; no new retry semantics.
- Actions are keyboard-reachable (focusable buttons, visible on
  `focus-within`, not hover-only) and hidden while that message is
  streaming.
- Composer: `Cmd/Ctrl+Enter` sends in addition to Enter; after a send,
  focus returns to the textarea (existing `composer.focus()` path);
  streaming/shimmer animations respect `prefers-reduced-motion` via a
  CSS media query in `index.css` scoped to the chat working indicator.

## Error handling

- Batcher: a throwing flush cannot break the stream — publication errors
  surface through the existing `errorText` path; chunk folding is
  unchanged and already total (unknown chunk types are ignored in
  `chunks.ts`).
- Cache: a stale cache paint is always corrected by the history fetch that
  follows; a failed fetch keeps the cached paint (today it keeps an empty
  list — strictly better). Cache is discarded for a chat on delete
  (`store.remove` already cleans queued/paused state; it cleans the cache
  and draft too).
- Drafts: storage failures (`writePref` throwing, e.g. private mode) are
  swallowed — a draft is a convenience, never a send blocker.

## Testing

Existing `modules/chat/*.test.ts` must pass unmodified. New tests:

- `streamBatch.test.ts` — chunks fold immediately, publication coalesces
  to one flush per frame, terminal chunks flush synchronously, the 50ms
  fallback fires without rAF, cancel on close drops a pending flush.
- `store.test.ts` additions — draft save/restore per chat, debounced
  persistence, send clears the draft, delete clears draft + cache.
- `ChatPanel.test.ts` additions — reopening a visited chat paints the
  cached transcript without the loading state; the window caps mounted
  messages at 60 and load-earlier advances it; edit-and-resend loads the
  draft and sends through the normal path; copy writes the message text.
- `ChatTranscript.test.ts` additions — trimming the window while scrolled
  up preserves the anchored message.
- Architecture tests (`cargo test --test architecture`,
  `pnpm -C web test src/architecture.test.ts`) still pass: all new code
  stays inside `modules/chat/`, daemon access remains behind
  `@/infrastructure`.

## Non-goals

- No IndexedDB or cross-restart transcript persistence.
- No hand-rolled virtual list replacing `UChatMessages` (variable-height
  row recycling in Vue is a scroll-anchor risk disproportionate to the
  win; the 60-message window captures the DOM benefit).
- No branching/regeneration of assistant turns (needs daemon support).
- No wire, route, envelope, or daemon changes; no new dependencies.

## Rollout

One module, landed as a single change series ordered: batcher → cache →
window cap → memoization → drafts → actions/polish. Each step is
independently testable and behaviour-preserving on its own; streaming
correctness (chunk order, dedup, permissions, checkpoints) is untouched
throughout.
