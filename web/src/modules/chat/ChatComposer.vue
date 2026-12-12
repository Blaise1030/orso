<script setup lang="ts">
import { computed, ref } from "vue";
import { TooltipProvider } from "reka-ui";
import type { DropdownMenuItem as MenuItem } from "@nuxt/ui";
import { ContextChip, PromptBox } from "@orso/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UChatPromptSubmit from "@nuxt/ui/components/ChatPromptSubmit.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UFileUpload from "@nuxt/ui/components/FileUpload.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import { pageContextBadge, viewportBadge, type PageContext } from "./pageContext";
import ModelPicker from "./ModelPicker.vue";

export type ChatAttachment = { name: string; path: string };
/** An element picked from the preview, carried with the next message. */
export type ChatReference = { label: string; full: string };

const props = defineProps<{
  providers: string[];
  /** Each assistant's models; missing or empty offers Default only. */
  models: Record<string, { id: string; name: string }[]>;
  /** The chat already has messages: its provider can't change. */
  providerLocked: boolean;
  /** A turn is in flight: offer Stop instead of Send. */
  streaming: boolean;
  /** Held queue after Stop: empty draft offers Resume thread instead of Send. */
  canResume?: boolean;
  /** Why sending is unavailable right now, if it is. */
  blocked: string | null;
  /** Why the input is replaced by a stage line (a sync chat while the site is checked). */
  locked?: string | null;
  /** Files already uploaded for the next message. */
  attachments: ChatAttachment[];
  /** An upload is in flight. */
  attaching: boolean;
  /** Elements picked from the preview for the next message. */
  references: ChatReference[];
  /** Ambient page context that will be sent with the next message. */
  pageContext?: PageContext | null;
  /** Run the assistant's tools without asking. */
  autoApprove: boolean;
}>();
const VIEWPORT_ICON: Record<string, string> = {
  desktop: "i-hugeicons-computer",
  tablet: "i-hugeicons-tablet-01",
  mobile: "i-hugeicons-smart-phone-01",
};

const emit = defineEmits<{
  submit: [text: string];
  stop: [];
  /** Release a held queue and start the next turn (T3 “Resume thread”). */
  resume: [];
  attach: [files: File[]];
  removeAttachment: [index: number];
  removeReference: [index: number];
  clearPageContext: [];
  clearViewport: [];
  setAutoApprove: [on: boolean];
  /** The user wants to set up another assistant; the caller opens its setup. */
  setup: [];
}>();
const text = defineModel<string>({ required: true });
const provider = defineModel<string | null>("provider", { required: true });
/** `null` keeps the assistant's own default. */
const model = defineModel<string | null>("model", { required: true });

const pickerOpen = ref(false);

function setupAnother() {
  emit("setup");
}
/** Tool approvals: an ask/auto pair; the mode in force shows a check (see `#item-trailing`). */
const approvalItems = computed<MenuItem[][]>(() => [
  [{ type: "label", label: "Tool approvals" }],
  [
    {
      label: "Ask each time",
      active: !props.autoApprove,
      "data-testid": "chat-approval-ask",
      onSelect: () => emit("setAutoApprove", false),
    },
    {
      label: "Auto-approve",
      active: props.autoApprove,
      "data-testid": "chat-approval-auto",
      onSelect: () => emit("setAutoApprove", true),
    },
  ],
]);
const prompt = ref<{ focus: () => void } | null>(null);
const dropping = ref(false);

const canSend = computed(
  () =>
    !props.blocked &&
    !props.locked &&
    !props.attaching &&
    (!!text.value.trim() || props.attachments.length > 0 || props.references.length > 0) &&
    !!provider.value,
);
/** Empty draft + held queue: primary action resumes instead of sending. */
const showResume = computed(
  () => !!props.canResume && !props.streaming && !canSend.value && !props.blocked && !props.locked,
);

function submit() {
  if (canSend.value) emit("submit", text.value);
}

