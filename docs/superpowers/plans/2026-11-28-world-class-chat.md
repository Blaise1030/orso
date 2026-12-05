# World-Class Chat Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make orso's chat render streaming at frame rate, reopen instantly from a local cache, keep the mounted message count bounded, preserve per-chat drafts, and add message actions — without touching the daemon or any wire contract.

**Architecture:** Six independent, behaviour-preserving steps inside `web/src/modules/chat/`: a frame batcher between SSE and publication, a Pinia-held transcript cache (stale-while-revalidate), a two-ended 60-message render window, WeakMap-memoized step grouping, per-chat debounced drafts, and Nuxt UI message actions. Each step lands with its own tests and can be reviewed/rejected alone.

**Tech Stack:** Vue 3.5, Pinia 4, Nuxt UI 4.12 (`UChatMessages`/`UChatPrompt`), `vue-stream-markdown`, Vitest 5 + happy-dom, `@orso/utils` `readPref`/`writePref`. No new dependencies.

**Spec:** [world-class chat design](/Users/blaise/Developer/cms/docs/superpowers/specs/2026-11-28-world-class-chat-design.md)

## Global Constraints

- Files touched stay inside `web/src/modules/chat/`, plus one scoped `prefers-reduced-motion` rule in `web/src/index.css` (Task 6).
- No daemon, route, wire-type, or `{error:{code,message}}` envelope changes; daemon access stays behind `@/infrastructure`.
- Every pre-existing `web/src/modules/chat/*.test.ts` passes unmodified after each task.
- UI uses existing Nuxt UI primitives; colours/spacing via semantic tokens; `data-testid` on every new interactive node.
- Verify per task: `pnpm -C web test -- <file>.test.ts`; at the end also `pnpm -C web build` and `pnpm -C web test src/architecture.test.ts`.
- Do not commit unless the user asks in-session (repo rule overrides plan-template commit steps; stage files and report instead).

## Review Focus

- A `permission` or `turn_end` chunk arriving in the same frame as text deltas — must act immediately, never wait for the batched flush (Task 1 test).
- Reopening a chat whose daemon history shrank (chat deleted elsewhere) — cached paint must be replaced, not merged (Task 2 test).
- Trimming the window while a stream is live — the streaming tail must stay mounted (Task 3 test).
- Switching chats mid-stream — the outgoing chat's draft saves, the incoming chat's draft restores, neither sends (Task 5 test).
- Edit-and-resend on a user message with attachments/page-context blocks — only the clean typed text loads into the composer (Task 6 test).

---

### Task 1: Frame-batched stream publication

**Files:**
- Create: `web/src/modules/chat/streamBatch.ts`
- Create: `web/src/modules/chat/streamBatch.test.ts`
- Modify: `web/src/modules/chat/ChatPanel.vue` (`applyChunk`, `stopStream`, `onBeforeUnmount`)

**Interfaces:**
- Consumes: existing `publishTranscript()` and `transcript.push(chunk)` in `ChatPanel.vue`; `UiChunk` from `@/core/types`.
- Produces: `createStreamBatch(opts: { publish: () => void; isTerminal?: (chunk: UiChunk) => boolean; raf?: typeof requestAnimationFrame; caf?: typeof cancelAnimationFrame; setTimer?: typeof setTimeout; clearTimer?: typeof clearTimeout }): { schedule(chunk: UiChunk): void; flush(): void; cancel(): void }` — injectable timing functions so tests drive frames manually.

- [x] **Step 1: Write the failing test** — `streamBatch.test.ts`: with a manual rAF queue, three `schedule(text_delta)` calls produce zero `publish` calls until one frame runs, then exactly one; `schedule(turn_end)` (terminal via default predicate on `chunk.type`) publishes synchronously; with rAF never firing, the 50ms fallback timer publishes once; `cancel()` after `schedule` publishes never; `flush()` publishes pending work immediately and is a no-op when empty.
- [x] **Step 2: Run it** — `pnpm -C web test -- streamBatch.test.ts` — expected FAIL (module missing).
- [x] **Step 3: Implement `createStreamBatch`** in `streamBatch.ts`: default terminal predicate `chunk.type === "turn_end" || chunk.type === "permission" || chunk.type === "error"`; `schedule` folds nothing (folding stays in `ChatPanel`), it only marks dirty and arms one rAF + one 50ms timer, whichever first flushes and disarms the other.
- [x] **Step 4: Wire into `ChatPanel.vue`** — replace direct `publishTranscript()` in `applyChunk` with `batch.schedule(chunk)`; keep transcript folding, permission handling, and `drainQueue` triggers exactly as-is (they run per chunk, only rendering is batched); call `batch.cancel()` in `stopStream` and `onBeforeUnmount`; call `batch.flush()` before `setTranscript` rebuilds.
- [x] **Step 5: Run tests** — `pnpm -C web test -- streamBatch.test.ts ChatPanel.test.ts stream.test.ts chunks.test.ts` — expected PASS, existing tests unmodified.

