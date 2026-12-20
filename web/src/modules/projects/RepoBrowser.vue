<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { useWindowFocus } from "@vueuse/core";
import UButton from "@nuxt/ui/components/Button.vue";
import UCard from "@nuxt/ui/components/Card.vue";
import UIcon from "@nuxt/ui/components/Icon.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import ULink from "@nuxt/ui/components/Link.vue";
import { errorMessage } from "@orso/utils";
import { useGithubStore, GhGuide } from "@/modules/github";
import { projectPath } from "@/router";
import { relativeTime } from "@/lib/relativeTime";
import { openErrorMessage } from "./invite";
import { useProjectsStore } from "./store";

const gh = useGithubStore();
const projects = useProjectsStore();
const router = useRouter();
/** With canPush, only repos the writer can push to are listed, and choosing one emits `pick`
 *  instead of cloning it (Connect to GitHub links it to a local site). */
const props = defineProps<{ canPush?: boolean }>();
/** `opened`: after the opened project's page is pushed; onboarding closes on it. */
const emit = defineEmits<{ opened: []; pick: [fullName: string] }>();

const filter = ref("");
const opening = ref<string | null>(null);
const loaded = ref(false);
/** Whether the daemon has told us who (if anyone) is signed in. */
const authChecked = ref(gh.user !== null);
const loadError = ref<string | null>(null);
const openError = ref<string | null>(null);

const REPO_LIMIT = 5;
const verb = computed(() => (props.canPush ? "Use" : "Open"));

/** Every repo this list offers, before the filter. */
const listed = computed(() => gh.repos.filter((r) => !props.canPush || r.canPush));

const shown = computed(() => {
  const q = filter.value.trim().toLowerCase();
  return listed.value.filter((r) => !q || r.fullName.toLowerCase().includes(q)).slice(0, REPO_LIMIT);
});

/** A focus reload runs behind what is shown, so rows and links don't move under a click. */
const quiet = ref(false);

async function load(background = false) {
  // Signing in while the mount-time load is in flight would otherwise fetch twice.
  if (gh.reposLoading) return;
  loadError.value = null;
  quiet.value = background;
  try {
    await gh.loadRepos();
  } catch (e) {
    loadError.value = errorMessage(e);
  } finally {
    loaded.value = true;
    quiet.value = false;
  }
}

async function open(fullName: string) {
  if (props.canPush) return emit("pick", fullName);
  if (opening.value) return;
  const local = projects.projects.find((p) => p.repo === fullName);
  if (local) {
    await router.push(projectPath(local.id));
    emit("opened");
    return;
  }
  opening.value = fullName;
  openError.value = null;
  try {
    const created = await projects.cloneRepo(fullName);
    await router.push(projectPath(created.id));
    emit("opened");
  } catch (e) {
    openError.value = openErrorMessage(e);
  } finally {
    opening.value = null;
  }
}

onMounted(async () => {
  try {
    if (!gh.user) await gh.load();
  } catch {
    // A failed check leaves no user; the prompt then says how to sign in.
  } finally {
    authChecked.value = true;
  }
  if (gh.user) void load();
});

watch(
  () => gh.user,
  (u) => {
    if (u) void load();
  },
);

// Repository access is changed on GitHub; coming back to orso shows the change.
const focused = useWindowFocus();
watch(focused, (f) => {
  if (f && gh.user) void load(true);
});
</script>

<template>
  <section class="flex flex-col gap-3" data-testid="repo-browser">
    <!-- The home page puts its own heading here (with a back button). -->
    <slot name="heading">
      <h2 class="text-highlighted text-lg font-medium">Open a project</h2>
    </slot>
    <p
      v-if="!authChecked"
      class="text-muted flex items-center gap-2 text-sm"
      data-testid="repo-auth-loading"
      role="status"
    >
      <UIcon name="i-hugeicons-loading-03" class="size-4 animate-spin" />
      Checking GitHub sign-in…
    </p>
    <!-- Signed out: the GitHub guide (install gh, `gh auth login`); it re-checks until signed in. -->
    <div v-else-if="!gh.user" class="flex flex-col gap-2" data-testid="repo-sign-in">
      <p class="text-default text-sm">Connect GitHub to see your repositories.</p>
      <GhGuide />
    </div>
    <template v-else>
      <UInput
        v-model="filter"
        class="w-full"
        icon="i-hugeicons-search-01"
        placeholder="Search repositories by name"
        aria-label="Search repositories"
      />
      <UCard :ui="{ body: 'divide-y divide-default p-0 sm:p-0' }" data-testid="repo-list">
        <div
          v-if="!loaded || (gh.reposLoading && !quiet)"
          class="text-muted flex items-center gap-2 px-4 py-2.5 text-sm"
          data-testid="repo-loading"
          role="status"
        >
          <UIcon name="i-hugeicons-loading-03" class="size-4 animate-spin" />
          Loading repositories…
        </div>
        <div v-for="r in shown" :key="r.fullName" class="flex items-center gap-3 px-4 py-2.5" data-testid="repo-item">
          <span class="text-highlighted min-w-0 flex-1 truncate text-sm">{{ r.fullName }}</span>
          <span v-if="relativeTime(r.pushedAt)" class="text-muted text-xs">
            {{ relativeTime(r.pushedAt) }}
          </span>
          <UButton
            color="neutral"
            variant="outline"
            size="sm"
            :label="opening === r.fullName ? undefined : verb"
            :loading="opening === r.fullName"
            :disabled="opening !== null"
            :aria-label="opening === r.fullName ? `Opening ${r.fullName}` : `${verb} ${r.fullName}`"
            :aria-busy="opening === r.fullName"
            @click="open(r.fullName)"
          />
        </div>
        <p
          v-if="loaded && (!gh.reposLoading || quiet) && !loadError && shown.length === 0"
          class="text-muted px-4 py-2.5 text-sm"
        >
          <template v-if="filter.trim()">No repositories match.</template>
          <template v-else-if="gh.manageAccessUrl">
            orso can't see any repositories yet.
            <ULink :to="gh.manageAccessUrl" target="_blank" class="text-highlighted underline underline-offset-4">
              Choose repositories on GitHub
            </ULink>
          </template>
          <template v-else>No repositories yet. Ask whoever set up orso's GitHub access to add some.</template>
        </p>
      </UCard>
      <ULink
        v-if="gh.manageAccessUrl && listed.length > 0"
        :to="gh.manageAccessUrl"
        target="_blank"
        class="text-muted self-start text-sm underline underline-offset-4"
      >
        Manage repository access
      </ULink>
    </template>
    <!-- Outside the branches above: a rejected token signs the user out, but the failure must stay visible. -->
    <p v-if="loadError" class="text-error text-sm" role="alert">
      {{ loadError }} <UButton variant="link" size="sm" label="Retry" @click="load()" />
    </p>
    <!-- A clone failure is retried by pressing Open again, so no Retry here (it would reload, not clone). -->
    <p v-else-if="openError" class="text-error text-sm" role="alert">{{ openError }}</p>
  </section>
</template>
