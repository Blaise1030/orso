# VALIDATE

**Goal:** proof that the slice works: required checks green, a demo for UI changes, and a draft PR.
**In:** a built branch.
**Out:** a draft PR whose evidence is real command output.
**Gate:** none. Go straight to review.md.

1. **Evidence before claims.** Never say a check passes unless you ran it in this phase and read its output.
   - Run every check the project requires, plus this slice's end-to-end test, on the current commit.
   - For each one: run the whole command, read the output and the exit code, count the failures. Then report what it showed: "34/34 pass", or the failures by name.
   - Output from before your last change doesn't count. Neither does a subagent's report that something passed: check it yourself.
   - Not "should pass", "looks fine" or "probably". If you didn't run it, say it wasn't run.
2. If a check fails, go back to BUILD for that failure. A test the project lists as known-flaky gets one rerun on its own first.
3. **If the slice changes UI,** record a short demo of the flow with `recording-product-demos` and save it where the project keeps demos.
4. Open a **draft** PR against the target from the integration rules.
   - Write the title and body in the project's PR format, and fill every section of its template.
   - Link the slice's tracker item.
   - Under testing, put the commands and their real results. List anything you didn't run as not run.
