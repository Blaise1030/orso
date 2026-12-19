<script setup lang="ts">
import { onMounted, ref } from "vue";
import UPageCard from "@nuxt/ui/components/PageCard.vue";
import type { Project, Template } from "@/core/types";
import NewProjectDialog from "./NewProjectDialog.vue";
import { useProjectsStore } from "./store";

const emit = defineEmits<{ created: [project: Project] }>();
const store = useProjectsStore();

// Framework keys from GET /api/templates, mapped to the app's Hugeicons set (it has no brand logos).
const FRAMEWORK_ICON: Record<string, string> = {
  astro: "i-hugeicons-rocket-01",
};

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
        :icon="FRAMEWORK_ICON[template.framework] ?? 'i-hugeicons-frameworks'"
        :title="template.name"
        :description="template.description"
        class="border-default hover:bg-elevated/50 focus-visible:outline-primary border text-left transition-colors focus-visible:outline-2"
        :ui="{
          container: 'gap-0 p-0 sm:p-0 lg:flex',
          wrapper: 'px-3 py-2.5 border-t border-default',
          leading: 'px-3 pt-2.5 mb-0',
          title: 'text-sm font-medium',
          description: 'text-xs text-muted',
        }"
        :data-testid="`template-${template.id}`"
        @click="pick(template)"
        @keydown.enter.prevent="pick(template)"
      >
        <!-- Layout sketch of a site, not real content. -->
        <span class="bg-muted order-first flex aspect-[16/10] flex-col gap-1.5 rounded-t-lg p-3" aria-hidden="true">
          <span class="bg-accented h-2 w-1/3 rounded-full" />
          <span class="bg-accented mt-1 h-3 w-3/4 rounded" />
          <span class="bg-elevated h-2 w-full rounded" />
          <span class="bg-elevated min-h-0 flex-1 rounded" />
        </span>
      </UPageCard>
    </div>
    <NewProjectDialog v-model:open="showNew" :template="picked" @created="emit('created', $event)" />
  </section>
</template>