function resume() {
  if (showResume.value) emit("resume");
}

function onKeydown(e: KeyboardEvent) {
  // Enter submits — with Cmd/Ctrl held too; Shift+Enter is a newline.
  if (e.key !== "Enter" || e.shiftKey || e.isComposing) return;
  e.preventDefault();
  if (showResume.value) {
    resume();
    return;
  }
  submit();
}

function onPicked(picked: unknown[] | null | undefined) {
  const files = (picked ?? []).filter((f): f is File => f instanceof File);
  if (files.length) emit("attach", files);
}

function onPaste(e: ClipboardEvent) {
  const files = [...(e.clipboardData?.files ?? [])];
  if (!files.length) return;
  e.preventDefault();
  emit("attach", files);
}

const carriesFiles = (e: DragEvent) => e.dataTransfer?.types.includes("Files") ?? false;

function onDragOver(e: DragEvent) {
  if (!carriesFiles(e)) return;
  e.preventDefault();
  dropping.value = true;
}

function onDragLeave(e: DragEvent) {
  if (!(e.currentTarget as Element).contains(e.relatedTarget as Node | null)) dropping.value = false;
}

function onDrop(e: DragEvent) {
  if (!carriesFiles(e)) return;
  e.preventDefault();
  dropping.value = false;
  const files = [...(e.dataTransfer?.files ?? [])];
  if (files.length) emit("attach", files);
}

defineExpose({ focus: () => prompt.value?.focus() });
</script>

