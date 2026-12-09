<script setup lang="ts" generic="T extends string | number">
import { computed, useAttrs } from "vue";
import { RouterLink, type RouteLocationRaw } from "vue-router";
import UIcon from "@nuxt/ui/components/Icon.vue";
import { cn } from "@/lib/utils";

/**
 * The app's segmented control: one choice of a few, the selected segment raised on a muted
 * track. A segment is a button, or a link when it has `to` (switching places, like Review | Build).
 */
export interface Segment<V> {
  value: V;
  label: string;
  /** Iconify name shown before the label. */
  icon?: string;
  to?: RouteLocationRaw;
  /** A count shown after the label, e.g. reviews waiting on you. */
  badge?: number | null;
  /** `primary` calls for attention (waiting on you); `neutral` is just a count. */
  badgeTone?: "primary" | "neutral";
  ariaLabel?: string;
  /** The browser tooltip, e.g. a name with its shortcut. */
  title?: string;
  testid?: string;
}

const props = defineProps<{ items: Segment<T>[]; modelValue: T; label: string; disabled?: boolean; size?: "xs" | "sm" }>();
const emit = defineEmits<{ "update:modelValue": [value: T] }>();

// A caller's class merges into the track's (e.g. more padding), rather than fighting it.
defineOptions({ inheritAttrs: false });
const attrs = useAttrs();
const rest = computed(() => {
  const { class: _class, ...others } = attrs;
  return others;
});

const segmentClass = (active: boolean) =>
  cn(
    "inline-flex items-center gap-1.5 rounded-[5px] px-2 font-medium whitespace-nowrap transition-colors",
    "focus-visible:outline-primary focus-visible:outline-2 focus-visible:-outline-offset-1",
    props.size === "sm" ? "h-7 text-sm" : "h-6 text-xs",
    active
      ? "bg-white text-highlighted shadow-xs ring-1 ring-default dark:bg-accented"
      : "text-muted hover:text-highlighted",
    props.disabled && "pointer-events-none opacity-60",
  );
</script>

<template>
  <!-- 28px tall overall at the default size, like the header's buttons (24px segments, 1px inset, 1px border). -->
  <div
    v-bind="rest"
    :class="cn('bg-elevated border-default inline-flex shrink-0 items-center gap-0.5 rounded-md border', size === 'sm' ? 'p-0.5' : 'p-px', attrs.class as string)"
    role="group"
    :aria-label="label"
  >
    <component
      :is="item.to ? RouterLink : 'button'"
      v-for="item in items"
      :key="item.value"
      :type="item.to ? undefined : 'button'"
      :to="item.to"
      :class="segmentClass(item.value === modelValue)"
      :aria-pressed="item.to ? undefined : item.value === modelValue"
      :aria-current="item.to && item.value === modelValue ? 'page' : undefined"
      :aria-label="item.ariaLabel"
      :title="item.title"
      :disabled="item.to ? undefined : disabled"
      :data-testid="item.testid"
      data-segment
      @click="!item.to && emit('update:modelValue', item.value)"
    >
      <UIcon v-if="item.icon" :name="item.icon" class="size-3.5 shrink-0" aria-hidden="true" />
      {{ item.label }}
      <span
        v-if="item.badge"
        :class="cn(
          'flex min-w-4 items-center justify-center rounded-full px-1 text-[10px] leading-4 font-medium tabular-nums',
          item.badgeTone === 'neutral' ? 'bg-accented text-default' : 'bg-primary text-inverted',
        )"
        :data-testid="item.testid ? `${item.testid}-badge` : undefined"
      >{{ item.badge }}</span>
    </component>
  </div>
</template>
