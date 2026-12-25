import { toast } from "@/lib/toast";
import { ApiError } from "@/infrastructure";
import { useGithubStore } from "@/modules/github";
import { WORKFLOW_REFUSED_TOAST_ID } from "./store";

/**
 * GitHub refused a draft's push because orso's app may not send workflow files: say so, with the page
 * to approve it on when orso has one (F4.5). Any other error answers false, for the caller to show.
 */
export async function explainWorkflowRefusal(e: unknown): Promise<boolean> {
  if (!(e instanceof ApiError) || e.reason !== "workflow_not_allowed") return false;
  const gh = useGithubStore();
  if (!gh.user) await gh.load().catch(() => {}); // no answer leaves no link
  const url = gh.manageAccessUrl;
  toast.error(e.message, {
    id: WORKFLOW_REFUSED_TOAST_ID,
    duration: 0,
    description: url
      ? "Approve orso's new permissions on GitHub, then try again. If there's nothing to approve, ask whoever set up orso's GitHub access."
      : "Ask whoever set up orso's GitHub access, then try again.",
    actions: url
      ? [{ label: "Approve on GitHub", onClick: () => void window.open(url, "_blank", "noopener,noreferrer") }]
      : undefined,
  });
  return true;
}
