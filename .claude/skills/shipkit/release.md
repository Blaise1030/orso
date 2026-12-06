# RELEASE

**Goal:** a release that passes the project's release checklist and is deployed in the planned order, reported where the human merges and deploys it.
**In:** merged work, the plan's deployment item, and the project's pending release, for example an open release PR. If there's no pending release, tell the human and stop.
**Out:** a report on the release, plus any follow-up PRs the checklist asks for.
**Gate:** 🧑 the human merges, tags, publishes and deploys. `/shipkit` never does.

1. Run each item of the project's release checklist on the release candidate (each repo's checklist, with more than one repo). Record the real result of each one, or "skipped: <reason>" when a tool is missing.
2. **Security:** a high or critical finding marks the release blocked. Stop there.
3. **Regression:** a failure becomes a tracker item with the ready label, so `/buildkit` can fix it. Stop there.
4. **Deployment:** collect the `Deploy:` section of every merged slice PR. Add each step that isn't in the deployment item yet, in its place in the order, and strike through steps for slices that didn't ship. If there's no deployment item and a PR lists a step, create the item now (plan.md § Track). A line still marked `⚠️ confirm` blocks the release: ask its owner. Stop there.
5. **Announcements and docs:** make the changes the checklist names in one PR, using the demos from the merged slices.
6. Post the report on the release (checks, results, the deployment steps in order, the follow-up PR) and ask the human to merge and deploy, ticking each deployment step as it's done. Stop.
