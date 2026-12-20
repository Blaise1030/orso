<script setup lang="ts">
// First-run setup, one step at a time in two columns: sign in to GitHub, add the site builder, set up
// an assistant, then (with no projects yet) start a first site. The wizard keeps the component name
// (and the `continue` event) used by App.vue, but replaces the old single card.
//
// Copy rules: never show "agent", "CLI", "ACP", "SDK", "npx", "PATH" or
// "runtime" to the user. Keep the product words: assistant, site, download.
import { computed, onBeforeUnmount, onMounted, provide, ref, watch } from "vue";
import UAvatar from "@nuxt/ui/components/Avatar.vue";
import UBadge from "@nuxt/ui/components/Badge.vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCard from "@nuxt/ui/components/Card.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import URadioGroup from "@nuxt/ui/components/RadioGroup.vue";
import UProgress from "@nuxt/ui/components/Progress.vue";
import USeparator from "@nuxt/ui/components/Separator.vue";
import { errorMessage } from "@orso/utils";
import { useDaemon } from "@/core/daemon";
import { isMacDesktop } from "@/lib/desktop";
import { toast } from "@/lib/toast";
import type { RuntimePhase, RuntimeStatus, SetupProvider, SetupStatus } from "@/core/types";
import BearMark from "@/app/BearMark.vue";
import { ProviderIcon } from "@/modules/chat";
import { PROVIDER_NAMES, deriveRow, type AssistantRow, type RowTone, formatDownloadSize, sourceLabel, CliGuide, toastSetupCheckFailed, useAssistantStore, siteBuilderCard } from "@/modules/assistant";
import { GH_COMMANDS, ReauthNotice, useGithubStore } from "@/modules/github";
import { RepoBrowser, TemplateGallery, useProjectsStore } from "@/modules/projects";
import { useRouter } from "vue-router";
import { projectPath } from "@/router";
import type { Project } from "@/core/types";
import CommandBlock from "@/components/CommandBlock.vue";
import { onboardingStartStep } from "@/app/setup";
import {
  freshHidesGithubUser,
  freshProvider,
  freshSetup,
  freshStatus,
  markRan,
} from "@/app/freshSetup";
import { COMMAND_RUNNER } from "@/components/commandRunner";

/** `initial`: a status the caller already fetched; without it the check fetches its own. */
const props = defineProps<{ initial?: SetupStatus }>();
const emit = defineEmits<{ continue: [] }>();
/** The macOS app draws the traffic lights over the window's top-left corner. */
const macDesktop = isMacDesktop();

const daemon = useDaemon();
const gh = useGithubStore();
const assistant = useAssistantStore();
const projects = useProjectsStore();
const router = useRouter();

type Step = 1 | 2 | 3 | 4;

const ALL_STEPS: readonly { n: Step; label: string }[] = [
  { n: 1, label: "GitHub" },
  { n: 2, label: "Site builder" },
  { n: 3, label: "Assistant" },
  { n: 4, label: "Your first site" },
];

/**
 * "Your first site" shows only for a user with no projects. Decided once, when the list loads, so
 * the project the step itself creates doesn't remove the step while it opens.
 */
const firstSite = ref(false);
watch(
  () => projects.loaded,
  (loaded) => {
    if (loaded) firstSite.value = projects.projects.length === 0;
  },
  { immediate: true },
);
// The shell loads the list on connect; load it here too if that hasn't happened or failed.
if (!projects.loaded && !projects.loading) void projects.load();
const STEPS = computed(() => (firstSite.value ? ALL_STEPS : ALL_STEPS.slice(0, 3)));
const lastStep = computed(() => STEPS.value.length as Step);

/** Step 4: which way the user picked to start. */
const startWith = ref<"template" | "repo" | undefined>(undefined);
/** `iconName`, not `icon`: URadioGroup would draw its own icon for `icon` as well. */
const START_ITEMS = [
  { value: "template", label: "Start from a template", iconName: "i-hugeicons-dashboard-square-add" },
  { value: "repo", label: "Use a GitHub repository", iconName: "i-hugeicons-github" },
];

