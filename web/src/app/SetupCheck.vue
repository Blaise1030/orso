<script setup lang="ts">
// First-run setup, in three short steps: pick an assistant, add the site
// builder, then optionally connect GitHub. The wizard keeps the component name
// (and the `continue` event) used by App.vue, but replaces the old single card.
//
// Copy rules: never show "agent", "CLI", "ACP", "SDK", "npx", "PATH" or
// "runtime" to the user. Keep the product words: assistant, site, download.
import { computed, nextTick, onBeforeUnmount, onMounted, provide, ref, watch } from "vue";
import UAvatar from "@nuxt/ui/components/Avatar.vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCard from "@nuxt/ui/components/Card.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UPageHeader from "@nuxt/ui/components/PageHeader.vue";
import URadioGroup from "@nuxt/ui/components/RadioGroup.vue";
import UProgress from "@nuxt/ui/components/Progress.vue";
import { useDaemon } from "@/core/daemon";
import { ApiError } from "@/core/api";
import type { RuntimePhase, RuntimeStatus, SetupProvider, SetupStatus } from "@/core/types";
import { errorMessage } from "@orso/utils";
import BearMark from "@/app/BearMark.vue";
import { ProviderIcon } from "@/modules/chat";
import { PROVIDER_NAMES, deriveRow, type AssistantRow, type RowTone, formatDownloadSize, sourceLabel, CliGuide, toastSetupCheckFailed, useAssistantStore, installGuide, siteBuilderCard } from "@/modules/assistant";
import { GhGuide, useGithubStore, GH_COMMANDS } from "@/modules/github";
import { SettingsRow } from "@/modules/settings";
import { onboardingStartStep } from "@/app/setup";
import {
  freshHidesGithubUser,
  freshProvider,
  freshSetup,
  freshStatus,
  markRan,
} from "@/app/freshSetup";
import SetupTerminal from "@/app/SetupTerminal.vue";
import { COMMAND_RUNNER } from "@/components/commandRunner";

/** `initial`: a status the caller already fetched; without it the check fetches its own. */
const props = defineProps<{ initial?: SetupStatus }>();
const emit = defineEmits<{ continue: [] }>();

const daemon = useDaemon();
const gh = useGithubStore();
const assistant = useAssistantStore();

type Step = 1 | 2 | 3;

const STEPS: readonly { n: Step; label: string }[] = [
  { n: 1, label: "Assistant" },
  { n: 2, label: "Site builder" },
  { n: 3, label: "GitHub" },
];

/** Step titles: a page header without its default rule and padding. */
const HEADER_UI = {
  root: "border-none py-0",
  title: "font-semibold tracking-tight text-balance",
  description: "mt-2 max-w-xl text-base",
};

/** The square tile behind a provider or package icon. */
const AVATAR_UI = { root: "bg-background rounded-lg border border-default", icon: "text-default size-5" };

function toneColor(tone: RowTone): "success" | "warning" | "error" | "neutral" {
  if (tone === "success") return "success";
  if (tone === "warning") return "warning";
  if (tone === "destructive") return "error";
  return "neutral";
}

function toneIcon(tone: RowTone): string | undefined {
  if (tone === "success") return "i-hugeicons-checkmark-circle-02";
  if (tone === "destructive") return "i-hugeicons-alert-circle";
  return undefined;
}

/** The card list order; OpenCode is the recommendation and the default. */
const CARD_ORDER = ["opencode", "claude", "codex", "cursor"] as const;

const EMPTY_RUNTIME: RuntimeStatus = {
  phase: "notDownloaded",
  version: null,
  source: null,
  progress: null,
  message: null,
};

const step = ref<Step>(1);
const selectedId = ref("opencode");
const status = ref<SetupStatus | null>(props.initial ?? null);
/** The status as onboarding shows it (dev fresh setup pretends nothing is done). */
const view = computed(() => freshStatus(status.value));
const checking = ref(false);
const failed = ref(false);

/** The GitHub tools and account stay the user's; the assistant is set up here. */
async function recheck() {
  checking.value = true;
  try {
    const [next] = await Promise.all([daemon.api.setupStatus(), assistant.load()]);
    status.value = next;
    failed.value = false;
  } catch {
    failed.value = true;
    toastSetupCheckFailed(() => void recheck());
  } finally {
    checking.value = false;
  }
}

