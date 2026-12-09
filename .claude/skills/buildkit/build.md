# BUILD

**Goal:** the work working, with a test written first for every acceptance criterion.
**In:** one item (a tracker item, a `/shipkit` slice, or a confirmed task) with acceptance criteria and no open blockers. Its base and branch come from the project's integration rules.
**Out:** commits on the item's branch, with every acceptance criterion covered by a passing test.
**Gate:** none. Go straight to review.md.

1. Read the item and any spec and plan sections it links to. SKILL.md's **Before building** checks have already run, so the work fits one PR and its expected outcome is confirmed. If a blocker is still open, mark the item blocked and stop.
2. If it's a tracker item, claim it: remove the ready label and comment which branch you're working on.
3. Work in an isolated workspace on the branch the project's integration rules give you.
4. Read the conventions for every area you'll touch, including where tests live.
5. Build test first, in this order:
   1. Write the item's end-to-end test and watch it fail.
   2. For each acceptance criterion, run the cycle below.
   3. The end-to-end test passes last.
6. When something breaks, follow **When something breaks** below rather than guessing.
7. Make small commits in the project's commit format.
8. **Before handing over to review.md,** run `elephant-goldfish-review` on the item's tests (`test_critic`). Give it the acceptance criteria and the changed test files only, never the production code or your reasoning. Fix every criterion with no test and every test that couldn't fail, through the cycle below: the test must fail first.

## The rule

**No production code without a failing test first.** Code written before its test gets deleted, not kept as a reference or adapted: you'd be testing after. Exploring first is fine; throw the exploration away, then start the cycle.

## The cycle

For each behaviour:

1. **Red.** Write one test for one behaviour, named for what the code should do. Read [writing-good-tests.md](writing-good-tests.md) before writing or changing any test: name the break the test catches, and exercise the real thing, not a mock.
2. **Watch it fail.** Run that test alone. It must fail, not error, with the message you expected, because the behaviour is missing rather than because of a typo. If it passes straight away, it tests something that already exists: fix the test. If it errors, fix the error and run it again.
3. **Green.** Write the least code that makes it pass. Nothing the test doesn't ask for.
4. **Watch it pass.** Run it again, with the tests around it. A test that still fails means fix the code, not the test.
5. **Refactor.** Remove duplication, improve names, extract helpers. No new behaviour. Stay green.

Run the narrowest tests while you iterate: the one test, then its file. Before moving on to REVIEW, run the tests the project's verification rules require before a PR. That is the project's suite for this change, not necessarily every test: the project's rules say which, and when it runs the rest. Report any failure by name, even one you didn't cause.

## When something breaks

**No fix before you know the root cause.** A test failure, a bug or a build error gets these four steps, in order:

1. **Root cause.** Read the whole error and stack trace. Reproduce it reliably. Check what changed recently. Trace the bad value back to where it came from, not where it surfaced.
2. **Compare.** Find similar code that works, and list every difference from the broken code.
3. **One hypothesis.** State it ("X fails because Y"), and test it with the smallest change. One variable at a time. Wrong? Form a new one; don't stack fixes.
4. **Fix with a test.** Write a failing test that reproduces the bug, then one fix for the root cause, then run the tests again.

Stop and go back to step 1 if you catch yourself trying "just one more fix", changing several things at once, or fixing without understanding why. **After 3 failed fixes, stop:** the design is probably wrong. Say so in the item and ask the human, rather than trying a fourth.

## Stuck

| Problem | Do this |
|---|---|
| Don't know how to test it | Write the API you wish existed, then the assertion first |
| The test is too complicated | The design is. Simplify the interface |
| Everything has to be mocked | The code is too coupled. Inject the dependency |
| Test setup is huge | Extract helpers. Still huge? Simplify the design |

## Test first, even under pressure

| Excuse | Answer |
|---|---|
| "Half the code is already written, so I'll finish it and test afterwards" | Write the failing tests for the criteria first, then make the existing code pass them. Untested code proves nothing |
| "Too simple to test" | Simple code breaks. The test takes a minute |
| "I'll write the tests after" | A test written after passes at once, which proves nothing. You never saw it catch the bug |
| "I already tested it by hand" | A manual check leaves no record and can't be re-run. Write the test |
| "Deleting what I wrote wastes time" | That time is spent either way. Keeping code you can't trust is the waste |
| "The demo is in 20 minutes" | One test per criterion takes minutes. A demo without tests is a claim, not evidence |
| "The human said tests can come later" | If they waive tests, the work isn't done. Say so in the item and the PR; don't call it done |

**Start over** if you notice any of these: code before its test, a new test that passed at once, a failure you can't explain, or "just this once".
