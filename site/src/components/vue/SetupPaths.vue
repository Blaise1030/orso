<script setup lang="ts">
import { onBeforeUnmount, ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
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

const frameworks = [
  { name: "Astro", icon: "i-simple-icons-astro" },
  { name: "Next.js", icon: "i-simple-icons-nextdotjs" },
  { name: "Nuxt", icon: "i-simple-icons-nuxt" },
  { name: "11ty", icon: "i-simple-icons-eleventy" },
  { name: "SvelteKit", icon: "i-simple-icons-svelte" },
  { name: "Remix", icon: "i-simple-icons-remix" },
  { name: "TanStack Start", icon: "i-simple-icons-tanstack" },
];
const path = ref<"existing" | "new">("existing");
const pathButton = "press relative justify-center text-on-night hover:bg-transparent hover:text-on-night active:bg-transparent active:text-on-night mix-blend-difference";
const copied = ref<"command" | "prompt" | null>(null);
let copyTimer: number | undefined;
onBeforeUnmount(() => window.clearTimeout(copyTimer));

async function copy(kind: "command" | "prompt", value: string) {
  try {
    await navigator.clipboard.writeText(value);
    copied.value = kind;
    window.clearTimeout(copyTimer);
    copyTimer = window.setTimeout(() => { copied.value = null; }, 2000);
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
      <div class="setup-switch relative isolate mt-7 grid w-72 max-w-full grid-cols-2 rounded-lg border border-on-night/20 bg-night/80 p-1" role="group" :aria-label="props.labels.paths">
        <span aria-hidden="true" class="pointer-events-none absolute inset-1">
          <span class="setup-selection block h-full w-1/2 rounded-md bg-on-night" :class="{ 'translate-x-full': path === 'new' }"></span>
        </span>
        <UButton
          variant="ghost"
          color="neutral"
          size="sm"
          icon="i-simple-icons-github"
          :label="props.labels.existing"
          :aria-pressed="path === 'existing'"
          :class="pathButton"
          @click="path = 'existing'"
        />
        <UButton
          variant="ghost"
          color="neutral"
          size="sm"
          icon="i-hugeicons-add-01"
          :label="props.labels.newSite"
          :aria-pressed="path === 'new'"
          :class="pathButton"
          @click="path = 'new'"
        />
      </div>
      <!-- Shared grid cells reserve the taller option at each screen width. -->
      <div class="mt-5 grid max-w-measure text-body text-on-night">
        <p class="col-start-1 row-start-1" :class="{ invisible: path !== 'existing' }">{{ props.labels.existingBody }}</p>
        <p class="col-start-1 row-start-1" :class="{ invisible: path !== 'new' }">{{ props.labels.newBody }}</p>
        <UButton
          :to="path === 'existing' ? props.compatHref : props.starterHref"
          :label="path === 'existing' ? props.labels.compat : props.labels.starterGuide"
          trailing-icon="i-hugeicons-arrow-right-02"
          color="neutral"
          variant="outline"
          class="press guide-link col-start-1 row-start-2 mt-5 justify-self-start bg-night/70 text-small text-on-night ring-on-night/40 hover:bg-night-ghost hover:text-on-night active:bg-night active:text-on-night"
        />
      </div>
    </div>

    <div class="grid w-full min-w-0 grid-cols-1 grid-rows-[auto_1fr] overflow-hidden rounded-xl border border-on-night/20 bg-night/80 shadow-raised lg:before:col-start-1 lg:before:row-span-2 lg:before:row-start-1 lg:before:aspect-15/8 lg:before:w-full">
      <div class="col-start-1 row-start-1 flex min-h-8 items-center gap-3 border-b border-line bg-surface px-3 text-small text-ink" :class="{ invisible: path !== 'existing' }">
        <span class="flex gap-1.5" aria-hidden="true">
          <span class="size-3 rounded-full bg-terminal-close"></span>
          <span class="size-3 rounded-full bg-terminal-minimize"></span>
          <span class="size-3 rounded-full bg-terminal-expand"></span>
        </span>
        <span class="flex items-center gap-1.5 font-semibold whitespace-nowrap">
          <UIcon name="i-hugeicons-folder-01" class="size-4 text-muted" aria-hidden="true" />
          {{ props.labels.panelExisting }}
        </span>
        <a class="link ml-auto text-label text-muted" :href="props.guideHref">{{ props.labels.guide }}</a>
      </div>
      <div class="col-start-1 row-start-1 flex min-h-8 items-center border-b border-on-night/15 px-4 text-small text-on-night" :class="{ invisible: path !== 'new' }">{{ props.labels.panelNew }}</div>

      <div class="col-start-1 row-start-2 bg-night px-5 sm:px-6" :class="{ invisible: path !== 'existing' }" :inert="path !== 'existing'">
        <div class="border-b border-night-line py-4">
          <div class="mb-3 flex items-center justify-between gap-3">
            <p class="m-0 flex items-center gap-2 font-mono text-small text-on-night-muted">
              <UIcon name="i-hugeicons-computer-terminal-01" class="size-4" aria-hidden="true" />
              {{ props.labels.terminal }}
            </p>
            <UButton
              color="neutral"
              variant="outline"
              size="xs"
              :label="copied === 'command' ? props.labels.copied : props.labels.copy"
              :aria-label="props.labels.copyCommand"
              :icon="copied === 'command' ? 'i-hugeicons-tick-02' : 'i-hugeicons-copy-01'"
              :data-copied="copied === 'command'"
              class="press setup-copy bg-transparent text-on-night ring-night-line hover:bg-night-ghost hover:text-on-night active:bg-night-ghost"
              @click="copy('command', props.labels.command)"
            />
          </div>
          <div class="flex gap-3 font-mono text-small text-on-night">
            <span class="select-none text-terminal-prompt" aria-hidden="true">%</span>
            <code class="min-w-0 wrap-anywhere">{{ props.labels.command }}</code>
          </div>
        </div>
        <div class="py-4">
          <div class="mb-3 flex items-center justify-between gap-3">
            <p class="m-0 flex items-center gap-2 font-mono text-small font-medium text-claude">
              <span class="size-5 bg-current mask-[url(/logos/claude-mark.svg)] mask-contain mask-center mask-no-repeat" aria-hidden="true"></span>
              {{ props.labels.agent }}
            </p>
            <UButton
              color="neutral"
              variant="outline"
              size="xs"
              :label="copied === 'prompt' ? props.labels.copied : props.labels.copy"
              :aria-label="props.labels.copyPrompt"
              :icon="copied === 'prompt' ? 'i-hugeicons-tick-02' : 'i-hugeicons-copy-01'"
              :data-copied="copied === 'prompt'"
              class="press setup-copy bg-transparent text-on-night ring-night-line hover:bg-night-ghost hover:text-on-night active:bg-night-ghost"
              @click="copy('prompt', props.labels.prompt)"
            />
          </div>
          <div class="flex items-start gap-3 rounded-md bg-night-ghost px-3 py-2.5 font-mono text-small text-on-night">
            <span class="select-none text-claude" aria-hidden="true">❯</span>
            <code>{{ props.labels.prompt }}<span class="ml-1 inline-block h-4 w-2 align-middle bg-on-night" aria-hidden="true"></span></code>
          </div>
        </div>
        <p class="m-0 border-t border-on-night/15 py-4 text-small text-on-night-muted">
          {{ props.labels.noteBefore }}
          <a class="link text-on-night" :href="props.handHref">{{ props.labels.noteLink }}</a>
        </p>
      </div>

      <div class="col-start-1 row-start-2 flex flex-col" :class="{ invisible: path !== 'new' }" :inert="path !== 'new'">
        <ul class="m-0 grid min-h-32 grow list-none grid-cols-4 items-center gap-y-4 bg-night-raised px-2 py-4 text-center text-on-night sm:px-10" :aria-label="props.labels.starterTitle">
          <li v-for="framework in frameworks" :key="framework.name" class="flex flex-col items-center gap-2 text-label sm:text-small">
            <UIcon :name="framework.icon" class="size-8 sm:size-10" aria-hidden="true" />
            {{ framework.name }}
          </li>
        </ul>
        <div class="mt-auto flex flex-col items-start gap-5 px-5 py-5">
          <p class="m-0 text-small text-on-night">{{ props.labels.starterSteps }}</p>
          <DownloadButton client:visible onDark :labels="props.download" />
        </div>
      </div>
    </div>
  </div>
</template>
