import { computed, toValue, type MaybeRefOrGetter } from "vue";
import { useMutation, useQuery, useQueryClient } from "@tanstack/vue-query";
import { useDaemon } from "@/infrastructure";

export const pluginKeys = {
  catalog: () => ["plugins", "catalog"] as const,
  project: (id: string) => ["plugins", "project", id] as const,
};

/** The signed catalog (remote, cached or bundled); the daemon does the caching. */
export function usePluginCatalog() {
  const daemon = useDaemon();
  return useQuery({
    queryKey: pluginKeys.catalog(),
    queryFn: () => daemon.api.pluginCatalog(),
    staleTime: 60_000,
    retry: false,
  });
}

/** What is connected in `projectId`, and which skill folders exist on disk. */
export function useProjectPlugins(projectId: MaybeRefOrGetter<string>) {
  const daemon = useDaemon();
  return useQuery({
    queryKey: computed(() => pluginKeys.project(toValue(projectId))),
    queryFn: () => daemon.api.projectPlugins(toValue(projectId)),
    retry: false,
  });
}

export function useInstallPlugin(projectId: MaybeRefOrGetter<string>) {
  const daemon = useDaemon();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (pluginId: string) => daemon.api.installPlugin(toValue(projectId), pluginId),
    onSuccess: () => client.invalidateQueries({ queryKey: pluginKeys.project(toValue(projectId)) }),
  });
}

export function useUninstallPlugin(projectId: MaybeRefOrGetter<string>) {
  const daemon = useDaemon();
  const client = useQueryClient();
  return useMutation({
    mutationFn: (v: { pluginId: string; removeSkill: boolean }) =>
      daemon.api.uninstallPlugin(toValue(projectId), v.pluginId, v.removeSkill),
    onSuccess: () => client.invalidateQueries({ queryKey: pluginKeys.project(toValue(projectId)) }),
  });
}
