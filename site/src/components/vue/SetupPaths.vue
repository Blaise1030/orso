<script setup lang="ts">
import { ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import type { DownloadLabels } from "./DownloadButton.vue";
import DownloadButton from "./DownloadButton.vue";

const props = defineProps<{
  labels: {
    paths: string;
    existing: string;
    newSite: string;
    existingBody: string;
    newBody: string;
    compat: string;
    starterGuide: string;
    panelExisting: string;
    panelNew: string;
    guide: string;
    copy: string;
    copied: string;
    copyCommand: string;
    copyPrompt: string;
    terminal: string;
    agent: string;
    command: string;
    prompt: string;
    noteBefore: string;
    noteLink: string;
    starterTitle: string;
    starterSteps: string;
  };
  download: DownloadLabels;
  compatHref: string;
  starterHref: string;
  guideHref: string;
  handHref: string;
}>();

const path = ref<"existing" | "new">("existing");
const selectedStyle = "bg-on-night text-night hover:bg-on-night hover:text-night active:bg-on-night active:text-night";
const idleStyle = "bg-transparent text-on-night hover:bg-night-ghost hover:text-on-night active:bg-night-ghost active:text-on-night";
const copied = ref<"command" | "prompt" | null>(null);

async function copy(kind: "command" | "prompt", value: string) {
  try {
    await navigator.clipboard.writeText(value);
    copied.value = kind;
    window.setTimeout(() => {
      if (copied.value === kind) copied.value = null;
    }, 2000);
  } catch {
    copied.value = null;
  }
}
</script>

<template>
  <div class="grid items-center gap-10 lg:grid-cols-[minmax(0,22rem)_minmax(0,1fr)] lg:gap-16">
    <div>
      <h2 id="setup-title" class="text-title tracking-display text-on-night">
        <slot name="title" />
      </h2>
      <div class="mt-7 inline-flex rounded-lg border border-on-night/20 bg-night/50 p-1" role="group" :aria-label="props.labels.paths">
        <UButton
          variant="ghost"
          color="neutral"
          size="sm"
          icon="i-simple-icons-github"
          :label="props.labels.existing"
          :aria-pressed="path === 'existing'"
          class="press"
          :class="path === 'existing' ? selectedStyle : idleStyle"
          @click="path = 'existing'"
        />
        <UButton
          variant="ghost"
          color="neutral"
          size="sm"
          icon="i-hugeicons-add-01"
          :label="props.labels.newSite"
          :aria-pressed="path === 'new'"
          class="press"
          :class="path === 'new' ? selectedStyle : idleStyle"
          @click="path = 'new'"
        />
      </div>
      <!-- Shared grid cells reserve the taller option at each screen width. -->
      <div class="mt-5 grid max-w-measure text-body text-on-night">
        <p class="col-start-1 row-start-1" :class="{ invisible: path !== 'existing' }">{{ props.labels.existingBody }}</p>
        <p class="col-start-1 row-start-1" :class="{ invisible: path !== 'new' }">{{ props.labels.newBody }}</p>
        <UButton
          :to="props.compatHref"
          :label="props.labels.compat"
          trailing-icon="i-hugeicons-arrow-right-02"
          color="neutral"
          variant="outline"
          class="press col-start-1 row-start-2 mt-5 justify-self-start bg-night/70 text-small text-on-night ring-on-night/40 hover:bg-night-ghost hover:text-on-night active:bg-night active:text-on-night"
          :class="{ invisible: path !== 'existing' }"
        />
        <a class="link col-start-1 row-start-2 mt-5 justify-self-start text-small" :class="{ invisible: path !== 'new' }" :href="props.starterHref">{{ props.labels.starterGuide }}</a>
      </div>
    </div>

    <div class="grid min-w-0 grid-cols-1 overflow-hidden rounded-setup border border-on-night/20 bg-night/80 shadow-raised">
      <div class="col-start-1 row-start-1 flex items-center gap-2 border-b border-on-night/15 px-5 py-4 text-small text-on-night" :class="{ invisible: path !== 'existing' }">
        <span>{{ props.labels.panelExisting }}</span>
        <a class="link ml-auto text-small text-on-night-muted" :href="props.guideHref">{{ props.labels.guide }}</a>
      </div>
      <div class="col-start-1 row-start-1 flex items-center border-b border-on-night/15 px-5 py-4 text-small text-on-night" :class="{ invisible: path !== 'new' }">{{ props.labels.panelNew }}</div>

      <div class="col-start-1 row-start-2 px-5 py-2" :class="{ invisible: path !== 'existing' }" :inert="path !== 'existing'">
        <div class="border-b border-on-night/15 py-4">
          <div class="mb-2 flex items-center justify-between gap-3">
            <p class="m-0 text-small text-on-night-muted">{{ props.labels.terminal }}</p>
            <UButton
              color="neutral"
              variant="outline"
              size="xs"
              :label="copied === 'command' ? props.labels.copied : props.labels.copy"
              :aria-label="props.labels.copyCommand"
              class="press"
              @click="copy('command', props.labels.command)"
            />
          </div>
          <code class="block font-mono text-small text-on-night">{{ props.labels.command }}</code>
        </div>
        <div class="py-4">
          <div class="mb-2 flex items-center justify-between gap-3">
            <p class="m-0 text-small text-on-night-muted">{{ props.labels.agent }}</p>
            <UButton
              color="neutral"
              variant="outline"
              size="xs"
              :label="copied === 'prompt' ? props.labels.copied : props.labels.copy"
              :aria-label="props.labels.copyPrompt"
              class="press"
              @click="copy('prompt', props.labels.prompt)"
            />
          </div>
          <code class="block font-mono text-small text-on-night">{{ props.labels.prompt }}</code>
        </div>
        <p class="m-0 border-t border-on-night/15 py-4 text-small text-on-night-muted">
          {{ props.labels.noteBefore }}
          <a class="link text-on-night" :href="props.handHref">{{ props.labels.noteLink }}</a>
        </p>
      </div>

      <div class="col-start-1 row-start-2" :class="{ invisible: path !== 'new' }" :inert="path !== 'new'">
        <div class="flex h-32 items-center justify-center gap-3 bg-night-raised">
          <img src="/logos/astro-mark-on-dark.svg" alt="" width="42" height="42" class="size-10" />
          <p class="m-0 font-display text-title text-on-night">{{ props.labels.starterTitle }}</p>
        </div>
        <div class="flex flex-col items-start gap-5 px-5 py-5">
          <p class="m-0 text-small text-on-night">{{ props.labels.starterSteps }}</p>
          <DownloadButton client:visible onDark :labels="props.download" />
        </div>
      </div>
    </div>
  </div>
</template>
