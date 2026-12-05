# RELEASE

**Goal:** a release that passes the project's release checklist, reported where the human merges it.
**In:** merged work and the project's pending release, for example an open release PR. If there's no pending release, tell the human and stop.
**Out:** a report on the release, plus any follow-up PRs the checklist asks for.
**Gate:** 🧑 the human merges, tags and publishes. `/shipkit` never does.

1. Run each item of the project's release checklist on the release candidate. Record the real result of each one, or "skipped: <reason>" when a tool is missing.
2. **Security:** a high or critical finding marks the release blocked. Stop there.
3. **Regression:** a failure becomes a tracker item with the ready label, so `/buildkit` can fix it. Stop there.
4. **Announcements and docs:** make the changes the checklist names in one PR, using the demos from the merged slices.
5. Post the report on the release (checks, results, the follow-up PR) and ask the human to merge. Stop.