/** Always show four cards; a daemon that does not report one still lets the user try. */
function cardFor(id: string): AssistantRow {
  const provider = assistant.providers.find((p) => p.id === id);
  if (provider) return deriveRow(freshProvider(provider));
  const fallback: SetupProvider = {
    id,
    name: PROVIDER_NAMES[id] ?? id,
    available: false,
    runtime: EMPTY_RUNTIME,
    installed: false,
    signedIn: null,
    chatReady: false,
    freeModels: id === "opencode",
    reason: null,
  };
  return deriveRow(fallback);
}

const cards = computed<AssistantRow[]>(() => CARD_ORDER.map(cardFor));

/** If OpenCode is not reported, the first card acts as the selection. */
const selectedRow = computed<AssistantRow | null>(() => {
  const card = cards.value.find((row) => row.id === selectedId.value);
  if (card) return card;
  const provider = assistant.providers.find((p) => p.id === selectedId.value);
  if (provider) return deriveRow(freshProvider(provider));
  return cards.value[0] ?? null;
});

/** Radio items; `row` feeds the custom label and description slots. */
const cardItems = computed(() => cards.value.map((row) => ({ value: row.id, row })));
const selectedCardId = computed(() =>
  cards.value.some((r) => r.id === selectedRow.value?.id) ? selectedRow.value?.id : undefined,
);

/**
 * The selected assistant's install guide shows until it can chat (and, for
 * OpenCode, until Console sign-in is done). Opening it in the store starts the
 * status polling, so the steps tick off once the user has run the commands.
 */
const guideRow = computed<AssistantRow | null>(() => {
  if (step.value !== 1 || !selectedRow.value) return null;
  const row = selectedRow.value;
  if (row.chatReady && !row.signInRequired) return null;
  return row;
});

watch(
  () => guideRow.value?.id ?? null,
  (next, previous) => {
    if (previous) assistant.closeGuide(previous);
    if (next) assistant.openGuide(next);
  },
  { immediate: true },
);
onBeforeUnmount(() => {
  if (guideRow.value) assistant.closeGuide(guideRow.value.id);
});

/** "Not installed" at the end of a card's first line, until the user installs it. */
function notInstalled(row: AssistantRow): boolean {
  return row.action === "setup" && row.phase !== "ready";
}

/** Whether a card has a status/version line; without one it adds no empty row. */
function hasDetails(row: AssistantRow): boolean {
  if (row.status) return true;
  return row.phase === "ready" && row.version != null;
}

/** Picking an assistant only shows its guide; a command runs only from its Run button. */
function select(id: string) {
  selectedId.value = id;
}

// The built-in terminal (steps 1 and 3): only a guide's "Run" button feeds
// it, so the user watches the step they chose happen here.
const terminal = ref<InstanceType<typeof SetupTerminal> | null>(null);
const terminalLabel = ref<string | null>(null);

/** The friendly line for a command, e.g. "Installing OpenCode". */
function labelFor(cmd: string): string | null {
  if (cmd === GH_COMMANDS.install) return "Installing the GitHub tools";
  if (cmd === GH_COMMANDS.signIn) return "Signing in to GitHub";
  for (const id of CARD_ORDER) {
    const guide = installGuide(id);
    const name = PROVIDER_NAMES[id] ?? id;
    if (guide?.install === cmd) return `Installing ${name}`;
    if (guide?.signIn === cmd) return `Signing in to ${name}`;
  }
  return null;
}

function runCommand(cmd: string) {
  terminalLabel.value = labelFor(cmd);
  terminal.value?.run(cmd);
}

provide(COMMAND_RUNNER, runCommand);

/** A command finished: check what changed. The next command waits for its own Run button. */
async function onTerminalExit(cmd: string, code: number | null) {
  if (code !== 0) return;
  markRan(cmd);
  await recheck();
  if (step.value === 3) await gh.loadSetup().catch(() => {});
}

/** The terminal's run state and status line, shown in the form's footer. */
const terminalState = ref<"idle" | "running" | "done" | "failed">("idle");
const terminalStatus = ref<string | null>(null);

