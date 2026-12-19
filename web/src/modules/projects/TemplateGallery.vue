<script setup lang="ts">
import { onMounted, ref } from "vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UPageCard from "@nuxt/ui/components/PageCard.vue";
import type { Project, Template } from "@/core/types";
import NewProjectDialog from "./NewProjectDialog.vue";
import { useProjectsStore } from "./store";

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
    <h2 class="text-highlighted text-lg font-medium">Create from a template</h2>
    <div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      <!-- A real <button> root keeps the card keyboard-reachable; UPageCard only links with `to`.
           The explicit Enter handler matches the browser's own button behaviour and makes it testable without one. -->
      <UPageCard
        v-for="template in store.templates"
        :key="template.id"
        as="button"
        type="button"
        variant="outline"
        :title="template.name"
        :description="template.description"
        class="border-default hover:bg-elevated/50 focus-visible:outline-primary border text-left transition-colors focus-visible:outline-2"
        :ui="{
          container: 'gap-0 p-0 sm:p-0 lg:flex',
          wrapper: 'px-3 py-2.5 border-t border-default',
          title: 'text-sm font-medium',
          description: 'text-xs text-muted',
        }"
        :data-testid="`template-${template.id}`"
        @click="pick(template)"
        @keydown.enter.prevent="pick(template)"
      >
        <!-- Thumbnail: the framework's logo; the card's title names it for screen readers. -->
        <span
          class="bg-muted order-first flex aspect-[16/10] items-center justify-center rounded-t-lg"
          aria-hidden="true"
          data-testid="template-logo"
          :data-logo="logo(template.framework)"
        >
          <UIcon :name="logo(template.framework)" class="text-highlighted size-12" />
        </span>
      </UPageCard>
    </div>
    <NewProjectDialog v-model:open="showNew" :template="picked" @created="emit('created', $event)" />
  </section>
</template>
