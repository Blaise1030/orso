# GitHub App sign-in: slice plan

- Status: draft
- Spec: [docs/specs/2026-12-20-github-app-signin.md](../specs/2026-12-20-github-app-signin.md)
- Parent: <filled in when tracked>
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-20

Orso's app is registered: **projectorso**, client ID `Iv23li4VaFpvRceC7Baa`, install URL `https://github.com/apps/projectorso/installations/new`.

```mermaid
graph LR
  S1[1 Sign in with orso's app] --> S3[3 Token refresh]
  S2[2 Repository access links] --> S4[4 Switch to orso's app]
  S3 --> S4
  S2 --> S6[6 Setup docs]
  S3 --> S6
  S5[5 Protection without Administration]
```

Slices 1, 2 and 5 start together. Slice 3 follows slice 1. Slice 6 follows 2 and 3, because its docs tell admins to turn token expiry on. Slices 1, 3 and 5 all edit `e2e/fixtures/githubStub.ts`: whichever merges later rebases on the earlier one. Slice 4 flips the defaults to orso's app, so it goes last, after 2 and 3. Until then, a release would still ship the old app, which keeps working. If slice 1 flipped them, a release without slice 3's refresh would sign everyone out every 8 hours.

## Slice 1: Sign in with orso's app

- Tracker: <id>
- Depends on: none
- Flow: person clicks Sign in with GitHub → enters the code → orso lists the repositories the app can reach
- Acceptance criteria:
  - F1.1: Given any client ID, when sign-in starts, then the device-code request sends `scope=repo` (`read:user` is gone). GitHub Apps ignore `scope`; custom OAuth apps still need `repo`.
  - F1.2: Given the token response includes `expires_in` and `refresh_token`, when sign-in completes, then the session file (mode 0600) stores the access token, the refresh token, the access token's expiry time and the client ID it was issued to.
  - F1.3: Given someone signed in with orso's app installed on some repositories, when they open "Open a project", then the list shows only repositories the app can reach.
