import { computed, readonly, ref } from "vue";
import { createSharedComposable } from "@vueuse/core";
import { readPref, writePref } from "@orso/utils";

/** How the agent chat is presented: docked column, or floating from a button on the workspace edge. */
export type ChatPanelLayout = "sidebar" | "floating";

export const PANEL_LAYOUT_KEY = "orso.chat.panelLayout";

function parse(value: string | null): ChatPanelLayout {
  return value === "sidebar" ? "sidebar" : "floating";
}

/** Agent panel layout preference. Floating (a button on the workspace edge) by default. */
export const useChatPanelLayout = createSharedComposable(() => {
  const layout = ref<ChatPanelLayout>(parse(readPref(PANEL_LAYOUT_KEY)));
  const floating = computed(() => layout.value === "floating");

  function set(next: ChatPanelLayout) {
    layout.value = next;
    writePref(PANEL_LAYOUT_KEY, next === "sidebar" ? "sidebar" : null);
  }

  return { layout: readonly(layout), floating, set };
});
