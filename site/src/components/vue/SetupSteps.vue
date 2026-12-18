<script setup lang="ts">
import { computed, ref } from "vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UTabs from "@nuxt/ui/components/Tabs.vue";

/**
 * Setup steps as pill tabs: choosing a step shows its one-line description under the tabs and
 * cross-fades the laptop screen below to that step's picture. Below `lg` the tabs stack so labels
 * aren't truncated; from `lg` they sit in one centred pill row. Pictures come in as named slots,
 * one per step key (`screen-<key>`), so the page can pass a real capture or a small panel. The laptop
 * is a `bg-night` bezel with a notch; its wrapper shows only the top, so the panel's edge cuts it off.
 */
export type SetupStep = { key: string; title: string; body: string };

const props = defineProps<{ steps: SetupStep[]; label: string; aspect: string }>();

const active = ref("0");
const index = computed(() => Number(active.value));
const items = computed(() =>
  props.steps.map((step, i) => ({ label: step.title.replace(/\.$/, ""), value: String(i) })),
);
</script>

<template>
  <div>
    <UTabs
      v-model="active"
      :items="items"
      :content="false"
      variant="pill"
      color="neutral"
      :aria-label="props.label"
      class="mx-auto w-full max-w-md lg:w-fit lg:max-w-full"
      :ui="{
        // Stack on small screens so labels stay readable; single pill row from lg.
        // Hide the sliding indicator below lg (it tracks the horizontal axis) and paint
        // the active trigger instead.
        list: 'w-full flex-col gap-1 rounded-xl bg-mist p-1 lg:w-fit lg:flex-row lg:flex-wrap lg:justify-center lg:rounded-full',
        indicator: 'rounded-full bg-surface shadow-soft max-lg:hidden',
        trigger:
          'min-w-min grow-0 justify-start rounded-full py-1.5 ps-1.5 pe-4 text-small text-muted hover:text-ink data-[state=active]:bg-surface data-[state=active]:text-ink data-[state=active]:shadow-soft lg:justify-center lg:data-[state=active]:bg-transparent lg:data-[state=active]:shadow-none',
        label: 'overflow-visible whitespace-normal',
      }"
    >
      <!-- Each step's number as a round badge before its label; the active step's badge is solid. -->
      <template #default="{ item, index: i }">
        <span class="flex items-center gap-2">
          <UBadge
            :label="String(i + 1)"
            color="neutral"
            :variant="i === index ? 'solid' : 'soft'"
            size="sm"
            class="size-5 justify-center rounded-full p-0 tabular-nums"
          />
          <span>{{ item.label }}</span>
        </span>
      </template>
    </UTabs>

    <p class="mx-auto mt-4 min-h-14 max-w-measure text-small text-on-night/90" aria-live="polite">
      {{ props.steps[index]?.body }}
    </p>
    <slot name="after-body" />
    <div class="mx-auto mt-8 aspect-16/7 w-full max-w-4xl overflow-hidden md:mt-10">
      <div class="relative rounded-t-xl bg-night px-3 pt-6 shadow-raised md:px-4 md:pt-8">
        <div class="absolute top-0 left-1/2 h-4 w-24 -translate-x-1/2 rounded-b-lg bg-night-raised" aria-hidden="true"></div>
        <div class="grid grid-cols-[minmax(0,1fr)] overflow-hidden rounded-md">
          <div
            v-for="(step, i) in props.steps"
            :key="step.key"
            class="col-start-1 row-start-1 min-w-0 transition-opacity duration-slow ease-gentle"
            :class="i === index ? 'opacity-100' : 'pointer-events-none opacity-0'"
            :style="{ aspectRatio: props.aspect }"
            :aria-hidden="i !== index"
            :inert="i !== index"
          >
            <slot :name="`screen-${step.key}`" />
          </div>
        </div>
      </div>
    </div>
  </div>
</template>
