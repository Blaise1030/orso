<script setup lang="ts">
import { onMounted, ref } from "vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UCard from "@nuxt/ui/components/Card.vue";
import type { Project, Template } from "@/core/types";
import NewProjectDialog from "./NewProjectDialog.vue";
import { useProjectsStore } from "./store";

// The home page shows its own heading, with a back button, so it turns this one off.
const { heading = true } = defineProps<{ heading?: boolean }>();
const emit = defineEmits<{ created: [project: Project] }>();
const store = useProjectsStore();

// Framework keys from GET /api/templates → Simple Icons brand marks (the set the landing page uses).
// Full literal names: Nuxt UI bundles only the icon names it finds in src/.
const FRAMEWORK_LOGO: Record<string, string> = {
  astro: "i-simple-icons-astro",
  next: "i-simple-icons-nextdotjs",
  nuxt: "i-simple-icons-nuxt",
  eleventy: "i-simple-icons-eleventy",
  svelte: "i-simple-icons-svelte",
  "react-router": "i-simple-icons-remix",
  tanstack: "i-simple-icons-tanstack",
};
const logo = (framework: string) => FRAMEWORK_LOGO[framework] ?? "i-hugeicons-frameworks";

const picked = ref<Template | null>(null);
const showNew = ref(false);

function pick(template: Template) {
  picked.value = template;
  showNew.value = true;
}

onMounted(() => {
  if (!store.templates.length) void store.loadTemplates();
});
</script>

<template>
  <section class="flex flex-col gap-3" data-testid="template-gallery">
    <h2 v-if="heading" class="text-highlighted text-lg font-medium">Create from a template</h2>
    <UCard :ui="{ body: 'divide-y divide-default p-0 sm:p-0' }" data-testid="template-list">
      <!-- A real <button> row keeps each template keyboard-reachable.
           The explicit Enter handler matches the browser's own button behaviour and makes it testable without one. -->
      <button
        v-for="template in store.templates"
        :key="template.id"
        type="button"
        class="hover:bg-elevated/50 focus-visible:outline-primary flex w-full items-center gap-3 px-4 py-2.5 text-left transition-colors first:rounded-t-lg last:rounded-b-lg focus-visible:outline-2"
        :data-testid="`template-${template.id}`"
        @click="pick(template)"
        @keydown.enter.prevent="pick(template)"
      >
        <!-- Avatar: the framework's logo; the name beside it labels the row for screen readers. -->
        <span
          class="bg-muted flex size-9 shrink-0 items-center justify-center rounded-md"
          aria-hidden="true"
          data-testid="template-logo"
          :data-logo="logo(template.framework)"
        >
          <UIcon :name="logo(template.framework)" class="text-highlighted size-5" />
        </span>
        <span class="min-w-0 flex-1">
          <span class="text-highlighted block truncate text-sm font-medium">{{ template.name }}</span>
          <span class="text-muted block truncate text-xs">{{ template.description }}</span>
        </span>
        <!-- Looks like the Open buttons in the other lists; the whole row is the real button. -->
        <span
          class="ring-accented text-default shrink-0 rounded-md px-2.5 py-1.5 text-xs font-medium ring ring-inset"
          aria-hidden="true"
          >Create</span
        >
      </button>
    </UCard>
    <NewProjectDialog v-model:open="showNew" :template="picked" @created="emit('created', $event)" />
  </section>
</template>
