<script setup lang="ts">
import { defineAsyncComponent, onBeforeUnmount, onMounted, ref, watch } from "vue";
import { onBeforeRouteLeave, onBeforeRouteUpdate } from "vue-router";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UEmpty from "@nuxt/ui/components/Empty.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { NewChangeDialog } from "@/modules/changes";
import type { Change } from "@/core/types";
import { askAgentToApplyDesign } from "./agentRequests";
import DesignTokensForm from "./DesignTokensForm.vue";
import { useDesignStore } from "./store";
import { loadMarkdownBodyEditor } from "@/modules/content";

// Tiptap and CodeMirror load with the first design, not with the app shell.
const MarkdownBodyEditor = defineAsyncComponent(loadMarkdownBodyEditor);
const props = defineProps<{ projectId: string }>();
const store = useDesignStore();
const showNewChange = ref(false);
// Saving on the live site asks for a task through the New task dialog (no inline alert); closing it
// without creating one leaves the draft as it is.
watch(() => store.needsChange, needs => { if (needs) showNewChange.value = true; });
watch(showNewChange, open => { if (!open && store.needsChange) store.needsChange = false; });


watch(() => props.projectId, id => void store.open(id), { immediate: true });
onBeforeRouteLeave(() => store.canLeave());
onBeforeRouteUpdate(() => store.canLeave());

async function save() { try { await store.save(); } catch { /* recorded on the store; the draft stays */ } }
async function resume(change: Change) { try { await store.resumeSave(change.branch); } catch { /* recorded on the store */ } }

function beforeUnload(event: BeforeUnloadEvent) { if (store.dirty) { event.preventDefault(); event.returnValue = ""; } }
onMounted(() => window.addEventListener("beforeunload", beforeUnload));
onBeforeUnmount(() => window.removeEventListener("beforeunload", beforeUnload));
</script>

