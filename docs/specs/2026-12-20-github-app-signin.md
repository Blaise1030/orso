# GitHub App sign-in: choose which repositories orso can use

- Status: approved (2026-12-20)
- Tracker: none yet
- Areas: `wails/github/` (sign-in, session, token use), `wails/server/adapters.go` (`HasToken`), `wails/cmd/orso/` (flags), `web/src/modules/github/`, `web/src/modules/projects/RepoBrowser.vue`, `web/src/modules/settings/GithubSettings.vue`, `docs/github-setup.md`, `e2e/fixtures/githubStub.ts`, `e2e/specs/settings/onboarding-github-sign-in.spec.ts`
- Cost: unknown · model claude-opus-5-5 · review claude-opus-5-5 · generated 2026-12-20

## Problem

Orso's own "Sign in with GitHub" uses an OAuth App (`DefaultClientID = "Ov23liUU4NzEYSAS8jY8"`, `wails/github/github.go:63`) and asks for `repo read:user` (`github.go:37`). GitHub's consent screen then says **"Full control of private repositories"** and **"Read all user profile data"**. An OAuth App can't ask for less. `repo` covers every private repository the person can reach, and there's no way to pick individual repositories.

Orso only works on the site repositories a person opens, so this is far more than it needs. People who notice the screen either stop at it or grant access they didn't mean to give. `read:user` isn't needed at all: `fetchUser` (`github.go:711`) reads only `login`, `id`, `name` and `avatar_url`, which GitHub returns for any token.

A **GitHub App** fixes both problems. Whoever installs it picks "Only select repositories", and it asks only for the permissions listed below. Signing in through the GitHub CLI (`gh`) isn't affected.

## Flows

Terms used below:
- **Orso's app:** the GitHub App this spec registers. Its client ID and slug become the defaults.
- **Old app:** the OAuth App `Ov23liUU4NzEYSAS8jY8`.
- **Custom app:** any client ID set with `ORSO_GITHUB_CLIENT_ID` or `--github-client-id`, whether an OAuth App or a GitHub App.
- **Session file:** `.orso/github.json` in the projects directory (`~/orso-projects` by default).

### F1: Sign in and choose repositories
`person clicks Sign in with GitHub → enters the code on GitHub → sees a consent screen listing only orso's permissions → installs the app on selected repositories → orso lists only those repositories`

Acceptance criteria:
- F1.1: Given any client ID, when sign-in starts, then the device-code request sends `scope=repo` (`read:user` is gone). GitHub Apps ignore `scope`; custom OAuth apps still need `repo`.
- F1.2: Given the token response includes `expires_in` and `refresh_token`, when sign-in completes, then the session file (mode 0600) stores the access token, the refresh token, the access token's expiry time and the client ID it was issued to.
- F1.3: Given someone signed in with orso's app installed on some repositories, when they open "Open a project", then the list shows only repositories the app can reach.
- F1.4: Given someone signed in with orso's app and the app can reach no repositories, when they open "Open a project", then they see "orso can't see any repositories yet" and a **Choose repositories on GitHub** link to `<WebURL>/apps/<slug>/installations/new`.
- F1.5: Given someone signed in with orso's app and the list has repositories, when they open "Open a project" or GitHub settings, then a **Manage repository access** link to the same URL is shown.
- F1.6: Given no app slug is configured (a custom app without `ORSO_GITHUB_APP_SLUG`), when the list is empty, then the text says "No repositories yet. Ask whoever set up orso's GitHub access to add some." and no link is shown.
- F1.7: Given "Open a project" is showing, when the browser window regains focus (`useWindowFocus` from `@vueuse/core`), then the repository list reloads, so access changed on GitHub shows up.

### F2: Stay signed in past 8 hours
`person keeps using orso for days → isn't asked to sign in again until the refresh token runs out (6 months) or access is revoked`

GitHub App user tokens last 8 hours and refresh tokens 6 months. A token from the device flow can be refreshed with the client ID alone, no secret ([GitHub: refreshing user access tokens](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens), [generating a user access token](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/generating-a-user-access-token-for-a-github-app)).

