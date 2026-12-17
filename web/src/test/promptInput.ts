// The chat composer's input is a TipTap editor, not a textarea: `setValue` and `.value` don't
// apply. These set and read its text the way typing would, through the editor on its element.
import { flushPromises, type VueWrapper } from "@vue/test-utils";

type EditorElement = HTMLElement & {
  editor: {
    commands: { setContent: (content: unknown) => boolean };
    getText: (options?: { blockSeparator?: string }) => string;
  };
};

function inputOf(w: Pick<VueWrapper, "get">): EditorElement {
  return w.get("[data-testid='chat-input']").element as EditorElement;
}

/** Replace the composer text with `text` (lines become paragraphs), as if typed. */
export async function typeIntoPrompt(w: Pick<VueWrapper, "get">, text: string) {
  const content = text.split("\n").map((line) => (line ? { type: "paragraph", content: [{ type: "text", text: line }] } : { type: "paragraph" }));
  inputOf(w).editor.commands.setContent({ type: "doc", content });
  await flushPromises();
}

/** The composer text as shown (badges read as their reference text). */
export const promptText = (w: Pick<VueWrapper, "get">) => inputOf(w).editor.getText({ blockSeparator: "\n" });
