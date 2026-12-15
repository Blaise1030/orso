<script setup lang="ts">
// Connect GitHub. When the daemon has a GitHub client ID (`deviceFlow`), orso signs in
// itself: one button, a one-time code to enter on github.com, no GitHub CLI. Otherwise
// the user installs `gh` and runs `gh auth login` in Terminal. It polls setup status
// while shown so each step ticks off once it's done.
import { computed, onBeforeUnmount, onMounted, ref, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import CommandBlock from "@/components/CommandBlock.vue";
import { GH_COMMANDS, GH_GUIDE_POLL_MS } from "./guide";
import { useGithubStore } from "./store";
import { freshHidesGithubUser, freshStatus } from "@/app/freshSetup";

const gh = useGithubStore();
const checking = ref(false);

/** Dev fresh setup pretends the tools and sign-in aren't done yet. */
const setup = computed(() => (gh.setup ? freshStatus(gh.setup) : null));
const ghReady = computed(() => setup.value?.gh === true);
/** orso's own sign-in is available, so the GitHub CLI isn't needed. */
const ownSignIn = computed(() => gh.deviceFlow);
const signedIn = computed(
  () => (gh.user != null && !freshHidesGithubUser()) || setup.value?.githubSignedIn === true,
);
// No Git step: orso downloads its own git, and the site builder step shows its progress.
const done = computed(() => (ownSignIn.value || ghReady.value) && signedIn.value);

interface Step {
  id: "install" | "sign-in";
  title: string;
  doneTitle: string;
  ready: boolean;
}

const steps = computed<Step[]>(() => [
  ...(ownSignIn.value
    ? []
    : [{ id: "install" as const, title: "Install the GitHub tools", doneTitle: "The GitHub tools are installed", ready: ghReady.value }]),
  { id: "sign-in", title: "Sign in to GitHub", doneTitle: "Signed in to GitHub", ready: signedIn.value },
]);

async function recheck() {
  if (checking.value) return;
  checking.value = true;
  try {
    await gh.loadSetup();
  } finally {
    checking.value = false;
  }
}

let timer: ReturnType<typeof setInterval> | null = null;

function stop() {
  if (timer !== null) clearInterval(timer);
  timer = null;
}

onMounted(() => {
  if (!gh.setup) void recheck();
});
watch(
  done,
  (finished) => {
    if (finished) stop();
    else if (timer === null) timer = setInterval(() => void recheck(), GH_GUIDE_POLL_MS);
  },
  { immediate: true },
);
onBeforeUnmount(stop);
</script>

<template>
  <section
    v-if="!done"
    class="border-default bg-default flex flex-col gap-4 rounded-lg border p-4 text-sm"
    aria-label="Connect GitHub"
    data-testid="github-guide"
  >
    <ol class="flex flex-col gap-4">
      <li
        v-for="(step, index) in steps"
        :key="step.id"
        class="flex gap-3"
        :data-done="step.ready ? 'true' : undefined"
        :data-testid="`github-guide-${step.id}`"
      >
        <span
          class="mt-0.5 grid size-5 shrink-0 place-items-center rounded-full text-xs font-medium"
          :class="step.ready ? 'bg-success/15 text-success' : 'bg-elevated text-muted'"
          aria-hidden="true"
        >
          <UIcon v-if="step.ready" name="i-hugeicons-tick-02" class="size-3.5" />
          <template v-else>{{ index + 1 }}</template>
        </span>
        <div class="flex min-w-0 flex-1 flex-col gap-2">
          <p class="text-highlighted font-medium">{{ step.ready ? step.doneTitle : step.title }}</p>

          <template v-if="!step.ready && step.id === 'install'">
            <p class="text-muted">Run this in Terminal:</p>
            <CommandBlock runnable :command="GH_COMMANDS.install" what="the install command" copy-testid="github-guide-copy-install" />
            <a
              href="https://cli.github.com"
              target="_blank"
              rel="noopener noreferrer"
              class="text-muted hover:text-default self-start text-xs underline"
            >
              No Homebrew? Download the installer from GitHub
            </a>
          </template>

          <template v-else-if="!step.ready && step.id === 'sign-in' && ownSignIn">
            <template v-if="gh.device">
              <p class="text-muted">Open GitHub and enter this code:</p>
              <code
                class="bg-elevated text-highlighted self-start rounded-md px-3 py-1.5 font-mono text-lg tracking-widest select-all"
                data-testid="github-guide-code"
                >{{ gh.device.userCode }}</code
              >
              <div class="flex flex-wrap gap-2">
                <UButton
                  v-if="gh.device.verificationUri.startsWith('https://')"
                  size="sm"
                  icon="i-hugeicons-link-square-02"
                  label="Open GitHub"
                  :href="gh.device.verificationUri"
                  target="_blank"
                  rel="noopener noreferrer"
                  data-testid="github-guide-open"
                />
                <UButton color="neutral" variant="ghost" size="sm" label="Cancel" @click="gh.cancel()" />
              </div>
              <p class="text-muted text-xs">orso finishes signing in once you approve it on GitHub.</p>
            </template>
            <template v-else>
              <p class="text-muted">Sign in so orso can open your sites and share your changes.</p>
              <p v-if="gh.error" class="text-error" role="alert">{{ gh.error }}</p>
              <UButton
                class="self-start"
                size="sm"
                icon="i-hugeicons-github"
                label="Sign in with GitHub"
                data-testid="github-guide-sign-in-button"
                @click="gh.signIn()"
              />
            </template>
          </template>

          <template v-else-if="!step.ready && step.id === 'sign-in'">
            <p class="text-muted">
              {{ ghReady ? "Run this in Terminal" : "Then run this" }}. It shows a one-time code: press
              Enter to open GitHub in your browser, and paste the code there.
            </p>
            <CommandBlock runnable :command="GH_COMMANDS.signIn" what="the sign-in command" copy-testid="github-guide-copy-sign-in" />
          </template>
        </div>
      </li>
    </ol>

    <!-- orso's own sign-in finishes by itself; the footer is for the Terminal steps. -->
    <div v-if="!ownSignIn" class="border-default flex flex-wrap items-center justify-between gap-2 border-t pt-3">
      <p class="text-muted flex min-w-0 items-center gap-1.5 text-xs" aria-live="polite">
        <UIcon name="i-hugeicons-loading-03" class="size-3.5 shrink-0 animate-spin" aria-hidden="true" />
        orso checks for you every few seconds.
      </p>
      <UButton
        color="neutral"
        variant="outline"
        size="xs"
        icon="i-hugeicons-refresh"
        label="Check again"
        :loading="checking"
        :disabled="checking"
        data-testid="github-guide-recheck"
        @click="recheck"
      />
    </div>
  </section>
</template>
