<script setup lang="ts">
import SegmentedControl, { type Segment } from "@/components/ui/SegmentedControl.vue";
import { computed, defineAsyncComponent, nextTick, ref, watch } from "vue";
import { useRouter } from "vue-router";
import type { SplitterItem } from "@nuxt/ui";
import UAlert from "@nuxt/ui/components/Alert.vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UEmpty from "@nuxt/ui/components/Empty.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import USplitter from "@nuxt/ui/components/Splitter.vue";
import UTooltip from "@nuxt/ui/components/Tooltip.vue";
import { useDaemon } from "@/core/daemon";
import {
  BrowserFrame,
  isHttpUrl,
  splitFirstLoadToken,
  type BrowserFramePick,
  type BrowserFramePin,
  type BrowserFrameSide,
} from "@/components/ui/browser-frame";
import { useShotQueue, type ShotItem } from "./shots/queue";
import type { ReviewPreview } from "@/core/types";
import { relativeTime } from "@/lib/relativeTime";
import { toast } from "@/lib/toast";
import { reviewPath, type ReviewPage } from "@/router";
import SendBackDialog from "./SendBackDialog.vue";
import { reviewPins } from "./pins";
import { useChange, useConversation, usePreview } from "./queries";
import { labelStyle } from "./labels";

// Lazy: the Pierre renderers bring Shiki along, which must stay out of the precached app shell.
const ChangedFilesTree = defineAsyncComponent(() => import("@/modules/checkpoints").then((m) => m.loadChangedFilesTree()));
const DiffView = defineAsyncComponent(() => import("@/modules/checkpoints").then((m) => m.loadDiffView()));
// Lazy too: the chat feed keeps the precached app shell under its 2.5 MiB cap.
const ReviewConversation = defineAsyncComponent(() => import("./ReviewConversation.vue"));
// Lazy as well: the screenshot picker and queue (capture, popover, slideover).
const ShotPicker = defineAsyncComponent(() => import("./shots/ShotPicker.vue"));
const ShotQueue = defineAsyncComponent(() => import("./shots/ShotQueue.vue"));

const props = defineProps<{ projectId: string; number: number; page: ReviewPage }>();
const store = useChange(
  () => props.projectId,
  () => props.number,
);
const daemon = useDaemon();
const router = useRouter();

const diffs = ref<HTMLElement | null>(null);
const liveUrl = ref<string | null>(null);
const sendingBack = ref(false);

// The live site link is a convenience; a failed lookup just hides it.
watch(
  () => props.projectId,
  async (id) => {
    try {
      const url = await daemon.api.liveSiteUrl(id);
      liveUrl.value = url && /^https?:\/\/./i.test(url) ? url : null;
    } catch {
      liveUrl.value = null;
    }
  },
  { immediate: true },
);

const change = computed(() => store.current);
const talk = useConversation(
  () => props.projectId,
  () => props.number,
  () => change.value?.headSha,
);
/** Open / Draft / Merged / Closed, as GitHub labels the pull request. */
const STATES = {
  open: { label: "Open", color: "success", icon: "i-hugeicons-git-pull-request" },
  draft: { label: "Draft", color: "neutral", icon: "i-hugeicons-git-pull-request-draft" },
  // GitHub's purple, as in the inbox. The theme's `secondary` is near-white in light mode.
  merged: { label: "Merged", color: "neutral", icon: "i-hugeicons-git-merge", class: "bg-violet-600 text-white" },
  closed: { label: "Closed", color: "error", icon: "i-hugeicons-git-pull-request-closed" },
} as const;
const prState = computed(() => {
  const c = change.value;
  if (!c) return STATES.open;
  if (c.merged) return STATES.merged;
  if (!c.open) return STATES.closed;
  return c.draft ? STATES.draft : STATES.open;
});
const filesCount = computed(() => store.diff?.files.length ?? null);

/** Everything about the change, read again: detail and diff, plus this page's conversation or preview. */
const refreshing = ref(false);
async function refresh() {
  if (refreshing.value) return;
  refreshing.value = true;
  try {
    await Promise.all([
      store.refresh(),
      props.page === "conversation" ? talk.reload() : reloadPreview(),
    ]);
  } finally {
    refreshing.value = false;
  }
}
const back = () => router.push(reviewPath(props.projectId));

