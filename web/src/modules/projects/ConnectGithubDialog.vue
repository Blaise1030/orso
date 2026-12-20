<script setup lang="ts">
import { onMounted, ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import ULink from "@nuxt/ui/components/Link.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { ApiError } from "@/infrastructure";
import type { Project } from "@/core/types";
import { errorMessage } from "@orso/utils";
import { GhGuide, useGithubStore } from "@/modules/github";
import RepoBrowser from "./RepoBrowser.vue";
import { useProjectsStore } from "./store";

/**
 * Connect to GitHub: pick a repo the writer can push to (a new one is made on GitHub's own form
 * first: orso's GitHub App can't create repositories), confirm where the site goes, then connect
 * (link it, and upload the site when the repo is empty). Signed out, GitHub's sign-in comes first.
 * With `retryRepo` (a linked site whose upload never happened), it opens at connect, offering Retry.
 */
const open = defineModel<boolean>("open", { default: false });
const props = defineProps<{ project: Project; retryRepo?: string }>();

const gh = useGithubStore();
const projects = useProjectsStore();

/** The daemon has said who, if anyone, is signed in. */
const checked = ref(gh.user !== null);
const step = ref<"choose" | "confirm" | "done">(props.retryRepo ? "confirm" : "choose");
const running = ref(false);
const repo = ref(props.retryRepo ?? "");
/** Whether connecting pushed the site (an empty repo) or only linked it (one with its history). */
const uploaded = ref(false);
/** The words for a site linked to `name` whose upload failed (or never happened). */
const notUploaded = (name: string) => `Your site is linked to ${name}, but it wasn't uploaded.`;
/** Why the last Confirm failed, shown in the dialog (a toast would sit behind the modal). */
const error = ref<string | null>(props.retryRepo ? notUploaded(props.retryRepo) : null);
/** What git or GitHub said, under the plain error when it isn't plain itself. */
const detail = ref<string | null>(null);
/** The last failure may pass on a second try (git, GitHub or the network failing, not a 4xx
 *  answer to the request itself), so Confirm reads Retry. */
const retry = ref(Boolean(props.retryRepo));

// GitHub's documented prefill for its new-repository form; the writer can change any of it there.
const newRepoUrl = `https://github.com/new?${new URLSearchParams({ name: props.project.id, owner: "@me", visibility: "private" })}`;

onMounted(async () => {
  try {
    if (!gh.user) await gh.load();
  } catch {
    // No answer leaves no user: the sign-in step shows.
  } finally {
    checked.value = true;
  }
});

function pick(fullName: string) {
  repo.value = fullName;
  error.value = null;
  detail.value = null;
  retry.value = false;
  step.value = "confirm";
}

function back() {
  error.value = null;
  detail.value = null;
  retry.value = false;
  step.value = "choose";
}

async function confirm() {
  if (running.value) return;
  running.value = true;
  error.value = null;
  detail.value = null;
  try {
    uploaded.value = (await projects.connectRepo(props.project.id, repo.value)).uploaded;
    step.value = "done";
  } catch (e) {
    const reason = e instanceof ApiError ? e.reason : undefined;
    retry.value = !(e instanceof ApiError) || e.status >= 500;
    if (reason === "has_origin") {
      error.value = `${props.project.name} is already connected somewhere else, so it can't be put on GitHub from here.`;
    } else if (!retry.value) {
      error.value = errorMessage(e);
    } else {
      error.value =
        reason === "push_failed" ? notUploaded(repo.value) : `Couldn't connect to ${repo.value}.`;
      detail.value = errorMessage(e);
    }
  } finally {
    running.value = false;
  }
}
</script>

<template>
  <UModal v-model:open="open" title="Connect to GitHub" :description="`Put ${project.name} on GitHub.`">
    <template #body>
      <div v-if="checked && !gh.user" class="flex flex-col gap-2">
        <p class="text-default text-sm">Sign in to GitHub first.</p>
        <GhGuide />
      </div>
      <div v-else-if="checked && step === 'choose'" class="flex flex-col gap-4">
        <div class="flex flex-col gap-2" data-testid="connect-github-create">
          <p class="text-default text-sm">
            New repository? Make it on GitHub and don't add a README, so it starts empty. Then
            {{ gh.manageAccessUrl ? "give orso access to it and" : "" }} pick it below.
          </p>
          <UButton
            :to="newRepoUrl"
            target="_blank"
            color="neutral"
            variant="outline"
            class="self-start"
            icon="i-hugeicons-link-square-02"
            label="Create on GitHub"
          />
        </div>
        <RepoBrowser can-push @pick="pick">
          <template #heading>
            <h3 class="text-highlighted text-sm font-medium">Your repositories</h3>
          </template>
        </RepoBrowser>
      </div>
      <div v-else-if="step === 'confirm'" class="flex flex-col gap-3">
        <p class="text-default text-sm" data-testid="connect-github-confirm">
          Your site will be uploaded to GitHub as <strong>{{ repo }}</strong>. If your site deploys from GitHub, as the
          Astro starter does, this also puts your live site online. If {{ repo }} already holds this site's history,
          nothing is uploaded or overwritten.
        </p>
        <p v-if="error" class="text-error text-sm" role="alert">{{ error }}</p>
        <p v-if="detail" class="text-muted font-mono text-xs break-words" data-testid="connect-github-detail">
          {{ detail }}
        </p>
      </div>
      <p v-else-if="step === 'done'" class="text-default text-sm" data-testid="connect-github-done">
        {{ uploaded ? "Your site is on GitHub:" : "Your site is linked to" }}
        <ULink :to="`https://github.com/${repo}`" target="_blank" class="text-primary underline">{{ repo }}</ULink
        >{{ uploaded ? "" : ". Nothing was uploaded or overwritten: it already shares your site's history." }}
      </p>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <template v-if="gh.user && step === 'confirm'">
          <UButton v-if="!retryRepo" color="neutral" variant="outline" label="Back" :disabled="running" @click="back" />
          <UButton :label="retry ? 'Retry' : 'Confirm'" :loading="running" :disabled="running" @click="confirm" />
        </template>
        <UButton v-else-if="step === 'done'" label="Done" @click="open = false" />
        <UButton v-else color="neutral" variant="outline" label="Close" @click="open = false" />
      </div>
    </template>
  </UModal>
</template>
