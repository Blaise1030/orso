import type { SourceEntry } from "./catalog-types.ts";

export const catalog: SourceEntry[] = [
  {
    // First-party, not a partner: no referral, so no Partner badge. The app also bundles this
    // entry and its tarball (src/plugins/bundled-catalog.json); keep the two in step.
    id: "contact-form",
    name: "Contact form",
    category: "email",
    summary:
      "Add a contact form that emails each message to you through Web3Forms. No server or sign-up flow needed: just your email address.",
    when_to_suggest: "The site needs a contact, enquiry or get-in-touch form, or a form has nowhere to send its data.",
    logo: "data:image/svg+xml,%3Csvg%20xmlns='http://www.w3.org/2000/svg'%20viewBox='0%200%2032%2032'%3E%3Crect%20width='32'%20height='32'%20rx='8'%20fill='%2318181b'/%3E%3Crect%20x='8'%20y='10'%20width='16'%20height='12'%20rx='2'%20fill='none'%20stroke='%23fff'%20stroke-width='1.75'/%3E%3Cpath%20d='m8.5%2011%207.5%206%207.5-6'%20fill='none'%20stroke='%23fff'%20stroke-width='1.75'%20stroke-linecap='round'%20stroke-linejoin='round'/%3E%3C/svg%3E",
    partner: null,
    skill: { file: "skill-1.0.0.tar.gz", sha256: "c433b7d2656ad2d5fb094f6b2ede317ffe9a2848fc05c87e2b22456c4f69805c" },
    min_app_version: "0.1.0",
  },
];