<template>
  <div class="relative flex h-full min-h-0 flex-col" data-testid="design-panel">
    <UAlert
      v-if="store.invalid"
      role="alert"
      color="error"
      variant="subtle"
      icon="i-hugeicons-alert-circle"
      title="DESIGN.md has invalid frontmatter. Ask your assistant to fix it."
      class="m-4 w-auto"
      data-testid="design-invalid"
    >
      <template #description>
        <p class="text-muted text-xs">{{ store.invalid }}</p>
        <pre
          v-if="store.invalidSource"
          class="bg-muted text-default mt-2 max-h-96 overflow-auto rounded-md p-3 font-mono text-xs whitespace-pre-wrap"
          data-testid="design-invalid-source"
        >{{ store.invalidSource }}</pre>
      </template>
    </UAlert>
    <UEmpty
      v-else-if="store.doc && !store.doc.exists && !store.dirty"
      variant="naked"
      icon="i-hugeicons-paint-board"
      description="This project has no DESIGN.md yet."
      class="h-full"
    >
      <template #actions>
        <UButton type="button" label="Create design" data-testid="design-create" @click="store.create()" />
      </template>
    </UEmpty>
    <template v-else-if="store.doc">
      <header class="pointer-events-none absolute start-2 end-[max(0.45rem,var(--shell-chat,0px))] top-(--shell-top) z-10 flex items-center justify-between gap-2" data-full-bleed>
        <div class="bg-island/90 backdrop-blur-xl border border-default rounded-full shadow-pill flex items-center px-1 py-0.5 pointer-events-auto min-w-0 gap-1 ps-2 pe-2" data-pill>
        <h2 class="text-highlighted truncate px-1 text-sm font-medium">DESIGN.md</h2>
        <UBadge color="neutral" variant="subtle" size="sm" icon="i-hugeicons-git-branch" :label="store.doc.branch" class="min-w-0 truncate" />
        </div>
        <div class="bg-island/90 backdrop-blur-xl border border-default rounded-full shadow-pill flex items-center px-1 py-0.5 pointer-events-auto ml-auto shrink-0 gap-2" data-pill>
          <UButton
            type="button"
            color="neutral"
            variant="ghost"
            size="sm"
            label="Discard"
            data-testid="design-discard"
            :disabled="!store.dirty || store.saving"
            @click="store.discard()"
          />
          <UButton
            type="button"
            color="neutral"
            variant="outline"
            size="sm"
            :label="store.saving ? 'Saving…' : 'Save'"
            :loading="store.saving"
            data-testid="design-save"
            :disabled="!store.dirty || store.saving"
            @click="save"
          />
          <UButton
            type="button"
            size="sm"
            label="Apply to site"
            data-testid="design-apply"
            :disabled="store.dirty || !store.doc.exists"
            :title="store.dirty ? 'Save your changes first' : undefined"
            @click="askAgentToApplyDesign()"
          />
        </div>
      </header>
      <div class="min-h-0 flex-1 overflow-auto pt-[calc(var(--shell-top,0px)+2.7rem)] pe-(--shell-chat) [container-type:size]">
        <div class="flex flex-col gap-3 px-4">
          <p v-if="store.error" role="alert" class="text-error text-sm" data-testid="design-error">{{ store.error }}</p>
          <UAlert
            v-if="store.changedOnDisk"
            role="status"
            color="neutral"
            variant="subtle"
            icon="i-hugeicons-information-circle"
            description="DESIGN.md changed on disk. Your unsaved draft is preserved."
            data-testid="design-changed-on-disk"
          >
            <template #actions>
              <UButton type="button" color="neutral" variant="outline" size="sm" label="Reload" data-testid="design-reload" @click="store.reloadFromDisk()" />
            </template>
          </UAlert>
          <UAlert
            v-if="store.conflict"
            role="alert"
            color="error"
            variant="subtle"
            icon="i-hugeicons-alert-circle"
            :description="`${store.conflict.message}. Your edits are kept.`"
            data-testid="design-conflict"
          >
            <template #actions>
              <UButton type="button" color="neutral" variant="outline" size="sm" label="Reload" data-testid="design-reload" @click="store.reloadFromDisk()" />
            </template>
          </UAlert>
        </div>
        <div class="@container flex min-h-full">
          <div class="flex min-h-full w-full flex-col @3xl:flex-row">
            <aside class="bg-default border-default mx-2 mt-4 min-w-0 rounded-lg border px-2 pt-3 pb-2 @3xl:sticky @3xl:top-4 @3xl:order-2 @3xl:ms-0 @3xl:max-h-[calc(100cqh-2rem)] @3xl:w-80 @3xl:shrink-0 @3xl:self-start @3xl:overflow-y-auto" data-testid="design-side">
              <DesignTokensForm :model-value="store.draftTokens" @update:model-value="store.setTokens" />
            </aside>
            <div class="min-w-0 flex-1 px-4 pt-4 pb-8 @3xl:order-1 @3xl:px-6">
              <div class="mx-auto w-full max-w-3xl">
                <MarkdownBodyEditor :body="store.draftBody" :original="store.doc.body" kind="markdown" :rich="true" @change="store.setBody($event.body)" />
              </div>
            </div>
          </div>
        </div>
      </div>
      <NewChangeDialog v-model:open="showNewChange" :project-id="props.projectId" :heading="store.needsChange ? 'Create a task to save' : undefined" :notice="store.needsChange ? 'You\'re on the live site, which can\'t be edited directly. Your design edits are kept and saved on the new task.' : undefined" @created="resume" />
    </template>
    <p v-else-if="store.loading" class="text-muted flex items-center gap-2 p-4 text-sm">
      <UIcon name="i-hugeicons-loading-03" class="size-4 animate-spin" /> Loading design…
    </p>
    <p v-else-if="store.error" role="alert" class="text-error p-4 text-sm" data-testid="design-error">{{ store.error }}</p>
  </div>
</template>