Acceptance criteria:
- F2.1: Given the stored access token expires within 5 minutes, when a GitHub call or git command needs the token, then orso first refreshes it with `grant_type=refresh_token`, `client_id` and `refresh_token` at `/login/oauth/access_token`, saves the new pair, and uses the new token.
- F2.2: Given several callers need a refresh at the same moment, when they run, then GitHub receives one refresh request and every caller uses its result.
- F2.3: Given another orso process already refreshed and rewrote the session file, when this process needs a refresh, then it re-reads the file first and uses the newer token instead of spending its old refresh token. GitHub replaces the refresh token on every refresh, so spending a stale one would fail.
- F2.4: Given GitHub answers a refresh with `bad_refresh_token`, or an API call gets a 401, when it happens, then orso re-reads the session file first. If the file holds a different token (another orso process refreshed it), orso uses that token and keeps the session. Otherwise the session is cleared and the caller gets the existing "your GitHub session expired — sign in again" error.
- F2.5: Given a refresh fails for any other reason (network down, 5xx), when the current token hasn't expired yet, then orso uses it without an error. When it has expired, the caller gets "cannot reach GitHub" and the session is kept. In neither case is the session signed out.
- F2.6: Given a session has no refresh token (a custom OAuth app, or a GitHub App with expiry turned off), when callers need the token, then orso uses it as today and never refreshes.

### F3: Existing sign-ins move to orso's app
`person signed in with the old app updates orso → is signed out → sees why, and how to revoke the old access → signs in again and picks repositories`

Acceptance criteria:
- F3.1: Given the session file's client ID differs from the one orso runs with, when the daemon starts, then it deletes the file. A file with no client ID (every file written before this change) counts as the old app's when orso runs with orso's app, and as the running custom app's otherwise.
- F3.2: Given F3.1 dropped an old-app session and orso runs with orso's app, when the person sees the sign-in prompt, then it says: "orso now asks GitHub for access to only the repositories you choose. Sign in again to pick them, then remove the old orso app under GitHub → Settings → Applications → Authorized OAuth Apps." The text links to `<WebURL>/settings/applications`. The notice is held in memory and clears on sign-in or daemon restart.
- F3.3: Given a session written for the client ID orso runs with, when the daemon restarts, then the person stays signed in.
- F3.4: Given orso runs with a custom app, when its people update, then a file with no client ID is kept (F3.1), gets the running client ID written into it, and no notice is shown.

### F4: Publishing without Administration access
`person publishes a change on a repo whose main branch is protected → orso still opens a PR instead of pushing to main, without the app needing Administration permission`

Today orso reads classic protection from `/branches/{branch}/protection`, which needs Administration: read. Without that permission the call fails and `MainProtection` (`pulls.go:1917`) reports "unknown" instead of "unprotected".

Acceptance criteria:
- F4.1: Given classic protection on the main branch, when orso checks protection, then it reads `protected` from `GET /repos/{repo}/branches/{branch}` and reports protected.
- F4.2: Given rulesets on the main branch include a `pull_request` rule, when orso checks protection, then it reports protected, as it does today through `/rules/branches/{branch}`.
- F4.3: Given neither source says protected, when orso checks, then it reports unprotected. Given either call fails or times out, then it reports unknown, as today.
- F4.4: Given the change ships, when the code is searched, then no call to `/branches/{branch}/protection` remains.

### F5: Setup docs match
`admin reads docs/github-setup.md → registers their own GitHub App with exactly the permissions below`

Acceptance criteria:
- F5.1: Given the docs, when an admin follows them, then they register a **GitHub App** with device flow on, token expiry on, no webhook, and the permission table below. They also learn to set `ORSO_GITHUB_APP_SLUG` to get the repository-access links.
- F5.2: Given the docs, when someone reads what orso can access, then it names the GitHub App permissions, no longer mentions `read:user`, and says how to revoke the old OAuth App.

## Approach

**Chosen: a public GitHub App with expiring user tokens, refreshed locally.** The device flow is identical for OAuth Apps and GitHub Apps, so sign-in barely changes. What's new is storing and refreshing the token in `Auth.Token()`, which every API call and `GitEnv()` already go through (`github.go`, `pulls.go`). There's still no server.

Rejected:
- **GitHub App with token expiry turned off.** There'd be no refresh to build, but "starting January 5, 2027, newly registered GitHub Apps and OAuth apps on GitHub.com will only support expiring user access tokens" ([GitHub](https://docs.github.com/en/apps/creating-github-apps/authenticating-with-a-github-app/refreshing-user-access-tokens)). Orso's app may be registered after that date, and the refresh code is small.
- **Keep the OAuth App and narrow its scopes.** The only smaller scope, `public_repo`, breaks private repositories, and repositories still can't be picked.

### GitHub App registration (done by the owner on github.com)

