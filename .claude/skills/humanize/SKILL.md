---
name: humanize
description: >
  Write and present work so a tired human can approve it without rubber-stamping.
  Use whenever addressing a human at a gate or in chat — specs, plans, PR bodies,
  review summaries, merge tables, status reports — or when shipkit/buildkit require
  it. Also use when output is a wall of text, buries the behaviour change, reprints
  a full artifact, or dumps open questions instead of picking defaults.
---

# Humanize

The generic skill for human-facing writing in shipit. Dense walls of text cause review fatigue and rubber-stamping. Treat scannability as how you work, not as a section of the project's SDLC. Project PR/test templates and required pasted evidence still win when they conflict — put evidence where those rules say, and keep the surrounding narrative short.

Write as if the reader saw none of the working thread. Do the cognitive prep before they see it.

## Readable for humans

- **Progressive disclosure.** Full detail lives in the artifact on disk (spec, plan, PR). At a gate or in chat, lead with a short brief a tired reviewer can act on; link or point to the rest. On revisions, show the delta, not a reprint.
- **Confirm before you generate.** Align on goal, non-goals and affected areas before writing a long draft. Don't burn a full spec (or plan) on a misunderstood scope.
- **Artifacts over narrative.** Prefer tables, checklists, diagrams, or type/JSON shapes when they carry the idea faster than paragraphs. Keep explanations short; make the behaviour change easy to spot.
- **Only escalate real decisions.** Pick defaults for the rest and write them into the artifact. Open questions are for judgement calls, not for dumping uncertainty.
- **Compress before you ping.** After goldfish (or your own pass), collapse anything too dense for a human gate before asking for approval.