### Task 2: Local-first transcript cache

**Files:**
- Modify: `web/src/modules/chat/store.ts`
- Modify: `web/src/modules/chat/store.test.ts`
- Modify: `web/src/modules/chat/ChatPanel.vue` (`loadChat`, `setTranscript`, `removeChat` path)
- Modify: `web/src/modules/chat/ChatPanel.test.ts`

**Interfaces:**
- Consumes: `UiChunk[]` chunk logs already built by `setTranscript`/`applyChunk` in `ChatPanel.vue`; `createTranscript` from `chunks.ts`.
- Produces on the chat store: `cacheTranscript(projectId: string, chatId: string, chunks: UiChunk[]): void`, `cachedChunks(projectId: string, chatId: string): UiChunk[] | null`, `dropChatData(projectId: string, chatId: string): void` (cache + draft + queue cleanup; called by existing `remove`).

- [x] **Step 1: Write failing store tests** — `cacheTranscript` then `cachedChunks` returns the same chunks; caching a 9th distinct chat evicts the least recently cached one (access via `cachedChunks` refreshes recency); `dropChatData` makes `cachedChunks` return `null`.
- [x] **Step 2: Run** — `pnpm -C web test -- store.test.ts` — expected FAIL.
- [x] **Step 3: Implement the cache in `store.ts`** — a `ref<Map<string, UiChunk[]>>` keyed `${projectId}/${chatId}` plus an insertion-ordered key list for LRU at capacity 8; `remove` calls `dropChatData`.
- [x] **Step 4: Write failing panel test** — open chat A (history lands), switch to chat B, switch back to A with `chatHistory` mocked to hang: the cached transcript is painted and `chat-loading` never appears; when the fetch resolves with fewer chunks, the painted transcript is replaced by the fetched one.
- [x] **Step 5: Wire `ChatPanel.vue`** — in `loadChat`, if `cachedChunks` hits, `setTranscript(cached)` and skip `loadingChat = true`; always still fetch and `setTranscript(fetched)`; write the cache in `setTranscript` and on `turn_end` in `applyChunk`.
- [x] **Step 6: Run tests** — `pnpm -C web test -- store.test.ts ChatPanel.test.ts` — expected PASS.

### Task 3: Two-ended 60-message window

**Files:**
- Modify: `web/src/modules/chat/ChatPanel.vue` (`firstVisibleMessage`, `visibleMessages`, `loadEarlierMessages`, template)
- Modify: `web/src/modules/chat/ChatPanel.test.ts`
- Modify: `web/src/modules/chat/ChatTranscript.test.ts`

**Interfaces:**
- Consumes: `messages`/`visibleMessages` flow and `ChatTranscript`'s `loadEarlier` emit + prepend anchoring in `ChatTranscript.vue:37-55`.
- Produces: `windowStart`/`windowEnd` refs in `ChatPanel.vue` with `visibleMessages = messages.slice(windowStart, windowEnd)`; `const WINDOW_MAX = 60`; a `chat-jump-latest` button (`data-testid`) shown when `windowEnd < messages.length`.

- [x] **Step 1: Write failing panel tests** — with a 100-message history, initial mount renders the last 10 (existing behaviour, unchanged); repeated `loadEarlier` grows the mounted count by 10 up to the 60 cap, then keeps it at 60 while `windowStart` decreases and `windowEnd` drops below `messages.length`; clicking `chat-jump-latest` restores the window to the last 60 and hides the button; while streaming with the window trimmed, a new chunk keeps the last message mounted.
- [x] **Step 2: Run** — `pnpm -C web test -- ChatPanel.test.ts` — expected FAIL.
- [x] **Step 3: Implement the window in `ChatPanel.vue`** — replace `firstVisibleMessage` with `windowStart`/`windowEnd` (initial: last 10, expanding to last 60 once history lands); `loadEarlierMessages` moves `windowStart` back 10 and clamps `windowEnd = windowStart + WINDOW_MAX`; any send or `turn_end` snaps `windowEnd = messages.length`; template adds the `chat-jump-latest` `UButton` above the composer when `windowEnd < messages.length`.
- [x] **Step 4: Add the `ChatTranscript.test.ts` case** — prepending with the bottom trimmed preserves the anchored message's `scrollTop` (extends the existing prepend test's setup).
- [x] **Step 5: Run tests** — `pnpm -C web test -- ChatPanel.test.ts ChatTranscript.test.ts` — expected PASS, prior window tests updated only where they asserted `firstVisibleMessage` internals (test names/assertions on behaviour stay).

