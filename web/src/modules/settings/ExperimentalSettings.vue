<script setup lang="ts">
import USwitch from "@nuxt/ui/components/Switch.vue";
import { isFeatureOn, setFeature } from "@/lib/features";
import SettingsRow from "./SettingsRow.vue";
import SettingsSection from "./SettingsSection.vue";

/** Features still being built: hidden until the designer turns them on here. Saved per machine. */
</script>

<template>
  <div class="flex flex-col gap-5" data-testid="experimental-settings">
    <SettingsSection label="Features in progress" icon="i-hugeicons-test-tube-01">
      <SettingsRow
        icon="i-hugeicons-puzzle"
        title="Plugins"
        description="Adds a Plugins tab to each project, where you connect plugins to your site. Still in progress, so it's off by default."
      >
        <template #actions>
          <USwitch
            :model-value="isFeatureOn('plugins')"
            aria-label="Plugins"
            data-testid="experimental-plugins"
            @update:model-value="(on: boolean) => setFeature('plugins', on)"
          />
        </template>
      </SettingsRow>
    </SettingsSection>
  </div>
</template>
