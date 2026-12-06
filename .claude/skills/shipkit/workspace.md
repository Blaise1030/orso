# WORKSPACE (more than one repo)

Read this only when the project's SDLC doc has a **Workspace** section (written by `/shipkit init workspace`). A single repo has none: skip this file, and every phase works as written.

The SDLC doc that holds the Workspace section is the **workspace doc**. It lives in one place (a hub repo, or the repo where specs and plans are kept) and holds the rules that cross repos. Each repo keeps its own SDLC doc for its own rules, and `buildkit` reads that one.

## Workspace rules

| Rule | What it answers |
|---|---|
| Repos | One row per repo: name, purpose, where its clone is or how to reach it, its SDLC doc, owner, and its repo label |
| Tracker and repo labels | The one tracker that holds the feature's items (for example the hub repo's GitHub Issues), and the label that tags an item with its repo (for example `repo:<name>`) |
| Contract | Where shapes that cross repos are written (API routes, payloads, events, shared types, package APIs), and which repo owns each kind. The repo that produces a shape owns it |
| Cross-repo order | How one repo builds on another's unmerged change (a published package, a merged API spec, a feature flag, or wait for the merge), and which kinds of change go first |
| Deployment | The workspace doc's Deployment rule orders deploys **across** repos. Each repo's own Deployment rule orders the steps inside it |

A rule the workspace doesn't state is asked, like any other rule. Never guess an order between repos.

## Per phase

**Spec.** Before step 1's "explore":
1. **Find the repos.** Pick candidates from the Repos table by purpose, then follow one hop: a repo that produces or consumes what the feature changes. With a code search across repos (an org-wide index or `gh search code`), use it to confirm, then read the files themselves. A repo that isn't in the table is named and asked about, not read.
2. **Survey each repo in its own read-only subagent,** briefed with the idea, the repo's root agent instructions and the files the search found. Each writes its findings (flows touched, `path:line`, the closest existing pattern) to a notes file and returns a short summary. The main session drafts from the notes, so raw code stays out of it.

The spec lists the repos it touches, and gains a **Contract** section: every shape that crosses repos, shown as real code or JSON, marked new or changed, with its owning repo.

**Plan.** A slice is still one user-visible flow. It ships as **one PR per repo it touches**:
- List each slice's repo items, each with its own end-to-end or contract test where that repo can prove its part, and the ids of the slice's criteria that repo proves. Every criterion of the slice is proved by at least one repo item.
- Order the items inside a slice by the cross-repo order rule. A Contract change goes first, so other repos build against it.
- Dependencies between slices stay slice ids. Dependencies inside a slice are repo items.

**Track.** All items go in the workspace's one tracker. Each repo item is its own item, tagged with its **repo label**, linked to its slice's item the way the tracker links work (sub-issues on GitHub), with `Blocked by:` listing the items it needs. The slice item carries no repo label and no ready label: it closes when its repo items do. The repo items get the ready label when their blockers are clear. The label is how agents and people filter one repo's work (`gh issue list --label repo:<name>`).

**Dispatch.** Each repo item is dispatched on its own, in a workspace of the repo its label names, and its PR closes the repo item (`Closes #<id>` on GitHub). The limit of 3 at once counts repo items. Its integration fields (branch, base, PR target) come from **that repo's** SDLC doc. It's ready when every item it's blocked by is merged, or available in a form the cross-repo order rule allows building on.

**Merge gate.** The table gains a repo column. A slice is merged when all of its repo PRs are merged.

**Release.** Run each repo's own release checklist, then the deployment item (release.md).

## Init: `/shipkit init workspace [<org or repo list>]`

Sets up the workspace doc once, in one draft PR. The same ground rules as init.md apply: the repos suggest, the owner decides.

1. **List.** From an org, list its repos (`gh repo list <org>`). Leave out archived repos and forks, and offer a cut-off for repos with no recent pushes (default: 6 months).
2. **Profile** each repo in a parallel read-only subagent, reading only: the README, the root agent instructions, the package manifest (name, and dependencies on other repos in the list), deploy files, and CODEOWNERS. Each returns one row: purpose, kind (service, package, client, docs, infra), owner, depends on, depended on by. Offer to profile a subset first (for example, repos pushed in the last 90 days) on a large org.
3. **Draft** the Repos table, and a draft order from the dependency graph: packages before the code that uses them, producers' contracts before consumers.
4. **Ask** only what the code can't answer: which repos are in scope, where the workspace doc and the specs and plans live, which tracker holds the items and the repo label pattern (default `repo:<name>`), the Contract and cross-repo order rules, the Deployment rule.
5. **Write** the workspace doc and open one draft PR. List the repo labels to create in the PR body; creating them is the owner's. Each repo still runs `/shipkit init` for its own rules.

`/shipkit init workspace report` re-runs steps 1–3 and reports what drifted (new repos, archived repos, changed dependencies) without writing anything.