/** The toast of a failed approve or send-back: a repeat replaces it, and a decision that goes through closes it. */
const DECIDE_TOAST = "review-decide";
/** The change moved since it was opened: that stays a line on the page, next to the reloaded change. */
const moved = ref(false);

function openSendBack() {
  store.decideError = null;
  moved.value = false;
  sendingBack.value = true;
}
/**
 * Run a decision; queued screenshot comments ride along, then leave the queue. A failure is a toast, unless the change moved (the page says so) or the send-back
 * dialog is open (the dialog shows it next to the comment). Read at failure time: the reviewer can
 * close the dialog while a send-back runs.
 */
async function decide(choice: "greenlight" | "send_back", comment?: string) {
  const shots = [...shotQueue.items.value];
  moved.value = false;
  const done = await store.decide(choice, comment, shots);
  if (done === true) {
    toast.dismiss(DECIDE_TOAST);
    if (shots.length) shotQueue.clear();
  } else if (done === "head_moved") moved.value = true;
  else if (store.decideError && !sendingBack.value) {
    toast.error(choice === "greenlight" ? "Couldn't approve the task" : "Couldn't send the task back", {
      id: DECIDE_TOAST,
      description: store.decideError,
    });
  }
  return done;
}
const greenlight = () => decide("greenlight");
async function sendBack(comment: string) {
  const done = await decide("send_back", comment);
  // A moved change closes the dialog (and drops the comment) so the reviewer sees the reloaded
  // change before choosing again; other failures stay in the dialog with the comment.
  if (done || store.gone) sendingBack.value = false;
}

/** Screenshot comments: the side being picked on, the area just picked, and the queue. */
const picking = ref<string | null>(null);
const pickedArea = ref<BrowserFramePick | null>(null);
const frame = ref<{
  open: (path: string) => void;
  canCapture: (side: string) => boolean;
  captureSide: (side: string, rect: BrowserFramePick["rect"]) => Promise<string>;
} | null>(null);
const shotQueue = useShotQueue(
  () => props.projectId,
  () => props.number,
);
/** The queue pane beside the preview; opens by itself when a new comment is queued. */
const queueShown = ref(false);
watch(
  () => shotQueue.items.value.length,
  (n, before) => {
    if (n > (before ?? 0)) queueShown.value = true;
    if (n === 0) queueShown.value = false;
  },
);
async function toggleQueue() {
  if (props.page !== "files") {
    await router.push(reviewPath(props.projectId, props.number, "files"));
    view.value = "preview";
    queueShown.value = true;
    return;
  }
  view.value = "preview";
  queueShown.value = !queueShown.value;
}
/** The preview, and the queue beside it when shown. The preview pane keeps its id, so showing the
 *  queue never remounts (and reloads) the frames. */
const previewSplit = computed<SplitterItem[]>(() => [
  { id: "review-preview-frames", slot: "frames", defaultSize: 72, minSize: 40 },
  ...(queueShown.value
    ? [{ id: "review-shot-queue", slot: "queue", defaultSize: 28, minSize: 18, maxSize: 50 } as SplitterItem]
    : []),
]);

/** Comments already sent, pinned where they were left on the preview (their pages draw them). */
const pins = computed<BrowserFramePin[]>(() => reviewPins(talk.conversation.value?.items ?? []));
/** A pin was clicked: its review is in the conversation. */
const openPin = () => router.push(reviewPath(props.projectId, props.number, "conversation"));

/** Opens a queued comment's page, on the Review page's preview, with its side showing. */
async function revisitShot(item: ShotItem) {
  if (props.page !== "files") await router.push(reviewPath(props.projectId, props.number, "files"));
  view.value = "preview";
  collapsed.value = null;
  await nextTick();
  frame.value?.open(item.path);
}

/** The change's deploy preview next to the live site; nothing is built on this machine. */
const { preview, error: previewError, loading: previewLoading, reload: reloadPreview } = usePreview(
  () => props.projectId,
  () => props.number,
  () => change.value?.headSha,
);
const previewLive = computed(() => preview.value?.liveUrl ?? liveUrl.value);

