# GitHub sign-in setup

## Easiest: use the GitHub CLI

1. Install the [GitHub CLI](https://cli.github.com) (`brew install gh`).
2. Run `gh auth login` once and follow the prompts.
3. Start `orso serve`. You are signed in: your avatar and name appear in the top-right,
   and **Clone…** on the Projects screen lists your repositories.

No GitHub App or client ID is needed, and orso never stores your token: it runs
`gh api …` for your profile, repositories and pull requests (Share preview, Ready for review,
PR status), and git asks `gh auth git-credential` for credentials when cloning and pushing. Commits are authored with your global git name and email
(`git config --global user.name` / `user.email`) when set, otherwise your GitHub name and
noreply address. There is no Sign out in this mode; use `gh auth logout`. (A
logged-in `gh` is re-checked about once a minute, a logged-out one every few seconds.)

The daemon runs `gh` from its own environment, so start it from a shell where `gh` is on
`PATH`. Launching it from a GUI app or launchd may not see `/opt/homebrew/bin`.

## In-app sign-in without the GitHub CLI

Choose **Connect GitHub** in the top-right, then **Sign in with GitHub**. It works with no setup:
orso signs in with its own app. An in-app session takes priority over the CLI login.
After signing in, choose **Choose repositories on GitHub** (or **Manage repository access**) to
pick which repositories orso can use. Until you do, the list can be empty.

orso keeps the session in `.orso/github.json` inside your projects directory (`~/orso-projects`
by default), readable only by you. **Sign out** deletes that file. To revoke orso's access on
GitHub itself, go to github.com → Settings → Applications → **Authorized GitHub Apps** and
revoke it there. To also remove its repository access, uninstall it under
**Installed GitHub Apps**.

**Signed in before orso moved to a GitHub App?** The old orso was an OAuth App. Remove it under
github.com → Settings → Applications → **Authorized OAuth Apps** → orso → **Revoke**.

## What a GitHub App can access

orso acts as the signed-in person, through the app. It can change only the repositories the app
is installed on (and that the person can reach), with only the permissions in the table below.
It can also create repositories in the person's own account, and GitHub gives it access to those.
Like any GitHub sign-in, it can also read public repositories.

Each person installs the app on their own repositories and picks which ones. For an
organisation's repositories, an organisation owner (or an admin of those repositories) installs
it. When a member asks for it, GitHub asks the owner to approve.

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
     | Repository creation | Write | **Create repository** in **Connect to GitHub**, and the checkbox in the New site dialog. It doesn't let orso delete or reconfigure repositories |
     | Workflows | Read and write | Upload a site, or send a draft, that has files under `.github/workflows/`, such as the Astro starter's deploy workflow. Those files can use the repository's secrets, so orso asks before it sends a draft that changes them |
     | Metadata | Read-only | Always on for every GitHub App |

   - **Account permissions:** none. orso reads your GitHub name (used for commits when git has
     no global name), which needs no account permission.
   - **Where can this GitHub App be installed?** *Any account*, so each person can install it on
     their own repositories.
2. Choose *Create GitHub App*, then copy its **Client ID** (it starts with `Iv`). orso needs no
   client secret and no private key.

**Already have an app?** Add **Repository creation** and **Workflows**. Whoever installed the app
(each person, or an organisation owner) then approves the new permissions on GitHub. Until then the old
permissions stay in force: **Create repository**, and uploading a site or sending a draft with a workflow
file, say that orso needs your permission.

Everyone then starts the daemon with the client ID and the slug:

```sh
ORSO_GITHUB_CLIENT_ID=<client-id> ORSO_GITHUB_APP_SLUG=<slug> orso serve
# or: orso serve --github-client-id <client-id> --github-app-slug <slug>
```

The Mac app reads the same two variables from its environment, which an app opened from Finder
doesn't share with your shell. Set them with `launchctl setenv ORSO_GITHUB_CLIENT_ID <client-id>`
and `launchctl setenv ORSO_GITHUB_APP_SLUG <slug>`, then open the app.

The slug turns on the links to choose repositories: **Choose repositories on GitHub** when orso
can't see any yet, and **Manage repository access** under **Clone…** on the Projects screen, in
the setup wizard and in the account menu. They open
`https://github.com/apps/<slug>/installations/new`. Without the slug, sign-in still works, but
people must find the app's install page themselves.

An existing OAuth App client ID (with **Enable Device Flow** ticked) keeps working. orso then
asks for the `repo` scope, which covers every repository the person can reach, and there's no
way to pick individual repositories. It doesn't ask for the `workflow` scope, so GitHub refuses a site
or a draft with a workflow file, and orso shows GitHub's message. Don't set a slug for an OAuth App: the
links would point to a page that doesn't exist. New setups should use a GitHub App.

## Known limitations

- **Previews of opened repositories:** orso serves each preview at the root of its own
  loopback address, so a site previews with plain root-relative links and no orso settings.
  A site whose live build needs a `base` path opens at `/`; type the base path in the
  preview's address bar.
- Opening a repository runs `npm install`, which executes that repository's install scripts —
  only open repositories you trust (the same trust you need to run `npm run dev` on them).
