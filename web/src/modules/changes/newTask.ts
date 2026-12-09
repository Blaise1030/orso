import { ref } from "vue";

/**
 * Whether the New task dialog is open. One dialog serves the whole project page, so the header's
 * New task button, the command palette and the New task key all open the same one by setting this.
 */
export const newTaskOpen = ref(false);
