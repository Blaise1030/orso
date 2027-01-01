import type { PostHog } from "posthog-js";
import { site } from "../site";

/** PostHog's public project key: safe in client code, it can only send events. */
const KEY = "phc_mT7pjPct8DY6meAwzu9RPCfyN3rjaBKB83FEx9nbXEjJ";

/** The visitor's cookie choice (CookieBanner.vue). Storing the choice itself needs no consent. */
const CONSENT_KEY = "orso-cookie-consent";
export type Consent = "accepted" | "declined";

export function consent(): Consent | null {
  try {
    const value = localStorage.getItem(CONSENT_KEY);
    return value === "accepted" || value === "declined" ? value : null;
  } catch {
    return null; // storage blocked: ask again, count without cookies meanwhile
  }
}

/** Until a visitor accepts, PostHog keeps its ID in memory only: each visit counts, nothing is stored. */
const persistence = () => (consent() === "accepted" ? "localStorage+cookie" : "memory");

/**
 * Only the live site counts: not `astro dev`, not a preview inside orso, and not the copy of the
 * landing page embedded in the /try demo (which would count every demo visit twice).
 * `import.meta.env.DEV` keeps PostHog, including feature-flag requests, off every local preview.
 */
const live = () =>
  !import.meta.env.DEV && location.hostname === new URL(site.url).hostname && window.self === window.top;

let started = false;
let client: PostHog | undefined;
let loading: Promise<void> | undefined;

/** Page views (including ClientRouter navigations), UTM tags and referrers. */
export function startAnalytics() {
  if (started || loading || !live()) return;
  loading = import("posthog-js").then(({ default: posthog }) => {
    if (!live()) return;
    client = posthog;
    started = true;
    posthog.init(KEY, {
      // PostHog's managed reverse proxy: a DNS-only CNAME in Cloudflare. ui_host keeps links to the PostHog app working.
      api_host: "https://hello.projectorso.cc",
      ui_host: "https://us.posthog.com",
      defaults: "2025-05-24",
      persistence: persistence(),
      autocapture: false,
      // Core Web Vitals (LCP, INP, CLS, FCP) from real visitors: PostHog's Web analytics › Web vitals tab.
      capture_performance: { web_vitals: true },
      disable_session_recording: true,
    });
    posthog.set_config({ persistence: persistence() });
  });
}

export function setConsent(value: Consent) {
  try {
    localStorage.setItem(CONSENT_KEY, value);
  } catch {
    // storage blocked: the choice lasts for this page only
  }
  if (started && client) client.set_config({ persistence: value === "accepted" ? "localStorage+cookie" : "memory" });
}

export function track(event: string, properties?: Record<string, unknown>) {
  if (started && client) client.capture(event, properties);
}