### Task 4: Memoized settled messages

**Files:**
- Modify: `web/src/modules/chat/parts.ts` (add memoized grouping)
- Modify: `web/src/modules/chat/parts.test.ts`
- Modify: `web/src/modules/chat/ChatMessage.vue` (use memoized grouping)

**Interfaces:**
- Consumes: `groupSteps(parts: Part[]): MessageGroup[]` in `parts.ts:103`; `publishTranscript`'s identity guarantee (only the last message is cloned) in `ChatPanel.vue:296-302`.
- Produces: `groupStepsMemoized(message: UIMessage): MessageGroup[]` in `parts.ts`, backed by `WeakMap<UIMessage, MessageGroup[]>`.

- [x] **Step 1: Write failing tests** — same message object twice returns the identical array (`toBe`); a cloned message (new identity, same parts) recomputes and returns an equal-but-new array; mutating parts in place on the same object returns the cached groups (documents the identity contract the streaming clone upholds).
- [x] **Step 2: Run** — `pnpm -C web test -- parts.test.ts` — expected FAIL.
- [x] **Step 3: Implement `groupStepsMemoized`** in `parts.ts` (WeakMap get-or-compute over `groupSteps(message.parts)`) and switch `ChatMessage.vue`'s `groups` computed to it.
- [x] **Step 4: Run tests** — `pnpm -C web test -- parts.test.ts ChatMessage.test.ts` — expected PASS.

### Task 5: Per-chat drafts

**Files:**
- Modify: `web/src/modules/chat/store.ts`
- Modify: `web/src/modules/chat/store.test.ts`
- Modify: `web/src/modules/chat/ChatPanel.vue` (`input`, `activeId` watcher, `submit`)
- Modify: `web/src/modules/chat/ChatPanel.test.ts`

**Interfaces:**
- Consumes: `readPref`/`writePref` from `@orso/utils` (pattern in `providers.ts:105-110`); `store.newChat`/`setActive` in `store.ts`.
- Produces on the chat store: `draft(projectId: string, chatId: string): string`, `setDraft(projectId: string, chatId: string, text: string): void`, `clearDraft(projectId: string, chatId: string): void`; pref key `orso.chat.draft.<projectId>.<chatId>`; persistence debounced 300ms inside `setDraft` (injectable timer for tests, same pattern as Task 1).

- [x] **Step 1: Write failing store tests** — `setDraft`/`draft` round-trips per chat independently; the pref is written once after 300ms despite five rapid `setDraft` calls (fake timers); `clearDraft` removes the pref (`writePref(key, null)`); a throwing `writePref` does not throw out of `setDraft`.
- [x] **Step 2: Run** — `pnpm -C web test -- store.test.ts` — expected FAIL.
- [x] **Step 3: Implement drafts in `store.ts`** — in-memory `Record<projectId, Record<chatId, string>>` hydrated lazily from prefs; `dropChatData` (Task 2) also clears the draft.
- [x] **Step 4: Write failing panel tests** — type in chat A, switch to B (composer empty), type in B, switch back: A's text is restored and nothing was sent; submitting in A clears only A's draft.
- [x] **Step 5: Wire `ChatPanel.vue`** — replace the bare `input` ref with a computed bound to `store.draft/setDraft` for `activeId`; keep the draft-ID keying for unsaved chats via the existing `activeId` (draft chats already have IDs from `newChat`).
- [x] **Step 6: Run tests** — `pnpm -C web test -- store.test.ts ChatPanel.test.ts ChatComposer.test.ts` — expected PASS.

### Task 6: Message actions and composer polish

