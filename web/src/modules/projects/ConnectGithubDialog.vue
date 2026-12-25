<script setup lang="ts">
import { onMounted, ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCheckbox from "@nuxt/ui/components/Checkbox.vue";
import UFormField from "@nuxt/ui/components/FormField.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import ULink from "@nuxt/ui/components/Link.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import type { Project } from "@/core/types";
import { GhGuide, useGithubStore } from "@/modules/github";
import RepoBrowser from "./RepoBrowser.vue";
import { newRepoUrl, type NewRepo, useGithubUpload, validRepoName } from "./useGithubUpload";

/**
 * Connect to GitHub: name a repo for orso to create, or pick one the writer can push to, confirm
 * where the site goes, then create it if it's new and connect (link it, and upload the site when
 * the repo is empty). Signed out, GitHub's sign-in comes first.
 * With `retryRepo` (a linked site whose upload never happened), it opens at connect, offering Retry.
 */
const open = defineModel<boolean>("open", { default: false });
const props = defineProps<{ project: Project; retryRepo?: string }>();

const gh = useGithubStore();
const { repo, newRepo, settled, running, uploaded, error, detail, retry, refused, clear, choose, upload } = useGithubUpload(
  props.retryRepo,
);

/** The daemon has said who, if anyone, is signed in. */
const checked = ref(gh.user !== null);
const step = ref<"choose" | "confirm" | "done">(props.retryRepo ? "confirm" : "choose");
const NAME_RULE =
  "Use only letters, digits, hyphens, underscores and dots, up to 100 characters. It can't start with a hyphen or end in .git.";
/** The new-repository form. */
const form = ref<NewRepo>({ name: props.project.id, isPrivate: true });

onMounted(async () => {
  try {
    if (!gh.user) await gh.load();
  } catch {
    // No answer leaves no user: the sign-in step shows.
  } finally {
    checked.value = true;
  }
});

function pick(target: string | NewRepo) {
  choose(target);
  step.value = "confirm";
}

function create() {
  if (validRepoName(form.value.name)) pick({ ...form.value });
}

function back() {
  clear();
  step.value = "choose";
}

async function confirm() {
  if (await upload(props.project)) step.value = "done";
  else if (refused.value === "name_taken") step.value = "choose";
}
</script>

<template>
  <UModal v-model:open="open" title="Connect to GitHub" :description="`Put ${project.name} on GitHub.`">
    <template #body>
      <div v-if="checked && !gh.user" class="flex flex-col gap-2">
        <p class="text-default text-sm">Sign in to GitHub first.</p>
        <GhGuide />
      </div>
      <div v-else-if="checked && step === 'choose'" class="flex flex-col gap-6">
        <form class="flex flex-col gap-3" data-testid="connect-github-new" @submit.prevent="create">
          <UFormField
            label="Repository name"
            name="repo-name"
            :error="validRepoName(form.name) ? (error ?? undefined) : NAME_RULE"
          >
            <!-- Back here after a taken name, the writer lands on the field to change. -->
            <UInput
              v-model="form.name"
              name="repo-name"
              class="w-full"
              autocomplete="off"
              spellcheck="false"
              :autofocus="refused === 'name_taken'"
              @update:model-value="clear"
            />
          </UFormField>
          <UCheckbox v-model="form.isPrivate" label="Private" />
          <UButton type="submit" class="self-start" label="Create repository" :disabled="!validRepoName(form.name)" />
        </form>
        <RepoBrowser can-push @pick="pick">
          <template #heading>
            <h3 class="text-highlighted text-sm font-medium">Your repositories</h3>
          </template>
        </RepoBrowser>
        <p class="text-muted text-sm" data-testid="connect-github-create">
          For an organisation's repository, use
          <ULink :to="newRepoUrl(form)" target="_blank" class="text-highlighted underline underline-offset-4"
            >Create on GitHub</ULink
          >: choose the organisation as its owner, and create it without a README so it starts empty. Then
          {{ gh.manageAccessUrl ? "give orso access to it and" : "" }} pick it above.
        </p>
      </div>
      <div v-else-if="step === 'confirm'" class="flex flex-col gap-3">
        <p v-if="newRepo" class="text-default text-sm" data-testid="connect-github-confirm">
          Your site will be uploaded to <strong>{{ repo }}</strong
          >, a new {{ newRepo.isPrivate ? "private repository" : "public repository that anyone can see" }}.
        </p>
        <p v-else class="text-default text-sm" data-testid="connect-github-confirm">
          Your site will be uploaded to GitHub as <strong>{{ repo }}</strong>. If your site deploys from GitHub, as the
          Astro starter does, this also puts your live site online. If {{ repo }} already holds this site's history,
          nothing is uploaded or overwritten.
        </p>
        <p v-if="error" class="text-error text-sm" role="alert">{{ error }}</p>
        <p v-if="detail" class="text-muted font-mono text-xs break-words" data-testid="connect-github-detail">
          {{ detail }}
        </p>
        <div v-if="refused === 'create_not_allowed' || refused === 'workflow_not_allowed'" class="flex flex-col gap-3" data-testid="connect-github-approve">
          <p class="text-default text-sm">
            <template v-if="refused === 'workflow_not_allowed'">Your site is linked to {{ repo }}. </template>
            <template v-if="gh.manageAccessUrl">
              <!-- GitHub answers the same when orso's app isn't installed and when it may not create repositories. -->
              Approve orso's new permissions on GitHub{{
                refused === "create_not_allowed" ? ", or install orso there if you haven't" : ""
              }}, then choose Retry. If there's nothing to approve, ask whoever set up orso's GitHub access.
            </template>
            <template v-else>Ask whoever set up orso's GitHub access, then choose Retry.</template>
            <template v-if="refused === 'create_not_allowed'">
              You can also create the repository on GitHub without a README,
              {{ gh.manageAccessUrl ? "give orso access to it," : "" }} then go Back and pick it in the list.
            </template>
          </p>
          <div class="flex flex-wrap gap-2">
            <UButton
              v-if="gh.manageAccessUrl"
              :to="gh.manageAccessUrl"
              target="_blank"
              color="neutral"
              variant="outline"
              icon="i-hugeicons-link-square-02"
              label="Approve on GitHub"
            />
            <UButton
              v-if="newRepo && refused === 'create_not_allowed'"
              :to="newRepoUrl(newRepo)"
              target="_blank"
              color="neutral"
              variant="outline"
              icon="i-hugeicons-link-square-02"
              label="Create on GitHub"
            />
          </div>
        </div>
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
          <UButton v-if="!settled" color="neutral" variant="outline" label="Back" :disabled="running" @click="back" />
          <UButton :label="retry ? 'Retry' : 'Confirm'" :loading="running" :disabled="running" @click="confirm" />
        </template>
        <UButton v-else-if="step === 'done'" label="Done" @click="open = false" />
        <UButton v-else color="neutral" variant="outline" label="Close" @click="open = false" />
      </div>
    </template>
  </UModal>
</template>