<template>
  <!-- UApp provides this in the app; kept here so the composer also mounts on its own. -->
  <TooltipProvider>
    <div
      class="relative"
      data-testid="chat-composer"
      @dragover="onDragOver"
      @dragleave="onDragLeave"
      @drop="onDrop"
    >
      <div
        v-if="dropping"
        class="bg-default/80 border-accented pointer-events-none absolute inset-0 z-10 flex items-center justify-center rounded-lg border border-dashed text-sm"
        data-testid="chat-drop-overlay"
      >
        Drop files for your assistant
      </div>
      <!-- `as="div"`: sending is driven by our own keydown/buttons (attachments-only sends, queueing). -->
      <PromptBox
        ref="prompt"
        v-model="text"
        placeholder="Ask your assistant to change your site"
        :locked="locked"
        @keydown="onKeydown"
        @paste="onPaste"
      >
        <template v-if="attachments.length || attaching || references.length || pageContext" #chips>
          <ContextChip
            v-if="pageContext"
            icon="i-hugeicons-location-01"
            :label="pageContextBadge(pageContext)"
            :remove-label="`Remove ${pageContextBadge(pageContext)}`"
            remove-testid="chat-page-context-remove"
            data-testid="chat-page-context"
            @remove="emit('clearPageContext')"
          />
          <ContextChip
            v-if="viewportBadge(pageContext ?? null)"
            :icon="VIEWPORT_ICON[pageContext?.fields.viewport?.split(' ')[0] ?? ''] ?? 'i-hugeicons-computer'"
            :label="viewportBadge(pageContext ?? null)!"
            :remove-label="`Remove ${viewportBadge(pageContext ?? null)}`"
            remove-testid="chat-device-remove"
            data-testid="chat-device"
            @remove="emit('clearViewport')"
          />
          <ContextChip
            v-for="(reference, i) in references"
            :key="reference.full"
            icon="i-hugeicons-cursor-pointer-01"
            :label="reference.label"
            :remove-label="`Remove ${reference.label}`"
            remove-side="end"
            remove-testid="chat-reference-remove"
            data-testid="chat-reference"
            @remove="emit('removeReference', i)"
          />
          <ContextChip
            v-for="(a, i) in attachments"
            :key="a.path"
            variant="outline"
            icon="i-hugeicons-attachment-01"
            :label="a.name"
            :remove-label="`Remove ${a.name}`"
            remove-side="end"
            data-testid="chat-attachment"
            @remove="emit('removeAttachment', i)"
          />
          <span v-if="attaching" class="text-muted inline-flex items-center gap-1.5 py-1 text-xs">
            <UIcon name="i-hugeicons-loading-03" class="size-3.5 animate-spin" aria-hidden="true" /> Attaching…
          </span>
        </template>

        <template #footer-start>
          <!-- The picker only: the whole composer is the drop target. -->
          <UFileUpload
            v-slot="{ open }"
            multiple
            reset
            :dropzone="false"
            :model-value="[]"
            accept="image/png,image/jpeg,image/gif,image/webp,application/pdf,text/plain,text/markdown,text/csv,application/json,.md"
            class="shrink-0"
            data-testid="chat-attach-input"
            @update:model-value="onPicked"
          >
            <UButton
              color="neutral"
              variant="ghost"
              size="sm"
              icon="i-hugeicons-attachment-01"
              class="shrink-0"
              aria-label="Attach image or file"
              data-testid="chat-attach"
              :disabled="attaching"
              @click="open()"
            />
          </UFileUpload>
          <ModelPicker
            v-model:open="pickerOpen"
            v-model:provider="provider"
            v-model:model="model"
            :providers="providers"
            :models="models"
            :provider-locked="providerLocked"
            @setup="setupAnother"
          />
          <UDropdownMenu :items="approvalItems" :content="{ align: 'start' }" :ui="{ content: 'w-56' }">
            <UButton
              color="neutral"
              variant="outline"
              size="xs"
              :icon="autoApprove ? 'i-hugeicons-shield-check' : 'i-hugeicons-shield-01'"
              trailing-icon="i-hugeicons-arrow-down-01"
              :label="autoApprove ? 'Auto' : 'Ask'"
              data-testid="chat-auto-approve"
              :data-approve="autoApprove ? 'auto' : 'ask'"
              :aria-label="`Tool approvals: ${autoApprove ? 'Auto-approve' : 'Ask each time'}`"
              title="Choose whether your assistant asks before running tools"
              class="h-7 shrink-0 whitespace-nowrap"
              :ui="{ trailingIcon: 'text-dimmed' }"
            />
            <template #item-trailing="{ item }">
              <UIcon v-if="item.active" name="i-hugeicons-tick-02" class="size-4" aria-hidden="true" />
            </template>
          </UDropdownMenu>
        </template>
        <template #footer-end>
          <UTooltip :text="blocked ?? (streaming ? 'Queue message' : showResume ? 'Resume thread' : 'Send')">
            <!-- The span keeps the tooltip reachable while the button is disabled. -->
            <span tabindex="0" class="shrink-0 rounded-md">
              <!-- While a turn runs, a new message is queued (UChatPromptSubmit has no queue state). -->
              <UButton
                v-if="streaming"
                size="sm"
                icon="i-hugeicons-add-to-list"
                :aria-label="blocked ?? 'Queue message'"
                data-testid="chat-queue"
                :disabled="!canSend"
                @click="submit"
              />
              <UButton
                v-else-if="showResume"
                size="sm"
                icon="i-hugeicons-play"
                label="Resume thread"
                :aria-label="blocked ?? 'Resume thread'"
                data-testid="chat-resume"
                @click="resume"
              />
              <UChatPromptSubmit
                v-else
                status="ready"
                size="sm"
                icon="i-hugeicons-arrow-up-01"
                :aria-label="blocked ?? 'Send'"
                data-testid="chat-send"
                :disabled="!canSend"
                @click="submit"
              />
            </span>
          </UTooltip>
          <UChatPromptSubmit
            v-if="streaming"
            status="streaming"
            size="sm"
            streaming-icon="i-hugeicons-stop"
            class="shrink-0"
            aria-label="Stop"
            data-testid="chat-stop"
            @stop="emit('stop')"
          />
        </template>
      </PromptBox>
    </div>
  </TooltipProvider>
</template>
