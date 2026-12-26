<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { consent } from "../../lib/analytics";
import { askAiHref, askAiProviders } from "../../lib/askAi";

export type AskAiLabels = {
  label: string;
  placeholder: string;
  prompt: string;
  close: string;
  open: string;
};

const props = defineProps<{ labels: AskAiLabels; pageUrl: string; sourcesUrl: string }>();

const DISMISS_KEY = "orso-ask-ai-dismissed";
const SCROLL_SHOW = 160;

const ready = ref(false);
const scrolled = ref(false);
const dismissed = ref(false);
const question = ref("");
const cookieOpen = ref(false);

const visible = computed(() => ready.value && scrolled.value && !dismissed.value);

function syncScroll() {
  scrolled.value = window.scrollY > SCROLL_SHOW;
}

function syncCookie() {
  cookieOpen.value = window.self === window.top && consent() === null;
}

function dismiss() {
  dismissed.value = true;
  try {
    sessionStorage.setItem(DISMISS_KEY, "1");
  } catch {
    // storage blocked: the bar stays closed for this page only
  }
}

function hrefFor(provider: (typeof askAiProviders)[number]) {
  return askAiHref(provider, question.value, props.labels.prompt, props.pageUrl, props.sourcesUrl);
}

function openFirst() {
  window.open(hrefFor(askAiProviders[0]), "_blank", "noopener,noreferrer");
}

let cookieWatch: MutationObserver | undefined;

onMounted(() => {
  if (window.self !== window.top) return;
  try {
    dismissed.value = sessionStorage.getItem(DISMISS_KEY) === "1";
  } catch {
    dismissed.value = false;
  }
  ready.value = true;
  syncScroll();
  syncCookie();
  window.addEventListener("scroll", syncScroll, { passive: true });
  cookieWatch = new MutationObserver(syncCookie);
  cookieWatch.observe(document.body, { childList: true, subtree: true });
});

onBeforeUnmount(() => {
  window.removeEventListener("scroll", syncScroll);
  cookieWatch?.disconnect();
});
</script>

<template>
  <form
    v-if="visible"
    class="ask-ai fixed right-gutter left-gutter z-40 flex items-center gap-1.5 rounded-full border border-night-line bg-night py-1 pr-1 pl-3 text-on-night shadow-raised sm:left-auto"
    :class="cookieOpen ? 'bottom-52 sm:bottom-gutter' : 'bottom-gutter'"
    :aria-label="props.labels.label"
    @submit.prevent="openFirst"
  >
    <label class="sr-only" for="ask-ai-question">{{ props.labels.label }}</label>
    <input
      id="ask-ai-question"
      v-model="question"
      type="text"
      name="q"
      autocomplete="off"
      :placeholder="props.labels.placeholder"
      class="min-w-0 flex-1 bg-transparent text-small text-on-night outline-none placeholder:text-on-night-muted sm:w-52 sm:flex-none"
    />
    <div class="flex shrink-0 items-center">
      <a
        v-for="provider in askAiProviders"
        :key="provider.id"
        :href="hrefFor(provider)"
        :aria-label="props.labels.open.replace('{name}', provider.name)"
        :title="provider.name"
        class="press grid size-8 place-items-center rounded-full text-on-night hover:bg-night-ghost"
        target="_blank"
        rel="noopener noreferrer"
      >
        <UIcon v-if="provider.id === 'chatgpt'" name="i-simple-icons-openai" class="size-4" aria-hidden="true" />
        <UIcon v-else-if="provider.id === 'claude'" name="i-simple-icons-claude" class="size-4" aria-hidden="true" />
        <UIcon v-else-if="provider.id === 'perplexity'" name="i-simple-icons-perplexity" class="size-4" aria-hidden="true" />
        <img
          v-else-if="provider.id === 'grok'"
          src="/logos/grok-mark-on-dark.svg"
          alt=""
          width="16"
          height="16"
          class="size-4 object-contain"
        />
        <UIcon v-else name="i-simple-icons-mistralai" class="size-4" aria-hidden="true" />
      </a>
    </div>
    <button
      type="button"
      class="press grid size-8 shrink-0 place-items-center rounded-full text-on-night-muted hover:bg-night-ghost hover:text-on-night"
      :aria-label="props.labels.close"
      @click="dismiss"
    >
      <UIcon name="i-hugeicons-cancel-01" class="size-4" aria-hidden="true" />
    </button>
  </form>
</template>
