# PLAN

**Goal:** a slice plan the human approved, mirrored in the tracker.
**In:** a spec with `Status: approved`. If it isn't approved, present it at the spec gate.
**Out:** a plan from [templates/plan.md](templates/plan.md), saved where the project keeps plans. Plus a parent tracker item and one item per slice.
**Gate:** 🧑 approve the plan.

## Slice

A slice is one flow from the spec, end to end: from the entry point to the observable outcome, through every layer that flow needs and nothing more. It ships as one reviewable change and carries a test that proves the flow.

- **Slice 1 is the walking skeleton:** the thinnest end-to-end version of the main flow. It creates the schema and types the later slices extend.
- **Split by flow, never by layer.** There are no "database", "API", "types" or "foundation" slices. If a flow is too big, ship its happy path first and its edge cases as later slices.
- **Dependencies are slice ids,** listed only when the flow really needs the other slice. Slices that don't depend on each other run in parallel.
- **No end-to-end harness yet?** Then slice 0 sets one up: a runner, one smoke test that runs in CI, and a short conventions note. Every other slice depends on it.
- **Fill in for each slice:** the owner and any shared seams, from the project's ownership rules.

**REQUIRED SUB-SKILL:** `elephant-goldfish-review` on the plan (`zoom_out`, `design_critic`), with the project's architecture rules as the rules it must follow. Resolve every finding.

Present the plan, with the goldfish findings and their resolutions, and ask for approval. Stop. On approval, set `Status: approved (<date>)`.

## Track

Use the project's tracker. If the project doesn't name one, ask.

1. **Parent item:** the feature name, linking the spec and the plan.
2. **One item per slice.** The body is the slice section copied as written, then the definition of done, then `Blocked by: <ids>`. Give the project's ready label only to slices with no open blockers.
3. Write each slice's tracker id back into the plan.
4. Commit the spec and the plan, and open a PR for them as the project's rules say. Slices don't wait for that PR to merge.
