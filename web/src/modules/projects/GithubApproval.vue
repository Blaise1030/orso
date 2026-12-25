<script setup lang="ts">
import UButton from "@nuxt/ui/components/Button.vue";
import { useGithubStore } from "@/modules/github";

/** How to give orso the permission GitHub refused it for: to create `repo`, or to upload a workflow file to it. */
defineProps<{ refused: "create_not_allowed" | "workflow_not_allowed"; repo: string }>();
/** Default: another way on, after the text. `actions`: buttons beside Approve on GitHub. */
defineSlots<{ default?: () => unknown; actions?: () => unknown }>();
const gh = useGithubStore();
</script>

<template>
  <div class="flex flex-col gap-3" data-testid="connect-github-approve">
    <p class="text-default text-sm">
      <template v-if="refused === 'workflow_not_allowed'">Your site is linked to {{ repo }}. </template>
      <template v-if="gh.manageAccessUrl">
        <!-- GitHub answers the same when orso's app isn't installed and when it may not create repositories. -->
        Approve orso's new permissions on GitHub{{
          refused === "create_not_allowed" ? ", or install orso there if you haven't" : ""
        }}, then choose Retry. If there's nothing to approve, ask whoever set up orso's GitHub access.
      </template>
      <template v-else>Ask whoever set up orso's GitHub access, then choose Retry.</template>
      <slot />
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
      <slot name="actions" />
    </div>
  </div>
</template>
