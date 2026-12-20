<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import { toast } from "@/lib/toast";
import type { DropdownMenuItem } from "@nuxt/ui";
import UButton from "@nuxt/ui/components/Button.vue";
import UCard from "@nuxt/ui/components/Card.vue";
import UChip from "@nuxt/ui/components/Chip.vue";
import UDropdownMenu from "@nuxt/ui/components/DropdownMenu.vue";
import UInput from "@nuxt/ui/components/Input.vue";
import UModal from "@nuxt/ui/components/Modal.vue";
import USkeleton from "@nuxt/ui/components/Skeleton.vue";
import BearMark from "@/app/BearMark.vue";
import type { Project } from "@/core/types";
import { isMacDesktop } from "@/lib/desktop";
import { errorMessage } from "@orso/utils";
import { GithubAccount } from "@/modules/github";
import ConnectGithubDialog from "./ConnectGithubDialog.vue";
import InviteDialog from "./InviteDialog.vue";
import RepoBrowser from "./RepoBrowser.vue";
import TemplateGallery from "./TemplateGallery.vue";
import { STATUS_LABEL } from "./status";
import { useProjectsStore } from "./store";
import { projectPath } from "@/router";

const emit = defineEmits<{ deleted: [id: string] }>();
const router = useRouter();
const store = useProjectsStore();
const macDesktop = isMacDesktop();

/**
 * What the page shows under the start actions: recent projects, a folder path to open (browsers;
 * the Mac app shows its native picker instead), the template gallery, or your GitHub repos.
 */
type View = "recent" | "open" | "new" | "clone";
const view = ref<View>("recent");
/** New and Clone swap the view; the view's back button returns to recent projects. */
function toggle(v: View) {
  view.value = v;
}

const TOGGLES = [
  { view: "new", label: "New project…", icon: "i-hugeicons-folder-add" },
  { view: "clone", label: "Clone…", icon: "i-hugeicons-git-branch" },
] as const satisfies { view: View; label: string; icon: string }[];

/** The back button in front of each start view's heading. */
const BACK = {
  color: "neutral",
  variant: "outline",
  size: "sm",
  icon: "i-hugeicons-arrow-left-01",
  class: "rounded-full bg-background/90 ring-default shadow-pill backdrop-blur-xl",
  "aria-label": "Back to recent projects",
} as const;

const folderPath = ref("");
const openingFolder = ref(false);
const openError = ref<string | null>(null);

async function openFolder(path: string) {
  openingFolder.value = true;
  openError.value = null;
  try {
    open(await store.openLocal(path));
  } catch (e) {
    openError.value = errorMessage(e);
    if (macDesktop) toast.error(`Could not open ${path}: ${openError.value}`);
  } finally {
    openingFolder.value = false;
  }
}

/** Open project…: a folder on this machine, from the Mac app's picker or a typed path. */
async function openProject() {
  if (!macDesktop) return toggle("open");
  if (openingFolder.value) return;
  try {
    const path = await store.pickFolder();
    if (path) await openFolder(path);
  } catch (e) {
    toast.error(`Could not open the folder picker: ${errorMessage(e)}`);
  }
}

const cloneInput = ref("");
const cloning = ref(false);
const cloneError = ref<string | null>(null);
/** `owner/name`, from either that form or a GitHub URL; null when it's neither. */
const cloneRepo = computed(() => {
  const m = cloneInput.value
    .trim()
    .match(/^(?:https?:\/\/github\.com\/)?([\w.-]+)\/([\w.-]+?)(?:\.git)?\/?$/);
  return m ? `${m[1]}/${m[2]}` : null;
});

async function clone() {
  if (!cloneRepo.value || cloning.value) return;
  cloning.value = true;
  cloneError.value = null;
  try {
    const created = await store.cloneRepo(cloneRepo.value);
    cloneInput.value = "";
    open(created);
  } catch (e) {
    cloneError.value = errorMessage(e);
  } finally {
    cloning.value = false;
  }
}

function created(project: Project) {
  open(project);
}

/** Newest first, capped: the daemon and the store append new projects to the end. */
const RECENT_LIMIT = 5;
const recent = computed(() => [...store.projects].reverse().slice(0, RECENT_LIMIT));

const STATUS_COLOR = {
  starting: "warning",
  ready: "success",
  crashed: "error",
  needsSetup: "neutral",
} as const satisfies Record<Project["devserver"], string>;

const inviteProject = ref<Project | null>(null);
const connectProject = ref<Project | null>(null);
const pendingDelete = ref<Project | null>(null);
const deleting = ref(false);

