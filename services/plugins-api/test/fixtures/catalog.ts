import type { SourceEntry } from "../../src/catalog-types.ts";

export const catalog: SourceEntry[] = [
  {
    id: "resend",
    name: "Resend",
    category: "email",
    summary: "Send transactional email.",
    when_to_suggest: "The site needs a contact form.",
    logo: "resend.svg",
    partner: { referral_url: "https://resend.com/?ref=orso", disclosure: "Orso earns a referral fee." },
    skill: { file: "skill-1.0.0.tar.gz", sha256: "39e921c4a87cf11d04a56644024225c84562311e904ae072a0b068b7bd8a9875" },
    mcp: {
      transport: "stdio",
      package: "resend-mcp@1.4.2",
      env: [{ name: "RESEND_KEY", label: "API key", secret: true }],
    },
    min_app_version: "1.2.3",
  },
];
