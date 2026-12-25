import { ref } from "vue";
import { errorMessage } from "@orso/utils";
import type { Project } from "@/core/types";
import { ApiError } from "@/infrastructure";
import { useGithubStore } from "@/modules/github";
import { useProjectsStore } from "./store";

export interface NewRepo {
  name: string;
  isPrivate: boolean;
}

/** Names orso can create and then connect: GitHub's characters, as the daemon checks them. */
export const validRepoName = (name: string) => /^(?!-|\.{1,2}$)[\w.-]{1,100}$/.test(name) && !/\.git$/i.test(name);

/** GitHub's documented prefill for its new-repository form; the writer can change any of it there. */
export const newRepoUrl = ({ name, isPrivate }: NewRepo) =>
  `https://github.com/new?${new URLSearchParams({ name, owner: "@me", visibility: isPrivate ? "private" : "public" })}`;

/**
 * Puts a local site on GitHub: creates the repository when it's a new one, then connects it (links
 * it, and uploads the site when the repository is empty). `upload` again retries from the step
 * that failed. With `retryRepo`, it starts as a linked site whose upload never happened.
 */
export function useGithubUpload(retryRepo?: string) {
  const gh = useGithubStore();
  const projects = useProjectsStore();

  /** `owner/name` of the repository the site goes to. */
  const repo = ref(retryRepo ?? "");
  /** The repository to create first; null for one that was already on GitHub. */
  const newRepo = ref<NewRepo | null>(null);
  /** `newRepo` is on GitHub now, so Retry only connects. */
  const created = ref(false);
  /** The repository is decided: orso made it, or the site is linked to it. Choosing another would
   *  leave a stray one, or be refused. */
  const settled = ref(Boolean(retryRepo));
  const running = ref(false);
  /** Whether connecting pushed the site (an empty repo) or only linked it (one with its history). */
  const uploaded = ref(false);
  /** The words for a site linked to `name` whose upload failed (or never happened). */
  const notUploaded = (name: string) => `Your site is linked to ${name}, but it wasn't uploaded.`;
  /** Why the last upload failed, for the dialog to show (a toast would sit behind the modal). */
  const error = ref<string | null>(retryRepo ? notUploaded(retryRepo) : null);
  /** What git or GitHub said, under the plain error when it isn't plain itself. */
  const detail = ref<string | null>(null);
  /** Trying again may work: git, GitHub or the network failed, or the writer can fix the cause. */
  const retry = ref(Boolean(retryRepo));
  /** The refusals that have their own way on: two to create a repository, one to upload a workflow file. */
  const refused = ref<"name_taken" | "create_not_allowed" | "workflow_not_allowed" | null>(null);

  function clear() {
    error.value = null;
    detail.value = null;
    refused.value = null;
    retry.value = false;
  }

  /** Aim at a repository already on GitHub (`owner/name`), or at one to create. */
  function choose(target: string | NewRepo) {
    clear();
    newRepo.value = typeof target === "string" ? null : target;
    repo.value = typeof target === "string" ? target : `${gh.user?.login}/${target.name}`;
  }

  function createFailed(e: unknown) {
    const reason = e instanceof ApiError ? e.reason : undefined;
    if (reason === "name_taken") {
      refused.value = reason;
      error.value = `You already have a repository named ${newRepo.value?.name}. Choose another name, or search for it in the list below and pick it.${gh.manageAccessUrl ? " If it isn't there, give orso access to it." : ""}`;
    } else if (reason === "create_not_allowed") {
      refused.value = reason;
      retry.value = true;
      error.value = "orso needs your permission to create repositories.";
    } else {
      retry.value = !(e instanceof ApiError) || e.status >= 500;
      error.value = `Couldn't create ${repo.value}.`;
      detail.value = errorMessage(e);
    }
  }

  function connectFailed(e: unknown, project: Project) {
    const reason = e instanceof ApiError ? e.reason : undefined;
    if (reason === "has_origin") {
      retry.value = false;
      const made = created.value ? `${repo.value} was created, but ` : "";
      error.value = `${made}${project.name} is already connected somewhere else, so it can't be put on GitHub from here.`;
      return;
    }
    if (reason === "workflow_not_allowed") {
      settled.value = true;
      retry.value = true;
      refused.value = reason;
      error.value = errorMessage(e);
      return;
    }
    // A repository orso just made is empty, so no refusal of it is final.
    retry.value = created.value || !(e instanceof ApiError) || e.status >= 500;
    if (!retry.value) {
      error.value = errorMessage(e);
      return;
    }
    detail.value = errorMessage(e);
    if (reason === "push_failed") {
      settled.value = true;
      error.value = notUploaded(repo.value);
    } else if (created.value) error.value = `${repo.value} was created, but orso couldn't connect your site to it.`;
    else error.value = `Couldn't connect to ${repo.value}.`;
  }

  /** The daemon has no usable GitHub session any more: reading that makes the dialog ask for sign-in. */
  async function recheckSignIn(e: unknown) {
    if (!(e instanceof ApiError) || !e.needsGithubSignIn) return;
    await gh.load().catch(() => {});
    if (!gh.user) clear();
  }

  /** Runs the steps that are left; true once the site is on GitHub. */
  async function upload(project: Project): Promise<boolean> {
    if (running.value) return false;
    running.value = true;
    error.value = null;
    detail.value = null;
    refused.value = null;
    try {
      if (newRepo.value && !created.value) {
        try {
          const confirmed = repo.value;
          repo.value = (await gh.createRepo(newRepo.value.name, newRepo.value.isPrivate)).fullName;
          created.value = settled.value = true;
          // The GitHub account changed since the writer confirmed: ask again before uploading.
          if (repo.value.toLowerCase() !== confirmed.toLowerCase()) {
            retry.value = false;
            error.value = `GitHub created ${repo.value}, not ${confirmed}. Choose Confirm to upload your site there.`;
            return false;
          }
        } catch (e) {
          createFailed(e);
          await recheckSignIn(e);
          return false;
        }
      }
      uploaded.value = (await projects.connectRepo(project.id, repo.value)).uploaded;
      return true;
    } catch (e) {
      connectFailed(e, project);
      await recheckSignIn(e);
      return false;
    } finally {
      running.value = false;
    }
  }

  return { repo, newRepo, settled, running, uploaded, error, detail, retry, refused, clear, choose, upload };
}
