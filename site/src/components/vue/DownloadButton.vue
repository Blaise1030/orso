<script setup lang="ts">
import { computed, ref } from "vue";
import type { DropdownMenuItem } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UFieldGroup from "@nuxt/ui/components/FieldGroup.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { site } from "../../site";
import { mailtoLink, sendLink } from "../../lib/sendLink";
import { track } from "../../lib/analytics";

const { repo, sponsorUrl, downloads } = site.release;

/** The button's copy, from `download` in src/i18n/messages (`{platform}` is filled in here). */
export type DownloadLabels = {
  button: string;
  short: string;
  otherPlatform: string;
  allReleases: string;
  thanksTitle: string;
  thanksDescription: string;
  macSteps: string;
  macCost: string;
  sponsor: string;
  later: string;
  /** Phones and tablets get these instead: the Mac app can't be installed there. */
  sendLink: string;
  sendLinkShort: string;
  sendLinkText: string;
  linkCopied: string;
};
const props = withDefaults(
  defineProps<{
    labels: DownloadLabels;
    /** Shorter control for tight chrome (header). */
    compact?: boolean;
    /** For a dark surface (the demo banner): light buttons instead of ink ones. */
    onDark?: boolean;
    /** One button that opens the download menu, with the chevron at the end. */
    dropdown?: boolean;
  }>(),
  { compact: false, onDark: false, dropdown: false },
);
const tone = computed(() => (props.onDark ? ({ color: "neutral", variant: "subtle" } as const) : {}));
type Download = (typeof downloads)[number];

/** `releases/latest/download` redirects to the newest release's asset, so no version is in the URL. */
const assetUrl = (d: { target: string; ext: string }) => `${repo}/releases/latest/download/orso-${d.target}.${d.ext}`;

/** Orso is a Mac app; the button names the first download's platform, and the menu lists every build. */
const primary = ref<Download>(downloads[0]);

/** The platform's logo, shown at the front of the button and beside each build in the menu. */
const platformIcons: Record<string, string> = { mac: "i-simple-icons-apple" };
const platformIcon = (d: Download) => platformIcons[d.os] ?? "i-hugeicons-download-04";

const size = computed(() => (props.compact ? "sm" : "lg"));
const fullLabel = computed(() => props.labels.button.replace("{platform}", primary.value.label));

/** The link still downloads the file; the thank-you popup opens alongside it. */
const downloaded = ref<Download | null>(null);
function download(d: Download) {
  downloaded.value = d;
  track("download", { target: d.target, ext: d.ext });
}
const open = computed({
  get: () => downloaded.value !== null,
  set: (value) => { if (!value) downloaded.value = null; },
});

/**
 * On a touch-first device the download is swapped for "Send the link to your computer": the share
 * sheet, else the clipboard, else an email draft. The swap is a CSS media query (`pointer-coarse`),
 * so the static HTML is right before the island hydrates.
 */
const copied = ref(false);
async function sendToComputer() {
  const url = `${window.location.origin}${window.location.pathname}`;
  const result = await sendLink(url, site.name, props.labels.sendLinkText);
  if (result === "copied") {
    copied.value = true;
    window.setTimeout(() => (copied.value = false), 3000);
  } else if (result === "failed") {
    window.location.href = mailtoLink(url, props.labels.sendLinkText);
  }
}
const sendLabel = computed(() => (copied.value ? props.labels.linkCopied : props.compact ? props.labels.sendLinkShort : props.labels.sendLink));

const items = computed<DropdownMenuItem[][]>(() => [
  downloads.map((d) => ({
    label: d.label,
    icon: platformIcon(d),
    detail: `${d.detail} .${d.ext}`,
    to: assetUrl(d),
    target: "_self",
    rel: "noopener noreferrer",
    slot: "download" as const,
    onSelect: () => download(d),
  })),
  [{ label: props.labels.allReleases, icon: "i-simple-icons-github", to: `${repo}/releases/latest`, rel: "noopener noreferrer", class: "text-muted" }],
]);
</script>