async function openCreated(project: Project) {
  await router.push(projectPath(project.id));
  emit("continue");
}

/** Skip for now: close on the Projects screen, even when onboarding was reopened from Settings. */
async function skipFirstSite() {
  await router.push("/");
  emit("continue");
}

/** Each step's heading (a muted lead-in, then the question) and the hint above its content. */
const COPY: Record<Step, { lead: string; title: string; hint: string }> = {
  1: { lead: "Welcome to orso.", title: "Sign in to GitHub to get started.", hint: "Your sign-in stays on this Mac." },
  2: { lead: "Next, the site builder.", title: "Add it to build and preview your sites.", hint: "Downloaded once." },
  3: {
    lead: "Set up your assistant.",
    title: "Pick the one that makes changes to your site.",
    hint: "Choose one. OpenCode is free to start; the others use your plan.",
  },
  4: { lead: "Your first site.", title: "How do you want to start?", hint: "Choose one." },
};

const STEP_TESTID: Record<Step, string> = {
  1: "onboarding-step-github",
  2: "onboarding-step-site",
  3: "onboarding-step-assistant",
  4: "onboarding-step-first-site",
};

/**
 * Option cards: a 2-column grid of bordered cards. The real radio stays (visually hidden) for
 * keyboard and screen readers; each card draws its own circle, a filled check once picked.
 */
const CHOICE_UI = {
  fieldset: "grid grid-cols-1 gap-2 sm:grid-cols-2",
  item: "bg-elevated/50 has-data-[state=checked]:border-inverted has-data-[state=checked]:bg-elevated/50",
  wrapper: "flex-row items-center text-start",
  label: "w-full font-normal",
};

/** The step's heading takes focus once it has faded in, so screen readers announce the new step. */
const heading = ref<HTMLElement | null>(null);

/** Characters of the heading (lead-in, then question) typed so far; restarts on each step. */
const typed = ref(Infinity);
let typing: ReturnType<typeof setInterval> | undefined;
function typeHeading() {
  clearInterval(typing);
  const total = COPY[step.value].lead.length + COPY[step.value].title.length;
  if (window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) return void (typed.value = total);
  typed.value = 0;
  typing = setInterval(() => {
    if (++typed.value >= total) clearInterval(typing);
  }, 18);
}
onBeforeUnmount(() => clearInterval(typing));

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

