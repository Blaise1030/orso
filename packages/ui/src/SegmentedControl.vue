<script setup lang="ts" generic="T extends string | number">
import { computed, useAttrs, type Component } from "vue";
import UIcon from "@nuxt/ui/components/Icon.vue";

/**
 * A segmented control: one choice of a few, the selected segment raised on a muted track. A segment
 * is a button, or a link when it has `to` (switching places, like Review | Build). The router stays
 * out of this package: the app passes its `RouterLink` as `link`; without one a segment is a button.
 */
export interface Segment<V, To = unknown> {
  value: V;
  label: string;
  /** Iconify name shown before the label. */
  icon?: string;
  to?: To;
  /** A count shown after the label, e.g. reviews waiting on you. */
  badge?: number | null;
  /** `primary` calls for attention (waiting on you); `neutral` is just a count. */
  badgeTone?: "primary" | "neutral";
  ariaLabel?: string;
  /** The browser tooltip, e.g. a name with its shortcut. */
  title?: string;
  testid?: string;
}

const props = defineProps<{
  items: Segment<T>[];
  modelValue: T;
  label: string;
  disabled?: boolean;
  size?: "xs" | "sm";
  /** Component that renders a segment with `to` (e.g. vue-router's `RouterLink`). */
  link?: Component;
  /** Unselected segments with an icon show only the icon; the label stays for screen readers. */
  collapseInactive?: boolean;
  /** No track: the segments sit straight on what holds them (e.g. a header pill). */
  bare?: boolean;
}>();
const emit = defineEmits<{ "update:modelValue": [value: T] }>();

// A caller's class joins the track's (e.g. more padding) while other attributes land on it too.
defineOptions({ inheritAttrs: false });
const attrs = useAttrs();
const rest = computed(() => {
  const { class: _class, ...others } = attrs;
  return others;
});

const linked = (item: Segment<T>) => Boolean(item.to && props.link);
const segmentClass = (active: boolean) => [
  "inline-flex items-center gap-1.5 rounded-md px-2 font-medium whitespace-nowrap transition-[color,background-color,box-shadow] duration-200 ease-out motion-reduce:transition-none",
  "focus-visible:outline-primary focus-visible:outline-2 focus-visible:-outline-offset-1",
  props.size === "sm" ? "h-7 text-sm" : "h-6 text-xs",
  active ? "bg-white text-highlighted ring ring-default dark:bg-accented" : "text-muted hover:text-highlighted",
  props.disabled && "pointer-events-none opacity-60",
];
</script>

<template>
  <!-- 28px tall overall at the default size, like the header's buttons (24px segments, 1px inset, 1px border). -->
  <div
    v-bind="rest"
    :class="[
      'inline-flex shrink-0 items-center gap-0.5 rounded-full',
      !bare && 'bg-elevated',
      !bare && (size === 'sm' ? 'p-[3px]' : 'p-0.5'),
      attrs.class,
    ]"
    role="group"
    :aria-label="label"
  >
    <component
      :is="linked(item) ? link : 'button'"
      v-for="item in items"
      :key="item.value"
      :type="linked(item) ? undefined : 'button'"
      :to="linked(item) ? item.to : undefined"
      :class="segmentClass(item.value === modelValue)"
      :aria-pressed="linked(item) ? undefined : item.value === modelValue"
      :aria-current="linked(item) && item.value === modelValue ? 'page' : undefined"
      :aria-label="item.ariaLabel"
      :title="item.title"
      :disabled="linked(item) ? undefined : disabled"
      :data-testid="item.testid"
      data-segment
      @click="!linked(item) && emit('update:modelValue', item.value)"
    >
      <UIcon v-if="item.icon" :name="item.icon" class="size-3.5 shrink-0" aria-hidden="true" />
      <!-- In a tight project rail (`@container/rail`) the selected one goes icon-only too; screen readers keep the name. -->
      <!-- Collapsing labels open and close (a 0fr/1fr grid column) instead of popping. -->
      <span
        v-if="collapseInactive && item.icon"
        class="-ms-1.5 grid transition-[grid-template-columns,opacity,margin] duration-200 ease-out motion-reduce:transition-none @max-xl/rail:sr-only"
        :class="item.value === modelValue ? 'ms-0 grid-cols-[1fr] opacity-100' : 'grid-cols-[0fr] opacity-0'"
      >
        <span class="overflow-hidden">{{ item.label }}</span>
      </span>
      <span v-else>{{ item.label }}</span>
      <span
        v-if="item.badge"
        :class="[
          'flex min-w-4 items-center justify-center rounded-full px-1 text-[10px] leading-4 font-medium tabular-nums',
          item.badgeTone === 'neutral' ? 'bg-accented text-default' : 'bg-primary text-inverted',
        ]"
        :data-testid="item.testid ? `${item.testid}-badge` : undefined"
      >{{ item.badge }}</span>
    </component>
  </div>
</template>