const CHANGE_LABEL = "This task";
const LIVE_LABEL = "Live site";
const COLLAPSED_KEY = "orso.review.collapsed";
/** The side this browser last folded ("change" / "live" / none). Storage may be unavailable. */
function storedCollapsed(): string | null {
  try {
    const v = localStorage.getItem(COLLAPSED_KEY);
    return v === "change" || v === "live" ? v : null;
  } catch {
    return null;
  }
}
/** `undefined` until the reviewer folds or unfolds a side while this change is open. */
const picked = ref<string | null | undefined>(undefined);
watch(
  () => [props.projectId, props.number] as const,
  () => (picked.value = undefined),
);
/** Both sides show side by side; a side with nothing to show starts folded, else the remembered one. */
const collapsed = computed<string | null>({
  get: () => {
    if (picked.value !== undefined) return picked.value;
    if (!isHttpUrl(previewLive.value)) return "live";
    if (preview.value && preview.value.state !== "ready") return "change";
    return storedCollapsed();
  },
  set: (value) => {
    picked.value = value;
    try {
      if (value) localStorage.setItem(COLLAPSED_KEY, value);
      else localStorage.removeItem(COLLAPSED_KEY);
    } catch {
      // Remembering is a convenience.
    }
  },
});
const CHANGE_STATUS: Record<ReviewPreview["state"], string> = {
  deploying: "Deploying…",
  failed: "Deploy failed",
  none: "No preview",
  ready: "",
};
/** Links to this task to share: its pull request on GitHub, and its preview once deployed. */
async function copyLink(url: string, what: string) {
  try {
    await navigator.clipboard.writeText(url);
    toast.success(`${what} copied`);
  } catch {
    toast.error("Couldn't copy the link");
  }
}
const copyItems = computed(() => {
  const items = [];
  if (change.value?.url) {
    const url = change.value.url;
    items.push({ label: "Copy GitHub link", icon: "i-hugeicons-github", onSelect: () => copyLink(url, "GitHub link") });
  }
  const previewUrl = preview.value?.deployUrl;
  if (previewUrl && isHttpUrl(previewUrl)) {
    items.push({ label: "Copy preview link", icon: "i-hugeicons-computer-video", onSelect: () => copyLink(previewUrl, "Preview link") });
  }
  return items;
});

const remote = computed(() => splitFirstLoadToken(preview.value?.url));
const frames = computed<BrowserFrameSide[]>(() => [
  {
    key: "change",
    label: CHANGE_LABEL,
    url: remote.value.url,
    token: remote.value.token,
    status: preview.value ? CHANGE_STATUS[preview.value.state] || undefined : "Loading…",
  },
  {
    key: "live",
    label: LIVE_LABEL,
    url: previewLive.value ?? null,
    status: isHttpUrl(previewLive.value) ? undefined : "Not found",
  },
]);
const checksUrl = computed(() => (change.value?.url ? `${change.value.url.replace(/\/+$/, "")}/checks` : null));

/** The rendered change fills the view by default; What changed is one click away. */
type View = "preview" | "changes";
const VIEWS: Segment<View>[] = [
  { label: "Preview", value: "preview", icon: "i-hugeicons-computer-video", testid: "review-view-preview" },
  { label: "What changed", value: "changes", icon: "i-hugeicons-file-validation", testid: "review-view-changes" },
];
const view = ref<View>("preview");
/** What changed is built the first time it's opened: highlighting every file's diff up front
 *  (66 on a big change) held up the switch to the Review page by seconds. */
const changesOpened = ref(false);
watch(view, (v) => v === "changes" && (changesOpened.value = true), { immediate: true });
watch(
  () => [props.projectId, props.number] as const,
  () => {
    view.value = "preview";
    changesOpened.value = false;
  },
);

const SPLIT: SplitterItem[] = [
  { id: "review-files-tree", slot: "tree", defaultSize: 20, minSize: 12, maxSize: 45 },
  { id: "review-diffs", slot: "diffs", defaultSize: 80, minSize: 40 },
];

/** Scroll a file's diff into view when it is picked in the changed-files tree. */
function reveal(path: string) {
  const section = [...(diffs.value?.querySelectorAll<HTMLElement>("section[data-path]") ?? [])].find(
    (el) => el.dataset.path === path,
  );
  section?.scrollIntoView({ behavior: "smooth", block: "start" });
}
</script>