async function recheck() {
  checking.value = true;
  try {
    const [next] = await Promise.all([
      daemon.api.setupStatus(),
      assistant.load(),
      gh.load().catch(() => {
        // Without GitHub status the welcome keeps the sign-in guide.
      }),
    ]);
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
  if (step.value !== 3 || !selectedRow.value) return null;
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

/** Picking an assistant only shows its guide; a command runs only from its Run button. */
function select(id: string) {
  selectedId.value = id;
}

// Commands open the Terminal app (CommandBlock's default). Dev fresh setup can't see their exit
// code, so there a command counts as done once Terminal opens it.
if (freshSetup.value) {
  provide(COMMAND_RUNNER, (cmd) => {
    markRan(cmd);
    void daemon.api.runInTerminal(cmd).catch(() => {});
  });
}

// One step shows at a time; the dots go back to any step reached so far.
const furthest = ref<Step>(1);
watch(step, (n) => {
  if (n > furthest.value) furthest.value = n;
});

// Step 2: the site builder. One card covers Node and, on a Mac, orso's own git, which starts
// downloading by itself when orso starts: Download starts Node and joins git's download.
const sitePresent = computed(() => assistant.node != null);
const git = computed<RuntimeStatus | null>(() => assistant.snapshot?.git ?? null);

/**
 * Whether this card asked for git's current download. Only then may its Cancel stop git: the
 * download orso starts by itself at launch is left alone, since the rest of orso waits for it.
 */
const gitStartedHere = ref(false);
watch(
  () => git.value?.phase,
  (phase) => {
    if (phase !== "downloading" && phase !== "finishing") gitStartedHere.value = false;
  },
);

/** The parts seen missing while the card is open: they make up its progress bar. */
const counted = ref<("node" | "git")[]>([]);
watch(
  [() => assistant.node, git],
  ([node, gitNow]) => {
    for (const [id, runtime] of [["node", node], ["git", gitNow]] as const) {
      if (!runtime || counted.value.includes(id)) continue;
      if (runtime.phase !== "ready" && runtime.phase !== "updateAvailable") counted.value = [...counted.value, id];
    }
  },
  { immediate: true },
);

const site = computed(() => siteBuilderCard(assistant.node, git.value, counted.value));
const siteReady = computed(
  () => !sitePresent.value || site.value.phase === "ready" || site.value.phase === "updateAvailable",
);

const busy = (phase: RuntimePhase | undefined) => phase === "downloading" || phase === "finishing";
/** Something Cancel may stop: Node, or a git download this card started. */
const cancellable = computed(
  () => busy(assistant.node?.phase) || (gitStartedHere.value && busy(git.value?.phase)),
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

/** Start (or retry) whatever is still missing; a part already downloading or ready is left alone. */
function fetchMissing() {
  const node = assistant.node;
  if (node?.phase === "notDownloaded") void assistant.download("node");
  else if (node?.phase === "downloadError") void assistant.retry("node");
  const gitPhase = git.value?.phase;
  if (gitPhase === "notDownloaded" || gitPhase === "downloadError") {
    gitStartedHere.value = true;
    void (gitPhase === "downloadError" ? assistant.retry("git") : assistant.download("git"));
  }
}

function cancelSite() {
  if (busy(assistant.node?.phase)) void assistant.cancel("node");
  if (gitStartedHere.value && busy(git.value?.phase)) {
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
      next();
      break;
    default:
      break;
  }
}

// Step 1: GitHub.
const githubSignedIn = computed(
  () => (gh.user != null && !freshHidesGithubUser()) || view.value?.githubSignedIn === true,
);

/** Back to the welcome's sign-in; a `gh auth login` outside orso still counts as signed in. */
async function signOut() {
  try {
    await gh.signOut();
  } catch (e) {
    toast.error(`Sign-out failed: ${errorMessage(e)}`);
    return;
  }
  // Drop the stale sign-in first, or syncStartStep skips past step 1 mid-recheck.
  if (status.value) status.value = { ...status.value, githubSignedIn: false };
  step.value = 1;
  await recheck();
}

// The GitHub guide re-checks through the GitHub store; its newer status feeds the rows here.
watch(
  () => gh.setup,
  (next) => {
    if (next) status.value = next;
  },
);

// A finished in-app sign-in changes what the daemon reports. Watch the login, not the object:
// recheck reloads the user, which would retrigger this.
watch(
  () => gh.user?.login,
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
  const target = onboardingStartStep({ githubSignedIn: githubSignedIn.value, siteReady: resolveSiteReady() });
  // Only into steps not reached yet, so a user who went back to a step stays there.
  if (target > furthest.value) step.value = target;
  if (chatReady) {
    const ready =
      cards.value.find((row) => row.chatReady) ??
      view.value?.providers.find((provider) => provider.chatReady);
    if (ready) selectedId.value = ready.id;
  }
}

/**
 * Whether the first step to show is known. Until then the loading line shows, so a returning user
 * doesn't see step 1 first and then a fade to their step.
 */
const started = ref(false);
// Type each step's heading as it appears, starting once the loading line gives way to the form.
watch([step, started], () => started.value && typeHeading());
function start() {
  syncStartStep();
  started.value = true;
}

watch([() => assistant.providers, () => assistant.node, () => assistant.gitReady, githubSignedIn, status], syncStartStep, {
  deep: true,
});

onMounted(() => {
  if (!status.value) {
    void recheck().finally(start);
  } else if (!assistant.snapshot) {
    void assistant
      .load()
      .catch(() => {
        // The step falls back to an empty assistant list; Skip setup stays available.
      })
      .finally(start);
  } else {
    start();
  }
  gh.load().catch(() => {
    // Without GitHub status the account row keeps the manual sign-in hint.
  });
});

const nextLabel = computed(() => {
  if (step.value === 3 && selectedRow.value && !selectedRow.value.chatReady) {
    if (selectedRow.value.phase === "downloading") return "Downloading…";
    if (selectedRow.value.phase === "finishing") return "Setting up…";
  }
  return step.value === lastStep.value ? "Start building" : "Continue";
});

const nextDisabled = computed(() => {
  if (step.value === 1) return !githubSignedIn.value;
  if (step.value === 2) return !siteReady.value;
  // Can chat is done, as `setupIncomplete` counts it; OpenCode's Console sign-in stays optional.
  return !selectedRow.value?.chatReady;
});

function next() {
  if (nextDisabled.value) return;
  if (step.value === lastStep.value) {
    emit("continue");
    return;
  }
  step.value = (step.value + 1) as Step;
}

function back() {
  if (step.value > 1) step.value = (step.value - 1) as Step;
}

function goToStep(n: Step) {
  if (n <= furthest.value) step.value = n;
}

function dotLabel(n: Step): string {
  const label = STEPS.value.find((s) => s.n === n)?.label ?? "";
  const total = STEPS.value.length;
  if (n === step.value) return `Step ${n} of ${total}: ${label}`;
  if (n <= furthest.value) return `Go to step ${n}: ${label}`;
  return `Step ${n} of ${total}: ${label}`;
}

// The one-time code is typed on github.com: copying it saves retyping (and typos).
const codeCopied = ref(false);
let codeCopiedTimer: ReturnType<typeof setTimeout> | undefined;
function copyCode(code: string) {
  void navigator.clipboard?.writeText(code).catch(() => {}); // best-effort, as in CommandBlock
  codeCopied.value = true;
  clearTimeout(codeCopiedTimer);
  codeCopiedTimer = setTimeout(() => (codeCopied.value = false), 1500);
}
</script>

<template>
  <div
    class="bg-background text-default flex h-screen flex-col"
    data-testid="setup-check"
  >
    <!-- On macOS the logo drops below the traffic lights, and the strip above it drags the window. -->
    <header
      class="flex items-center justify-between gap-3 px-6 sm:px-10"
      :class="macDesktop ? 'pt-12 fullscreen:pt-5' : 'pt-5'"
      :data-tauri-drag-region="macDesktop ? '' : undefined"
    >
      <BearMark class="size-8" data-testid="onboarding-logo" />
      <UBadge
        v-if="freshSetup"
        color="warning"
        variant="subtle"
        size="sm"
        label="Dev: fresh setup"
        title="Dev build: each step counts as not done until its command succeeds here."
        data-testid="onboarding-fresh-setup"
      />
    </header>

    <main class="flex min-h-0 flex-1 flex-col overflow-y-auto px-6 sm:px-10" data-testid="onboarding-scroll">
      <p
        v-if="!started"
        class="text-muted m-auto flex items-center gap-2 text-sm"
        data-testid="setup-loading"
      >
        <UIcon name="i-hugeicons-loading-03" class="size-3.5 animate-spin" aria-hidden="true" />
        Checking your setup…
      </p>

      <!-- One step at a time: the old one fades out, then the new one fades in. -->
      <Transition
        v-else
        mode="out-in"
        enter-active-class="transition-opacity duration-150 ease-out motion-reduce:duration-0"
        enter-from-class="opacity-0"
        leave-active-class="transition-opacity duration-150 ease-out motion-reduce:duration-0"
        leave-to-class="opacity-0"
        @after-enter="heading?.focus()"
      >
        <section
          :key="step"
          :data-step="step"
          data-active="true"
          :data-testid="STEP_TESTID[step]"
          class="mx-auto mt-[8vh] mb-auto grid w-full max-w-[840px] grid-cols-[auto_1fr] gap-x-12 gap-y-8 py-12 md:grid-cols-[2fr_3fr]"
        >
          <!-- Left: a muted lead-in, then the step's question -->
          <div class="col-span-2 flex flex-col gap-6 md:col-span-1">
            <nav class="flex items-center gap-1.5" aria-label="Setup steps">
              <UButton
                v-for="item in STEPS"
                :key="item.n"
                color="neutral"
                variant="solid"
                class="relative h-1 rounded-full p-0 transition-colors after:absolute after:-inset-x-[3px] after:-inset-y-2.5 disabled:cursor-default disabled:opacity-100 motion-reduce:transition-none"
                :class="[
                  item.n === step ? 'bg-inverted w-8' : 'w-4',
                  item.n !== step && item.n <= furthest ? 'bg-inverted/40 hover:bg-inverted/70' : '',
                  item.n > furthest ? 'bg-inverted/15 disabled:bg-inverted/15' : '',
                ]"
                :aria-label="dotLabel(item.n)"
                :aria-current="item.n === step ? 'step' : undefined"
                :disabled="item.n > furthest"
                :data-testid="`onboarding-dot-${item.n}`"
                @click="goToStep(item.n)"
              />
            </nav>
            <h1 ref="heading" tabindex="-1" class="text-2xl leading-tight font-normal text-balance outline-none">
              <span class="sr-only">{{ COPY[step].lead }} {{ COPY[step].title }}</span>
              <!-- Typed text over the invisible rest, so lines wrap where they will end up and nothing shifts. -->
              <span
                v-for="(part, i) in [COPY[step].lead, COPY[step].title]"
                :key="i"
                aria-hidden="true"
                class="block"
                :class="i === 0 ? 'text-muted' : 'text-highlighted'"
                >{{ part.slice(0, Math.max(0, typed - (i ? COPY[step].lead.length : 0)))
                }}<span class="invisible">{{
                  part.slice(Math.max(0, typed - (i ? COPY[step].lead.length : 0)))
                }}</span></span
              >
            </h1>
          </div>

          <!-- Right: a hint, then the step's content -->
          <div
            class="col-span-2 flex w-full min-w-0 flex-col gap-3 md:col-span-1"
            :class="step === 1 ? 'md:max-w-xs md:justify-self-center' : ''"
          >
            <p class="text-muted text-sm">{{ COPY[step].hint }}</p>

            <!-- 1. Sign in to GitHub -->
            <template v-if="step === 1">
              <div
                v-if="githubSignedIn"
                class="bg-elevated/50 border-default flex w-full max-w-xs items-center gap-3 rounded-lg border px-3 py-2.5 text-sm"
                data-testid="onboarding-github-account"
              >
                <UAvatar v-if="gh.user" :src="gh.user.avatarUrl" alt="" size="md" />
                <UIcon v-else name="i-hugeicons-github" class="size-5 shrink-0" aria-hidden="true" />
                <span class="flex min-w-0 flex-1 flex-col">
                  <span v-if="gh.user" class="text-highlighted truncate font-medium">{{ gh.user.name || gh.user.login }}</span>
                  <span class="text-muted flex items-center gap-1 text-xs">
                    <UIcon name="i-hugeicons-checkmark-circle-02" class="text-success size-3.5" aria-hidden="true" />
                    <template v-if="gh.user">Signed in as {{ gh.user.login }}.</template>
                    <template v-else>You're signed in to GitHub.</template>
                  </span>
                </span>
                <UButton
                  v-if="gh.user"
                  color="neutral"
                  variant="ghost"
                  size="sm"
                  label="Sign out"
                  data-testid="onboarding-github-sign-out"
                  @click="signOut"
                />
              </div>
              <div v-else class="flex w-full max-w-xs flex-col items-start gap-4" data-testid="onboarding-github-sign-in">
                <ReauthNotice class="text-sm" />
                <!-- orso's own sign-in: a one-time code to enter on github.com. -->
                <template v-if="gh.device">
                  <p class="text-muted text-sm">Open GitHub and enter this code:</p>
                  <div class="bg-elevated flex items-center gap-1 rounded-md">
                    <code
                      class="text-highlighted py-1.5 ps-3 font-mono text-lg tracking-widest select-all"
                      data-testid="onboarding-github-code"
                      >{{ gh.device.userCode }}</code
                    >
                    <UButton
                      color="neutral"
                      variant="ghost"
                      size="xs"
                      class="me-1"
                      :icon="codeCopied ? 'i-hugeicons-tick-02' : 'i-hugeicons-copy-01'"
                      :aria-label="codeCopied ? 'Copied' : 'Copy the code'"
                      data-testid="onboarding-github-code-copy"
                      @click="copyCode(gh.device.userCode)"
                    />
                  </div>
                  <div class="flex gap-2">
                    <UButton
                      v-if="gh.device.verificationUri.startsWith('https://')"
                      icon="i-hugeicons-link-square-02"
                      label="Open GitHub"
                      :href="gh.device.verificationUri"
                      target="_blank"
                      rel="noopener noreferrer"
                      data-testid="onboarding-github-open"
                    />
                    <UButton color="neutral" variant="ghost" label="Cancel" @click="gh.cancel()" />
                  </div>
                </template>
                <template v-else>
                  <template v-if="gh.deviceFlow">
                    <UButton
                      block
                      label="Sign in with GitHub"
                      data-testid="onboarding-github-sign-in-button"
                      @click="gh.signIn()"
                    >
                      <template #leading>
                        <!-- GitHub's own mark (Octicons mark-github, MIT); hugeicons only has an outline. -->
                        <svg viewBox="0 0 16 16" class="size-4" fill="currentColor" aria-hidden="true">
                          <path
                            d="M8 0c4.42 0 8 3.58 8 8a8.013 8.013 0 0 1-5.45 7.59c-.4.08-.55-.17-.55-.38 0-.27.01-1.13.01-2.2 0-.75-.25-1.23-.54-1.48 1.78-.2 3.65-.88 3.65-3.95 0-.88-.31-1.59-.82-2.15.08-.2.36-1.02-.08-2.12 0 0-.67-.22-2.2.82-.64-.18-1.32-.27-2-.27-.68 0-1.36.09-2 .27-1.53-1.03-2.2-.82-2.2-.82-.44 1.1-.16 1.92-.08 2.12-.51.56-.82 1.28-.82 2.15 0 3.06 1.86 3.75 3.64 3.95-.23.2-.44.55-.51 1.07-.46.21-1.61.55-2.33-.66-.15-.24-.6-.83-1.23-.82-.67.01-.27.38.01.53.34.19.73.9.82 1.13.16.45.68 1.31 2.69.94 0 .67.01 1.3.01 1.49 0 .21-.15.45-.55.38A7.995 7.995 0 0 1 0 8c0-4.42 3.58-8 8-8Z"
                          />
                        </svg>
                      </template>
                    </UButton>
                    <p v-if="gh.error" class="text-error text-sm" role="alert">{{ gh.error }}</p>
                    <USeparator label="or" />
                  </template>
                  <CommandBlock class="w-full text-start" :command="GH_COMMANDS.signIn" what="the sign-in command" copy-testid="onboarding-github-copy" />
                </template>
              </div>
            </template>

            <!-- 2. Site builder (Node) -->
            <UCard
              v-else-if="step === 2"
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

            <!-- 3. Assistant -->
            <template v-else-if="step === 3">
              <URadioGroup
                :model-value="selectedCardId"
                :items="cardItems"
                variant="card"
                color="neutral"
                indicator="hidden"
                aria-label="Assistant"
                class="w-full"
                :ui="CHOICE_UI"
                @update:model-value="(id) => select(String(id))"
              >
                <template #label="{ item }">
                  <span
                    class="flex items-center gap-3"
                    :data-testid="`onboarding-provider-${item.row.id}`"
                    :data-selected="selectedRow?.id === item.row.id ? 'true' : undefined"
                    :data-phase="item.row.phase"
                  >
                    <ProviderIcon :provider="item.row.id" class="size-5 shrink-0" />
                    <span class="flex min-w-0 flex-1 flex-col gap-1">
                      <span class="flex items-center gap-2">
                        <span class="text-highlighted font-medium">{{ item.row.name }}</span>
                        <UBadge
                          v-if="item.row.recommended"
                          color="neutral"
                          variant="subtle"
                          size="sm"
                          class="ml-auto rounded-full"
                          label="Recommended"
                        />
                      </span>
                      <span class="text-muted flex flex-wrap items-center gap-1.5 text-xs">
                        <span v-if="notInstalled(item.row)" :data-testid="`onboarding-not-installed-${item.row.id}`">
                          Not installed
                        </span>
                        <UBadge
                          v-if="item.row.status"
                          :color="toneColor(item.row.tone)"
                          variant="soft"
                          size="sm"
                          :icon="toneIcon(item.row.tone)"
                          :label="item.row.status"
                          :data-testid="`onboarding-status-${item.row.id}`"
                        />
                      </span>
                    </span>
                    <span
                      aria-hidden="true"
                      class="flex size-5 shrink-0 items-center justify-center rounded-full"
                      :class="selectedRow?.id === item.row.id ? 'bg-inverted text-inverted' : 'ring-accented ring ring-inset'"
                    >
                      <UIcon v-if="selectedRow?.id === item.row.id" name="i-hugeicons-tick-02" class="size-3.5" />
                    </span>
                  </span>
                </template>
              </URadioGroup>
              <!-- The selected assistant's install guide, until it can chat. -->
              <CliGuide v-if="guideRow" embedded :row="guideRow" :checking="checking" class="mt-2" @recheck="recheck" />
            </template>

            <!-- 4. Your first site: only for a user with no projects yet -->
            <template v-else-if="step === 4">
              <URadioGroup
                v-model="startWith"
                :items="START_ITEMS"
                variant="card"
                color="neutral"
                indicator="hidden"
                aria-label="How to start"
                class="w-full"
                :ui="CHOICE_UI"
              >
                <template #label="{ item }">
                  <span class="flex items-center gap-3">
                    <UIcon :name="item.iconName" class="size-5 shrink-0" aria-hidden="true" />
                    <span class="text-highlighted min-w-0 flex-1 font-medium">{{ item.label }}</span>
                    <span
                      aria-hidden="true"
                      class="flex size-5 shrink-0 items-center justify-center rounded-full"
                      :class="startWith === item.value ? 'bg-inverted text-inverted' : 'ring-accented ring ring-inset'"
                    >
                      <UIcon v-if="startWith === item.value" name="i-hugeicons-tick-02" class="size-3.5" />
                    </span>
                  </span>
                </template>
              </URadioGroup>

              <!-- The gallery hands back the new project to open; the repo list opens its project itself. -->
              <TemplateGallery v-if="startWith === 'template'" class="mt-2" @created="openCreated" />
              <RepoBrowser v-else-if="startWith === 'repo'" class="mt-2" @opened="emit('continue')" />
            </template>

            <!-- Back and Continue sit right under the step's content, so the gap stays the same on every step -->
            <div class="mt-3 flex items-center gap-2">
              <UButton
                v-if="step > 1"
                color="neutral"
                variant="outline"
                icon="i-hugeicons-arrow-left-01"
                aria-label="Back"
                data-testid="onboarding-back"
                @click="back"
              />
              <template v-if="step === 1">
                <UButton
                  v-if="githubSignedIn"
                  label="Continue"
                  data-testid="onboarding-github-continue"
                  @click="next"
                />
                <UButton
                  v-else
                  color="neutral"
                  variant="ghost"
                  size="xs"
                  class="text-muted"
                  icon="i-hugeicons-refresh"
                  loading-icon="i-hugeicons-refresh"
                  label="Refresh"
                  :loading="checking"
                  :disabled="checking"
                  data-testid="setup-recheck"
                  @click="recheck"
                />
              </template>
              <UButton
                v-else-if="step === 4"
                color="neutral"
                variant="outline"
                label="Skip for now"
                data-testid="onboarding-skip"
                @click="skipFirstSite"
              />
              <UButton
                v-else
                :label="nextLabel"
                :disabled="nextDisabled"
                data-testid="onboarding-next"
                @click="next"
              />
            </div>
          </div>
        </section>
      </Transition>
    </main>

  </div>
</template>
