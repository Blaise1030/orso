<script setup lang="ts">
import { computed, ref, useSlots } from "vue";
import { ShellView } from "@orso/ui";
import { isMacDesktop } from "@/lib/desktop";

/**
 * The app's page frame: the shared `@orso/ui` shell plus the desktop window's chrome (the top bar
 * clears the macOS traffic lights and doubles as the window's drag region).
 */
const emit = defineEmits<{ chatOpen: [open: boolean] }>();
defineProps<{ showChat?: boolean; chatDetached?: boolean; hideTopBar?: boolean }>();

const slots = useSlots();
const macDesktop = isMacDesktop();
/** Header gutter to the screen edge (`px-3`); the traffic lights end ~80px from the window's left edge. */
const topBarClass = !macDesktop ? "px-3" : "pr-3 pl-24 fullscreen:px-3";

const shell = ref<InstanceType<typeof ShellView> | null>(null);
defineExpose({
  openChat: () => shell.value?.openChat(),
  toggleChat: () => shell.value?.toggleChat(),
  chatOpen: computed(() => shell.value?.chatOpen ?? true),
});
</script>

<template>
  <ShellView
    ref="shell"
    :show-chat="showChat"
    :chat-detached="chatDetached"
    :hide-top-bar="hideTopBar"
    :top-bar-class="topBarClass"
    :drag-region="macDesktop ? 'deep' : undefined"
    @chat-open="emit('chatOpen', $event)"
  >
    <template v-for="name in Object.keys(slots)" :key="name" #[name]>
      <slot :name="name" />
    </template>
  </ShellView>
</template>
