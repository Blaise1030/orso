<script setup lang="ts">
import { computed, ref } from "vue";
import UTabs from "@nuxt/ui/components/Tabs.vue";

/**
 * Setup as tabs: the steps are a vertical tab list on the left (number, title, one line; the active
 * one sits on a raised pill that slides between them), and the step's picture is on the right, in a
 * track that slides sideways to the chosen step. Pictures come in as named slots, one per step key,
 * so the page can pass real captures and small faux panels. Stacks below lg.
 */
export type SetupStep = { key: string; title: string; body: string };

const props = defineProps<{ steps: SetupStep[]; label: string; aspect: string }>();

const active = ref("0");
const index = computed(() => Number(active.value));
const items = computed(() => props.steps.map((step, i) => ({ ...step, value: String(i) })));
</script>

<template>
  <div class="lg:flex lg:items-center lg:gap-12">
    <UTabs
      v-model="active"
      :items="items"
      :content="false"
      orientation="vertical"
      variant="pill"
      color="neutral"
      :aria-label="props.label"
      class="lg:w-2/5 lg:shrink-0"
      :ui="{
        list: 'w-full gap-2 bg-transparent p-0',
        indicator: 'rounded-lg bg-surface shadow-soft',
        trigger: 'w-full items-start justify-start gap-4 rounded-lg px-5 py-4 text-left text-muted hover:text-ink data-[state=active]:text-ink',
      }"
    >
      <template #default="{ item, index: i }">
        <span class="flex gap-4">
          <span class="w-6 shrink-0 pt-0.5 font-mono text-label text-muted">{{ String(i + 1).padStart(2, "0") }}</span>
          <span class="min-w-0">
            <span class="block text-body font-medium">{{ item.title }}</span>
            <span class="mt-1 block text-small font-normal text-muted whitespace-normal">{{ item.body }}</span>
          </span>
        </span>
      </template>
    </UTabs>

    <div class="mt-8 min-w-0 overflow-hidden rounded-lg lg:mt-0 lg:flex-1">
      <div
        class="flex transition-transform duration-slow ease-settle"
        :style="{ transform: `translateX(-${index * 100}%)` }"
      >
        <div
          v-for="(step, i) in props.steps"
          :key="step.key"
          class="w-full shrink-0"
          :style="{ aspectRatio: props.aspect }"
          :aria-hidden="i !== index"
          :inert="i !== index"
        >
          <slot :name="step.key" />
        </div>
      </div>
    </div>
  </div>
</template>
