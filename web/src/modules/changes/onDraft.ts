import { ApiError } from "@/core/api";
import { useChangesStore } from "./store";

/** What a chat message's draft is called: its first 6 words, at most 40 characters, "…" when cut. */
export function chatDraftName(message: string): string {
  const words = message.trim().split(/\s+/);
  const name = Array.from(words.slice(0, 6).join(" "));
  if (words.length <= 6 && name.length <= 40) return name.join("") || "New draft";
  return `${name.slice(0, 39).join("").trimEnd()}…`;
}

/**
 * Send a write opened on branch `opened`. When the Live site refuses it, start a draft called
 * `name` and send it once more there. An edit opened on the Live site goes to the draft that is
 * open now, whatever started it; the write's own hash check still catches a different file.
 */
export async function onDraft<T>(project: string, name: string, opened: string, send: (branch: string) => Promise<T>): Promise<T> {
  const changes = useChangesStore();
  const here = () => changes.projectId === project;
  const target = here() && opened === changes.defaultBranch ? changes.active?.branch ?? opened : opened;
  try {
    return await send(target);
  } catch (e) {
    // The writer may have opened another project meanwhile: never start a draft there.
    if (!(e instanceof ApiError) || e.code !== "CHANGE_REQUIRED" || !here()) throw e;
    // The draft it was sent to was closed in another window: read which one is open now.
    if (changes.active?.branch === target) await changes.load(project);
    if (!here()) throw e;
    return send((await changes.ensureDraft(name)).branch);
  }
}

/** `onDraft` for a write that is a save: the first one on a New draft names it `name` too. */
export async function saveOnDraft<T>(project: string, name: string, opened: string, save: (branch: string) => Promise<T>): Promise<T> {
  let on = opened;
  const saved = await onDraft(project, name, opened, (branch) => save((on = branch)));
  void useChangesStore().nameNewDraft(project, on, name);
  return saved;
}
