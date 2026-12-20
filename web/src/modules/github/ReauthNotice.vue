<script setup lang="ts">
// #535 F3.2: shown at the sign-in prompt after the daemon dropped a sign-in made with orso's old
// OAuth app, so the person knows why and removes that app's access on GitHub.
import { useGithubStore } from "./store";

const gh = useGithubStore();
</script>

<template>
  <!-- shortcut: the notice only follows orso's own app, which only exists on github.com; take WebURL from the daemon if that changes. -->
  <p v-if="gh.notice === 'reauthRepoAccess'" class="text-default" data-testid="github-reauth-notice">
    orso now asks GitHub for access to only the repositories you choose. Sign in again to pick them, then remove the
    old orso app under
    <a
      href="https://github.com/settings/applications"
      target="_blank"
      rel="noopener noreferrer"
      class="text-highlighted underline underline-offset-4"
      >GitHub → Settings → Applications → Authorized OAuth Apps</a
    >.
  </p>
</template>
