import { toast } from "@/lib/toast";
import { useAgentOutboxStore } from "@/modules/chat";

/** Prompt the agent to describe the site's content in orso.yml so Content can list collections. */
export const SETUP_TOOLKIT_PROMPT =
  "Set up the Content tab for this site: write `content` in orso.yml, one entry per folder of Markdown, JSON or YAML files the site reads, with its `name`, `path`, `pattern`, `kind` and `fields`, and a `preview` page where entries have one. Keep the existing files as they are. The person asking is not technical — talk in plain language, skip jargon and file/API details unless they ask, and explain only what they need to know.";

export function askAgentToSetupToolkit() {
  useAgentOutboxStore().send({
    kind: "text",
    text: SETUP_TOOLKIT_PROMPT,
    submit: true,
  });
  toast.info("Asked the agent to set up the content");
}