| Setting | Value |
|---|---|
| Who can install | Any account |
| Device flow | Enabled |
| Expire user authorization tokens | On (the default) |
| Webhook | Off |
| Callback URL | Any URL (device flow doesn't use it) |
| Repository permissions | Contents: read and write · Pull requests: read and write · Issues: read and write · Checks: read · Deployments: read · Metadata: read (always on) |
| Account permissions | None |

What each permission covers:
- **Contents:** clone, push, the git data API, `contents/`.
- **Pull requests:** find, create, merge, close and review PRs, and switch them between draft and ready.
- **Issues:** PR comments and labels, and the issue list.
- **Checks:** `check-runs`.
- **Deployments:** deployments and their statuses.

### Shapes

```go
// wails/github/github.go
const scopes = "repo" // (CHANGED) drops read:user

const DefaultClientID = "<orso's app client ID>" // (CHANGED)
const DefaultAppSlug  = "<orso's app slug>"      // (NEW)
const oldClientID     = "Ov23liUU4NzEYSAS8jY8"   // (NEW) F3.1: with the default client ID, a file with no client ID is this app's

type Config struct {
    // ...
    // (NEW) "" hides the repository-access links. Defaults to DefaultAppSlug exactly when ClientID
    // defaults to DefaultClientID. Flag --github-app-slug, env ORSO_GITHUB_APP_SLUG.
    AppSlug string
}

// Session file (CHANGED): new fields are optional, so old files still parse.
type session struct {
    Token        string    `json:"token"`
    RefreshToken string    `json:"refreshToken,omitempty"`
    ExpiresAt    time.Time `json:"expiresAt,omitzero"` // zero: never expires
    ClientID     string    `json:"clientId,omitempty"`
    User         User      `json:"user"`
}

type Status struct { // (CHANGED); Source stays "oauth" for any device-flow session
    // ...existing fields
    ManageAccessURL *string `json:"manageAccessUrl,omitempty"` // (NEW) device-flow session and AppSlug != ""
    Notice          *string `json:"notice,omitempty"`          // (NEW) "reauthRepoAccess" (F3.2)
}

// Token returns a usable session token, refreshing first when it expires within 5 minutes (F2).
// "" with nil error means no device-flow session. Errors follow F2.4 and F2.5.
func (a *Auth) Token() (string, error) // (CHANGED: was Token() string)

// HasToken reports whether a device-flow session exists, without refreshing or any network call.
func (a *Auth) HasToken() bool // (NEW) used by server/adapters.go in place of Token() != ""
```

```ts
// web/src/core/types.ts
interface GithubStatus { /* ... */ manageAccessUrl?: string; notice?: "reauthRepoAccess" } // (CHANGED)
```

Text that changes along with this: "OAuth App" in the `--github-client-id` help (`cmd/orso/main.go:203`), the device-flow-disabled error (`github.go:559`), and the doc comments at `github.go:51,61`. They become "GitHub App (or OAuth App)".

**Repository list (F1.3).** Checked on github.com on 2026-12-20: with a projectorso user token and the app installed nowhere, `GET /user/repos` listed 57 public repositories, while `GET /user/installations` listed none. A GitHub App token can read any public repository, so `/user/repos` isn't limited to the app's repositories. For a GitHub App token (prefix `ghu_`), the list therefore comes from `GET /user/installations` followed by `GET /user/installations/{id}/repositories` for each installation, mapped to the same `RepoInfo` and sorted by `pushed_at`. Other tokens (custom OAuth apps) keep `GET /user/repos`.

## Out of scope

- The `gh` CLI sign-in path and its scopes.
- Pushing changes to `.github/workflows/*`. It needs the Workflows permission and already fails today, because orso doesn't ask for the `workflow` scope.
- Creating repositories from orso. Orso doesn't do this today.
- Organisation approval. A member who isn't an admin can only *request* the install; GitHub handles that request.
- Revoking the old OAuth token from orso. Revoking needs the client secret, so F3.2 tells the person how to do it on GitHub instead.
- Refreshing after a 401 on a token orso thought was still fresh (a clock more than 5 minutes off, or an access token revoked on its own). The person signs in again, as today.
- Moving tokens to the macOS Keychain. They stay in the 0600 session file, as today.

## Open questions

- ❓ **Who registers orso's app, and under which account?** The code needs its client ID and slug.
  Why it matters: the defaults in F1 and F3 depend on them, and the account name appears on the consent screen.
  ➡️ Recommended: you register it under the account that owns `Blaise1030/orso`, named `orso` (or `orso-app` if that's taken), with the settings above. It's a deployment step, tracked as its own item. Slices build and test against the e2e GitHub stub (`e2e/fixtures/githubStub.ts`) before the app exists.

## Release notes

Signing in with GitHub now lets you choose which repositories orso can use, and orso asks only for the permissions it needs. If you were signed in before, sign in again once to choose your repositories, then remove the old orso app from your GitHub settings.
