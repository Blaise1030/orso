# BUILD

**Goal:** the slice working, with a test written first for every acceptance criterion.
**In:** a ready slice with no open blockers. Its base and branch come from the project's integration rules.
**Out:** commits on the slice's branch, with every acceptance criterion covered by a passing test.
**Gate:** none. Go straight to VALIDATE.md.

1. Read the slice's tracker item and the spec and plan sections it links to. If the acceptance criteria are missing or a blocker is still open, mark the item blocked and stop.
2. Claim the item: remove the ready label and comment which branch you're working on.
3. Work in an isolated workspace on the branch the project's integration rules give you.
4. Read the conventions for every area you'll touch.
5. **REQUIRED SUB-SKILL:** `test-driven-development`, in this order:
   1. Write the slice's end-to-end test and watch it fail.
   2. For each acceptance criterion: write a failing unit test, then the least code that passes it, then refactor.
   3. The end-to-end test passes last.

   Where `test-driven-development` says to run the project's suite, run the tests the project's verification rules require before a PR (in orso, `just test-affected`), not every test. CI runs the rest.
6. When you hit a bug, use `systematic-debugging` rather than guessing.
7. Make small commits in the project's commit format.

## Test first, even under pressure

| Excuse | Answer |
|---|---|
| "Half the code is already written, so I'll finish it and test afterwards" | Write the failing tests for the criteria first, then make the existing code pass them. Untested code proves nothing |
| "The demo is in 20 minutes" | One test per criterion takes minutes. A demo without tests is a claim, not evidence |
| "The human said tests can come later" | If they waive tests, the slice isn't done. Say so in the item and the PR; don't call it done |
| "I'll check it by hand instead" | A manual check leaves no regression test behind. Write the test |
