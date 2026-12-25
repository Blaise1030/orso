import { errorMessage } from "@orso/utils";
import { toast } from "@/lib/toast";
import { useDaemon } from "@/core/daemon";
import type { DraftUpdate } from "@/core/types";
import { useChangesStore } from "./store";

const TOAST_ID = "changes-drafts-updated";
/** Longer than a plain note: this is the only place to undo it. */
const UNDO_MS = 15_000;

/** Opening `projectId` brought the live site into `drafts`: say so, offer Undo and show the result. */
export async function draftsUpdated(projectId: string, drafts: DraftUpdate[] | undefined) {
  if (!drafts?.length) return;
  const store = useChangesStore();
  const { api } = useDaemon();

  async function undo() {
    try {
      const { undone, kept } = await api.undoDraftUpdate(projectId, Object.fromEntries(drafts!.map((d) => [d.branch, d.commit])));
      if (kept.length) toast.info("Some drafts are in use or have changed since, so they were left as they are");
      await store.draftsMoved(projectId, undone);
    } catch (e) {
      toast.error(errorMessage(e));
    }
  }

  toast.info("Updated with the latest site changes", {
    id: TOAST_ID,
    duration: UNDO_MS,
    actions: [{ label: "Undo", onClick: () => void undo() }],
  });
  await store.draftsMoved(projectId, drafts.map((d) => d.branch));
}
