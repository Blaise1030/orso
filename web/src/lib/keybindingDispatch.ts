import { onScopeDispose, getCurrentScope } from "vue";
import { isMacPlatform } from "./desktop";
import { ACTIONS, bindingFor, matchesEvent, type ActionId } from "./keybindings";

/**
 * Turns key presses into actions. A component handles an action by registering a handler for its
 * id while it is mounted; an action with no handler mounted does nothing, and its key is left to
 * the browser. That is all "where a shortcut works" means.
 */

const handlers = new Map<ActionId, Array<() => void>>();
let listening = false;
let suspended = false;

/**
 * Stops every action from running while a key is being recorded in Settings, so the key being
 * chosen (even the one being rebound) is only read, never run. The key is left uncancelled; the
 * recorder cancels it itself.
 */
export function setDispatchSuspended(on: boolean): void {
  suspended = on;
}

function handlerOf(id: ActionId): (() => void) | undefined {
  return handlers.get(id)?.at(-1);
}

function onKeydown(e: KeyboardEvent): void {
  if (suspended) return;
  // An input method is composing text: the key belongs to it. 229 is the legacy keyCode for that.
  if (e.isComposing || e.keyCode === 229) return;
  const mac = isMacPlatform();
  for (const action of ACTIONS) {
    const run = handlerOf(action.id);
    if (!run || !matchesEvent(bindingFor(action.id), e, mac)) continue;
    // Only a key we handle is cancelled, so the editor and terminal never see it and the browser's
    // own meaning (find, new window) is left alone for every other key.
    e.preventDefault();
    e.stopPropagation();
    // A held key repeats: it is cancelled (⌘F must not open the browser's find on the second
    // tick) but runs once.
    if (!e.repeat) run();
    return;
  }
}

function sync(): void {
  const want = [...handlers.values()].some((list) => list.length > 0);
  if (want === listening) return;
  listening = want;
  // Capture phase, so the code editor and terminal can't swallow the key.
  if (want) window.addEventListener("keydown", onKeydown, { capture: true });
  else window.removeEventListener("keydown", onKeydown, { capture: true });
}

/** Handles an action until the calling component (or effect scope) is gone. The last handler registered for an id wins. */
export function useActionHandler(id: ActionId, run: () => void): void {
  const list = handlers.get(id) ?? [];
  list.push(run);
  handlers.set(id, list);
  sync();
  if (getCurrentScope()) {
    onScopeDispose(() => {
      const at = list.lastIndexOf(run);
      if (at >= 0) list.splice(at, 1);
      sync();
    });
  }
}
