<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCheckbox from "@nuxt/ui/components/Checkbox.vue";
import UFormField from "@nuxt/ui/components/FormField.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { ApiError } from "@/infrastructure";
import type { Project } from "@/core/types";
import { errorMessage } from "@orso/utils";
import { GhGuide, useGithubStore } from "@/modules/github";
import { useProjectsStore } from "./store";

/**
 * Connect to GitHub: choose a name for a new repo, confirm where the site goes, then create the
 * repo and connect (link it and upload the site). Signed out, GitHub's sign-in comes first.
 */
const open = defineModel<boolean>("open", { default: false });
const props = defineProps<{ project: Project }>();

const gh = useGithubStore();
const projects = useProjectsStore();

/** The daemon has said who, if anyone, is signed in. */
const checked = ref(gh.user !== null);
const step = ref<"choose" | "confirm" | "done">("choose");
// A project id is already lowercase letters, digits and hyphens: a name GitHub takes as it is.
const name = ref(props.project.id);
const isPrivate = ref(true);
const running = ref(false);
const repo = ref("");
/** Why the last Confirm failed, shown in the dialog (a toast would sit behind the modal). */
const error = ref<string | null>(null);

/** GitHub's repo name characters (validPart in wails/github). */
const validName = computed(() => /^(?!\.{1,2}$)(?!-)[\w.-]{1,100}$/.test(name.value.trim()));
const target = computed(() => `${gh.user?.login ?? ""}/${name.value.trim()}`);

onMounted(async () => {
  try {
    if (!gh.user) await gh.load();
  } catch {
    // No answer leaves no user: the sign-in step shows.
  } finally {
    checked.value = true;
  }
});

async function confirm() {
  if (running.value) return;
  running.value = true;
  error.value = null;
  try {
    const created = await gh.createRepo(name.value.trim(), isPrivate.value);
    repo.value = created.fullName;
    await projects.connectRepo(props.project.id, created.fullName);
    step.value = "done";
  } catch (e) {
    error.value =
      e instanceof ApiError && e.reason === "has_origin"
        ? `${props.project.name} is already connected somewhere else, so it can't be put on GitHub from here.`
        : errorMessage(e);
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
      <form
        v-else-if="checked && step === 'choose'"
        id="connect-github-choose"
        class="flex flex-col gap-3"
        @submit.prevent="validName && (step = 'confirm')"
      >
        <UFormField label="New repository name" :error="validName ? undefined : 'Use letters, numbers, dots, dashes or underscores.'">
          <UInput v-model="name" class="w-full" aria-label="Repository name" />
        </UFormField>
        <UCheckbox
          v-model="isPrivate"
          label="Private"
          description="Only you and people you invite can see it. Untick to make it public."
          data-testid="connect-github-private"
        />
      </form>
      <div v-else-if="step === 'confirm'" class="flex flex-col gap-3">
        <p class="text-default text-sm" data-testid="connect-github-confirm">
          Your site will be uploaded to GitHub as <strong>{{ target }}</strong>. If your site deploys from GitHub, as the
          Astro starter does, this also puts your live site online.
        </p>
        <p v-if="error" class="text-error text-sm" role="alert">{{ error }}</p>
      </div>
      <p v-else-if="step === 'done'" class="text-default text-sm" data-testid="connect-github-done">
        Your site is on GitHub:
        <a :href="`https://github.com/${repo}`" target="_blank" rel="noopener noreferrer" class="text-primary underline">{{ repo }}</a>
      </p>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <template v-if="gh.user && step === 'choose'">
          <UButton color="neutral" variant="outline" label="Cancel" @click="open = false" />
          <UButton type="submit" form="connect-github-choose" label="Continue" :disabled="!validName" />
        </template>
        <template v-else-if="step === 'confirm'">
          <UButton color="neutral" variant="outline" label="Back" :disabled="running" @click="step = 'choose'" />
          <UButton label="Confirm" :loading="running" :disabled="running" @click="confirm" />
        </template>
        <UButton v-else-if="step === 'done'" label="Done" @click="open = false" />
        <UButton v-else color="neutral" variant="outline" label="Close" @click="open = false" />
      </div>
    </template>
  </UModal>
</template>
