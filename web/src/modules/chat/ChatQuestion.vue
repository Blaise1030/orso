<script setup lang="ts">
// The agent's question (an ACP form elicitation), shown in place of the composer until the
// person answers or skips it. Its fields are asked one at a time: a single-choice pick moves
// on (or sends, on the last one); multi-select and typed answers use Next / Send.
import { computed, ref, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import { cn } from "@/lib/utils";
import { answerContent, isComplete, questionFields, type QuestionAnswers, type QuestionField } from "./questionForm";

const props = defineProps<{
  message: string;
  schema: unknown;
  /** Questions still waiting after this one. */
  more?: number;
  busy?: boolean;
}>();

const emit = defineEmits<{
  answer: [content: Record<string, unknown>];
  skip: [];
}>();

const fields = computed(() => questionFields(props.schema));
const answers = ref<QuestionAnswers>({});
const step = ref(0);
/** Which way the last step went, so the next question slides in from that side; none on open. */
const direction = ref<"forward" | "back" | null>(null);
watch(
  () => props.schema,
  () => {
    answers.value = {};
    step.value = 0;
    direction.value = null;
  },
);

const current = computed(() => fields.value[step.value]);
const last = computed(() => step.value >= fields.value.length - 1);
const currentDone = computed(() => !!current.value && isComplete([current.value], answers.value));
const complete = computed(() => fields.value.length > 0 && isComplete(fields.value, answers.value));
/** A single-choice pick is the whole answer, so its button shows only once "other" is typed. */
const showNext = computed(() => {
  const f = current.value;
  if (!f || f.kind !== "choice" || f.multiple) return true;
  return !!(f.otherKey && answers.value[f.otherKey]);
});

function next() {
  if (!currentDone.value || props.busy) return;
  if (last.value) send();
  else {
    direction.value = "forward";
    step.value++;
  }
}

function back() {
  direction.value = "back";
  step.value--;
}

function picked(field: QuestionField, value: string): boolean {
  const v = answers.value[field.key];
  return Array.isArray(v) ? v.includes(value) : v === value;
}

function pick(field: Extract<QuestionField, { kind: "choice" }>, value: string) {
  if (field.multiple) {
    const current = (answers.value[field.key] as string[] | undefined) ?? [];
    answers.value = {
      ...answers.value,
      [field.key]: current.includes(value) ? current.filter((v) => v !== value) : [...current, value],
    };
    return;
  }
  answers.value = { ...answers.value, [field.key]: value };
  next();
}

function setValue(key: string, value: string | boolean) {
  answers.value = { ...answers.value, [key]: value };
}

function send() {
  if (!complete.value || props.busy) return;
  emit("answer", answerContent(fields.value, answers.value));
}
</script>

<template>
  <div
    class="border-default bg-default flex max-h-[60vh] flex-col overflow-hidden rounded-lg border shadow-xs"
    data-testid="chat-question"
    role="group"
    :aria-label="message || 'Question'"
  >
    <div class="flex items-start justify-between gap-2 px-3 pt-3">
      <p class="text-highlighted text-sm font-medium" data-testid="chat-question-message">
        {{ message || "The assistant has a question" }}
      </p>
      <span v-if="fields.length > 1 || more" class="text-muted shrink-0 text-xs tabular-nums" data-testid="chat-question-step">
        <template v-if="fields.length > 1">{{ step + 1 }} of {{ fields.length }}</template>
        <template v-if="more">{{ fields.length > 1 ? " · " : "" }}{{ more }} more</template>
      </span>
    </div>

    <div class="flex min-h-0 flex-col gap-4 overflow-y-auto px-3 py-3">
      <div
        v-for="field in current ? [current] : []"
        :key="field.key"
        :class="[
          'flex flex-col gap-1.5',
          direction && 'animate-in fade-in duration-150 ease-out motion-reduce:animate-none',
          direction === 'forward' && 'slide-in-from-right-2',
          direction === 'back' && 'slide-in-from-left-2',
        ]"
        :data-testid="`chat-question-field-${field.key}`">
        <div v-if="fields.length > 1 || field.title !== message">
          <p class="text-default text-sm">{{ field.title }}</p>
          <p v-if="field.description" class="text-muted text-xs">{{ field.description }}</p>
        </div>

        <template v-if="field.kind === 'choice'">
          <button
            v-for="(option, i) in field.options"
            :key="option.value"
            type="button"
            :disabled="busy"
            :role="field.multiple ? 'checkbox' : 'radio'"
            :aria-checked="picked(field, option.value)"
            :class="
              cn(
                'border-default hover:bg-elevated flex items-start gap-2 rounded-md border px-2.5 py-2 text-left text-sm transition-colors disabled:opacity-60',
                picked(field, option.value) && 'border-primary bg-primary/5',
              )
            "
            :data-testid="`chat-question-option-${field.key}-${i}`"
            @click="pick(field, option.value)"
          >
            <!-- A checkbox for multi-select, a radio for single choice. -->
            <span
              aria-hidden="true"
              :class="
                cn(
                  'border-accented mt-0.5 flex size-4 shrink-0 items-center justify-center border transition-colors',
                  field.multiple ? 'rounded-[4px]' : 'rounded-full',
                  picked(field, option.value) && 'border-primary bg-primary',
                )
              "
              :data-testid="`chat-question-mark-${field.key}-${i}`"
            >
              <template v-if="picked(field, option.value)">
                <UIcon v-if="field.multiple" name="i-hugeicons-tick-02" class="text-inverted size-3" />
                <span v-else class="bg-inverted size-1.5 rounded-full" />
              </template>
            </span>
            <span class="min-w-0">
              <span class="text-highlighted block">{{ option.label }}</span>
              <span v-if="option.description" class="text-muted block text-xs">{{ option.description }}</span>
            </span>
          </button>
          <UInput
            v-if="field.otherKey"
            :model-value="(answers[field.otherKey] as string | undefined) ?? ''"
            placeholder="Something else…"
            size="sm"
            :disabled="busy"
            :data-testid="`chat-question-other-${field.key}`"
            @update:model-value="setValue(field.otherKey!, String($event))"
            @keydown.enter.prevent="next"
          />
        </template>

        <div v-else-if="field.kind === 'boolean'" class="flex gap-2">
          <UButton
            v-for="choice in [true, false]"
            :key="String(choice)"
            size="sm"
            color="neutral"
            :variant="answers[field.key] === choice ? 'solid' : 'outline'"
            :label="choice ? 'Yes' : 'No'"
            :disabled="busy"
            @click="setValue(field.key, choice)"
          />
        </div>

        <UInput
          v-else
          :model-value="(answers[field.key] as string | undefined) ?? ''"
          :type="field.kind === 'number' ? 'number' : 'text'"
          size="sm"
          :disabled="busy"
          :data-testid="`chat-question-input-${field.key}`"
          @update:model-value="setValue(field.key, String($event))"
          @keydown.enter.prevent="next"
        />
      </div>
    </div>

    <div class="border-default flex items-center justify-end gap-2 border-t px-3 py-2">
      <UButton
        color="neutral"
        variant="ghost"
        size="sm"
        label="Skip"
        :disabled="busy"
        data-testid="chat-question-skip"
        @click="emit('skip')"
      />
      <UButton
        v-if="step > 0"
        color="neutral"
        variant="outline"
        size="sm"
        label="Back"
        :disabled="busy"
        data-testid="chat-question-back"
        @click="back"
      />
      <UButton
        v-if="showNext"
        size="sm"
        :label="last ? 'Send' : 'Next'"
        :loading="busy && last"
        :disabled="!currentDone || busy"
        :data-testid="last ? 'chat-question-send' : 'chat-question-next'"
        @click="next"
      />
    </div>
  </div>
</template>