function onTerminalStatus(state: typeof terminalState.value, text: string | null) {
  terminalState.value = state;
  terminalStatus.value = text;
}

// The form is one continuous scroll (Typeform-style): every step reached so far
// stays on the page, the active one scrolls into view, and scrolling back up to
// an earlier step makes it the active one again.
const furthest = ref<Step>(1);
watch(step, (n) => {
  if (n > furthest.value) furthest.value = n;
});

const sections = new Map<Step, HTMLElement>();
let autoScrolling: ReturnType<typeof setTimeout> | null = null;

function sectionRef(n: Step) {
  return (el: unknown) => {
    if (el instanceof HTMLElement) {
      sections.set(n, el);
      observer?.observe(el);
    } else {
      sections.delete(n);
    }
  };
}

function scrollToStep(n: Step) {
  const el = sections.get(n);
  if (!el) return;
  if (autoScrolling) clearTimeout(autoScrolling);
  autoScrolling = setTimeout(() => (autoScrolling = null), 700);
  el.scrollIntoView?.({ behavior: "smooth", block: "start" });
}

watch(step, (n) => void nextTick(() => scrollToStep(n)), { flush: "post" });

const observer =
  typeof IntersectionObserver === "undefined"
    ? null
    : new IntersectionObserver(
        (entries) => {
          if (autoScrolling) return;
          for (const entry of entries) {
            if (!entry.isIntersecting) continue;
            const n = Number((entry.target as HTMLElement).dataset.step) as Step;
            if (n && n !== step.value && n <= furthest.value) step.value = n;
          }
        },
        { threshold: 0.6 },
      );
onBeforeUnmount(() => observer?.disconnect());

// Step 2: the site builder. One card covers Node and, on a Mac, orso's own git, which starts
// downloading by itself when orso starts: Download starts Node and joins git's download.
const sitePresent = computed(() => assistant.node != null);
const git = computed<RuntimeStatus | null>(() => assistant.snapshot?.git ?? null);

/**
 * What the card shows for git after it asked the daemon itself, until git's own events say
 * otherwise: "downloading" once the daemon took (or was already running) the download, or the
 * error when the request itself failed. `from` is git's phase when the request went out.
 */
const gitStarted = ref<{ from: RuntimePhase; patch: Partial<RuntimeStatus> } | null>(null);
/**
 * Whether this card asked for git's current download. Only then may its Cancel stop git: the
 * download orso starts by itself at launch is left alone, since the rest of orso waits for it.
 */
const gitStartedHere = ref(false);
watch(
  () => git.value?.phase,
  (phase) => {
    if (gitStarted.value && phase !== gitStarted.value.from) gitStarted.value = null;
    if (!gitStarted.value && phase !== "downloading" && phase !== "finishing") gitStartedHere.value = false;
  },
);
const gitShown = computed<RuntimeStatus | null>(() => {
  const started = gitStarted.value;
  if (!git.value || !started || git.value.phase !== started.from) return git.value;
  return { ...git.value, ...started.patch };
});

/** The parts seen missing while the card is open: they make up its progress bar. */
const counted = ref<("node" | "git")[]>([]);
watch(
  [() => assistant.node, gitShown],
  ([node, gitNow]) => {
    for (const [id, runtime] of [["node", node], ["git", gitNow]] as const) {
      if (!runtime || counted.value.includes(id)) continue;
      if (runtime.phase !== "ready" && runtime.phase !== "updateAvailable") counted.value = [...counted.value, id];
    }
  },
  { immediate: true },
);

const site = computed(() => siteBuilderCard(assistant.node, gitShown.value, counted.value));
const siteReady = computed(
  () => !sitePresent.value || site.value.phase === "ready" || site.value.phase === "updateAvailable",
);

const busy = (phase: RuntimePhase | undefined) => phase === "downloading" || phase === "finishing";
/** Something Cancel may stop: Node, or a git download this card started. */
const cancellable = computed(
  () => busy(assistant.node?.phase) || (gitStartedHere.value && busy(gitShown.value?.phase)),
);

const siteLabel = computed(() => {
  switch (site.value.phase) {
    case "downloading":
      return cancellable.value ? "Cancel" : "Downloading…";
    case "finishing":
      return "Setting up…";
    case "downloadError":
      return "Retry";
    case "ready":
    case "updateAvailable":
      return "Continue";
    default:
      return "Download";
  }
});

