# SPEC

**Goal:** an approved spec whose acceptance criteria can each become a test.
**In:** an idea, or a tracker item.
**Out:** a spec from [templates/spec.md](templates/spec.md), saved where the project keeps specs.
**Gate:** 🧑 approve the spec.

1. Use the `brainstorming` skill to pin down intent, users and scope. If the idea is still vague after one round, use `grilling`. Stop at its spec: ignore its hand-off to `writing-plans`. The next step is this phase's gate, then PLAN.
2. Read the conventions for every area the feature touches, and list those areas in the spec.
3. Write each flow as `actor does X → sees Y`. Every flow must be observable through the product's UI or API.
4. Give each flow Given/When/Then acceptance criteria that a test can check. Anything that can't be tested goes under Out of scope or Open questions.
5. If the work started from a tracker item, link the spec on it.
6. **REQUIRED SUB-SKILL:** `elephant-goldfish-review` on the spec (`comprehension`, `zoom_out`). Resolve every finding, and list them with their resolutions for the human.
7. Present the spec and ask: "Approve this spec, or what should change?" Stop.