function actionsFor(project: Project): DropdownMenuItem[] {
  return [
    ...(project.repo
      ? []
      : [{ label: "Connect to GitHub", icon: "i-hugeicons-github", onSelect: () => (connectProject.value = project) }]),
    { label: "Invite", icon: "i-hugeicons-user-add-01", onSelect: () => (inviteProject.value = project) },
    {
      label: project.local ? "Remove from orso" : "Delete",
      icon: "i-hugeicons-delete-02",
      color: "error",
      onSelect: () => (pendingDelete.value = project),
    },
  ];
}

onMounted(() => {
  if (!store.loaded) void store.load();
});

async function confirmDelete() {
  const target = pendingDelete.value;
  if (!target) return;
  deleting.value = true;
  try {
    await store.remove(target.id);
    emit("deleted", target.id);
    toast.success(target.local ? `Removed ${target.name}` : `Deleted ${target.name}`);
  } catch (e) {
    toast.error(`Could not delete ${target.name}: ${errorMessage(e)}`);
  } finally {
    deleting.value = false;
    pendingDelete.value = null;
  }
}

function open(project: Project) {
  void router.push(projectPath(project.id));
}
</script>

<template>
  <!-- The window's canvas: see-through in the macOS app, so the desktop blur shows. -->
  <div class="bg-canvas flex h-full flex-col">
    <!-- One title-bar row. On macOS it is the drag region and clears the traffic lights. -->
    <div
      class="relative z-10 flex h-11 shrink-0 items-start justify-end bg-canvas pt-1"
      :class="macDesktop ? 'pr-3 fullscreen:hidden' : 'px-3'"
      :data-tauri-drag-region="macDesktop ? '' : undefined"
      data-testid="page-header"
    >
      <div
        class="pointer-events-none absolute inset-x-0 top-full h-6 bg-linear-to-b from-[var(--canvas,var(--background))] to-transparent"
        aria-hidden="true"
      />
      <div class="flex items-center gap-2" data-testid="account-slot">
        <GithubAccount />
      </div>
    </div>
    <div class="relative min-h-0 flex-1 overflow-y-auto" data-testid="projects-scroll">
      <div class="mx-auto flex w-full max-w-lg flex-col gap-8 px-10 pt-16 pb-16">
        <header data-testid="home-brand">
          <BearMark class="size-14 shrink-0" data-testid="home-logo" />
          <h1 class="sr-only">orso</h1>
        </header>

        <!-- Start actions: Open project… is the main one; New and Clone swap the view below. -->
        <!-- Hidden inside a start view: its back button returns here. -->
        <div v-if="view === 'recent'" class="grid grid-cols-3 gap-2" data-testid="home-actions">
          <UButton
            block
            class="rounded-full"
            icon="i-hugeicons-folder-open"
            label="Open project…"
            :loading="openingFolder"
            @click="openProject"
          />
          <UButton
            v-for="a in TOGGLES"
            :key="a.view"
            block
            color="neutral"
            variant="soft"
            class="rounded-full"
            :icon="a.icon"
            :label="a.label"
            @click="toggle(a.view)"
          />
        </div>

        <section v-if="view === 'open'" class="flex flex-col gap-2" data-testid="home-open">
          <div class="flex items-center gap-2">
            <UButton v-bind="BACK" @click="view = 'recent'" />
            <h2 class="text-highlighted text-lg font-medium">Open a folder</h2>
          </div>
          <form class="flex gap-2" @submit.prevent="openFolder(folderPath.trim())">
            <UInput
              v-model="folderPath"
              class="min-w-0 flex-1"
              placeholder="/Users/you/Sites/my-site"
              aria-label="Folder path"
              :disabled="openingFolder"
            />
            <UButton type="submit" label="Open" :loading="openingFolder" :disabled="!folderPath.trim() || openingFolder" />
          </form>
          <p class="text-muted text-xs">The site's git repository on this computer. It stays where it is.</p>
          <p v-if="openError" class="text-error text-sm" role="alert">{{ openError }}</p>
        </section>

        <section v-else-if="view === 'new'" class="flex flex-col gap-3" data-testid="home-new">
          <!-- The heading sits outside the gallery, so its buttons are only the templates. -->
          <div class="flex items-center gap-2">
            <UButton v-bind="BACK" @click="view = 'recent'" />
            <h2 class="text-highlighted text-lg font-medium">Create from a template</h2>
          </div>
          <TemplateGallery :heading="false" @created="created" />
        </section>

        <section v-else-if="view === 'clone'" class="flex flex-col gap-3" data-testid="home-clone">
          <div class="flex items-center gap-2">
            <UButton v-bind="BACK" @click="view = 'recent'" />
            <h2 class="text-highlighted text-lg font-medium">Clone a repository</h2>
          </div>
          <form class="flex flex-col gap-2" @submit.prevent="clone">
            <div class="flex gap-2">
              <UInput
                v-model="cloneInput"
                class="min-w-0 flex-1"
                placeholder="owner/name or https://github.com/owner/name"
                aria-label="Repository"
                :disabled="cloning"
              />
              <UButton type="submit" label="Clone" :loading="cloning" :disabled="!cloneRepo || cloning" />
            </div>
            <p v-if="cloneError" class="text-error text-sm" role="alert">{{ cloneError }}</p>
          </form>
          <RepoBrowser class="mt-3">
            <template #heading>
              <h3 class="text-muted text-sm font-medium">Your repositories</h3>
            </template>
          </RepoBrowser>
        </section>

        <section v-else class="flex flex-col gap-3" data-testid="home-recent">
          <h2 class="text-muted text-sm font-medium">Recent projects</h2>

          <p v-if="store.error" class="text-error text-sm" role="alert">
            {{ store.error }}
            <UButton variant="link" size="sm" label="Retry" @click="store.load()" />
          </p>

          <div v-if="store.loading && !store.loaded" class="flex flex-col gap-2">
            <USkeleton v-for="n in 3" :key="n" class="h-14 w-full" />
          </div>

          <p
            v-else-if="store.loaded && store.projects.length === 0"
            class="text-muted text-sm"
          >
            No projects yet.
          </p>

          <UCard
            v-else
            :ui="{ body: 'divide-y divide-default p-0 sm:p-0' }"
            data-testid="project-grid"
          >
            <div
              v-for="project in recent"
              :key="project.id"
              :data-testid="`project-${project.id}`"
              class="flex items-center gap-3 px-4 py-2.5"
            >
              <span class="flex" :title="STATUS_LABEL[project.devserver]" data-testid="project-status">
                <UChip
                  standalone
                  inset
                  size="md"
                  :color="STATUS_COLOR[project.devserver]"
                  :ui="{ base: project.devserver === 'starting' ? 'animate-pulse' : undefined }"
                />
                <span class="sr-only">{{ STATUS_LABEL[project.devserver] }}</span>
              </span>
              <span class="min-w-0 flex-1">
                <span class="text-highlighted block truncate text-sm">{{ project.name }}</span>
                <span v-if="project.repo" class="text-muted block truncate text-xs">
                  {{ project.repo }}
                </span>
              </span>
              <div class="flex items-center gap-1">
                <UButton
                  color="neutral"
                  variant="outline"
                  size="sm"
                  label="Open"
                  :to="projectPath(project.id)"
                  :aria-label="`Open ${project.name}`"
                />
                <UDropdownMenu :items="actionsFor(project)" :content="{ align: 'end' }">
                  <UButton
                    color="neutral"
                    variant="outline"
                    size="sm"
                    icon="i-hugeicons-more-vertical"
                    :aria-label="`Actions for ${project.name}`"
                    @keydown.enter.stop
                  />
                </UDropdownMenu>
              </div>
            </div>
          </UCard>
        </section>

      </div>
    </div>
  </div>

  <InviteDialog
    v-if="inviteProject"
    :open="inviteProject !== null"
    :name="inviteProject.name"
    :repo="inviteProject.repo"
    @update:open="(o) => !o && (inviteProject = null)"
  />

  <ConnectGithubDialog
    v-if="connectProject"
    :open="connectProject !== null"
    :project="connectProject"
    @update:open="(o) => !o && (connectProject = null)"
  />

  <UModal
    :ui="{ content: 'max-w-md' }"
    :open="pendingDelete !== null"
    :title="pendingDelete?.local ? `Remove ${pendingDelete?.name} from orso?` : `Delete ${pendingDelete?.name}?`"
    :description="
      pendingDelete?.local
        ? 'This stops the dev server and forgets the project. Its folder and files stay where they are.'
        : 'This stops the dev server and permanently removes the project\'s files, including its checkpoints. This cannot be undone.'
    "
    :close="false"
    @update:open="(o) => !o && (pendingDelete = null)"
  >
    <template #footer>
      <div class="flex w-full justify-end gap-2">
        <UButton color="neutral" variant="outline" label="Cancel" @click="pendingDelete = null" />
        <UButton
          color="error"
          :label="pendingDelete?.local ? 'Remove' : 'Delete project'"
          :loading="deleting"
          :disabled="deleting"
          @click="confirmDelete"
        />
      </div>
    </template>
  </UModal>
</template>