const siteDisabled = computed(
  () => site.value.phase === "finishing" || (site.value.phase === "downloading" && !cancellable.value),
);

/** Cancel and retry are the secondary look; download and continue are primary. */
const siteSecondary = computed(
  () => site.value.phase === "downloading" || site.value.phase === "downloadError",
);

const siteIcon = computed(() => {
  switch (site.value.phase) {
    case "notDownloaded":
    case "updateAvailable":
      return "i-hugeicons-download-01";
    case "downloading":
      return cancellable.value ? "i-hugeicons-cancel-01" : undefined;
    case "downloadError":
      return "i-hugeicons-arrow-turn-backward";
    default:
      return undefined;
  }
});

/**
 * Ask the daemon for git directly: the store would read its `Busy` answer (git's startup
 * download is already running) as a failed download, and here it means the card has joined it.
 */
async function startGit(kind: "download" | "retry") {
  const from = git.value?.phase ?? "notDownloaded";
  gitStarted.value = { from, patch: { phase: "downloading", progress: 0, message: null } };
  gitStartedHere.value = true;
  try {
    const result =
      kind === "retry" ? await daemon.api.retryRuntime("git") : await daemon.api.downloadRuntime("git");
    // The reply is git's final state; it counts when no event has said otherwise yet.
    if (gitStarted.value?.from === from && typeof result?.phase === "string") {
      gitStarted.value = { from, patch: result };
    }
  } catch (e) {
    if (e instanceof ApiError && e.status === 409) return;
    if (gitStarted.value?.from === from) {
      gitStarted.value = { from, patch: { phase: "downloadError", progress: null, message: errorMessage(e) } };
    }
  }
}

/** Start (or retry) whatever is still missing; a part already downloading or ready is left alone. */
function fetchMissing() {
  const node = assistant.node;
  if (node?.phase === "notDownloaded") void assistant.download("node");
  else if (node?.phase === "downloadError") void assistant.retry("node");
  const gitPhase = gitShown.value?.phase;
  if (gitPhase === "notDownloaded") void startGit("download");
  else if (gitPhase === "downloadError") void startGit("retry");
}

function cancelSite() {
  if (busy(assistant.node?.phase)) void assistant.cancel("node");
  if (gitStartedHere.value && busy(gitShown.value?.phase)) {
    gitStarted.value = null;
    gitStartedHere.value = false;
    void assistant.cancel("git");
  }
}

function startSite() {
  switch (site.value.phase) {
    case "notDownloaded":
    case "downloadError":
      fetchMissing();
      break;
    case "downloading":
      cancelSite();
      break;
    case "ready":
    case "updateAvailable":
      step.value = 3;
      break;
    default:
      break;
  }
}

// Step 3: GitHub.
const githubSignedIn = computed(
  () => (gh.user != null && !freshHidesGithubUser()) || view.value?.githubSignedIn === true,
);

/** The GitHub tools row; the GitHub guide says how to get them. orso brings its own git. */
const tools = computed(() => [
  {
    id: "tools",
    testId: "onboarding-github-tools",
    icon: "i-hugeicons-git-pull-request",
    title: "GitHub tools",
    description: "Connects your sites to GitHub.",
    ready: view.value?.gh === true,
  },
]);

// The GitHub guide re-checks through the GitHub store; its newer status feeds the rows here.
watch(
  () => gh.setup,
  (next) => {
    if (next) status.value = next;
  },
);

// A finished in-app sign-in changes what the daemon reports.
watch(
  () => gh.user,
  (user) => {
    if (user) void recheck();
  },
);

/** Prefer the live assistant snapshot; fall back to the status the shell already fetched. */
function resolveSiteReady(): boolean {
  const node = assistant.node ?? view.value?.node ?? null;
  if (node == null) {
    // No status yet: stay put. Status without node: older daemon, site builder not required.
    return status.value != null;
  }
  // Without the runtime snapshot (not loaded yet, or it failed), the status says whether git can run.
  const gitOk = assistant.snapshot ? assistant.gitReady : view.value?.git !== false;
  return (node.phase === "ready" || node.phase === "updateAvailable") && gitOk;
}

