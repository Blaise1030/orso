import type { PluginCatalogEntry } from "@/core/types";

/** Test data: a catalog entry as the daemon sends it. */
export const entry = (over: Partial<PluginCatalogEntry> = {}): PluginCatalogEntry => ({
  id: "resend",
  name: "Resend",
  category: "email",
  summary: "Send email from your site.",
  when_to_suggest: "forms",
  logo: "https://example.com/resend.svg",
  partner: { referral_url: "https://resend.com/?ref=orso", disclosure: "orso earns a referral fee." },
  skill: { url: "https://example.com/resend.tgz", sha256: "abc" },
  mcp: null,
  min_app_version: "0.1.0",
  ...over,
});