- End-to-end test: `e2e/specs/settings/onboarding-github-sign-in.spec.ts`. Extend the existing scenario so the stub's `/login/device/code` records the `scope` it got and its `/login/oauth/access_token` returns a `ghu_` token with `expires_in` and `refresh_token`; the stub serves `/user/installations` with one installation of two repositories, while `/user/repos` returns a third. Sign in, then assert: the recorded scope is `repo`; the session file has `refreshToken`, `expiresAt` and `clientId`; "Open a project" lists exactly the two installed repositories.
- Unit tests: F1.1 (`wails/github/github_test.go`: the device-code form body), F1.2 (the saved session JSON and its 0600 mode), F1.3 (`ReposChecked` with a `ghu_` token lists only the installations' repositories, across two installations and paginated, sorted by `pushed_at`; with any other token it still calls `/user/repos`)
- Live check (2026-12-20): with the app installed nowhere, `/user/repos` on a projectorso token listed 57 public repositories and `/user/installations` none. That's why F1.3 needs the installations endpoints.
- Touches: `wails/github/github.go` (`scopes`, the `session` struct, `PollDevice`, `ReposChecked`), `wails/cmd/orso/main.go` (flag help text), `e2e/fixtures/githubStub.ts`
- Builds: the installation-based repository list, `scopes = "repo"`, the `session` fields `RefreshToken`, `ExpiresAt` and `ClientID`. Changes the "OAuth App" wording in the `Config.ClientID` and `DefaultClientID` comments, the `device_flow_disabled` error in `PollDevice`, and the `--github-client-id` help to "GitHub App (or OAuth App)".
- Owner: Review & collaboration · Shared seams: `wails/cmd/`, `e2e/fixtures/` (Platform)
- Not in this slice: switching the defaults to orso's app and dropping old sessions (slice 4), refreshing (slice 3), the repository-access links (slice 2)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 2: Repository access links

- Tracker: <id>
- Depends on: none
- Flow: person with no repositories, or wanting to change access → sees a link to choose repositories on GitHub → comes back → the list has reloaded
- Acceptance criteria:
  - F1.4: Given someone signed in with orso's app and the app can reach no repositories, when they open "Open a project", then they see "orso can't see any repositories yet" and a **Choose repositories on GitHub** link to `<WebURL>/apps/<slug>/installations/new`.
  - F1.5: Given someone signed in with orso's app and the list has repositories, when they open "Open a project" or GitHub settings, then a **Manage repository access** link to the same URL is shown.
  - F1.6: Given no app slug is configured (a custom app without `ORSO_GITHUB_APP_SLUG`), when the list is empty, then the text says "No repositories yet. Ask whoever set up orso's GitHub access to add some." and no link is shown.
  - F1.7: Given "Open a project" is showing, when the browser window regains focus (`useWindowFocus` from `@vueuse/core`), then the repository list reloads, so access changed on GitHub shows up.
- End-to-end test: new `e2e/specs/projects/repo-access-links.spec.ts`. Start the daemon with `ORSO_GITHUB_APP_SLUG=projectorso` and the stub serving no repositories, sign in, and assert the empty text and the link's `href`. Add a repository to the stub, fire a window `focus` event, and assert the list shows it and the **Manage repository access** link is there. A second test without the slug asserts F1.6's text and no link.
- Unit tests: F1.4 and F1.6 (`RepoBrowser.test.ts`: empty state with and without `manageAccessUrl`), F1.5 (`RepoBrowser.test.ts` and `GithubAccount.test.ts`: link shown), F1.7 (`RepoBrowser.test.ts`: a focus change calls `loadRepos`). Go, as wiring for F1.4 and F1.6: `Status` sets `manageAccessUrl` only for a device-flow session with a slug; `ORSO_GITHUB_APP_SLUG` and `--github-app-slug` set `Config.AppSlug` through both config paths (`ConfigFromEnv` for the Mac app, `parseServe` for `orso serve`).
- Touches: `wails/github/github.go` (`Status`), `wails/github/config.go`, `wails/cmd/orso/main.go` (`--github-app-slug`, `envFlags`), `wails/cmd/orso/config.go` (`GithubConfig`), `wails/cmd/orso/wire.go`, `web/src/core/types.ts`, `web/src/modules/projects/RepoBrowser.vue`, `web/src/modules/github/GithubAccount.vue` (the link in its menu, shown on Projects and Settings). The e2e uses `startorso`'s existing `env` option.
- Builds: `Config.AppSlug` (no default yet; slice 4 adds it), `Status.ManageAccessURL`, `GithubStatus.manageAccessUrl`
- Owner: Review & collaboration, with Sites & onboarding for `projects` · Shared seams: `web/src/core/types.ts`, `wails/cmd/` (Platform)
- Not in this slice: the default slug and the re-sign-in notice (slice 4)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 3: Stay signed in past 8 hours

- Tracker: <id>
- Depends on: 1
- Flow: person keeps using orso for days → isn't asked to sign in again until the refresh token runs out or access is revoked
- Acceptance criteria:
  - F2.1: Given the stored access token expires within 5 minutes, when a GitHub call or git command needs the token, then orso first refreshes it with `grant_type=refresh_token`, `client_id` and `refresh_token` at `/login/oauth/access_token`, saves the new pair, and uses the new token.
  - F2.2: Given several callers need a refresh at the same moment, when they run, then GitHub receives one refresh request and every caller uses its result.
  - F2.3: Given another orso process already refreshed and rewrote the session file, when this process needs a refresh, then it re-reads the file first and uses the newer token instead of spending its old refresh token. GitHub replaces the refresh token on every refresh, so spending a stale one would fail.
  - F2.4: Given GitHub answers a refresh with `bad_refresh_token`, or an API call gets a 401, when it happens, then orso re-reads the session file first. If the file holds a different token (another orso process refreshed it), orso uses that token and keeps the session. Otherwise the session is cleared and the caller gets the existing "your GitHub session expired — sign in again" error.
  - F2.5: Given a refresh fails for any other reason (network down, 5xx), when the current token hasn't expired yet, then orso uses it without an error. When it has expired, the caller gets "cannot reach GitHub" and the session is kept. In neither case is the session signed out.
  - F2.6: Given a session has no refresh token (a custom OAuth app, or a GitHub App with expiry turned off), when callers need the token, then orso uses it as today and never refreshes.
- End-to-end test: new `e2e/specs/github/github-token-refresh.spec.ts`. The stub issues a token with `expires_in: 60` (inside the 5-minute window), then accepts a `refresh_token` grant, returns a new token with `expires_in: 28800`, and from then on accepts only the new token. Sign in, open "Open a project", and assert the list loads, the stub saw one refresh, and the session file holds the new pair. A second test has the stub answer `bad_refresh_token` and asserts the sign-in prompt with the expired message.
- Unit tests: one per criterion, F2.1–F2.6, in `wails/github/github_test.go` against an `httptest` server. F2.2 runs 10 goroutines and asserts one refresh request; F2.3 rewrites the file between token reads; F2.4 has two cases: `bad_refresh_token` and a 401 from `ReposChecked`, each with and without a newer token in the file.
- Touches: `wails/github/github.go` (`Token`, new `HasToken`, `SignOutIfToken`, and the callers `GitEnv`, `ReposChecked`, `getJSON`, `apiRaw`), `wails/github/pulls.go` (`setPRDraft`, the contents fetch, `MainProtection`), `wails/server/adapters.go` (`HasToken`), `e2e/fixtures/githubStub.ts`
- How: the refresh runs under its own mutex (as `cliMu` does), never `a.mu`, with a 10-second timeout, so `Status()` and `Identity()` never wait on the network. The three `GitEnv()` callers in `wails/changes/http.go` keep ignoring its error on purpose: with no usable token, git falls back to the person's own credentials, as it does when signed out.
- Builds: `Token() (string, error)`, `HasToken() bool`
- Owner: Review & collaboration · Shared seams: `wails/server/adapters.go`, `e2e/fixtures/` (Platform)
- Not in this slice: Keychain storage (out of scope)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 4: Switch to orso's app and move old sign-ins

- Tracker: <id>
- Depends on: 2, 3
- Flow: person signed in with the old app updates orso → is signed out → sees why and how to revoke the old access → signs in again
- Acceptance criteria:
  - F3.1: Given the session file's client ID differs from the one orso runs with, when the daemon starts, then it deletes the file. A file with no client ID (every file written before this change) counts as the old app's when orso runs with orso's app, and as the running custom app's otherwise.
  - F3.2: Given F3.1 dropped an old-app session and orso runs with orso's app, when the person sees the sign-in prompt, then it says: "orso now asks GitHub for access to only the repositories you choose. Sign in again to pick them, then remove the old orso app under GitHub → Settings → Applications → Authorized OAuth Apps." The text links to `<WebURL>/settings/applications`. The notice is held in memory and clears on sign-in or daemon restart.
  - F3.3: Given a session written for the client ID orso runs with, when the daemon restarts, then the person stays signed in.
  - F3.4: Given orso runs with a custom app, when its people update, then a file with no client ID is kept (F3.1), gets the running client ID written into it, and no notice is shown.
- End-to-end test: new `e2e/specs/github/github-old-session.spec.ts`. Before start, write a session file with no `clientId`. Start the daemon (custom client ID `cid`), and assert it stays signed in and the file now has `clientId: "cid"` (F3.4). Then write a session file with `clientId: "other"`, restart, and assert the sign-in prompt shows with no notice and the file is gone. F3.2's notice can only appear with orso's own client ID, which e2e doesn't run, so the unit tests cover it.
- Unit tests: wiring for F3 and F1.4: in both `ConfigFromEnv` and `parseServe`, `ClientID` defaults to `Iv23li4VaFpvRceC7Baa` and `AppSlug` to `projectorso` together; neither defaults when the API URL is set; and a custom client ID on github.com gets no slug. F3.1 (`Open` deletes files with a missing client ID, with `clientId` equal to `oldClientID`, and with any other mismatch, under the default config), F3.2 (`Status.Notice` is set after dropping a missing-ID or `oldClientID` file, not after other mismatches, and cleared by sign-in; `GhGuide.test.ts` renders the text and link), F3.3 (a matching file survives `Open`), F3.4 (a missing client ID under a custom config is kept and rewritten)
- Touches: `wails/github/github.go` (`DefaultClientID`, `Open`, `Status`, `commitSession`), `wails/github/config.go`, `wails/cmd/orso/main.go`, `.github/release-notes.md` (the spec's Release notes text), `web/src/core/types.ts`, `web/src/modules/github/GhGuide.vue`, `web/src/modules/github/store.ts`
- Builds: `DefaultClientID = "Iv23li4VaFpvRceC7Baa"`, `DefaultAppSlug = "projectorso"`, `oldClientID`, `Status.Notice`, `GithubStatus.notice`
- Owner: Review & collaboration · Shared seams: `web/src/core/types.ts`, `wails/cmd/` (Platform)
- Not in this slice: revoking the old token from orso (out of scope)
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 5: Protection check without Administration

- Tracker: <id>
- Depends on: none
- Flow: person publishes a change on a repo whose main branch is protected → orso still opens a PR instead of pushing to main
- Acceptance criteria:
  - F4.1: Given classic protection on the main branch, when orso checks protection, then it reads `protected` from `GET /repos/{repo}/branches/{branch}` and reports protected.
  - F4.2: Given rulesets on the main branch include a `pull_request` rule, when orso checks protection, then it reports protected, as it does today through `/rules/branches/{branch}`.
  - F4.3: Given neither source says protected, when orso checks, then it reports unprotected. Given either call fails or times out, then it reports unknown, as today.
  - F4.4: Given the change ships, when the code is searched, then no call to `/branches/{branch}/protection` remains.
- End-to-end test: `e2e/specs/changes/branch-protection-hint.spec.ts`, kept passing after the stub's `setMainProtected` moves from `/branches/main/protection` to the `protected` field of `/branches/main`. The stub answers 500 to any `/protection` request, and the test asserts it saw none (F4.4).
- Unit tests: F4.1–F4.3 in `wails/github/pulls_test.go`, one per outcome, against a test server that fails the test on any `/protection` request (F4.4)
- Touches: `wails/github/pulls.go` (`MainProtection`), `e2e/fixtures/githubStub.ts`
- Builds: the changed `MainProtection`
- Owner: Review & collaboration · Shared seams: `e2e/fixtures/` (Platform)
- Not in this slice: —
- Done when: every criterion above has a passing test, the end-to-end test passes, the required checks are green, and the PR links this item

## Slice 6: Setup docs

- Tracker: <id>
- Depends on: 2, 3
- Flow: admin reads `docs/github-setup.md` → registers their own GitHub App with exactly orso's permissions
- Acceptance criteria:
  - F5.1: Given the docs, when an admin follows them, then they register a **GitHub App** with device flow on, token expiry on, no webhook, and the permission table below. They also learn to set `ORSO_GITHUB_APP_SLUG` to get the repository-access links.
  - F5.2: Given the docs, when someone reads what orso can access, then it names the GitHub App permissions, no longer mentions `read:user`, and says how to revoke the old OAuth App.
- End-to-end test: none, docs only. The reviewer follows the steps against the spec's registration table.
- Unit tests: none, docs only. F5.1 and F5.2 are checked in review against the spec's table.
- Touches: `docs/github-setup.md`; `site/src/content/helpDocs` if `finding-help-docs-drift` flags sign-in articles
- Builds: —
- Owner: Review & collaboration, with Growth & docs for `site/` · Shared seams: none
- Not in this slice: —
- Done when: both criteria are met in the PR, the required checks are green, and the PR links this item

## Criteria coverage

| Criteria | Slice |
|---|---|
| F1.1, F1.2, F1.3 | 1 |
| F1.4, F1.5, F1.6, F1.7 | 2 |
| F2.1–F2.6 | 3 |
| F3.1–F3.4 | 4 |
| F4.1–F4.4 | 5 |
| F5.1, F5.2 | 6 |

## Deployment

- Tracker: <id> · Blocked by: every slice item · Deployed by: a human, ticking each step at release

1. [ ] Make **projectorso** public: github.com/settings/apps/projectorso → Advanced → Make public (github.com; before the release that includes slice 4). A private app can only be installed by its owner, so nobody else could sign in.
2. [ ] Merge the `chore(release): vX.Y.Z` PR after the [Release](../conventions/ai-sdlc.md#release) checks (orso; slices 1–6). Slice 4 is the switch: once it merges, the next release moves everyone to projectorso.
3. [ ] Check after deploy: on the released app, sign in with an account that never used orso, install on one repository, open it, and publish a change. To roll back, ship a patch release that reverts `DefaultClientID` and `DefaultAppSlug` only. F3.1 then silently drops every projectorso session, so everyone signs in again.
