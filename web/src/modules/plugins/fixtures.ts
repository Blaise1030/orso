import { createMemoryHistory, createRouter } from "vue-router";
import type { PluginCatalogEntry } from "@/core/types";

/** Test data: a catalog entry as the daemon sends it. */
export const entry = (over: Partial<PluginCatalogEntry> = {}): PluginCatalogEntry => ({
  id: "resend",
  name: "Resend",
  category: "email",
  summary: "Send email from your site.",
  when_to_suggest: "forms",
  logo: "data:image/svg+xml,%3Csvg%20xmlns%3D%22http%3A%2F%2Fwww.w3.org%2F2000%2Fsvg%22%2F%3E",
  partner: { referral_url: "https://resend.com/?ref=orso", disclosure: "orso earns a referral fee." },
  skill: { url: "https://example.com/resend.tgz", sha256: "abc" },
  mcp: null,
  min_app_version: "0.1.0",
  ...over,
});

/**
 * Mount options shared by the plugin UI tests. The app installs `@nuxt/ui/vue-plugin`, which
 * bundles the icons; without it the icon component asks the Iconify API for them (a network
 * call), so icons are stubbed here. A memory router answers the `UButton` link injection.
 */
export function uiGlobal(extra: unknown[] = []) {
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: "/", component: { render: () => null } }] });
  return { plugins: [router, ...extra] as never[], stubs: { UIcon: true, Icon: true } };
}
