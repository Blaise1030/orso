import { defineStore } from "pinia";
import { ref } from "vue";
import { elementPrompt, type PickedElement } from "@/modules/preview";
import { selectionPrompt } from "./references";

/** Something another panel wants to put in front of the agent. `submit` sends it as a request
 *  (starting a session if none is running) instead of leaving it in the input to edit. */
export type AgentMessage =
  /** `newChat`: start a fresh chat for this request instead of adding to the open one. */
  | { kind: "text"; text: string; submit?: boolean; newChat?: boolean }
  | { kind: "element"; element: PickedElement }
  /** Text selected in the content editor, with the file it came from. */
  | { kind: "selection"; path: string; text: string }
  /** A badge already in the input gets new text (a picked element's screenshot arrived). */
  | { kind: "reference-update"; from: string; to: string };

/** Picks and selections land as a badge in the input, not as typed text. */
export function isReference(message: AgentMessage): boolean {
  return message.kind === "element" || message.kind === "selection";
}

export function isRequest(message: AgentMessage): boolean {
  return message.kind === "text" && message.submit === true;
}

/** The text pasted into the agent's input for a message. */
export function agentPrompt(message: AgentMessage): string {
  if (message.kind === "element") return elementPrompt(message.element);
  if (message.kind === "selection") return selectionPrompt(message.path, message.text);
  if (message.kind === "reference-update") return message.to;
  return message.text;
}

/** Messages waiting for the agent, held until its session can take input. */
export const useAgentOutboxStore = defineStore("agentOutbox", () => {
  const messages = ref<AgentMessage[]>([]);
  /** Bumped on every send, so the page can bring the agent into view even after a quick drain. */
  const sent = ref(0);

  function send(message: AgentMessage) {
    messages.value.push(message);
    sent.value++;
  }

  /** Swap a badge's text without bringing the agent into view again. */
  function replace(from: string, to: string) {
    messages.value.push({ kind: "reference-update", from, to });
  }

  function drain(): AgentMessage[] {
    return messages.value.splice(0);
  }

  return { messages, sent, send, replace, drain };
});