/** Skip finished steps so a Connected assistant does not reopen on step 1. */
function syncStartStep() {
  const chatReady =
    cards.value.some((row) => row.chatReady) ||
    view.value?.providers.some((provider) => provider.chatReady) === true;
  const target = onboardingStartStep({ chatReady, siteReady: resolveSiteReady() });
  if (target > step.value) step.value = target;
  if (chatReady) {
    const ready =
      cards.value.find((row) => row.chatReady) ??
      view.value?.providers.find((provider) => provider.chatReady);
    if (ready) selectedId.value = ready.id;
  }
}

watch([() => assistant.providers, () => assistant.node, () => assistant.gitReady, status], syncStartStep, {
  deep: true,
});

onMounted(() => {
  if (!status.value) {
    void recheck().finally(syncStartStep);
  } else if (!assistant.snapshot) {
    void assistant
      .load()
      .catch(() => {
        // The step falls back to an empty assistant list; Skip setup stays available.
      })
      .finally(syncStartStep);
  } else {
    syncStartStep();
  }
  gh.load().catch(() => {
    // Without GitHub status the account row keeps the manual sign-in hint.
  });
});

const nextLabel = computed(() => {
  if (step.value === 3) return "Start building";
  if (step.value === 1 && selectedRow.value && !selectedRow.value.chatReady) {
    if (selectedRow.value.phase === "downloading") return "Downloading…";
    if (selectedRow.value.phase === "finishing") return "Setting up…";
  }
  return "Continue";
});

const nextDisabled = computed(() => {
  if (step.value === 1) {
    const row = selectedRow.value;
    return !row?.chatReady || row.signInRequired;
  }
  if (step.value === 2) return !siteReady.value;
  return false;
});

function next() {
  if (step.value === 3) {
    emit("continue");
    return;
  }
  if (nextDisabled.value) return;
  step.value = (step.value + 1) as Step;
}

function back() {
  if (step.value > 1) step.value = (step.value - 1) as Step;
}

function goToStep(n: Step) {
  if (n <= furthest.value) step.value = n;
}

function dotLabel(n: Step): string {
  const label = STEPS.find((s) => s.n === n)?.label ?? "";
  if (n === step.value) return `Step ${n} of 3: ${label}`;
  if (n <= furthest.value) return `Go to step ${n}: ${label}`;
  return `Step ${n} of 3: ${label}`;
}
</script>