<template>
  <div class="relative flex h-full min-h-0 flex-col" data-testid="review-change">
    <!-- The project top bar (Review | My work) sits above, so this row starts at the card's edge. -->
    <div class="flex min-h-10 shrink-0 items-center gap-3 px-3 pt-2 pb-3" data-testid="review-change-header">
      <UTooltip text="Back to inbox">
        <UButton
          color="neutral"
          variant="outline"
          size="sm"
          icon="i-hugeicons-arrow-left-01"
          class="rounded-full bg-background/90 ring-default shadow-pill backdrop-blur-xl self-start"
          aria-label="Back to inbox"
          data-testid="review-back"
          @click="back()"
        />
      </UTooltip>
      <div v-if="change" class="min-w-0 flex-1 space-y-1">
        <p class="flex min-w-0 items-center text-base font-medium">
          <span class="text-highlighted truncate" data-testid="review-title">{{ change.title }}</span>
          <span class="text-muted ml-1.5 shrink-0 font-normal" data-testid="review-number">#{{ change.number }}</span>
          <UDropdownMenu v-if="copyItems.length" :items="copyItems" :content="{ align: 'start' }">
            <UButton
              color="neutral"
              variant="ghost"
              size="xs"
              icon="i-hugeicons-link-01"
              class="ml-1 shrink-0"
              aria-label="Copy link"
              data-testid="review-copy-link"
            />
          </UDropdownMenu>
        </p>
        <div class="flex min-w-0 flex-wrap items-center gap-1.5">
          <UBadge
            :color="prState.color"
            variant="solid"
            :icon="prState.icon"
            :label="prState.label"
            :class="'class' in prState ? prState.class : undefined"
            data-testid="review-state"
          />
          <UBadge color="neutral" variant="soft" class="max-w-40 truncate" :label="change.author" />
          <UBadge color="neutral" variant="outline" :label="relativeTime(change.updatedAt) ?? ''" />
          <span
            v-for="label in change.labels ?? []"
            :key="label.name"
            class="rounded-full px-2 py-0.5 text-xs font-medium"
            :style="labelStyle(label.color)"
            data-testid="review-header-label"
          >{{ label.name }}</span>
        </div>
      </div>
      <div v-else class="flex-1" />
      <div v-if="change" class="flex shrink-0 items-center gap-2">
        <p v-if="!change.canDecide && change.reason" class="text-muted max-w-64 text-xs" data-testid="review-reason">
          {{ change.reason }}
        </p>
        <UButton
          color="neutral"
          variant="outline"
          size="sm"
          label="Send back"
          :disabled="!change.canDecide || store.deciding"
          data-testid="review-send-back"
          @click="openSendBack()"
        />
        <UButton
          size="sm"
          label="Approve"
          :loading="store.deciding"
          :disabled="!change.canDecide || store.deciding"
          data-testid="review-greenlight"
          @click="greenlight()"
        />
      </div>
    </div>

    <UAlert
      v-if="moved && store.decideError && !store.gone && !sendingBack"
      color="warning"
      variant="subtle"
      icon="i-hugeicons-alert-circle"
      :description="store.decideError"
      role="alert"
      class="mx-3 mb-2 w-auto shrink-0"
      data-testid="review-decide-error"
    />
    <UAlert
      v-if="store.refreshError && !store.gone"
      color="warning"
      variant="subtle"
      icon="i-hugeicons-alert-circle"
      :description="store.refreshError"
      role="alert"
      class="mx-3 mb-2 w-auto shrink-0"
      data-testid="review-refresh-error"
    />
    <SendBackDialog v-model:open="sendingBack" :busy="store.deciding" :error="store.decideError" @submit="sendBack" />
    <p v-if="store.opening" class="text-muted flex items-center gap-2 p-3 text-sm">
      <UIcon name="i-hugeicons-loading-03" class="size-4 animate-spin" />
      Loading change…
    </p>
    <UEmpty
      v-else-if="store.gone"
      variant="naked"
      icon="i-hugeicons-task-done-01"
      title="This task is no longer waiting"
    >
      <template #actions>
        <UButton color="neutral" variant="outline" label="Back to inbox" data-testid="review-gone-back" @click="back()" />
      </template>
    </UEmpty>
    <div v-else-if="store.openError" class="p-3">
      <UAlert color="error" variant="subtle" icon="i-hugeicons-alert-circle" :description="store.openError" role="alert" />
    </div>
    <template v-else-if="change">
      <!-- One card below the header: the page tabs as its top strip, then the page. -->
      <div
        class="border-default bg-default mx-3 mb-3 flex min-h-0 flex-1 flex-col overflow-hidden rounded-lg border"
        data-testid="review-card"
      >
        <nav class="bg-default border-default flex shrink-0 items-center gap-1 border-b px-2 py-1.5" aria-label="Change pages" data-testid="review-pages">
          <SegmentedControl
            class="self-center"
            label="Change pages"
            :model-value="page"
            :items="[
              {
                value: 'conversation',
                label: 'Conversation',
                icon: 'i-hugeicons-message-multiple-01',
                to: reviewPath(projectId, number),
                badge: talk.count.value,
                badgeTone: 'neutral',
                testid: 'review-tab-conversation',
              },
              {
                value: 'files',
                label: 'Review',
                icon: 'i-hugeicons-file-validation',
                to: reviewPath(projectId, number, 'files'),
                badge: filesCount,
                badgeTone: 'neutral',
                testid: 'review-tab-files',
              },
            ]"
          />
          <!-- Queued screenshot comments, when there are any: shows or hides their pane. -->
          <UButton
            v-if="change && shotQueue.items.value.length"
            color="neutral"
            :variant="queueShown && page === 'files' ? 'soft' : 'ghost'"
            size="sm"
            icon="i-hugeicons-crop"
            class="ml-auto self-center"
            :label="`Queued (${shotQueue.items.value.length})`"
            :aria-pressed="queueShown && page === 'files'"
            data-testid="shot-queue-open"
            @click="toggleQueue"
          />
          <!-- Review only: what the card below shows, as a compact switch beside Refresh. -->
          <SegmentedControl
            v-if="page === 'files'"
            v-model="view"
            :items="VIEWS"
            label="Show"
            :class="['self-center', !shotQueue.items.value.length && 'ml-auto']"
            data-testid="review-view-tabs"
          />
          <UTooltip text="Refresh">
            <UButton
              color="neutral"
              variant="ghost"
              size="sm"
              icon="i-hugeicons-refresh"
              :class="['self-center', page !== 'files' && !shotQueue.items.value.length && 'ml-auto']"
              aria-label="Refresh"
              :disabled="refreshing"
              :aria-busy="refreshing"
              :ui="{ leadingIcon: refreshing ? 'animate-spin' : '' }"
              data-testid="review-refresh"
              @click="refresh()"
            />
          </UTooltip>
        </nav>
        <ReviewConversation
          v-if="page === 'conversation'"
          :project-id="projectId"
          :change="change"
          :talk="talk"
          :preview="preview"
        />
        <div v-else class="flex min-h-0 flex-1 flex-col" data-testid="review-files">
          <div
            v-show="view === 'preview'"
            class="relative flex min-h-0 flex-1 flex-col"
            data-testid="review-preview"
          >
            <USplitter
              :items="previewSplit"
              auto-save-id="review-shot-queue"
              class="min-h-0 flex-1"
              :ui="{ handle: 'bg-default flex items-center justify-center' }"
            >
              <template #resize-handle>
                <div
                  class="bg-accented group-hover:bg-inverted/70 group-data-[resize-handle-state=drag]:bg-inverted h-8 w-1 rounded-full transition-colors"
                  aria-hidden="true"
                />
              </template>
              <template #frames>
                <div class="relative flex h-full min-h-0 w-full flex-col">
                <ShotPicker
                  v-if="change?.open"
                  :project-id="projectId"
                  :number="number"
                  :picking="picking"
                  :picked="pickedArea"
              :bridge="frame"
                  @cancel="picking = null"
                  @done="pickedArea = null"
                />
                <BrowserFrame
                  :key="`${projectId}:${number}`"
                  ref="frame"
                  v-model:collapsed="collapsed"
                  v-model:picking="picking"
                  :pickable="!!change?.open"
                  :frames="frames"
                  :pins="pins"
                  @pick="pickedArea = $event"
                  @pin="openPin"
                  class="min-h-0 flex-1"
                >
                  <template #placeholder="{ frame }">
                    <UEmpty
                      v-if="frame.key === 'live'"
                      variant="naked"
                      icon="i-hugeicons-globe-02"
                      title="No live site found for this project."
                      class="m-auto"
                      data-testid="review-live-missing"
                    />
                    <UEmpty
                      v-else-if="previewError"
                      variant="naked"
                      icon="i-hugeicons-alert-circle"
                      title="The preview could not be loaded."
                      :description="previewError"
                      class="m-auto"
                      role="alert"
                      data-testid="review-preview-error"
                    >
                      <template #actions>
                        <UButton
                          color="neutral"
                          variant="outline"
                          size="sm"
                          label="Try again"
                          data-testid="review-preview-retry"
                          @click="reloadPreview()"
                        />
                      </template>
                    </UEmpty>
                    <UEmpty
                      v-else-if="preview?.state === 'deploying' || (!preview && previewLoading)"
                      variant="naked"
                      :title="preview ? 'Deploying preview…' : 'Loading preview…'"
                      class="m-auto"
                      data-testid="review-preview-deploying"
                    >
                      <template #leading>
                        <UIcon name="i-hugeicons-loading-03" class="text-muted size-5 animate-spin" role="status" />
                      </template>
                    </UEmpty>
                    <UEmpty
                      v-else-if="preview?.state === 'failed'"
                      variant="naked"
                      icon="i-hugeicons-alert-02"
                      title="The preview deploy failed."
                      class="m-auto"
                      data-testid="review-preview-failed"
                    >
                      <template v-if="checksUrl" #actions>
                        <UButton
                          color="neutral"
                          variant="outline"
                          size="sm"
                          label="See the checks on GitHub"
                          trailing-icon="i-hugeicons-link-square-02"
                          :to="checksUrl"
                          target="_blank"
                          rel="noopener noreferrer"
                          data-testid="review-preview-checks"
                        />
                      </template>
                    </UEmpty>
                    <UEmpty
                      v-else-if="preview?.state === 'none'"
                      variant="naked"
                      icon="i-hugeicons-computer-video"
                      title="This site doesn't publish previews for changes."
                      description="See What changed."
                      class="m-auto"
                      data-testid="review-preview-none"
                    >
                      <template #actions>
                        <UButton
                          color="neutral"
                          variant="outline"
                          size="sm"
                          label="What changed"
                          data-testid="review-preview-to-changes"
                          @click="view = 'changes'"
                        />
                      </template>
                    </UEmpty>
                  </template>
                </BrowserFrame>
                </div>
              </template>
              <template #queue>
                <ShotQueue
                  v-if="change"
                  :project-id="projectId"
                  :number="number"
                  :head-sha="change.headSha"
                  :open="change.open"
                  @navigate="revisitShot"
                  @close="queueShown = false"
                />
              </template>
            </USplitter>
          </div>
          <div v-show="view === 'changes'" class="flex min-h-0 flex-1 flex-col" data-testid="review-changes">
            <UEmpty
              v-if="changesOpened && store.diff && store.diff.files.length === 0"
              variant="naked"
              icon="i-hugeicons-file-validation"
              title="No file changes in this change."
            />
            <USplitter
              v-else-if="changesOpened && store.diff"
              :items="SPLIT"
              auto-save-id="review-files-sidebar"
              class="min-h-0 flex-1"
              :ui="{ handle: 'bg-default flex items-center justify-center' }"
            >
              <template #resize-handle>
                <div
                  class="bg-accented group-hover:bg-inverted/70 group-data-[resize-handle-state=drag]:bg-inverted h-8 w-1 rounded-full transition-colors"
                  aria-hidden="true"
                />
              </template>
              <template #tree>
                <aside class="flex h-full w-full flex-col overflow-hidden px-1 pt-1">
                  <ChangedFilesTree fill :files="store.diff.files" @select="reveal" />
                </aside>
              </template>
              <template #diffs>
                <div class="h-full min-h-0 w-full overflow-y-auto">
                  <div ref="diffs" class="flex flex-col gap-3 p-3">
                    <section
                      v-for="file in store.diff.files"
                      :key="file.path"
                      :data-path="file.path"
                      class="flex scroll-mt-3 flex-col gap-1.5"
                    >
                      <template v-if="file.binary">
                        <div class="text-default flex items-center justify-between gap-2 font-mono text-xs">
                          <span class="truncate">{{ file.path }}</span>
                        </div>
                        <p class="text-muted text-xs">Binary file changed.</p>
                      </template>
                      <DiffView v-else :diff="file.meta" />
                    </section>
                  </div>
                </div>
              </template>
            </USplitter>
          </div>
        </div>
      </div>
    </template>
  </div>
</template>
