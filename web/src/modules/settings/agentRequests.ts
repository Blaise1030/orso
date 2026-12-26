import { useAgentOutboxStore } from "@/modules/chat";
import type { SettingsProblem } from "./settingsLint";

export const SETTINGS_HELP_URL = "https://projectorso.cc/help/orso-yml-overview/";

/** The request for help with the settings file; `draft` is the editor's text when it isn't saved yet. */
export function settingsHelpPrompt(file: string, problems: SettingsProblem[], draft: string | null): string {
  const lines = [`Help me with this project's settings file, ${file}. The reference is at ${SETTINGS_HELP_URL}. Explain in plain language what you change.`];
  if (draft !== null) lines.push("I have unsaved edits. Start from this text, not the file on disk:", `\`\`\`\`\n${draft.trimEnd()}\n\`\`\`\``);
  if (problems.length) lines.push("Fix these problems:", ...problems.map(p => `- ${p.path.length ? `${p.path.join(".")}: ` : ""}${p.message}`));
  else lines.push("What I want: ");
  return lines.join("\n");
}

/** Left in the agent's input, not sent: the writer says what they want first. */
export function askAgentAboutSettings(file: string, problems: SettingsProblem[], draft: string | null) {
  useAgentOutboxStore().send({ kind: "text", text: settingsHelpPrompt(file, problems, draft) });
}
