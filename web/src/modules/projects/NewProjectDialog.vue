<script setup lang="ts">
import { computed, onBeforeUnmount, reactive, ref, shallowRef, watch } from "vue";
import UButton from "@nuxt/ui/components/Button.vue";
import UCheckbox from "@nuxt/ui/components/Checkbox.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import { errorMessage } from "@orso/utils";
import type { Project, Template } from "@/core/types";
import { toast } from "@/lib/toast";
import { GhGuide, useGithubStore } from "@/modules/github";
import GithubApproval from "./GithubApproval.vue";
import { useProjectsStore } from "./store";
import { useGithubUpload } from "./useGithubUpload";

/**
 * Create a site from a template and, unless the writer unticks it, put it in a new private
 * repository on GitHub. Once the site exists, closing the dialog opens it, whatever GitHub said.
 */
const props = defineProps<{ template?: Template | null }>();
const open = defineModel<boolean>("open", { default: false });
const emit = defineEmits<{ created: [project: Project] }>();
const store = useProjectsStore();
const gh = useGithubStore();

const name = ref("");
const error = ref<string | null>(null);
/** The site this dialog created and is putting on GitHub; closing opens it. */
const site = ref<Project | null>(null);
/** The daemon confirmed the GitHub sign-in since the dialog opened. */
const confirmed = ref(false);
const toGithub = ref(true);
/** Create project was chosen; `offered`: with the checkbox showing. */
const submitted = ref<{ offered: boolean } | null>(null);
/** Fresh each time the dialog opens, so steps still running after it closed can't touch the next site. */
const github = shallowRef(reactive(useGithubUpload()));

/** Leaving the page closes the dialog too. */
let gone = false;
onBeforeUnmount(() => (gone = true));
const closed = () => gone || !open.value;

watch(
  open,
  async (isOpen) => {
    if (!isOpen) {
      if (site.value) emit("created", site.value);
      return;
    }
    site.value = null;
    submitted.value = null;
    name.value = "";
    error.value = null;
    confirmed.value = false;
    toGithub.value = true;
    const current = (github.value = reactive(useGithubUpload()));
    try {
      await gh.load();
      if (github.value === current) confirmed.value = true;
    } catch {
      // No answer: the site is only created on this Mac.
    }
  },
  { immediate: true },
);

// Not once the site is being created without it: it would promise an upload that doesn't come.
const offersGithub = computed(() => confirmed.value && gh.user !== null && submitted.value?.offered !== false);

async function submit() {
  if (!name.value.trim() || store.creating) return;
  error.value = null;
  const current = github.value;
  submitted.value = { offered: offersGithub.value };
  /** The account the writer agreed to; null to keep the site on this Mac. */
  const owner = offersGithub.value && toGithub.value ? gh.user!.login : null;
  let project: Project;
  try {
    project = await store.create(name.value, props.template?.id);
  } catch (e) {
    if (github.value !== current) return;
    error.value = errorMessage(e);
    submitted.value = null;
    return;
  }
  // Opened again meanwhile: the site waits in the projects list.
  if (github.value !== current) return;
  // Cancelled meanwhile, or not wanted on GitHub: only open the site.
  if (closed() || owner === null) {
    emit("created", project);
    open.value = false;
    return;
  }
  site.value = project;
  current.choose({ name: project.id, isPrivate: true });
  current.repo = `${owner}/${project.id}`;
  await putOnGithub();
}

/** Runs the GitHub steps that are left. They go on if the dialog closes. */
async function putOnGithub() {
  const current = github.value;
  const project = site.value;
  if (!project) return;
  const done = await current.upload(project);
  const left = github.value !== current || closed();
  if (done && !left) open.value = false;
  if (done || !left) return;
  const linked = store.projects.some((p) => p.id === project.id && p.repo);
  toast.error(
    `${project.name} isn't on GitHub. To see why and try again, ${linked ? "make an edit in a task and choose Share preview" : "choose Connect to GitHub in its ⋮ menu on the Projects screen"}.`,
  );
}

const running = computed(() => {
  if (submitted.value && !site.value) return "Creating site…";
  // `uploaded`: still said while the dialog closes.
  if (!github.value.running && !github.value.uploaded) return null;
  return github.value.settled ? "Uploading…" : "Creating repository…";
});
</script>

<template>
  <UModal
    v-model:open="open"
    :ui="{ content: 'max-w-md' }"
    :title="template ? `New ${template.name} site` : 'New project'"
    description="Scaffolds a site from the template and starts its dev server."
  >
    <template #body>
      <div v-if="site" class="flex flex-col gap-3">
        <p class="text-default text-sm" role="status">
          <template v-if="running">{{ site.name }} was created. Putting it on GitHub as {{ github.repo }}…</template>
          <template v-else>{{ site.name }} was created, but it isn't on GitHub.</template>
        </p>
        <template v-if="!gh.user">
          <p class="text-default text-sm">Sign in to GitHub again, then choose Retry.</p>
          <GhGuide />
        </template>
        <template v-else>
          <p v-if="github.error" class="text-error text-sm" role="alert">{{ github.error }}</p>
          <p v-if="github.detail" class="text-muted font-mono text-xs break-words">{{ github.detail }}</p>
          <p v-if="github.refused === 'name_taken'" class="text-default text-sm">
            To use another name, or that repository, open the site. Then go to Projects and choose Connect to GitHub in
            its ⋮ menu.
          </p>
          <GithubApproval v-else-if="github.refused" :refused="github.refused" :repo="github.repo" />
        </template>
      </div>
      <form v-else id="new-project-form" class="grid gap-4" @submit.prevent="submit">
        <UInput
          v-model="name"
          class="w-full"
          placeholder="Project name"
          aria-label="Project name"
          autofocus
        />
        <UCheckbox
          v-if="offersGithub"
          v-model="toGithub"
          label="Also create a private GitHub repository"
          :description="`Your site is uploaded there, in ${gh.user?.login}'s account.`"
          :disabled="store.creating"
        />
        <p v-if="error" class="text-error text-sm" role="alert">{{ error }}</p>
      </form>
    </template>
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <template v-if="site">
          <UButton type="button" color="neutral" variant="outline" label="Open site" @click="open = false" />
          <UButton
            v-if="running || gh.user"
            type="button"
            :loading="!!running"
            :disabled="!!running"
            :label="running ?? (github.settled && github.error && !github.retry ? 'Confirm' : 'Retry')"
            @click="putOnGithub"
          />
        </template>
        <template v-else>
          <UButton type="button" color="neutral" variant="outline" label="Cancel" @click="open = false" />
          <UButton
            type="submit"
            form="new-project-form"
            :loading="store.creating"
            :disabled="!name.trim() || store.creating"
            :label="running ?? 'Create project'"
          />
        </template>
      </div>
    </template>
  </UModal>
</template>