**Files:**
- Modify: `web/src/modules/chat/ChatMessage.vue`
- Modify: `web/src/modules/chat/ChatMessage.test.ts`
- Modify: `web/src/modules/chat/ChatPanel.vue` (handle edit-and-resend)
- Modify: `web/src/modules/chat/ChatPanel.test.ts`
- Modify: `web/src/modules/chat/ChatComposer.vue` (`Cmd/Ctrl+Enter`)
- Modify: `web/src/modules/chat/ChatComposer.test.ts`
- Modify: `web/src/index.css` (reduced-motion rule for the chat working indicator)

**Interfaces:**
- Consumes: `userTexts` (already splits attachments/page-context out of user text) in `ChatMessage.vue:48-55`; `insert(text)` + `composer.focus()` in `ChatPanel.vue:736-739`; `navigator.clipboard.writeText` (mocked in tests).
- Produces: emits `editMessage: [text: string]` from `ChatMessage`; `data-testid="chat-message-copy"` on both copy buttons, `data-testid="chat-message-edit"` on the user-message edit button; action row visible on hover and `focus-within`, hidden for the streaming message (prop `streaming?: boolean` added to `ChatMessage`, passed from `ChatPanel` for the last message while `streaming`).

- [x] **Step 1: Write failing message tests** — user message shows copy + edit buttons; copy writes the clean text (no attachment paths, no page-context block — reuse `userTexts`); assistant copy writes concatenated text parts; edit emits `editMessage` with the clean text; with `streaming` true, no action buttons render.
- [x] **Step 2: Run** — `pnpm -C web test -- ChatMessage.test.ts` — expected FAIL.
- [x] **Step 3: Implement actions in `ChatMessage.vue`** — a `UButton` row (`size="xs"`, `variant="ghost"`, copy/edit icons) under each message, `opacity-0 focus-within:opacity-100 hover:opacity-100` on the wrapper with `motion-safe:` transitions; clipboard failure is swallowed (no toast — keep to spec error handling: copy is best-effort, button shows a brief check icon on success via local ref).
- [x] **Step 4: Wire the panel + composer tests** — panel test: `editMessage` loads the text into the active chat's draft and focuses the composer, sending goes through the existing `submit` path; composer test: `Cmd+Enter` and `Ctrl+Enter` submit like Enter, plain Enter unchanged.
- [x] **Step 5: Implement** — `ChatPanel` handles `editMessage` via `insert()` (which already appends-or-sets + focuses; use set semantics: replace the draft when empty, else append with a space — current `insert` behaviour); `ChatComposer.onKeydown` accepts `(e.metaKey || e.ctrlKey) && e.key === "Enter"` as a submit in addition to plain Enter.
- [x] **Step 6: Reduced motion** — in `index.css`, add `@media (prefers-reduced-motion: reduce)` disabling the `animate-spin`/shimmer animation for `[data-testid="chat-working"]` descendants; no test (CSS-only, verified by `pnpm -C web build`).
- [x] **Step 7: Run tests** — `pnpm -C web test -- ChatMessage.test.ts ChatPanel.test.ts ChatComposer.test.ts` — expected PASS.

### Task 7: Full verification

**Files:** none (verification only).

- [x] **Step 1: Chat module suite** — `pnpm -C web test -- src/modules/chat` — expected: all PASS.
- [x] **Step 2: Architecture + build** — `pnpm -C web test src/architecture.test.ts` and `pnpm -C web build` (vue-tsc + vite) — expected PASS.
- [x] **Step 3: Manual smoke** — `just dev`, open a project chat: send during an active stream (queue still works), switch chats mid-draft, reopen a visited chat (no loading flash), scroll a long chat up (window trims, "Show latest" appears), copy/edit a message. Report any behaviour drift against the pre-change tests before calling it done.

## Execution ledger (2026-11-28)

- Tasks 1–6 were already implemented in the working tree; Task 7 verification ran after a test fix.
- **Ruling:** Update `ChatPanel` “keeps a raw agent error in a normal chat” to assert the setup card (path hidden) — matches `ChatMessage` / `chunks` contracts. Old assertion expected the binary path in `text()`, which the product intentionally no longer surfaces for `not_installed`. Cost if wrong: sync/normal distinction still covered by the sibling sync test + `chunks.test.ts`.
- **Out of scope left untouched:** `AssistantSettings.vue` (+ its new test) — unrelated WIP outside the chat plan file list.
- Cmd/Ctrl+Enter: already accepted by `onKeydown` (Enter without Shift); no code change needed.
