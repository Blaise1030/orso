# GitHub sign-in setup

## Easiest: use the GitHub CLI

1. Install the [GitHub CLI](https://cli.github.com) (`brew install gh`).
2. Run `gh auth login` once and follow the prompts.
3. Start `orso serve`. You are signed in: your avatar and name appear in the top-right,
   and **Open a project** lists your repositories.

No GitHub App or client ID is needed, and orso never stores your token: it runs
`gh api …` for your profile, repositories and pull requests (Share preview, Ready for review,
PR status), and git asks `gh auth git-credential` for credentials when cloning and pushing. Commits are authored with your global git name and email
(`git config --global user.name` / `user.email`) when set, otherwise your GitHub name and
noreply address. There is no Sign out in this mode; use `gh auth logout`. (A
logged-in `gh` is re-checked about once a minute, a logged-out one every few seconds.)

The daemon runs `gh` from its own environment, so start it from a shell where `gh` is on
`PATH`. Launching it from a GUI app or launchd may not see `/opt/homebrew/bin`.

## In-app sign-in without the GitHub CLI

**Sign in with GitHub** in the top-right works with no setup: orso signs in with its own app.
An in-app session takes priority over the CLI login.

orso keeps the session in `.orso/github.json` inside your projects directory (`~/orso-projects`
by default), readable only by you. **Sign out** deletes that file. To revoke orso's access on
GitHub itself, go to github.com → Settings → Applications → **Authorized GitHub Apps** and
revoke it there.

**Signed in before orso moved to a GitHub App?** The old orso was an OAuth App. Remove it under
github.com → Settings → Applications → **Authorized OAuth Apps** → orso → **Revoke**.

## Optional: your organisation's own GitHub App

Done once by an admin, only if your organisation wants people to sign in through its own app
instead of orso's.

1. GitHub → Settings → Developer settings → **GitHub Apps** → *New GitHub App*
   (for an organisation: Organisation settings → Developer settings → GitHub Apps).
   - GitHub App name: any name, for example `orso-acme`. Its URL name (the *slug*) is the last
     part of the app's public page, `https://github.com/apps/<slug>`.
   - Homepage URL: your site or repo URL.
   - Callback URL: any URL you control (the device flow doesn't use it).
   - **Expire user authorization tokens:** leave it ticked (the default). orso refreshes the
     token itself, with no client secret.
   - **Enable Device Flow:** tick it.
   - **Webhook:** untick *Active*. orso doesn't use webhooks.
   - **Permissions → Repository permissions:** set exactly these, and nothing else.

     | Permission | Access | What orso uses it for |
     |---|---|---|
     | Contents | Read and write | Clone and push, the git data API, reading and writing files |
     | Pull requests | Read and write | Find, create, merge, close and review pull requests, and switch them between draft and ready |
     | Issues | Read and write | Pull request comments and labels, and the issue list |
     | Checks | Read-only | Check runs on a pull request |
     | Deployments | Read-only | Deployments and their statuses (the Preview and live-site links) |
     | Metadata | Read-only | Always on for every GitHub App |

   - **Account permissions:** none. Your name on commits comes
     from your public profile, which a GitHub App can read without any account permission.
   - **Where can this GitHub App be installed?** *Any account*.
2. Choose *Create GitHub App*, then copy its **Client ID** (it starts with `Iv`). orso needs no
   client secret and no private key.

Everyone then starts the daemon with the client ID and the slug:

```sh
ORSO_GITHUB_CLIENT_ID=<client-id> ORSO_GITHUB_APP_SLUG=<slug> orso serve
# or: orso serve --github-client-id <client-id> --github-app-slug <slug>
```

The slug turns on the links to choose repositories: **Choose repositories on GitHub** when orso
can't see any yet, and **Manage repository access** on the Projects screen and in the account
menu. They open `https://github.com/apps/<slug>/installations/new`. Without the slug, sign-in
still works, but people must find the app's install page themselves.

### What the app can access

orso acts as the signed-in person, through the app: it reaches only the repositories the app is
installed on that the person can also reach, with only the permissions in the table above.
Each person (or, for an organisation's repositories, an organisation owner) installs the app and
picks the repositories. GitHub asks an owner to approve when a member requests it.

An OAuth App client ID still works too. orso then asks for the `repo` scope, which covers every
repository the person can reach, and there's no way to pick individual repositories.

## Known limitations

- **Previews of opened repositories:** orso serves each preview at the root of its own
  loopback address, so a site previews with plain root-relative links and no orso settings.
  A site whose live build needs a `base` path opens at `/`; type the base path in the
  preview's address bar.
- Opening a repository runs `npm install`, which executes that repository's install scripts —
  only open repositories you trust (the same trust you need to run `npm run dev` on them).