<template>
  <!--
    Dropdown trigger: the whole button (logo, "Download for macOS", chevron) opens the menu of builds
    and All releases. Used on the hero and in the header.
  -->
  <UDropdownMenu v-if="dropdown" :items="items" :content="{ align: compact ? 'end' : 'start' }" :ui="{ content: 'w-64' }" class="pointer-coarse:hidden">
    <UButton
      v-bind="tone"
      :size="size"
      :icon="platformIcon(primary)"
      trailing-icon="i-hugeicons-arrow-down-01"
      class="press whitespace-nowrap"
      :class="{ 'rounded-full': compact }"
    >
      <template v-if="compact">
        <span class="sm:hidden">{{ props.labels.short }}</span>
        <span class="hidden sm:inline">{{ fullLabel }}</span>
      </template>
      <template v-else>{{ fullLabel }}</template>
    </UButton>
    <template #download-label="{ item }">
      <span class="flex w-full justify-between gap-3">
        <span class="text-ink">{{ item.label }}</span>
        <span class="text-muted">{{ item.detail }}</span>
      </span>
    </template>
  </UDropdownMenu>
  <!--
    Split button: the main part (the platform's logo, then "Download for macOS") downloads the default
    build straight away; the arrow part opens the menu with every build (logo, platform, chip and file
    type) and All releases.
  -->
  <UFieldGroup v-else class="min-w-0 pointer-coarse:hidden">
    <UButton
      v-bind="tone"
      :size="size"
      :icon="platformIcon(primary)"
      :to="assetUrl(primary)"
      target="_self"
      rel="noopener noreferrer"
      class="press min-w-0"
      @click="download(primary)"
    >
      <template v-if="compact">
        <span class="sm:hidden">{{ props.labels.short }}</span>
        <span class="hidden sm:inline">{{ fullLabel }}</span>
      </template>
      <template v-else>{{ fullLabel }}</template>
    </UButton>
    <UDropdownMenu :items="items" :content="{ align: 'end' }" :ui="{ content: 'w-64' }">
      <UButton
        v-bind="tone"
        :size="size"
        icon="i-hugeicons-arrow-down-01"
        :aria-label="props.labels.otherPlatform"
        class="press border-l border-on-accent/20"
      />
      <template #download-label="{ item }">
        <span class="flex w-full justify-between gap-3">
          <span class="text-ink">{{ item.label }}</span>
          <span class="text-muted">{{ item.detail }}</span>
        </span>
      </template>
    </UDropdownMenu>
  </UFieldGroup>
  <UButton
    v-bind="tone"
    data-send-link
    :size="size"
    :icon="copied ? 'i-hugeicons-tick-02' : 'i-hugeicons-computer-phone-sync'"
    class="press hidden min-w-0 pointer-coarse:inline-flex"
    :class="{ 'rounded-full': compact }"
    @click="sendToComputer"
  >
    <span aria-live="polite">{{ sendLabel }}</span>
  </UButton>

  <UModal
    v-model:open="open"
    :title="props.labels.thanksTitle"
    :description="props.labels.thanksDescription"
    :ui="{ overlay: 'z-50 bg-night/30 backdrop-blur-md', content: 'z-50 max-w-xl', title: 'text-heading font-medium text-ink', description: 'text-small text-muted' }"
  >
    <template #body>
      <div class="space-y-4 text-small text-muted">
        <p>{{ props.labels.macSteps }}</p>
        <p>{{ props.labels.macCost }}</p>
      </div>
    </template>
    <template #footer="{ close }">
      <div class="flex flex-wrap items-center gap-3">
        <UButton
          size="lg"
          icon="i-hugeicons-favourite"
          trailing-icon="i-hugeicons-arrow-up-right-01"
          :label="props.labels.sponsor"
          :to="sponsorUrl"
          target="_blank"
          rel="noopener noreferrer"
        />
        <UButton size="lg" color="neutral" variant="ghost" :label="props.labels.later" @click="close" />
      </div>
    </template>
  </UModal>
</template>