<template>
  <div
    class="bg-background text-default flex h-screen flex-col lg:flex-row"
    data-testid="setup-check"
  >
    <!-- The form: one continuous scroll of steps -->
    <div class="flex min-h-0 flex-1 flex-col lg:w-1/2 lg:flex-none">
      <header class="flex items-center justify-end gap-3 px-6 pt-5 sm:px-10">
        <UBadge
          v-if="freshSetup"
          color="warning"
          variant="subtle"
          size="sm"
          label="Dev: fresh setup"
          title="Dev build: each step counts as not done until its command succeeds here."
          data-testid="onboarding-fresh-setup"
        />
        <UButton
          color="neutral"
          variant="ghost"
          size="sm"
          label="Skip setup"
          data-testid="onboarding-skip"
          @click="emit('continue')"
        />
      </header>

      <main
        class="min-h-0 flex-1 snap-y snap-proximity overflow-y-auto px-6 sm:px-10"
        data-testid="onboarding-scroll"
      >
        <p
          v-if="!status && !failed"
          class="text-muted flex min-h-full items-center justify-center gap-2 text-sm"
          data-testid="setup-loading"
        >
          <UIcon name="i-hugeicons-loading-03" class="size-3.5 animate-spin" aria-hidden="true" />
          Checking your setup…
        </p>

        <template v-else>
        <!-- 1. Assistant -->
        <section
          :ref="sectionRef(1)"
          data-step="1"
          :data-active="step === 1 ? 'true' : undefined"
          class="mx-auto flex min-h-full max-w-xl snap-start flex-col justify-center gap-8 py-16 transition-opacity duration-300 motion-reduce:transition-none"
          :class="step === 1 ? '' : 'cursor-pointer opacity-40'"
          data-testid="onboarding-step-assistant"
          @click="step !== 1 && goToStep(1)"
        >
          <UPageHeader
            title="Set up your assistant."
            description="Pick the assistant that makes changes to your site, then set it up in Terminal. OpenCode is free to start; the others use the account you already have."
            :ui="HEADER_UI"
          />

          <div class="flex flex-col gap-4">
            <URadioGroup
              :model-value="selectedCardId"
              :items="cardItems"
              variant="card"
              indicator="start"
              aria-label="Assistant"
              class="w-full"
              :ui="{ fieldset: 'gap-2', item: 'w-full items-start', wrapper: 'min-w-0 flex-1' }"
              @update:model-value="(id) => select(String(id))"
            >
              <template #label="{ item }">
                <span
                  class="flex flex-wrap items-center gap-2"
                  :data-testid="`onboarding-provider-${item.row.id}`"
                  :data-selected="selectedRow?.id === item.row.id ? 'true' : undefined"
                  :data-phase="item.row.phase"
                >
                  <ProviderIcon :provider="item.row.id" class="size-4" />
                  <span class="text-highlighted font-medium">{{ item.row.name }}</span>
                  <UBadge
                    v-if="item.row.recommended"
                    color="neutral"
                    variant="subtle"
                    size="sm"
                    class="rounded-full"
                    label="Recommended"
                  />
                  <span
                    v-if="notInstalled(item.row)"
                    class="text-muted ms-auto text-xs font-normal"
                    :data-testid="`onboarding-not-installed-${item.row.id}`"
                  >
                    Not installed
                  </span>
                </span>
              </template>
              <template #description="{ item }">
                <span class="flex flex-col gap-1">
                  <span>{{ item.row.description }}</span>
                  <span v-if="hasDetails(item.row)" class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs">
                    <UBadge
                      v-if="item.row.status"
                      :color="toneColor(item.row.tone)"
                      variant="soft"
                      size="sm"
                      :icon="toneIcon(item.row.tone)"
                      :label="item.row.status"
                      :data-testid="`onboarding-status-${item.row.id}`"
                    />
                    <span
                      v-if="item.row.phase === 'ready' && item.row.version"
                      :data-testid="`onboarding-version-${item.row.id}`"
                    >
                      Version {{ item.row.version }}<template v-if="sourceLabel(item.row.source)">
                        · {{ sourceLabel(item.row.source) }}</template
                      >
                    </span>
                  </span>
                  <!--
                    The selected assistant's install guide opens inside its card. Clicks and
                    keys stop here so its buttons don't also select the card.
                  -->
                  <span
                    v-if="guideRow && guideRow.id === item.row.id"
                    class="mt-3 block cursor-auto"
                    @click.stop
                    @keydown.stop
                  >
                    <CliGuide embedded :row="guideRow" :checking="checking" @recheck="recheck" />
                  </span>
                </span>
              </template>
            </URadioGroup>
          </div>

        </section>

        <!-- 2. Site builder -->
        <section
          v-if="furthest >= 2"
          :ref="sectionRef(2)"
          data-step="2"
          :data-active="step === 2 ? 'true' : undefined"
          class="mx-auto flex min-h-full max-w-xl snap-start flex-col justify-center gap-8 py-16 transition-opacity duration-300 motion-reduce:transition-none"
          :class="step === 2 ? '' : 'cursor-pointer opacity-40'"
          data-testid="onboarding-step-site"
          @click="step !== 2 && goToStep(2)"
        >
          <UPageHeader
            title="Add the site builder."
            description="orso uses this to install packages and preview your site. It is downloaded once."
            :ui="HEADER_UI"
          />

          <UCard
            variant="outline"
            :ui="{ root: 'rounded-xl', body: 'flex flex-col gap-3 p-4 sm:p-5' }"
            data-testid="onboarding-site"
          >
            <div class="flex items-start gap-3">
              <UAvatar size="lg" icon="i-hugeicons-package" :ui="AVATAR_UI" />

              <div class="flex min-w-0 flex-1 flex-col gap-0.5">
                <div class="flex flex-wrap items-center gap-2">
                  <span class="text-highlighted font-medium">Site builder</span>
                  <UBadge
                    v-if="siteReady && sitePresent"
                    color="success"
                    variant="subtle"
                    size="sm"
                    label="Ready"
                    data-testid="onboarding-site-ready"
                  />
                </div>
                <p class="text-muted text-sm">Lets orso build and preview your site.</p>
                <p
                  v-if="formatDownloadSize(site.downloadBytes)"
                  class="text-muted text-xs"
                  data-testid="onboarding-site-size"
                >
                  {{ formatDownloadSize(site.downloadBytes) }}
                </p>
                <p
                  v-if="
                    (site.phase === 'ready' || site.phase === 'updateAvailable') && site.version
                  "
                  class="text-muted text-xs"
                  data-testid="onboarding-site-version"
                >
                  Version {{ site.version }}<template v-if="sourceLabel(site.source)">
                    · {{ sourceLabel(site.source) }}</template
                  >
                </p>
              </div>

              <UButton
                v-if="sitePresent"
                :color="siteSecondary ? 'neutral' : 'primary'"
                :variant="siteSecondary ? 'outline' : 'solid'"
                :icon="siteIcon"
                :label="siteLabel"
                :disabled="siteDisabled"
                data-testid="onboarding-site-primary"
                @click="startSite"
              />
            </div>

            <p
              v-if="sitePresent && site.phase === 'downloadError'"
              class="text-error text-sm"
              role="alert"
              data-testid="onboarding-site-error"
            >
              The download didn't finish{{ site.message ? `: ${site.message}` : "." }}
            </p>

            <div
              v-if="sitePresent && (site.phase === 'downloading' || site.phase === 'finishing')"
              class="flex items-center gap-3"
              data-testid="onboarding-site-progress"
            >
              <UProgress
                :model-value="site.progress ?? 0"
                size="sm"
                :get-value-label="() => `Downloading the site builder: ${site.progress ?? 0}%`"
                class="max-w-72"
              />
              <span class="text-muted text-xs tabular-nums">
                {{ site.progress ?? 0 }}%
              </span>
            </div>

            <p v-if="!sitePresent" class="text-muted text-sm">
              This version of orso doesn't need a separate download.
            </p>
          </UCard>
        </section>

        <!-- 3. GitHub (optional) -->
        <section
          v-if="furthest >= 3"
          :ref="sectionRef(3)"
          data-step="3"
          :data-active="step === 3 ? 'true' : undefined"
          class="mx-auto flex min-h-full max-w-xl snap-start flex-col justify-center gap-8 py-16 transition-opacity duration-300 motion-reduce:transition-none"
          :class="step === 3 ? '' : 'cursor-pointer opacity-40'"
          data-testid="onboarding-step-github"
          @click="step !== 3 && goToStep(3)"
        >
          <UPageHeader
            title="Connect GitHub."
            description="Share previews and publish when you are ready. You can do this later."
            :ui="HEADER_UI"
          />

          <UCard
            variant="outline"
            :ui="{ root: 'overflow-hidden rounded-xl', body: 'divide-y divide-default p-0 sm:p-0' }"
          >
            <SettingsRow
              v-for="tool in tools"
              :key="tool.id"
              :icon="tool.icon"
              :description="tool.description"
              :data-testid="tool.testId"
            >
              <template #title>
                <UIcon
                  :name="tool.ready ? 'i-hugeicons-checkmark-circle-02' : 'i-hugeicons-alert-circle'"
                  :class="tool.ready ? 'text-success' : 'text-muted'"
                  class="size-3.5"
                  aria-hidden="true"
                />
                {{ tool.title }}
              </template>
              <template #actions>
                <UBadge
                  color="neutral"
                  :variant="tool.ready ? 'subtle' : 'outline'"
                  :label="tool.ready ? 'Ready' : 'Optional'"
                />
              </template>
            </SettingsRow>

            <SettingsRow
              icon="i-hugeicons-user-circle"
              align="start"
              data-testid="onboarding-github-account"
            >
              <template #title>
                <UIcon
                  :name="githubSignedIn ? 'i-hugeicons-checkmark-circle-02' : 'i-hugeicons-alert-circle'"
                  :class="githubSignedIn ? 'text-success' : 'text-muted'"
                  class="size-3.5"
                  aria-hidden="true"
                />
                GitHub account
              </template>
              <template #description>
                <template v-if="githubSignedIn">
                  <template v-if="gh.user">Signed in as {{ gh.user.login }}. </template>
                  <template v-else>You're signed in to GitHub. </template>
                  Share previews and publish when you are ready.
                </template>
                <template v-else>Sign in so orso can open your sites and share your changes.</template>
              </template>

              <template #actions>
                <UBadge
                  color="neutral"
                  :variant="githubSignedIn ? 'subtle' : 'outline'"
                  :label="githubSignedIn ? 'Ready' : 'Optional'"
                />
              </template>
            </SettingsRow>
          </UCard>

          <GhGuide v-if="!githubSignedIn || tools.some((tool) => !tool.ready)" />

          <div class="flex flex-wrap items-center justify-between gap-2">
            <UButton
              color="neutral"
              variant="ghost"
              label="Skip for now"
              data-testid="onboarding-github-skip"
              @click="emit('continue')"
            />
            <UButton
              color="neutral"
              variant="ghost"
              size="sm"
              icon="i-hugeicons-refresh"
              loading-icon="i-hugeicons-refresh"
              label="Recheck"
              :loading="checking"
              :disabled="checking"
              data-testid="setup-recheck"
              @click="recheck"
            />
          </div>
        </section>
        </template>
      </main>

      <footer
        class="grid grid-cols-[1fr_auto_1fr] items-center gap-4 px-6 py-4 sm:px-10"
      >
        <div class="flex min-w-0 items-center gap-2 text-sm" aria-live="polite">
          <template v-if="terminalStatus">
            <UIcon
              v-if="terminalState === 'running'"
              name="i-hugeicons-loading-03"
              class="text-muted size-4 shrink-0 animate-spin"
              aria-hidden="true"
            />
            <UIcon
              v-else-if="terminalState === 'done'"
              name="i-hugeicons-checkmark-circle-02"
              class="text-success size-4 shrink-0"
              aria-hidden="true"
            />
            <UIcon
              v-else
              name="i-hugeicons-alert-circle"
              class="text-warning size-4 shrink-0"
              aria-hidden="true"
            />
            <span class="truncate" data-testid="onboarding-terminal-status">{{ terminalStatus }}</span>
          </template>
          <BearMark v-else class="text-muted size-5" />
        </div>

        <div class="flex items-center justify-center gap-2" aria-label="Setup steps">
          <UButton
            v-for="item in STEPS"
            :key="item.n"
            :color="item.n === step ? 'primary' : 'neutral'"
            variant="solid"
            class="h-2.5 rounded-full p-0 transition-colors disabled:cursor-default disabled:opacity-100 motion-reduce:transition-none"
            :class="[
              item.n === step ? 'bg-primary w-5' : 'w-2.5',
              item.n < step ? 'bg-inverted/40 hover:bg-inverted' : '',
              item.n > step ? 'bg-inverted/15 disabled:bg-inverted/15' : '',
            ]"
            :aria-label="dotLabel(item.n)"
            :aria-current="item.n === step ? 'step' : undefined"
            :disabled="item.n > furthest"
            :data-testid="`onboarding-dot-${item.n}`"
            @click="goToStep(item.n)"
          />
        </div>

        <div class="flex items-center justify-end gap-2">
          <UButton
            color="neutral"
            variant="ghost"
            label="Back"
            :disabled="step === 1"
            data-testid="onboarding-back"
            @click="back"
          />
          <UButton
            :label="nextLabel"
            :disabled="nextDisabled"
            data-testid="onboarding-next"
            @click="next"
          />
        </div>
      </footer>
    </div>

    <!-- The whole right side is the terminal; each step's command runs here. -->
    <div class="h-[40vh] shrink-0 p-3 pt-0 lg:h-auto lg:w-1/2 lg:p-4 lg:ps-0">
      <SetupTerminal
        ref="terminal"
        :label="terminalLabel"
        class="h-full overflow-hidden rounded-lg shadow-[inset_0_1px_2px_rgb(0_0_0/0.12)] ring-1 ring-black/10 dark:shadow-[inset_0_1px_3px_rgb(0_0_0/0.35)] dark:ring-white/10"
        @exit="onTerminalExit"
        @status="onTerminalStatus"
      />
    </div>

  </div>
</template>
