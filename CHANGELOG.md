# Changelog

## v0.1.44

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.43...v0.1.44)

### Fixes

- **site:** Correct the privacy policy and supported frameworks ([#653](https://github.com/Blaise1030/CMS/pull/653))

## v0.1.43

[compare changes](https://github.com/Blaise1030/CMS/compare/nightly...v0.1.43)

### Features

- **ui:** Say draft instead of task everywhere ([#646](https://github.com/Blaise1030/CMS/pull/646))
- **ctl:** Point agents at the help docs, and serve each article as Markdown ([#649](https://github.com/Blaise1030/CMS/pull/649))
- **settings:** Link to help and ask the assistant from orso.yml settings ([#651](https://github.com/Blaise1030/CMS/pull/651))

### Performance

- **assistant:** Start chats with a short guide and read the rest when needed ([#648](https://github.com/Blaise1030/CMS/pull/648))

### Fixes

- **assistant:** Do every request on the open draft without comment ([#647](https://github.com/Blaise1030/CMS/pull/647))
- **site:** Show demo onboarding only from the landing page ([#650](https://github.com/Blaise1030/CMS/pull/650))

## v0.1.42

[compare changes](https://github.com/Blaise1030/CMS/compare/nightly...v0.1.42)

### Features

- **ui:** Join the docked chat with the header and frame the page ([#613](https://github.com/Blaise1030/CMS/pull/613))

### Performance

- **site:** Lighter hero paintings, cached build files and a current social card ([#617](https://github.com/Blaise1030/CMS/pull/617))

### Fixes

- **changes:** Show shared tasks with a GitHub CLI sign-in, and when GitHub is slow ([#616](https://github.com/Blaise1030/CMS/pull/616))

## v0.1.41

[compare changes](https://github.com/Blaise1030/CMS/compare/nightly...v0.1.41)

The Mac app now updates itself. Orso downloads new versions in the background and tells you when one is ready: choose Restart to update.

Orso then reopens on the new version. If an agent is working or you have unsaved changes, it asks first.

To get this, install this version by hand one last time: download the DMG and drag Orso to Applications.

Orso now needs macOS 13 (Ventura) or later.

### Fixes

- **security:** Patch open dependency advisories and CodeQL defects ([#608](https://github.com/Blaise1030/CMS/pull/608))
- **chat:** Check project ids in chat history, and teach CodeQL orso's path checks ([#610](https://github.com/Blaise1030/CMS/pull/610))

## v0.1.40

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.39...v0.1.40)

Orso for Mac is now signed and notarized by Apple, so it opens without a trip to System Settings. The download also has a proper install window: drag Orso to Applications.

### Features

- **ui:** Refresh the workspace layout and add a step-by-step tour ([#581](https://github.com/Blaise1030/CMS/pull/581))

### Fixes

- **ui:** Stop the page header's fade covering the chat panel's edge ([#584](https://github.com/Blaise1030/CMS/pull/584))

## v0.1.39

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.38...v0.1.39)

Signing in with GitHub now lets you choose which repositories orso can use, and orso asks only for the permissions it needs. If you were signed in before, sign in again once to choose your repositories, then remove the old orso app from your GitHub settings.

Put a local site on GitHub from the app: Connect to GitHub links a repository you already have, or helps you make a new one on GitHub, and uploads your site in the same step when the repository is empty.

### Features

- **ui:** Narrower confirm dialogs, shaded footers, no header divider ([e8b9298c](https://github.com/Blaise1030/CMS/commit/e8b9298c))
- **ui:** Copy button for the GitHub sign-in code ([f982a59c](https://github.com/Blaise1030/CMS/commit/f982a59c))
- **projects:** Connect a local site to a new GitHub repo ([#524](https://github.com/Blaise1030/CMS/pull/524), [#530](https://github.com/Blaise1030/CMS/pull/530))
- **github:** Sign in as orso's GitHub App and list the repositories it can reach ([#541](https://github.com/Blaise1030/CMS/pull/541))
- **github:** Links to choose which repositories orso's app can use ([#543](https://github.com/Blaise1030/CMS/pull/543))
- **github:** Refresh an expiring GitHub App token so people stay signed in ([#544](https://github.com/Blaise1030/CMS/pull/544))
- **github:** Switch to orso's GitHub App and sign out sessions from the old app ([#546](https://github.com/Blaise1030/CMS/pull/546))
- **ui:** Onboarding shows one step at a time in two columns ([#542](https://github.com/Blaise1030/CMS/pull/542))
- **projects:** Link an existing GitHub repo, and create new ones on GitHub ([#525](https://github.com/Blaise1030/CMS/pull/525), [#551](https://github.com/Blaise1030/CMS/pull/551))
- **ui:** Full-window canvas with floating Apple-style islands ([#553](https://github.com/Blaise1030/CMS/pull/553))
- **assistant:** Point the writer to Connect to GitHub instead of Terminal ([#549](https://github.com/Blaise1030/CMS/pull/549))
- **projects:** Retry a failed GitHub upload from the Connect dialog ([#555](https://github.com/Blaise1030/CMS/pull/555))
- **changes:** Share and Publish open Connect to GitHub before the site is on GitHub ([#557](https://github.com/Blaise1030/CMS/pull/557))

### Performance

- **preview:** Watch only the open project's files ([#518](https://github.com/Blaise1030/CMS/pull/518))

### Fixes

- **deps:** Patch all open Dependabot advisories ([#513](https://github.com/Blaise1030/CMS/pull/513))
- **gitshim:** Tell the user how to connect to GitHub when push or remote add is refused ([#519](https://github.com/Blaise1030/CMS/pull/519))
- **projects:** Remove a project's combine worktrees when it is deleted ([#521](https://github.com/Blaise1030/CMS/pull/521))
- **projects:** Refuse template symlinks that point out of the template ([#520](https://github.com/Blaise1030/CMS/pull/520))
- **ui:** Show the template page heading once ([d99debfd](https://github.com/Blaise1030/CMS/commit/d99debfd))
- **github:** Read main's protection without Administration access ([#540](https://github.com/Blaise1030/CMS/pull/540))
- **changes:** Remove only orso's own worktrees, never prune the user's ([#556](https://github.com/Blaise1030/CMS/pull/556))
- **preview:** Frame a pull request preview on a host of its own ([#560](https://github.com/Blaise1030/CMS/pull/560))
- **checkpoints:** Give every orso commit an identity when git has none ([#561](https://github.com/Blaise1030/CMS/pull/561))
- **github:** Use orso's GitHub App under its new name, orso-integration ([#564](https://github.com/Blaise1030/CMS/pull/564))

## v0.1.38

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.37...v0.1.38)

Typing sounds now come in 23 keyboard switches, from Cherry MX and Topre to an IBM buckling spring, and every one clicks on the way down and on the way up. Pick one in Settings → Appearance; your current choice carries over.

When your assistant clicks, hovers or types in the preview, the preview now glows blue, so you can tell at a glance that it is working there. The agent panel is also roomier: the floating panel is up to 480px wide, and the docked chat opens at 40% of the window.

### Features

- **ui:** Use clackety for typing sounds, with 23 switch packs ([#441](https://github.com/Blaise1030/CMS/pull/441))
- **ui:** Blue glow while the agent drives the preview, and a wider agent panel ([#443](https://github.com/Blaise1030/CMS/pull/443))
- **projects:** Download the starter template from GitHub instead of embedding it ([#465](https://github.com/Blaise1030/CMS/pull/465))
- **projects:** Pick a template from a gallery the daemon serves ([#467](https://github.com/Blaise1030/CMS/pull/467))
- **projects:** Show each framework's logo as its template card's thumbnail ([#483](https://github.com/Blaise1030/CMS/pull/483))
- **onboarding:** Let a new user start a first site from onboarding ([#485](https://github.com/Blaise1030/CMS/pull/485))
- **projects:** Create a site from a minimal Next.js template ([#472](https://github.com/Blaise1030/CMS/pull/472))
- **projects:** Add a minimal Nuxt starter template ([#482](https://github.com/Blaise1030/CMS/pull/482))
- **projects:** Add the 11ty template ([#479](https://github.com/Blaise1030/CMS/pull/479))
- **projects:** Add a SvelteKit starter template ([#478](https://github.com/Blaise1030/CMS/pull/478))
- **projects:** Add the Remix (React Router) starter template ([#484](https://github.com/Blaise1030/CMS/pull/484))
- **templates:** Add a TanStack Start starter template ([#486](https://github.com/Blaise1030/CMS/pull/486), [#492](https://github.com/Blaise1030/CMS/pull/492))
- **ui:** Rework the Projects home; open a local folder as a project ([8ec113cc](https://github.com/Blaise1030/CMS/commit/8ec113cc))
- **site:** Bare header until scroll; drop header on /try ([3eda5bbb](https://github.com/Blaise1030/CMS/commit/3eda5bbb))
- **changes:** Keep a combine in a git worktree so it survives a restart ([#502](https://github.com/Blaise1030/CMS/pull/502))
- **projects:** Read a project's GitHub repo from its origin ([#501](https://github.com/Blaise1030/CMS/pull/501))
- **changes:** Drop the hidden Get latest catch-up at turn end ([#500](https://github.com/Blaise1030/CMS/pull/500))
- **changes:** Title a change by its PR or its branch ([#507](https://github.com/Blaise1030/CMS/pull/507))
- **ui:** Send feedback from the app and from agents ([77f5fab7](https://github.com/Blaise1030/CMS/commit/77f5fab7))
- **changes:** Stop blocking on a combine finished some other way ([#505](https://github.com/Blaise1030/CMS/pull/505))
- **changes:** Push a shared change after its combine finishes ([#509](https://github.com/Blaise1030/CMS/pull/509))
- **changes:** Run the AI combine chat in the combine worktree ([#508](https://github.com/Blaise1030/CMS/pull/508))

### Performance

- **settings:** Mount a collapsed settings item only when it is opened ([#457](https://github.com/Blaise1030/CMS/pull/457))

### Fixes

- **chat:** Keep shell startup text out of the login PATH ([#456](https://github.com/Blaise1030/CMS/pull/456))
- **security:** Send frame-ancestors so a preview port can't frame the app ([#458](https://github.com/Blaise1030/CMS/pull/458))
- **server:** Wait for an in-flight cleanup run at shutdown ([#459](https://github.com/Blaise1030/CMS/pull/459))
- **terminal:** Put managed git first in the built-in terminal while git is still downloading ([#460](https://github.com/Blaise1030/CMS/pull/460))
- **deps:** Patch css-what and semver advisories in the astro starter ([#464](https://github.com/Blaise1030/CMS/pull/464))
- **changes:** Stop daemon git from holding index.lock during status ([#475](https://github.com/Blaise1030/CMS/pull/475))
- **changes:** Don't block Publish on a leftover combine ([#490](https://github.com/Blaise1030/CMS/pull/490))
- **e2e:** Make three specs pass with the header's Send feedback button ([#510](https://github.com/Blaise1030/CMS/pull/510))

## v0.1.37

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.36...v0.1.37)

Your assistant can now use the preview you're looking at. Ask it to open a page, click a button or fill in a form, and you watch its pointer do it while the preview's edge glows. It also checks what it built the way a visitor would.

Chat assistants now get orso's instructions with their first message, so they know these commands. The preview no longer reloads when the assistant finishes a turn: your edits arrive live, and the page keeps its place. With assistant steps hidden, the chat no longer jumps while the assistant works. On a narrow window, the header folds its buttons into a menu instead of overlapping, and the preview shows "Loading page…" while a page loads.

### Features

- **preview:** Let the chat agent open pages, click, hover and type in the preview ([#438](https://github.com/Blaise1030/CMS/pull/438))

## v0.1.36

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.35...v0.1.36)

### Features

- **changes:** Sign orso's commits when your git config asks for it ([#436](https://github.com/Blaise1030/CMS/pull/436))

## v0.1.35

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.34...v0.1.35)

### Fixes

- **platform:** Refuse the session cookie when another site frames the app ([#432](https://github.com/Blaise1030/CMS/pull/432))

## v0.1.34

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.33...v0.1.34)

### Features

- **ui:** Show only the icon on the unselected Reviews / My work tab ([#411](https://github.com/Blaise1030/CMS/pull/411))
- **preview:** Preview Next.js and Nuxt sites, in any folder ([#423](https://github.com/Blaise1030/CMS/pull/423))
- **content:** Edit content from orso.yml only, for any framework ([#424](https://github.com/Blaise1030/CMS/pull/424))
- **review:** Screenshot a pull request preview through a remote preview origin ([#422](https://github.com/Blaise1030/CMS/pull/422))
- **chat:** Ask questions over ACP, inline element badges, select shortcut ([#431](https://github.com/Blaise1030/CMS/pull/431))
- **chat:** Open assistant setup from Settings, not the model picker ([#428](https://github.com/Blaise1030/CMS/pull/428))

### Fixes

- **site:** Answer Run in Terminal in the /try demo ([#421](https://github.com/Blaise1030/CMS/pull/421))

## v0.1.33

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.32...v0.1.33)

### Features

- **ctl:** Agent chooses the screenshot's page and size ([#398](https://github.com/Blaise1030/CMS/pull/398))
- **assistant:** Tell agents to check visual changes with ctl screenshot ([#400](https://github.com/Blaise1030/CMS/pull/400))
- **ctl:** Agent gets a plain reason when a screenshot fails ([#405](https://github.com/Blaise1030/CMS/pull/405))
- **ctl:** Keep only the newest 10 screenshots per project ([#401](https://github.com/Blaise1030/CMS/pull/401))
- **ui:** Open setup on a minimal GitHub welcome, without the setup terminal ([#402](https://github.com/Blaise1030/CMS/pull/402))

### Fixes

- **preview:** Stop showing masked cross-origin "Script error." as a page error ([#403](https://github.com/Blaise1030/CMS/pull/403))
- **assistant:** Tell agents about ctl screenshot's --path and --device ([#409](https://github.com/Blaise1030/CMS/pull/409))

## v0.1.32

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.31...v0.1.32)

### Features

- **site:** Start the /try demo with first-run setup ([#389](https://github.com/Blaise1030/CMS/pull/389))
- **setup:** Order first-run setup as GitHub, then site builder, then assistant ([#392](https://github.com/Blaise1030/CMS/pull/392))

### Fixes

- **changes:** Show long task titles and branch names in full in the picker ([#391](https://github.com/Blaise1030/CMS/pull/391))
- **site:** Import the assistant module through its index in the /try demo ([#396](https://github.com/Blaise1030/CMS/pull/396))

## v0.1.31

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.30...v0.1.31)

### Features

- **github:** Sign in to GitHub without the GitHub CLI ([#358](https://github.com/Blaise1030/CMS/pull/358))
- **site:** Add comparison pages for Builder.io, Decap/Tina and Astro CMS options ([#380](https://github.com/Blaise1030/CMS/pull/380))
- **site:** Add a feedback link and the founder's X account ([#376](https://github.com/Blaise1030/CMS/pull/376))
- **site:** Add a /brand page with the logo, wordmark, colours and social card ([#379](https://github.com/Blaise1030/CMS/pull/379))
- **platform:** Report one build-time version everywhere ([#374](https://github.com/Blaise1030/CMS/pull/374))
- **wails:** Link the update for the Mac's chip in the Go app ([#375](https://github.com/Blaise1030/CMS/pull/375))
- **release:** Ship the Go app and CLI in releases ([#385](https://github.com/Blaise1030/CMS/pull/385))

## v0.1.30

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.29...v0.1.30)

### Fixes

- **chat:** Clear running before recording turn_end ([#355](https://github.com/Blaise1030/CMS/pull/355))

## v0.1.29

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.25...v0.1.29)

### Features

- **site:** Add a /changelog page built from CHANGELOG.md ([ff9d36b1](https://github.com/Blaise1030/CMS/commit/ff9d36b1))
- **git:** Orso downloads and uses its own git on macOS ([#334](https://github.com/Blaise1030/CMS/pull/334))
- **wails:** Add a Go port of the daemon and a Wails desktop shell ([#336](https://github.com/Blaise1030/CMS/pull/336))
- **wails:** Release-ready desktop app, and the daemon adds the preview bridge ([#342](https://github.com/Blaise1030/CMS/pull/342))

### Fixes

- **ci:** Run the release e2e against the release build it compiles ([#344](https://github.com/Blaise1030/CMS/pull/344))
- **e2e:** Force the macOS runtime target for git-download specs on Linux ([#348](https://github.com/Blaise1030/CMS/pull/348))

## v0.1.28

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.25...v0.1.28)

### Features

- **site:** Add a /changelog page built from CHANGELOG.md ([ff9d36b1](https://github.com/Blaise1030/CMS/commit/ff9d36b1))
- **git:** Orso downloads and uses its own git on macOS ([#334](https://github.com/Blaise1030/CMS/pull/334))
- **wails:** Add a Go port of the daemon and a Wails desktop shell ([#336](https://github.com/Blaise1030/CMS/pull/336))
- **wails:** Release-ready desktop app, and the daemon adds the preview bridge ([#342](https://github.com/Blaise1030/CMS/pull/342))

### Fixes

- **ci:** Run the release e2e against the release build it compiles ([#344](https://github.com/Blaise1030/CMS/pull/344))

## v0.1.27

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.25...v0.1.27)

### Features

- **site:** Add a /changelog page built from CHANGELOG.md ([ff9d36b1](https://github.com/Blaise1030/CMS/commit/ff9d36b1))
- **git:** Orso downloads and uses its own git on macOS ([#334](https://github.com/Blaise1030/CMS/pull/334))
- **wails:** Add a Go port of the daemon and a Wails desktop shell ([#336](https://github.com/Blaise1030/CMS/pull/336))
- **wails:** Release-ready desktop app, and the daemon adds the preview bridge ([#342](https://github.com/Blaise1030/CMS/pull/342))

### Fixes

- **ci:** Run the release e2e against the release build it compiles ([#344](https://github.com/Blaise1030/CMS/pull/344))

## v0.1.26

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.25...v0.1.26)

### Features

- **site:** Add a /changelog page built from CHANGELOG.md ([ff9d36b1](https://github.com/Blaise1030/CMS/commit/ff9d36b1))
- **git:** Orso downloads and uses its own git on macOS ([#334](https://github.com/Blaise1030/CMS/pull/334))
- **wails:** Add a Go port of the daemon and a Wails desktop shell ([#336](https://github.com/Blaise1030/CMS/pull/336))
- **wails:** Release-ready desktop app, and the daemon adds the preview bridge ([#342](https://github.com/Blaise1030/CMS/pull/342))

## v0.1.25

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.23...v0.1.25)

### Features

- **changes:** Open the Tasks picker as a centred command palette ([00e9893e](https://github.com/Blaise1030/CMS/commit/00e9893e))
- **ui:** Replace the bear logo with the ORSO cube ([c88d971e](https://github.com/Blaise1030/CMS/commit/c88d971e))
- **ui:** Make the cube favicon follow the light and dark theme ([69cbfa6f](https://github.com/Blaise1030/CMS/commit/69cbfa6f))
- **ui:** Use the cube for the PWA, touch and logo icons ([ef682db8](https://github.com/Blaise1030/CMS/commit/ef682db8))
- **ui:** Greet with the ORSO cube in the setup terminal ([602425de](https://github.com/Blaise1030/CMS/commit/602425de))
- **ui:** Use the 40x18 downscale of the ORSO art in the setup terminal ([25f62ca0](https://github.com/Blaise1030/CMS/commit/25f62ca0))
- **site:** Try the real Orso app on the landing page at /try ([756af86a](https://github.com/Blaise1030/CMS/commit/756af86a))
- **site:** Translate the landing page and /try into zh and ms ([c8b4105e](https://github.com/Blaise1030/CMS/commit/c8b4105e))
- **web:** Show the review panel and publish workflow in the /try demo ([af37d47e](https://github.com/Blaise1030/CMS/commit/af37d47e))
- **site:** Flip the Edit this page switch with the theme ([e28f287e](https://github.com/Blaise1030/CMS/commit/e28f287e))
- **site:** Offer "Send the link to your computer" on phones ([6877c88a](https://github.com/Blaise1030/CMS/commit/6877c88a))

### Fixes

- **site:** Give /try and the demo page a main heading ([99589e93](https://github.com/Blaise1030/CMS/commit/99589e93))
- **site:** Enlarge the download modal title and widen it ([fc79a970](https://github.com/Blaise1030/CMS/commit/fc79a970))
- **web:** Make the /try demo's publish flow match how the app polls ([b3a329e9](https://github.com/Blaise1030/CMS/commit/b3a329e9))
- **site:** Keep the /try banner dark so the back arrow shows in dark mode ([36794356](https://github.com/Blaise1030/CMS/commit/36794356))
- **web:** Raise the PWA shell budget to 2.25 MiB for the /try changes ([0d94b2eb](https://github.com/Blaise1030/CMS/commit/0d94b2eb))
- **web:** Reject /try preview paths a URL parser reads as another origin ([8c6b274f](https://github.com/Blaise1030/CMS/commit/8c6b274f))
- **site:** Keep the /try demo's headline edit to the landing page and drop the undo promise ([887bc280](https://github.com/Blaise1030/CMS/commit/887bc280))
- **site:** Make the /try banner text light on the dark banner ([60835709](https://github.com/Blaise1030/CMS/commit/60835709))
- **site:** Point links at the orso repo instead of the old cms path ([29823e68](https://github.com/Blaise1030/CMS/commit/29823e68))
- **desktop:** Use the ORSO cube for the desktop app icon ([c925da11](https://github.com/Blaise1030/CMS/commit/c925da11))
- **desktop:** Link the update download for the Mac's own chip ([4703c936](https://github.com/Blaise1030/CMS/commit/4703c936))

## v0.1.24

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.23...v0.1.24)

### Features

- **changes:** Open the Tasks picker as a centred command palette ([00e9893e](https://github.com/Blaise1030/CMS/commit/00e9893e))
- **ui:** Replace the bear logo with the ORSO cube ([c88d971e](https://github.com/Blaise1030/CMS/commit/c88d971e))
- **ui:** Make the cube favicon follow the light and dark theme ([69cbfa6f](https://github.com/Blaise1030/CMS/commit/69cbfa6f))
- **ui:** Use the cube for the PWA, touch and logo icons ([ef682db8](https://github.com/Blaise1030/CMS/commit/ef682db8))
- **ui:** Greet with the ORSO cube in the setup terminal ([602425de](https://github.com/Blaise1030/CMS/commit/602425de))
- **ui:** Use the 40x18 downscale of the ORSO art in the setup terminal ([25f62ca0](https://github.com/Blaise1030/CMS/commit/25f62ca0))
- **site:** Try the real Orso app on the landing page at /try ([756af86a](https://github.com/Blaise1030/CMS/commit/756af86a))
- **site:** Translate the landing page and /try into zh and ms ([c8b4105e](https://github.com/Blaise1030/CMS/commit/c8b4105e))

### Fixes

- **site:** Give /try and the demo page a main heading ([99589e93](https://github.com/Blaise1030/CMS/commit/99589e93))
- **site:** Enlarge the download modal title and widen it ([fc79a970](https://github.com/Blaise1030/CMS/commit/fc79a970))

## v0.1.23

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.22...v0.1.23)

### Features

- **settings:** Put plugins behind an experimental feature flag ([#270](https://github.com/Blaise1030/CMS/pull/270))

### Fixes

- **deps:** Bump serde_json, url, rustls-webpki and webpki-root-certs for RustSec advisories ([#273](https://github.com/Blaise1030/CMS/pull/273))

## v0.1.22

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.21...v0.1.22)

### Features

- **changes:** Treat a picked-up PR branch as a task on any branch ([c2a666cf](https://github.com/Blaise1030/CMS/commit/c2a666cf))
- **changes:** No delete or sync for a task picked up from another branch ([f5c438ea](https://github.com/Blaise1030/CMS/commit/f5c438ea))

### Performance

- **ui:** Keep the workspace responsive when opening menus and switching modules ([#265](https://github.com/Blaise1030/CMS/pull/265))

### Fixes

- **changes:** Offer a task PR whose local branch isn't a task yet ([eb970618](https://github.com/Blaise1030/CMS/commit/eb970618))
- **changes:** Best-effort task markers in the list, and no Main as a task ([e5bba1e5](https://github.com/Blaise1030/CMS/commit/e5bba1e5))

## v0.1.21

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.20...v0.1.21)

### Features

- **site:** Fresh landing captures, clips and slideshows ([bdecf9bb](https://github.com/Blaise1030/CMS/commit/bdecf9bb))
- **plugins-api:** Catalog types and source validation ([ea7162ad](https://github.com/Blaise1030/CMS/commit/ea7162ad))
- **plugins-api:** Validate, sign and build the catalog ([6d63c046](https://github.com/Blaise1030/CMS/commit/6d63c046))
- **plugins-api:** Serve the signed catalog and skill tarballs ([3fb70e7e](https://github.com/Blaise1030/CMS/commit/3fb70e7e))
- **plugins:** Catalog types, signature check and entry filtering ([69c8ab7c](https://github.com/Blaise1030/CMS/commit/69c8ab7c))
- **plugins:** Fetch, verify and cache the catalog with a bundled fallback ([85950119](https://github.com/Blaise1030/CMS/commit/85950119))
- **plugins:** Install and remove plugin skills in a project ([76ff1638](https://github.com/Blaise1030/CMS/commit/76ff1638))
- **plugins:** Plugins tab with partner disclosure and skill connect ([c4bea0cf](https://github.com/Blaise1030/CMS/commit/c4bea0cf))
- **review:** Pin review comments to the area they were left on ([82369388](https://github.com/Blaise1030/CMS/commit/82369388))
- **preview:** Full-page preview canvas ([cf90cf51](https://github.com/Blaise1030/CMS/commit/cf90cf51))
- **ui:** Monochrome palette with white panels on a light canvas ([a786115a](https://github.com/Blaise1030/CMS/commit/a786115a))
- **ui:** Stop reordering project tabs from the rail ([3105643a](https://github.com/Blaise1030/CMS/commit/3105643a))
- **content:** Translate entries stored as separate files ([5cf26560](https://github.com/Blaise1030/CMS/commit/5cf26560))
- **content:** Make read-only fields read-only everywhere ([0e041ed6](https://github.com/Blaise1030/CMS/commit/0e041ed6))
- **preview:** Show the device icon on each board label ([1bacf53b](https://github.com/Blaise1030/CMS/commit/1bacf53b))
- **skills:** Buildkit confirms the expected outcome and sends large work to shipkit ([fd99585e](https://github.com/Blaise1030/CMS/commit/fd99585e))
- **skills:** Buildkit requests review the way the project's PR rules say ([6c9463a1](https://github.com/Blaise1030/CMS/commit/6c9463a1))
- **content:** Save uploads to the configured media folder ([#157](https://github.com/Blaise1030/CMS/pull/157))
- **content:** Group collections under headings in the sidebar ([#155](https://github.com/Blaise1030/CMS/pull/155))
- **content:** Edit text fields in a multi-line box and code with highlighting ([#159](https://github.com/Blaise1030/CMS/pull/159))
- **content:** Show icons and create labels in the Content sidebar ([#158](https://github.com/Blaise1030/CMS/pull/158))
- **plugins:** Add a built-in Contact form plugin and a clearer empty state ([0e37190a](https://github.com/Blaise1030/CMS/commit/0e37190a))
- **content:** List, upload and delete media library files over HTTP ([63ded03f](https://github.com/Blaise1030/CMS/commit/63ded03f))
- **content:** Browse, upload, delete and reuse media library files ([4d449983](https://github.com/Blaise1030/CMS/commit/4d449983))
- **content:** Edit union variants and colour fields from orso.yml ([7d4a7afa](https://github.com/Blaise1030/CMS/commit/7d4a7afa))
- **content:** Widen the image dialog, use the app's segmented tabs, fill thumbnails ([e09e6127](https://github.com/Blaise1030/CMS/commit/e09e6127))
- **content:** Ask for alt text first in the image dialog ([5f69e28e](https://github.com/Blaise1030/CMS/commit/5f69e28e))
- **content:** Translate localized fields inside one file ([044fafea](https://github.com/Blaise1030/CMS/commit/044fafea))
- **content:** Named media libraries with type and rename rules ([f2093c59](https://github.com/Blaise1030/CMS/commit/f2093c59))
- **content:** Render content commits from settings.commit templates ([98bec62e](https://github.com/Blaise1030/CMS/commit/98bec62e))
- **content:** Named media libraries with type and rename rules ([7bc13145](https://github.com/Blaise1030/CMS/commit/7bc13145))
- **content:** Read tree views and create entries inside a folder ([e68aa4b1](https://github.com/Blaise1030/CMS/commit/e68aa4b1))
- **content:** Browse a tree collection by folder ([7b3b9aad](https://github.com/Blaise1030/CMS/commit/7b3b9aad))
- **preview:** Reopen the preview on the view you left ([#201](https://github.com/Blaise1030/CMS/pull/201))
- **preview:** Leave a comment on the canvas ([#202](https://github.com/Blaise1030/CMS/pull/202))
- **preview:** Reopen a comment's chat from its pin ([#203](https://github.com/Blaise1030/CMS/pull/203))
- **preview:** Keep comment pins on their element after edits ([#206](https://github.com/Blaise1030/CMS/pull/206))
- **preview:** Resolve a comment pin and show resolved pins ([#207](https://github.com/Blaise1030/CMS/pull/207))
- **preview:** Say why the comment tool is disabled, and document comments ([#214](https://github.com/Blaise1030/CMS/pull/214))
- **plugins:** Show a toast when a plugin connects ([#227](https://github.com/Blaise1030/CMS/pull/227))
- **settings:** Show a failed settings save as a toast ([#226](https://github.com/Blaise1030/CMS/pull/226))
- **design:** Show a failed design save as a toast ([#229](https://github.com/Blaise1030/CMS/pull/229))
- **content:** Toast a failed content save or image upload ([#228](https://github.com/Blaise1030/CMS/pull/228))
- **changes:** Show a toast when a conflict action fails ([#230](https://github.com/Blaise1030/CMS/pull/230))
- **review:** A failed approve or send-back shows an error toast ([#231](https://github.com/Blaise1030/CMS/pull/231))
- **keybindings:** Run existing shortcuts from one registry ([58c57e8a](https://github.com/Blaise1030/CMS/commit/58c57e8a))
- **keybindings:** Switch tabs, start a task and toggle chat from the keyboard ([69bb5ac3](https://github.com/Blaise1030/CMS/commit/69bb5ac3))
- **keybindings:** Show each action's key in tooltips and the palette ([61586336](https://github.com/Blaise1030/CMS/commit/61586336))
- **ctl:** Daemon takes a screenshot request and saves the app's PNG ([98e2d271](https://github.com/Blaise1030/CMS/commit/98e2d271))
- **ctl:** The app takes the screenshot an agent asks for ([62acac0b](https://github.com/Blaise1030/CMS/commit/62acac0b))
- **keybindings:** Keep the designer's overrides in local storage and pause shortcuts while recording ([dcc7e32a](https://github.com/Blaise1030/CMS/commit/dcc7e32a))
- **keybindings:** Edit keybindings in App settings ([533a6f04](https://github.com/Blaise1030/CMS/commit/533a6f04))
- **keybindings:** Keep keybinding overrides in the daemon ([cf07251d](https://github.com/Blaise1030/CMS/commit/cf07251d))
- **keybindings:** Load and save keybindings through the daemon ([235cd20a](https://github.com/Blaise1030/CMS/commit/235cd20a))
- **github:** List open task PRs for the Tasks dropdown ([7f54a492](https://github.com/Blaise1030/CMS/commit/7f54a492))
- **changes:** List remote task PRs and pick one up on switch ([6ed1832e](https://github.com/Blaise1030/CMS/commit/6ed1832e))
- **changes:** Show remote task rows and pick them up from the Tasks dropdown ([8b3b5fdc](https://github.com/Blaise1030/CMS/commit/8b3b5fdc))

### Fixes

- **plugins-api:** Bind id regex, transport exclusivity, tighter validator tests ([64827a6e](https://github.com/Blaise1030/CMS/commit/64827a6e))
- **plugins-api:** Keep test builds out of generated/ and harden the catalog build ([8d059ca9](https://github.com/Blaise1030/CMS/commit/8d059ca9))
- **chat:** Show a finished sync's closing line even when the stream missed it ([deea6d13](https://github.com/Blaise1030/CMS/commit/deea6d13))
- **plugins:** Expire future-dated cache, back off failed refreshes, single-flight refresh ([3d4faaeb](https://github.com/Blaise1030/CMS/commit/3d4faaeb))
- **plugins:** Bound skill decompression, leave project untouched on rejection ([4ec83191](https://github.com/Blaise1030/CMS/commit/4ec83191))
- **plugins:** Address final review — catalog URL docs, single install action, project-root bound ([f761fb38](https://github.com/Blaise1030/CMS/commit/f761fb38))
- **deps:** Patch open Dependabot advisories ([05d6830f](https://github.com/Blaise1030/CMS/commit/05d6830f))
- **content:** Keep list items and blocks with read-only values in place ([7a2deb0e](https://github.com/Blaise1030/CMS/commit/7a2deb0e))
- **content:** Rename, delete and paths follow the collection's translations ([f37a67c6](https://github.com/Blaise1030/CMS/commit/f37a67c6))
- **content:** Refuse dropping a list with read-only values and match the form to it ([6fbeef07](https://github.com/Blaise1030/CMS/commit/6fbeef07))
- **changes:** Render the Changes tab again ([587e6481](https://github.com/Blaise1030/CMS/commit/587e6481))
- **content:** Check required and pattern on nested fields ([#156](https://github.com/Blaise1030/CMS/pull/156))
- **content:** Refuse media deletes history couldn't undo, and tighten the picker ([bcea0681](https://github.com/Blaise1030/CMS/commit/bcea0681))
- **content:** Batch media uploads and keep the picker's Show more in reach ([173c51d9](https://github.com/Blaise1030/CMS/commit/173c51d9))
- **content:** Keep a too-big upload from sinking the rest, and never hide an upload ([accba00d](https://github.com/Blaise1030/CMS/commit/accba00d))
- **content:** Show a malformed union read-only instead of failing the config ([4d75f76b](https://github.com/Blaise1030/CMS/commit/4d75f76b))
- **content:** Keep union data on save and let new entries start a colour empty ([5c001ab0](https://github.com/Blaise1030/CMS/commit/5c001ab0))
- **content:** Catch a hidden field named like a union's discriminator ([9467c607](https://github.com/Blaise1030/CMS/commit/9467c607))
- **ui:** Apply default media library name after spread ([032f1228](https://github.com/Blaise1030/CMS/commit/032f1228))
- **ui:** Show file upload errors through the form field ([4ef41256](https://github.com/Blaise1030/CMS/commit/4ef41256))
- **content:** Keep fields-scheme editing locale and tighten checks ([dacf53eb](https://github.com/Blaise1030/CMS/commit/dacf53eb))
- **content:** Keep fields locale across reload and promote maps on load ([aad7a1e2](https://github.com/Blaise1030/CMS/commit/aad7a1e2))
- **content:** Keep fields-scheme locale across rename ([3712ba05](https://github.com/Blaise1030/CMS/commit/3712ba05))
- **content:** Bind renamed uploads and tighten media library edges ([2d0ffae4](https://github.com/Blaise1030/CMS/commit/2d0ffae4))
- **content:** Rename from_settings entries without preview ([ce845bcd](https://github.com/Blaise1030/CMS/commit/ce845bcd))
- **content:** Enforce allowCustomMessage and clear stale commit subjects ([876474b1](https://github.com/Blaise1030/CMS/commit/876474b1))
- **content:** Validate renamed from_settings entries like save_local ([fefbba41](https://github.com/Blaise1030/CMS/commit/fefbba41))
- **ui:** Apply default media library name after spread ([cc457568](https://github.com/Blaise1030/CMS/commit/cc457568))
- **ui:** Show file upload errors through the form field ([2187895d](https://github.com/Blaise1030/CMS/commit/2187895d))
- **content:** Bind renamed uploads and tighten media library edges ([1343bafa](https://github.com/Blaise1030/CMS/commit/1343bafa))
- **web:** Sync schema help text and pinia for DesignTokensForm ([093de8f9](https://github.com/Blaise1030/CMS/commit/093de8f9))
- **ui:** Restore field control padding in the content form ([771d99e4](https://github.com/Blaise1030/CMS/commit/771d99e4))
- **content:** Name tree entries from the right folder and base ([00211667](https://github.com/Blaise1030/CMS/commit/00211667))
- **content:** Name list files from their first item; plain folder names ([575f9dab](https://github.com/Blaise1030/CMS/commit/575f9dab))
- **content:** Accept existing folder names when creating in a tree ([2ae46895](https://github.com/Blaise1030/CMS/commit/2ae46895))
- **keybindings:** Ignore Mod+N and Mod+J before the project loads, close New task on project change ([6254c980](https://github.com/Blaise1030/CMS/commit/6254c980))
- **keybindings:** Show the switch key only on the mode you are not in ([52e9f2e5](https://github.com/Blaise1030/CMS/commit/52e9f2e5))
- **keybindings:** Recording ends on a click elsewhere, a blur or Tab, and shortcuts resume ([c8b135f8](https://github.com/Blaise1030/CMS/commit/c8b135f8))
- **ctl:** Free the screenshot slot when the command goes away, and tidy failures ([0533959d](https://github.com/Blaise1030/CMS/commit/0533959d))
- **keybindings:** Never save over a daemon copy that was not read; isolate prefs in every e2e daemon ([3a323a31](https://github.com/Blaise1030/CMS/commit/3a323a31))

## v0.1.20

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.19...v0.1.20)

### Features

- **chat:** Batch durable writes and share SSE fanout ([da87ef69](https://github.com/Blaise1030/CMS/commit/da87ef69))
- **web:** World-class chat render path and stream resume ([4449931b](https://github.com/Blaise1030/CMS/commit/4449931b))
- **providers:** Merge agents.json metadata onto built-in defaults ([4016df89](https://github.com/Blaise1030/CMS/commit/4016df89))
- **runtime:** Cache and install ACP Registry agents ([ca8d88b3](https://github.com/Blaise1030/CMS/commit/ca8d88b3))
- **setup:** APIs to add local and ACP Registry assistants ([a96f499c](https://github.com/Blaise1030/CMS/commit/a96f499c))
- **web:** API client for ACP Registry and local assistants ([1c3db4b0](https://github.com/Blaise1030/CMS/commit/1c3db4b0))
- **assistant:** Store actions for adding and removing user agents ([00d3cc1a](https://github.com/Blaise1030/CMS/commit/00d3cc1a))
- **settings:** Add assistant dialog for local and registry agents ([11d642a0](https://github.com/Blaise1030/CMS/commit/11d642a0))
- **chat:** List user-added ACP assistants in the provider picker ([609e393c](https://github.com/Blaise1030/CMS/commit/609e393c))
- **settings:** Parse orso.json content collections ([4c914387](https://github.com/Blaise1030/CMS/commit/4c914387))
- **content:** Build catalog from orso.json content ([0d327f67](https://github.com/Blaise1030/CMS/commit/0d327f67))
- **content:** Project list values and support yaml entries ([a81ab85e](https://github.com/Blaise1030/CMS/commit/a81ab85e))
- **content:** Save orso.json collections without preview endpoint ([899b6258](https://github.com/Blaise1030/CMS/commit/899b6258))
- **content:** View-aware entry list helpers ([8844e29a](https://github.com/Blaise1030/CMS/commit/8844e29a))
- **content:** Configurable entry list table from view ([36358eb7](https://github.com/Blaise1030/CMS/commit/36358eb7))
- **init:** Seed orso.json content catalog example ([23856ece](https://github.com/Blaise1030/CMS/commit/23856ece))
- **settings:** Parse content tree and components in orso.json ([39e2d103](https://github.com/Blaise1030/CMS/commit/39e2d103))
- **content:** Resolve orso.json components into field descriptors ([922d216e](https://github.com/Blaise1030/CMS/commit/922d216e))
- **content:** Catalog nav tree and file singletons ([ac24492c](https://github.com/Blaise1030/CMS/commit/ac24492c))
- **settings:** Round-trip content and components in settings draft ([09f44e1f](https://github.com/Blaise1030/CMS/commit/09f44e1f))
- **content-schema:** Pure tree and field model helpers ([ddbb593c](https://github.com/Blaise1030/CMS/commit/ddbb593c))
- **settings:** Mount content schema builder for orso.json ([0e62e93c](https://github.com/Blaise1030/CMS/commit/0e62e93c))
- **content:** Nested nav for groups and file singletons ([1acdd4f0](https://github.com/Blaise1030/CMS/commit/1acdd4f0))
- **settings:** Add JSON Schema for orso.json ([598c7b58](https://github.com/Blaise1030/CMS/commit/598c7b58))
- **web:** Move project rail into top bar to save horizontal space ([f3d51202](https://github.com/Blaise1030/CMS/commit/f3d51202))
- **content:** Show entry page preview beside the editor ([679d0dba](https://github.com/Blaise1030/CMS/commit/679d0dba))
- **content:** Resolve preview paths from orso.json templates ([a6a0743a](https://github.com/Blaise1030/CMS/commit/a6a0743a))
- **content:** Configure filename, preview, and document shape in orso.json ([5a3d0e40](https://github.com/Blaise1030/CMS/commit/5a3d0e40))
- **changes:** Live-site callout above every editing page ([76b6d043](https://github.com/Blaise1030/CMS/commit/76b6d043))
- **ui:** Schema-driven settings form, floating assistant button, Review ([ Build switch](https://github.com/Blaise1030/CMS/commit/ Build switch))
- **ui:** GitHub-style review inbox, coach-mark tour, translucent macOS window ([9a03df67](https://github.com/Blaise1030/CMS/commit/9a03df67))
- **site:** Landing shot helper with stand-ins ([d3b1b75a](https://github.com/Blaise1030/CMS/commit/d3b1b75a))
- **site:** Hero speaks to the developer handing off the site ([bf37f6e1](https://github.com/Blaise1030/CMS/commit/bf37f6e1))
- **site:** One-task story section ([a2f74365](https://github.com/Blaise1030/CMS/commit/a2f74365))
- **site:** Why the repo makes a better CMS ([34e1ebc0](https://github.com/Blaise1030/CMS/commit/34e1ebc0))
- **site:** What you keep grid ([e96918b4](https://github.com/Blaise1030/CMS/commit/e96918b4))
- **site:** Setup in three steps ([00fc6e31](https://github.com/Blaise1030/CMS/commit/00fc6e31))
- **site:** Trim FAQ and sharpen the closing CTA ([633d28e0](https://github.com/Blaise1030/CMS/commit/633d28e0))
- **site:** New landing page order and remove old sections ([2a5b8b2b](https://github.com/Blaise1030/CMS/commit/2a5b8b2b))
- **ui:** Chat-style review conversation and a Reviews mode label ([75d3f38e](https://github.com/Blaise1030/CMS/commit/75d3f38e))
- **desktop:** Solid window background instead of the translucent one ([2ff2a82e](https://github.com/Blaise1030/CMS/commit/2ff2a82e))

### Performance

- **chat:** Lighten model picker and fix favorite star icons ([4cbd3a55](https://github.com/Blaise1030/CMS/commit/4cbd3a55))

### Fixes

- **e2e:** Init orso.json after creating template projects ([943b55cd](https://github.com/Blaise1030/CMS/commit/943b55cd))
- **chat:** Restore providers tests and keep custom preferred picks ([c39c9a8d](https://github.com/Blaise1030/CMS/commit/c39c9a8d))
- **setup:** Mark local/registry agents chat-ready without managed runtimes ([68ee07e9](https://github.com/Blaise1030/CMS/commit/68ee07e9))
- **content:** Harden orso.json catalog validation ([7bccf55d](https://github.com/Blaise1030/CMS/commit/7bccf55d))
- **content:** Validate component refs and recursive nav ([31cfc06c](https://github.com/Blaise1030/CMS/commit/31cfc06c))
- **content:** Centre row-menu icons, normal-case table headers, sidebar toggle by filter ([660a0c54](https://github.com/Blaise1030/CMS/commit/660a0c54))
- Keep main's model picker favorites after the merge ([fe7e897d](https://github.com/Blaise1030/CMS/commit/fe7e897d))
- **ci:** Get fmt, clippy and the test suites green ([fe538705](https://github.com/Blaise1030/CMS/commit/fe538705))
- **e2e:** Start previews in fixtures and follow the header task controls ([f8582833](https://github.com/Blaise1030/CMS/commit/f8582833))
- **changes:** Bring back the branch-protection hint; e2e follows the header ([73c79c9f](https://github.com/Blaise1030/CMS/commit/73c79c9f))
- **site:** Offer the Mac app only and talk about tasks on the landing page ([28963bc6](https://github.com/Blaise1030/CMS/commit/28963bc6))
- **site:** Keep the setup help link valid without help articles ([a6a71b49](https://github.com/Blaise1030/CMS/commit/a6a71b49))
- **site:** Final review fixes for tests, copy and markup ([18055e2c](https://github.com/Blaise1030/CMS/commit/18055e2c))
- **ui:** Keep the task picker from sliding under the rail tabs ([934bc50e](https://github.com/Blaise1030/CMS/commit/934bc50e))
- **changes:** Write a sync's closing line before announcing it ended ([45185015](https://github.com/Blaise1030/CMS/commit/45185015))

## v0.1.19

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.16...v0.1.19)

### Features

- Ask-first project setup, assistant auth, and content toolkit help ([d03ac2b](https://github.com/Blaise1030/CMS/commit/d03ac2b))

### Fixes

- **assistant:** Drop unused provider binding that broke the release build ([415f60c](https://github.com/Blaise1030/CMS/commit/415f60c))
- **init:** Vendor VibeSDK frontend-design skills for release embeds ([5f1dbda](https://github.com/Blaise1030/CMS/commit/5f1dbda))

## v0.1.18

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.16...v0.1.18)

### Features

- Ask-first project setup, assistant auth, and content toolkit help ([d03ac2b](https://github.com/Blaise1030/CMS/commit/d03ac2b))

### Fixes

- **assistant:** Drop unused provider binding that broke the release build ([415f60c](https://github.com/Blaise1030/CMS/commit/415f60c))

## v0.1.17

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.16...v0.1.17)

### Features

- Ask-first project setup, assistant auth, and content toolkit help ([d03ac2b](https://github.com/Blaise1030/CMS/commit/d03ac2b))

## v0.1.16

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.15...v0.1.16)

### Features

- **setup:** Guided onboarding with a built-in terminal; delete a change ([224a92f](https://github.com/Blaise1030/CMS/commit/224a92f))

### Fixes

- **publish:** Only a change's own open combine blocks publishing it ([2b3082c](https://github.com/Blaise1030/CMS/commit/2b3082c))
- **ci:** Format terminal module; merged cleanup now deletes the remote branch ([0b1da77](https://github.com/Blaise1030/CMS/commit/0b1da77))

## v0.1.15

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.12...v0.1.15)

### Features

- **astro-starter:** Get-started home and site-owned posts sample ([a5d0e06](https://github.com/Blaise1030/CMS/commit/a5d0e06))
- Add orso init to vendor integrations/orso and orso.json ([33dca4e](https://github.com/Blaise1030/CMS/commit/33dca4e))
- **desktop:** Soft update nudge via GitHub releases ([dbc76db](https://github.com/Blaise1030/CMS/commit/dbc76db))
- **changes:** Convert waiting PRs back to draft from Review menu ([dc532ce](https://github.com/Blaise1030/CMS/commit/dc532ce))
- **content:** Add extensible named HTML blocks for rich Markdown ([bc88df8](https://github.com/Blaise1030/CMS/commit/bc88df8))

### Fixes

- **ci:** Update starter tests for posts and rustfmt ([6614c2f](https://github.com/Blaise1030/CMS/commit/6614c2f))
- **ci:** Seed fixture content separately from catalog manifests ([5a06bcd](https://github.com/Blaise1030/CMS/commit/5a06bcd))
- **ci:** Point content_history tests at starter posts path ([fb01f59](https://github.com/Blaise1030/CMS/commit/fb01f59))
- **ci:** Restore DESIGN.md frontmatter on the starter ([d09352c](https://github.com/Blaise1030/CMS/commit/d09352c))
- **ci:** Type PrMenu convert-to-draft mocks as PrStatus ([1a22894](https://github.com/Blaise1030/CMS/commit/1a22894))
- **e2e:** Point content editor specs at starter posts collection ([b26bd61](https://github.com/Blaise1030/CMS/commit/b26bd61))

## v0.1.14

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.12...v0.1.14)

### Features

- **astro-starter:** Get-started home and site-owned posts sample ([a5d0e06](https://github.com/Blaise1030/CMS/commit/a5d0e06))
- Add orso init to vendor integrations/orso and orso.json ([33dca4e](https://github.com/Blaise1030/CMS/commit/33dca4e))
- **desktop:** Soft update nudge via GitHub releases ([dbc76db](https://github.com/Blaise1030/CMS/commit/dbc76db))

### Fixes

- **ci:** Update starter tests for posts and rustfmt ([6614c2f](https://github.com/Blaise1030/CMS/commit/6614c2f))
- **ci:** Seed fixture content separately from catalog manifests ([5a06bcd](https://github.com/Blaise1030/CMS/commit/5a06bcd))
- **ci:** Point content_history tests at starter posts path ([fb01f59](https://github.com/Blaise1030/CMS/commit/fb01f59))

## v0.1.13

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.12...v0.1.13)

### Features

- **astro-starter:** Get-started home and site-owned posts sample ([a5d0e06](https://github.com/Blaise1030/CMS/commit/a5d0e06))
- Add orso init to vendor integrations/orso and orso.json ([33dca4e](https://github.com/Blaise1030/CMS/commit/33dca4e))
- **desktop:** Soft update nudge via GitHub releases ([dbc76db](https://github.com/Blaise1030/CMS/commit/dbc76db))

### Fixes

- **ci:** Update starter tests for posts and rustfmt ([6614c2f](https://github.com/Blaise1030/CMS/commit/6614c2f))
- **ci:** Seed fixture content separately from catalog manifests ([5a06bcd](https://github.com/Blaise1030/CMS/commit/5a06bcd))
- **ci:** Point content_history tests at starter posts path ([fb01f59](https://github.com/Blaise1030/CMS/commit/fb01f59))

## v0.1.12

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.11...v0.1.12)

### Fixes

- **deps:** Patch security vulnerabilities across workspaces ([c769d54](https://github.com/Blaise1030/CMS/commit/c769d54))
- **deps:** Clear remaining dependency vulnerabilities ([495dcd5](https://github.com/Blaise1030/CMS/commit/495dcd5))

## v0.1.11

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.10...v0.1.11)

### Features

- **history:** Search, a live filter, avatars and deployed-site links ([f230d68](https://github.com/Blaise1030/CMS/commit/f230d68))
- **astro:** Hide collections from orso on purpose with orso({ hide }) ([4f49f03](https://github.com/Blaise1030/CMS/commit/4f49f03))
- **publish:** Squash-merge published changes by default ([caf249c](https://github.com/Blaise1030/CMS/commit/caf249c))
- **editor:** Headings 1-6, checklist, divider and strikethrough ([0063322](https://github.com/Blaise1030/CMS/commit/0063322))
- **daemon:** Serve each preview at the root of its own origin ([a285acc](https://github.com/Blaise1030/CMS/commit/a285acc))
- **orso-astro:** Set HMR and bridge origins from the daemon ([d2a9be8](https://github.com/Blaise1030/CMS/commit/d2a9be8))
- **daemon:** Tell the app whether a conflict preview has a page ([3a3feba](https://github.com/Blaise1030/CMS/commit/3a3feba))
- **web:** Frame previews on their own origin, only through the bridge ([8661df0](https://github.com/Blaise1030/CMS/commit/8661df0))

### Performance

- **review:** Upload review images to GitHub in parallel ([7e66505](https://github.com/Blaise1030/CMS/commit/7e66505))
- **web:** Load each tab's panel on demand; shrink the start-up bundle ([8a06d03](https://github.com/Blaise1030/CMS/commit/8a06d03))

### Fixes

- **changes:** Disable Share preview and Publish until a new change has an edit ([00a6f21](https://github.com/Blaise1030/CMS/commit/00a6f21))
- **changes:** Publish as its own button; keep Update preview joined to Review ([ce088dc](https://github.com/Blaise1030/CMS/commit/ce088dc))
- **review:** Light-mode polish for the review inbox and rail ([8e51edf](https://github.com/Blaise1030/CMS/commit/8e51edf))
- **agents:** Tell orso's agents never to work in a worktree or copy ([4708bda](https://github.com/Blaise1030/CMS/commit/4708bda))
- **assistants:** Keep custom assistants the daemon offers ([e4c2cc2](https://github.com/Blaise1030/CMS/commit/e4c2cc2))
- **assistants:** Keep a picked custom assistant; chat list stays built-in ([2e3fd1d](https://github.com/Blaise1030/CMS/commit/2e3fd1d))
- **rail:** Keep the tab order with the daemon so it survives relaunch ([c5ca749](https://github.com/Blaise1030/CMS/commit/c5ca749))
- **orso-astro:** Address the bridge's first reports to the framing app ([ab37420](https://github.com/Blaise1030/CMS/commit/ab37420))
- **web:** Keep the preview's back stack across late reports and reloads ([0206a5d](https://github.com/Blaise1030/CMS/commit/0206a5d))
- **preview:** Keep preview origins off the ports projects have claimed ([4d6df48](https://github.com/Blaise1030/CMS/commit/4d6df48))
- **sync:** Build the combine in the site's folder, not the repository's top ([6caed92](https://github.com/Blaise1030/CMS/commit/6caed92))
- **preview:** Ignore the page being left reporting late after a navigation ([0f01b5e](https://github.com/Blaise1030/CMS/commit/0f01b5e))
- **preview:** Load the requested page again when the page being left cancels it ([1de6e11](https://github.com/Blaise1030/CMS/commit/1de6e11))
- **sync:** Don't let the site folder's dependency link block the combine ([0004c91](https://github.com/Blaise1030/CMS/commit/0004c91))

## v0.1.10

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.9...v0.1.10)

### Features

- **template:** Ship design, copywriting and web-quality skills with every site ([7b0b3c1](https://github.com/Blaise1030/CMS/commit/7b0b3c1))
- **template:** Scandinavian redesign, richer blog and help, SEO ([235d032](https://github.com/Blaise1030/CMS/commit/235d032))
- Add orso's own site in site/, run by orso via orso.json ([04c0d77](https://github.com/Blaise1030/CMS/commit/04c0d77))
- Scope the Code module and History to orso.json's site root ([252b39d](https://github.com/Blaise1030/CMS/commit/252b39d))
- Label the PRs orso opens, configurable via orso.json prLabels ([0af8e8d](https://github.com/Blaise1030/CMS/commit/0af8e8d))
- **github:** List labelled changes awaiting the signed-in reviewer ([324e0cc](https://github.com/Blaise1030/CMS/commit/324e0cc))
- Fetch and diff a teammate's change without a checkout ([df232bb](https://github.com/Blaise1030/CMS/commit/df232bb))
- Review inbox endpoints ([8b54a6b](https://github.com/Blaise1030/CMS/commit/8b54a6b))
- **web:** Review tab with inbox and what changed ([40f4749](https://github.com/Blaise1030/CMS/commit/40f4749))
- Greenlight or send back a change as a GitHub review ([ff377c4](https://github.com/Blaise1030/CMS/commit/ff377c4))
- **web:** Give a greenlight or send a change back ([504a74b](https://github.com/Blaise1030/CMS/commit/504a74b))
- Cache review previews with size and age limits ([2ef9761](https://github.com/Blaise1030/CMS/commit/2ef9761))
- Rendered preview of a change under review ([d29e1ba](https://github.com/Blaise1030/CMS/commit/d29e1ba))
- **review:** List everyone's changes, marking your own as Yours ([f77eeea](https://github.com/Blaise1030/CMS/commit/f77eeea))
- **review:** Preview a change from its deploy, not a local build ([ccf1da3](https://github.com/Blaise1030/CMS/commit/ccf1da3))
- **review:** Compare a change's deploy preview with the live site ([4711cf4](https://github.com/Blaise1030/CMS/commit/4711cf4))
- **review:** Read a change's conversation and comment on it ([47b81b4](https://github.com/Blaise1030/CMS/commit/47b81b4))
- **review:** Split a change into Conversation and Review pages ([d59a990](https://github.com/Blaise1030/CMS/commit/d59a990))
- **review:** Richer inbox rows and a closed listing ([ba9e20b](https://github.com/Blaise1030/CMS/commit/ba9e20b))
- **review:** A GitHub-style list of changes ([0aaa5ba](https://github.com/Blaise1030/CMS/commit/0aaa5ba))
- **review:** Always side by side, with either side folded away ([f3c603c](https://github.com/Blaise1030/CMS/commit/f3c603c))
- **review:** Refresh a change in place ([cf2967e](https://github.com/Blaise1030/CMS/commit/cf2967e))
- **review:** Fold long pushes to three commits and badge checkpoints ([1fd5916](https://github.com/Blaise1030/CMS/commit/1fd5916))
- **review:** Hide the project top bar on review pages; Review sits above App settings ([74fdb2d](https://github.com/Blaise1030/CMS/commit/74fdb2d))
- **review:** Conversation newest first, with the comment box under the description ([c8fbc2c](https://github.com/Blaise1030/CMS/commit/c8fbc2c))
- **review:** Hold review data in TanStack Query ([ca4dff4](https://github.com/Blaise1030/CMS/commit/ca4dff4))
- **github:** Cache GitHub GETs with ETags, short reuse and shared requests ([5e96f8b](https://github.com/Blaise1030/CMS/commit/5e96f8b))
- **review:** Title the inbox: Changes for review, with its repo and labels ([d10ded8](https://github.com/Blaise1030/CMS/commit/d10ded8))
- **review:** Conversation oldest first again, with avatars and review links ([629ff75](https://github.com/Blaise1030/CMS/commit/629ff75))
- **review:** Chat-style Conversation on Nuxt UI's chat components ([0b36f0c](https://github.com/Blaise1030/CMS/commit/0b36f0c))
- **review:** Send Conversation comments optimistically ([18dc5e0](https://github.com/Blaise1030/CMS/commit/18dc5e0))
- **review:** Preview / What changed as a compact switch beside Refresh ([e729134](https://github.com/Blaise1030/CMS/commit/e729134))
- **review:** Commit review images to an orso-review-assets branch ([c398b35](https://github.com/Blaise1030/CMS/commit/c398b35))
- **review:** Show review images through the daemon, private repos too ([21bace4](https://github.com/Blaise1030/CMS/commit/21bace4))
- **settings:** One scrolling list of sections, with the project rail beside it ([0edfa41](https://github.com/Blaise1030/CMS/commit/0edfa41))
- **review:** Attach images to Conversation comments ([515e802](https://github.com/Blaise1030/CMS/commit/515e802))
- **chat:** Reorder session tabs live by drag or Alt+Arrow; show picked elements as tags ([fd66a8e](https://github.com/Blaise1030/CMS/commit/fd66a8e))
- **content:** Ask AI on a selection in the body editor ([2ed39f9](https://github.com/Blaise1030/CMS/commit/2ed39f9))
- **review:** Pick areas of the preview and send them as screenshot comments ([cc79811](https://github.com/Blaise1030/CMS/commit/cc79811))
- **review:** Tidy the orso-review-assets branch as changes close ([9458c28](https://github.com/Blaise1030/CMS/commit/9458c28))
- **review:** Show neighbouring images in comments as a thumbnail grid ([9b66527](https://github.com/Blaise1030/CMS/commit/9b66527))
- **review:** Screenshot comments in a pane beside the preview, not a slideover ([622d83e](https://github.com/Blaise1030/CMS/commit/622d83e))
- **review:** Spotlight for comment images ([aa29694](https://github.com/Blaise1030/CMS/commit/aa29694))
- **desktop:** Bring back the Tauri desktop shell ([09c3b41](https://github.com/Blaise1030/CMS/commit/09c3b41))
- **astro:** Preview bridge in pull request preview builds, able to capture itself ([75c0953](https://github.com/Blaise1030/CMS/commit/75c0953))
- **desktop:** Capture_region snapshots an area of the app's own webview ([20016bf](https://github.com/Blaise1030/CMS/commit/20016bf))
- **review:** Screenshots from the preview itself or the desktop app before sharing the tab ([44972d7](https://github.com/Blaise1030/CMS/commit/44972d7))
- **desktop:** App icon on Altdorfer's Landscape with a Footbridge ([0c4fef2](https://github.com/Blaise1030/CMS/commit/0c4fef2))
- **web:** Reorder rail tabs, editor table toolbar and other local work ([f40e60c](https://github.com/Blaise1030/CMS/commit/f40e60c))

### Performance

- **review:** Load the Conversation lazily to keep the app shell under its cap ([4e3951e](https://github.com/Blaise1030/CMS/commit/4e3951e))
- **review:** Build What changed only when it's first opened ([e342e1f](https://github.com/Blaise1030/CMS/commit/e342e1f))

### Fixes

- **orso-astro:** Rewrite a flow list when an item and its length change ([8e1e390](https://github.com/Blaise1030/CMS/commit/8e1e390))
- Tighten review diff test, narrow fetch error mapping ([76c6e7b](https://github.com/Blaise1030/CMS/commit/76c6e7b))
- **web:** Scope review store to the project and split inbox/open errors ([9a409fb](https://github.com/Blaise1030/CMS/commit/9a409fb))
- Surface send-back failures in the dialog and refuse to publish a sent-back change ([db8a519](https://github.com/Blaise1030/CMS/commit/db8a519))
- Expire idle review previews and test build races ([41b71a0](https://github.com/Blaise1030/CMS/commit/41b71a0))
- Keep the review preview through transient poll errors and a moved head ([5c01bee](https://github.com/Blaise1030/CMS/commit/5c01bee))
- Gate review preview builds and bound inbox GitHub requests ([5bfad29](https://github.com/Blaise1030/CMS/commit/5bfad29))
- Sandbox review previews and abort superseded builds ([c0c31cd](https://github.com/Blaise1030/CMS/commit/c0c31cd))
- Keep secrets and git hooks out of preview builds ([f79c197](https://github.com/Blaise1030/CMS/commit/f79c197))
- Sweep leftover conflict previews at daemon startup ([4e1708b](https://github.com/Blaise1030/CMS/commit/4e1708b))
- Match a missing review ref in untranslated git output ([2e1e323](https://github.com/Blaise1030/CMS/commit/2e1e323))
- **web:** Poll the review inbox from the rail only ([d48560a](https://github.com/Blaise1030/CMS/commit/d48560a))
- **web:** Reload a change once when its diff and detail heads differ ([5d7202e](https://github.com/Blaise1030/CMS/commit/5d7202e))
- **web:** Let the review preview fill the change view ([3664eb3](https://github.com/Blaise1030/CMS/commit/3664eb3))
- **review:** Centre the inbox's loading and empty states ([14be853](https://github.com/Blaise1030/CMS/commit/14be853))
- **http:** Let the hosted UI read the review diff's X-Head-Sha header ([e74a858](https://github.com/Blaise1030/CMS/commit/e74a858))
- **review:** Fit each side's page to its own width, like the preview page ([40371be](https://github.com/Blaise1030/CMS/commit/40371be))
- **review:** Load the markdown renderer lazily ([6b08df7](https://github.com/Blaise1030/CMS/commit/6b08df7))
- **chat:** Wait out an ACP agent still finishing a cancelled prompt ([beba022](https://github.com/Blaise1030/CMS/commit/beba022))
- **review:** Check a change's head fresh, past the GitHub GET cache ([28f59ff](https://github.com/Blaise1030/CMS/commit/28f59ff))
- **review:** Render PR markdown statically so a trailing image loads ([40d770c](https://github.com/Blaise1030/CMS/commit/40d770c))
- **review:** Hide HTML comments in PR markdown, as GitHub does ([d5c8128](https://github.com/Blaise1030/CMS/commit/d5c8128))
- **preview:** Tooltips on the page details counts; keep the tab strip inside the panel ([b59d263](https://github.com/Blaise1030/CMS/commit/b59d263))
- **review:** Image links on github.com, not api.github.com; open the queue by hand ([9146c3a](https://github.com/Blaise1030/CMS/commit/9146c3a))
- **review:** Load review images when signed in through the gh CLI ([6c531e5](https://github.com/Blaise1030/CMS/commit/6c531e5))
- **chat:** Readable chat titles everywhere; cap reference badges ([9ca9a15](https://github.com/Blaise1030/CMS/commit/9ca9a15))
- **desktop:** Refresh the app's daemon copy when the sidecar is rebuilt ([a79afdd](https://github.com/Blaise1030/CMS/commit/a79afdd))
- **desktop:** Keep review pages clear of the traffic lights ([5cd06ff](https://github.com/Blaise1030/CMS/commit/5cd06ff))
- **desktop:** Let review preview frames load their sites ([7535c61](https://github.com/Blaise1030/CMS/commit/7535c61))
- **desktop:** Review headers clear the traffic lights, no empty strip ([990a71b](https://github.com/Blaise1030/CMS/commit/990a71b))
- **desktop:** More room above the review headers under the traffic lights ([944c107](https://github.com/Blaise1030/CMS/commit/944c107))
- **desktop:** Build the sidecar before tauri dev starts the app ([8a88675](https://github.com/Blaise1030/CMS/commit/8a88675))
- **desktop:** Centre the review headers' first row on the traffic lights ([8fa5638](https://github.com/Blaise1030/CMS/commit/8fa5638))

## v0.1.9

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.8...v0.1.9)

### Features

- Give a change a description that becomes its GitHub description ([693007d](https://github.com/Blaise1030/CMS/commit/693007d))

### Fixes

- **astro:** Skip Vite's dev-only inline CSS and JSON-LD in the huge-inline check ([5e329e7](https://github.com/Blaise1030/CMS/commit/5e329e7))
- **preview:** Forward every root /@ Vite module to the dev server ([3a1ed4d](https://github.com/Blaise1030/CMS/commit/3a1ed4d))
- **chat:** Drop stale approvals and send the preview device with prompts ([61657dc](https://github.com/Blaise1030/CMS/commit/61657dc))

## v0.1.8

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.7...v0.1.8)

### Features

- **web:** Bring back the bear as orso's icon everywhere ([b598a97](https://github.com/Blaise1030/CMS/commit/b598a97))

## v0.1.7

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.5...v0.1.7)

### Features

- Talk about sharing and greenlights instead of pull requests in daemon messages ([852b1f1](https://github.com/Blaise1030/CMS/commit/852b1f1))
- **web:** Redesign the conflict screen around pages and versions ([ba451f6](https://github.com/Blaise1030/CMS/commit/ba451f6))

### Fixes

- **runtime:** Drive the writer's own Claude/Codex CLI through the pinned managed adapter ([098b64b](https://github.com/Blaise1030/CMS/commit/098b64b))
- **web:** Show chat approvals one at a time instead of stacking them ([d505854](https://github.com/Blaise1030/CMS/commit/d505854))
- **e2e:** Match share, chat steps and Open preview to current behaviour ([0c4430f](https://github.com/Blaise1030/CMS/commit/0c4430f))

## v0.1.6

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.5...v0.1.6)

### Features

- Talk about sharing and greenlights instead of pull requests in daemon messages ([852b1f1](https://github.com/Blaise1030/CMS/commit/852b1f1))
- **web:** Redesign the conflict screen around pages and versions ([ba451f6](https://github.com/Blaise1030/CMS/commit/ba451f6))

### Fixes

- **runtime:** Drive the writer's own Claude/Codex CLI through the pinned managed adapter ([098b64b](https://github.com/Blaise1030/CMS/commit/098b64b))
- **web:** Show chat approvals one at a time instead of stacking them ([d505854](https://github.com/Blaise1030/CMS/commit/d505854))

## v0.1.5

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.4...v0.1.5)

### Fixes

- **web:** Center toasts and improve dark-mode toast visibility

## v0.1.4

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.3...v0.1.4)

### Fixes

- **web:** Unblock the release build (`vue-tsc` types in Page details)

## v0.1.3

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.2...v0.1.3)

### Features

- **setup:** Managed agent runtimes with OpenCode default ([6eb59ed](https://github.com/Blaise1030/CMS/commit/6eb59ed))
- **onboarding:** Three-step setup wizard ([cfbdcba](https://github.com/Blaise1030/CMS/commit/cfbdcba))
- **settings:** Add global app settings module ([9771a1b](https://github.com/Blaise1030/CMS/commit/9771a1b))
- Model picker flyouts, command change switcher, and settings polish ([932c2fd](https://github.com/Blaise1030/CMS/commit/932c2fd))
- Dock preview flush, split chat attachment bubbles ([615b30d](https://github.com/Blaise1030/CMS/commit/615b30d))
- **appearance:** Hide assistant steps by default ([020d809](https://github.com/Blaise1030/CMS/commit/020d809))
- **skills:** Package parse, catalog, and agent index ([6c28cce](https://github.com/Blaise1030/CMS/commit/6c28cce))
- **skills:** HTTP list/install/save/uninstall and global path settings ([d2ef60b](https://github.com/Blaise1030/CMS/commit/d2ef60b))
- **skills:** Inject skills index into agent guide and cursor rule ([7071948](https://github.com/Blaise1030/CMS/commit/7071948))
- **skills:** Web API, Skills tab route, and store ([03cd258](https://github.com/Blaise1030/CMS/commit/03cd258))
- **skills:** Skills panel with sidebar and markdown editor ([9ada5e5](https://github.com/Blaise1030/CMS/commit/9ada5e5))
- **skills:** Install dialog and global skills path settings ([7de3492](https://github.com/Blaise1030/CMS/commit/7de3492))
- **skills:** Add setup-orso for non-template Astro sites ([490c407](https://github.com/Blaise1030/CMS/commit/490c407))
- **skills:** Redesign install dialog as a catalog browser ([e5e5df8](https://github.com/Blaise1030/CMS/commit/e5e5df8))
- **skills:** Make the skills sidebar resizable ([839312d](https://github.com/Blaise1030/CMS/commit/839312d))
- **skills:** Move name and description into an editor sidebar ([2f91a35](https://github.com/Blaise1030/CMS/commit/2f91a35))
- **skills:** Open a full editor from New skill ([ef8b959](https://github.com/Blaise1030/CMS/commit/ef8b959))
- **skills:** Full-height drag-and-drop import area ([341df66](https://github.com/Blaise1030/CMS/commit/341df66))
- **skills:** Author new skills in the outer markdown editor ([eca9e01](https://github.com/Blaise1030/CMS/commit/eca9e01))
- **orso-astro:** Normalize collections option and hasPreviewPath ([6b2a030](https://github.com/Blaise1030/CMS/commit/6b2a030))
- **orso-astro:** Virtual:orso/collections from orso({ collections }) ([b59ffc7](https://github.com/Blaise1030/CMS/commit/b59ffc7))
- **orso-astro:** PreviewPath op on POST /__orso ([8e5a2fd](https://github.com/Blaise1030/CMS/commit/8e5a2fd))
- **astro-marketing:** Collections via orso marketing preset ([7d55c59](https://github.com/Blaise1030/CMS/commit/7d55c59))
- **content:** Preview-path API via __orso ([fa0ea8a](https://github.com/Blaise1030/CMS/commit/fa0ea8a))
- **content:** Open in preview from collection previewPath ([4d3ce16](https://github.com/Blaise1030/CMS/commit/4d3ce16))
- **orso-astro:** Add per-page preview check rules ([644068c](https://github.com/Blaise1030/CMS/commit/644068c))
- **orso-astro:** Audit dist and format CI check report ([833cdc3](https://github.com/Blaise1030/CMS/commit/833cdc3))
- **orso-astro:** Run preview checks on astro build ([2c865a7](https://github.com/Blaise1030/CMS/commit/2c865a7))
- **orso-astro:** Add in-page preview checks panel ([63f4ec9](https://github.com/Blaise1030/CMS/commit/63f4ec9))
- **preview-checks:** Fix this button sends finding to agent ([84b879a](https://github.com/Blaise1030/CMS/commit/84b879a))
- **preview-checks:** Vue + shadcn-style injected checks panel ([4bd8d86](https://github.com/Blaise1030/CMS/commit/4bd8d86))
- **preview-checks:** Show page SEO snapshot as Page details ([018d15d](https://github.com/Blaise1030/CMS/commit/018d15d))
- Page details sidebar and agent-drafted checkpoint subjects ([fdbbc76](https://github.com/Blaise1030/CMS/commit/fdbbc76))

### Fixes

- **onboarding:** Make Back navigate steps and hide the dead step-one control ([3650a2a](https://github.com/Blaise1030/CMS/commit/3650a2a))
- **setup:** Finish downloads in a background task and refresh readiness ([a86495f](https://github.com/Blaise1030/CMS/commit/a86495f))
- **skills:** Validate save fields and allow project-less global mutations ([18bba78](https://github.com/Blaise1030/CMS/commit/18bba78))
- **skills:** Surface load errors, truthful reload, and uninstall resume ([8d02843](https://github.com/Blaise1030/CMS/commit/8d02843))
- **skills:** Reachable install gating, dialog errors, and settings polish ([9c22509](https://github.com/Blaise1030/CMS/commit/9c22509))
- **skills:** Branch switching, save validation, and global polish ([ef8fcad](https://github.com/Blaise1030/CMS/commit/ef8fcad))
- **skills:** Keep sidebar beside the editor and fix build types ([c276188](https://github.com/Blaise1030/CMS/commit/c276188))
- **skills:** Clean up install dialog layout ([8b7c6c7](https://github.com/Blaise1030/CMS/commit/8b7c6c7))
- **skills:** Border catalog rows and use a scope switch ([cbfe77f](https://github.com/Blaise1030/CMS/commit/cbfe77f))
- **skills:** Taller install dialog without the close cross ([e1e5ea1](https://github.com/Blaise1030/CMS/commit/e1e5ea1))
- **skills:** Style install view tabs as secondary buttons ([9bdfa48](https://github.com/Blaise1030/CMS/commit/9bdfa48))
- **skills:** Remove catalog item borders and indent section label ([9abd1b7](https://github.com/Blaise1030/CMS/commit/9abd1b7))
- **skills:** Tighten install dialog spacing ([caba76b](https://github.com/Blaise1030/CMS/commit/caba76b))
- **skills:** Use ghost styling for the unselected install tab ([369c58b](https://github.com/Blaise1030/CMS/commit/369c58b))
- **skills:** Give the install dialog more height ([db4ed57](https://github.com/Blaise1030/CMS/commit/db4ed57))
- **skills:** Fully round the install tabs ([bd21c4b](https://github.com/Blaise1030/CMS/commit/bd21c4b))
- **skills:** Show installed skills as one list ([24cd2bf](https://github.com/Blaise1030/CMS/commit/24cd2bf))
- **skills:** Move the install action into the sidebar ([2699467](https://github.com/Blaise1030/CMS/commit/2699467))
- **skills:** Label the sidebar action Install skills ([d1b5bff](https://github.com/Blaise1030/CMS/commit/d1b5bff))
- **skills:** Use a textarea for the skill description ([6a39e30](https://github.com/Blaise1030/CMS/commit/6a39e30))
- **skills:** Pin install action to the sidebar footer ([1499e4e](https://github.com/Blaise1030/CMS/commit/1499e4e))
- **skills:** Show installed state as a badge ([12d79b2](https://github.com/Blaise1030/CMS/commit/12d79b2))
- **skills:** Pin the install scope control to the dialog footer ([eeac071](https://github.com/Blaise1030/CMS/commit/eeac071))
- **skills:** Keep Import to the file uploader only ([0e69a80](https://github.com/Blaise1030/CMS/commit/0e69a80))
- **skills:** Use the content module raised selection style ([9c7bb2b](https://github.com/Blaise1030/CMS/commit/9c7bb2b))
- **ui:** Match sidebar selection shadow gradient to checkpoint cards ([adec997](https://github.com/Blaise1030/CMS/commit/adec997))
- **shell:** Let the workspace take the chat column when chat is off ([6b1e6e0](https://github.com/Blaise1030/CMS/commit/6b1e6e0))
- **workspace:** Reserve floating chat space only when chat is shown ([eb8dc30](https://github.com/Blaise1030/CMS/commit/eb8dc30))
- **skills:** Fade the bottom of the skill editor scroll area ([2a687f1](https://github.com/Blaise1030/CMS/commit/2a687f1))
- **content:** Fade the bottom of the entry editor scroll area ([edfe896](https://github.com/Blaise1030/CMS/commit/edfe896))
- **editor:** Support task lists in the rich markdown view ([fd2aede](https://github.com/Blaise1030/CMS/commit/fd2aede))
- **orso-astro:** Pin previewPath ctx slug to entry id ([87bffe4](https://github.com/Blaise1030/CMS/commit/87bffe4))
- **orso-astro:** Resolve dist assets and html href aliases in link audit ([8ef70c2](https://github.com/Blaise1030/CMS/commit/8ef70c2))
- **preview:** Navigate the mounted iframe from Open in preview ([180c2e7](https://github.com/Blaise1030/CMS/commit/180c2e7))
- **preview-checks:** Skip external href schemes in broken-link audit ([d38f0e6](https://github.com/Blaise1030/CMS/commit/d38f0e6))
- **preview-checks:** Remount panel and default to orso dark chrome ([1c8b2e5](https://github.com/Blaise1030/CMS/commit/1c8b2e5))
- **preview-checks:** Clearer trigger label ([aefa2db](https://github.com/Blaise1030/CMS/commit/aefa2db))
- **preview-checks:** Isolate panel CSS in Shadow DOM and add severity icons ([dff2b29](https://github.com/Blaise1030/CMS/commit/dff2b29))

## v0.1.2

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.1...v0.1.2)

### Features

- **settings:** Restore app settings and floating/bottom agent panel layout

### Fixes

- **desktop:** Quit when the main window closes so the daemon stops with the app
- **setup:** Persist onboarding dismiss across relaunches and skip finished steps

## v0.1.1

[compare changes](https://github.com/Blaise1030/CMS/compare/v0.1.0...v0.1.1)

### Features

- **setup:** Managed agent runtimes with OpenCode default ([bf03245](https://github.com/Blaise1030/CMS/commit/bf03245))
- **onboarding:** Three-step setup wizard ([3512994](https://github.com/Blaise1030/CMS/commit/3512994))

### Fixes

- **runtime:** Clear clippy blockers for onboarding merge ([b7c2a0c](https://github.com/Blaise1030/CMS/commit/b7c2a0c))

## v0.1.0

- First public macOS desktop build.
- Unsigned build: use Gatekeeper **Open Anyway** the first time you launch the app.
- Astro marketing studio basics—edit content, preview your site, and chat with the assistant.

### Features

- Add daemon foundation ([0d534c4](https://github.com/Blaise1030/CMS/commit/0d534c4))
- Add project scaffolding ([2861dc6](https://github.com/Blaise1030/CMS/commit/2861dc6))
- Add checkpoints and file browsing ([a85193b](https://github.com/Blaise1030/CMS/commit/a85193b))
- Add ACP agent bridge ([8cb3160](https://github.com/Blaise1030/CMS/commit/8cb3160))
- Add preview proxy and devserver supervision ([8d58a6a](https://github.com/Blaise1030/CMS/commit/8d58a6a))
- Add web app shell and daemon client ([2ffd432](https://github.com/Blaise1030/CMS/commit/2ffd432))
- Add builder workflow UI ([8e9bd05](https://github.com/Blaise1030/CMS/commit/8e9bd05))
- Add PWA packaging and embedded hosting ([499d474](https://github.com/Blaise1030/CMS/commit/499d474))
- GrapesJS-style shell, AI Elements chat, Astro HMR proxy ([ed2c7eb](https://github.com/Blaise1030/CMS/commit/ed2c7eb))
- Editor UI refresh, preview browser shell, markdown chat, checkpoint authors ([a629374](https://github.com/Blaise1030/CMS/commit/a629374))
- GITHUB_ERR error code ([02ff276](https://github.com/Blaise1030/CMS/commit/02ff276))
- GitHub config and --github-client-id ([25200b8](https://github.com/Blaise1030/CMS/commit/25200b8))
- Per-repo git identity instead of a forced Workbench author ([b8dfa4b](https://github.com/Blaise1030/CMS/commit/b8dfa4b))
- GitHub device-flow sign-in, session storage and repo listing ([5adb7ac](https://github.com/Blaise1030/CMS/commit/5adb7ac))
- Projects can be cloned from a git URL and remember their GitHub repo ([a6743cc](https://github.com/Blaise1030/CMS/commit/a6743cc))
- GitHub sign-in endpoints and Open from GitHub (clone) ([7eb51fb](https://github.com/Blaise1030/CMS/commit/7eb51fb))
- **web:** GitHub API client and sign-in store ([51feb24](https://github.com/Blaise1030/CMS/commit/51feb24))
- **web:** Sign in with GitHub in the header ([09e3b96](https://github.com/Blaise1030/CMS/commit/09e3b96))
- **web:** Open from GitHub ([e2311ff](https://github.com/Blaise1030/CMS/commit/e2311ff))
- Sign in through the local GitHub CLI login ([d44a349](https://github.com/Blaise1030/CMS/commit/d44a349))
- **web:** Show the GitHub CLI account and hide sign-in without a client id ([d6530cb](https://github.com/Blaise1030/CMS/commit/d6530cb))
- **web:** Route projects through vue-router ([958a859](https://github.com/Blaise1030/CMS/commit/958a859))
- --ui-url so the dev ready link opens the Vite HMR app ([6ff9659](https://github.com/Blaise1030/CMS/commit/6ff9659))
- **web:** Pick an element in the preview and reference it in chat ([c0dbe3b](https://github.com/Blaise1030/CMS/commit/c0dbe3b))
- Start a change from latest main ([186e2ae](https://github.com/Blaise1030/CMS/commit/186e2ae))
- **changes:** List open changes and switch between them ([627aa69](https://github.com/Blaise1030/CMS/commit/627aa69))
- Guard edits on main for GitHub projects ([f65a4c2](https://github.com/Blaise1030/CMS/commit/f65a4c2))
- **changes:** Share preview pushes branch and opens draft PR ([1940465](https://github.com/Blaise1030/CMS/commit/1940465))
- **web:** Render checkpoint diffs with @pierre/diffs and a changed-files tree ([3793344](https://github.com/Blaise1030/CMS/commit/3793344))
- **web:** Viewport size selector in the preview toolbar ([896313c](https://github.com/Blaise1030/CMS/commit/896313c))
- **web:** Render checkpoint diffs with @pierre/diffs and a changed-files tree ([b1d3fe3](https://github.com/Blaise1030/CMS/commit/b1d3fe3))
- **web:** Viewport size selector in the preview toolbar ([f85a356](https://github.com/Blaise1030/CMS/commit/f85a356))
- **web:** Route-based workspace tabs, branch picker and CodeMirror file viewer ([f3250b0](https://github.com/Blaise1030/CMS/commit/f3250b0))
- **changes:** PR state, checks and preview URL via GET /api/changes/{branch}/status ([37a628f](https://github.com/Blaise1030/CMS/commit/37a628f))
- **web:** PR status pill and deployed preview link in the preview browser bar ([c0ca247](https://github.com/Blaise1030/CMS/commit/c0ca247))
- **template:** Deploy PR previews and publish their URL as a GitHub deployment ([eaae5e7](https://github.com/Blaise1030/CMS/commit/eaae5e7))
- **changes:** Clean up a merged change (POST /api/changes/{branch}/cleanup) ([47b5727](https://github.com/Blaise1030/CMS/commit/47b5727))
- **web:** Clean up a merged change from the preview bar ([d601c7c](https://github.com/Blaise1030/CMS/commit/d601c7c))
- **changes:** Mark a change's draft PR ready for review via GraphQL ([32e220e](https://github.com/Blaise1030/CMS/commit/32e220e))
- **changes:** Report unprotected main on share, persist hint dismissal per project ([046524c](https://github.com/Blaise1030/CMS/commit/046524c))
- **web:** Ready for review button and Open on GitHub link in the preview bar ([e1864a2](https://github.com/Blaise1030/CMS/commit/e1864a2))
- **changes:** Get latest merges main into every open change ([1763d14](https://github.com/Blaise1030/CMS/commit/1763d14))
- **web:** Branch protection hint after Share preview, with docs ([5252805](https://github.com/Blaise1030/CMS/commit/5252805))
- **web:** Get latest button in the editor menubar ([2bb7a44](https://github.com/Blaise1030/CMS/commit/2bb7a44))
- **terminal:** Provider registry with per-launch turn-end hooks ([1e2a7f2](https://github.com/Blaise1030/CMS/commit/1e2a7f2))
- **terminal:** Hook turn-end subcommand ([d40e9e5](https://github.com/Blaise1030/CMS/commit/d40e9e5))
- **terminal:** Xterm terminal panel replaces chat ([1e76640](https://github.com/Blaise1030/CMS/commit/1e76640))
- **terminal:** PTY manager with replay and process-group kill ([fe519ff](https://github.com/Blaise1030/CMS/commit/fe519ff))
- **terminal:** Terminal routes, websocket bridge and hook checkpoints ([3e5a95f](https://github.com/Blaise1030/CMS/commit/3e5a95f))
- **changes:** Prepare safe conflict resolutions ([dfc76ec](https://github.com/Blaise1030/CMS/commit/dfc76ec))
- **web:** Resolve change conflicts by file ([d1e61d7](https://github.com/Blaise1030/CMS/commit/d1e61d7))
- Add blog and help template pages ([2f4ebf7](https://github.com/Blaise1030/CMS/commit/2f4ebf7))
- **preview:** Compare and highlight conflict versions ([6cff5bb](https://github.com/Blaise1030/CMS/commit/6cff5bb))
- Browse template content ([1ee3cab](https://github.com/Blaise1030/CMS/commit/1ee3cab))
- **conflicts:** Handle deletions and missing preview pages ([b14db35](https://github.com/Blaise1030/CMS/commit/b14db35))
- Share template schemas with content helper ([6318d9f](https://github.com/Blaise1030/CMS/commit/6318d9f))
- Checkpoint selected content paths ([c34f2b1](https://github.com/Blaise1030/CMS/commit/c34f2b1))
- Safely save structured content ([99ff0ed](https://github.com/Blaise1030/CMS/commit/99ff0ed))
- Edit content schema fields ([c18fd49](https://github.com/Blaise1030/CMS/commit/c18fd49))
- Rename and delete content entries ([ec1d2e6](https://github.com/Blaise1030/CMS/commit/ec1d2e6))
- Author markdown content ([17e538c](https://github.com/Blaise1030/CMS/commit/17e538c))
- Attach images to content saves ([3501e5c](https://github.com/Blaise1030/CMS/commit/3501e5c))
- **git:** Per-file log and file-at-commit ([1e5396c](https://github.com/Blaise1030/CMS/commit/1e5396c))
- **http:** Content history endpoints ([19ecb20](https://github.com/Blaise1030/CMS/commit/19ecb20))
- **web:** Content history api and store ([e5242b1](https://github.com/Blaise1030/CMS/commit/e5242b1))
- **web:** Versions list and version diff components ([d0337f4](https://github.com/Blaise1030/CMS/commit/d0337f4))
- **content:** Per-entry history tab with diff and restore ([5780efd](https://github.com/Blaise1030/CMS/commit/5780efd))
- **design:** DESIGN.md design module ([895317e](https://github.com/Blaise1030/CMS/commit/895317e))
- **terminal:** Drag images into the agent tab ([439619e](https://github.com/Blaise1030/CMS/commit/439619e))
- **preview:** Scale desktop viewport to fit instead of reflowing ([eaa36a9](https://github.com/Blaise1030/CMS/commit/eaa36a9))
- Report agent activity and add screenshot dependency ([a94abb9](https://github.com/Blaise1030/CMS/commit/a94abb9))
- **providers:** Headless launch spec for agent sync ([664a262](https://github.com/Blaise1030/CMS/commit/664a262))
- **changes:** Auto-resolve result parsing and verification ([96b40e3](https://github.com/Blaise1030/CMS/commit/96b40e3))
- **changes:** Headless agent auto-resolve jobs ([ee480ad](https://github.com/Blaise1030/CMS/commit/ee480ad))
- **http:** Auto-resolve endpoints ([1eec770](https://github.com/Blaise1030/CMS/commit/1eec770))
- **web:** Auto-resolve api, event and store ([c31acb7](https://github.com/Blaise1030/CMS/commit/c31acb7))
- **web:** Sync dialog for agent auto-resolve ([5f5fd77](https://github.com/Blaise1030/CMS/commit/5f5fd77))
- **web:** Sync with live site button calls the daemon ([9a919b2](https://github.com/Blaise1030/CMS/commit/9a919b2))
- **desktop:** Scaffold Tauri shell with daemon sidecar staging ([8ed563e](https://github.com/Blaise1030/CMS/commit/8ed563e))
- **desktop:** Supervise daemon sidecar with health check and single instance ([1c85a1f](https://github.com/Blaise1030/CMS/commit/1c85a1f))
- **desktop:** Splash, error screen, watchdog recovery and log bundle ([9f461ef](https://github.com/Blaise1030/CMS/commit/9f461ef))
- First-run setup check for git, gh and agent CLIs ([ba0f8ac](https://github.com/Blaise1030/CMS/commit/ba0f8ac))
- **desktop:** Signed macOS release with deferred auto-update ([cd34995](https://github.com/Blaise1030/CMS/commit/cd34995))
- **desktop:** Overlay title bar with drag region ([c0e45f2](https://github.com/Blaise1030/CMS/commit/c0e45f2))
- **desktop:** Tauri dev loop with web HMR ([85fb730](https://github.com/Blaise1030/CMS/commit/85fb730))
- **providers:** Resume sessions in headless mode ([01deb9b](https://github.com/Blaise1030/CMS/commit/01deb9b))
- **chat:** UI message chunks and Cursor translator ([be54c75](https://github.com/Blaise1030/CMS/commit/be54c75))
- **chat:** Codex translator ([e3656ce](https://github.com/Blaise1030/CMS/commit/e3656ce))
- **chat:** Claude translator ([af47aa8](https://github.com/Blaise1030/CMS/commit/af47aa8))
- **chat:** Transcript store ([2b293e7](https://github.com/Blaise1030/CMS/commit/2b293e7))
- **chat:** ChatManager runs headless turns ([c9496c5](https://github.com/Blaise1030/CMS/commit/c9496c5))
- **chat:** HTTP routes for the chat panel ([dc78221](https://github.com/Blaise1030/CMS/commit/dc78221))
- **web:** Chat API client and store ([1586882](https://github.com/Blaise1030/CMS/commit/1586882))
- **web:** Render chat message parts ([36213db](https://github.com/Blaise1030/CMS/commit/36213db))
- **web:** Chat panel ([8ecec34](https://github.com/Blaise1030/CMS/commit/8ecec34))
- **web:** Chat and Terminal tabs share the agent conversation ([5778e60](https://github.com/Blaise1030/CMS/commit/5778e60))
- **web:** Show picked elements as compact tags in the chat ([5546e86](https://github.com/Blaise1030/CMS/commit/5546e86))
- **web:** Show an Agent is working indicator above the chat input ([6b3ec20](https://github.com/Blaise1030/CMS/commit/6b3ec20))
- **web:** Remove the Terminal tab ([5fe04b3](https://github.com/Blaise1030/CMS/commit/5fe04b3))
- **ctl:** Hook-token endpoints for preview and change status ([135f8a5](https://github.com/Blaise1030/CMS/commit/135f8a5))
- **ctl:** Workbench ctl client for agents ([2498724](https://github.com/Blaise1030/CMS/commit/2498724))
- **agents:** Workbench guide layer with ctl checks for every guided agent ([ce1b8a7](https://github.com/Blaise1030/CMS/commit/ce1b8a7))
- **chat:** Opencode provider, model listing and a searchable agent picker ([b70f00a](https://github.com/Blaise1030/CMS/commit/b70f00a))
- **desktop:** Mark the window chrome when the window goes full screen ([89fd70f](https://github.com/Blaise1030/CMS/commit/89fd70f))
- **web:** Geist type, quieter surfaces and one grid-loader spinner ([ba0f7c4](https://github.com/Blaise1030/CMS/commit/ba0f7c4))
- Rebrand Workbench to orso ([80ab024](https://github.com/Blaise1030/CMS/commit/80ab024))
- **settings:** Load and validate orso.json ([cc99608](https://github.com/Blaise1030/CMS/commit/cc99608))
- **settings:** Configured install and dependency fingerprint ([8ce55e9](https://github.com/Blaise1030/CMS/commit/8ce55e9))
- **settings:** Launch the configured dev command ([759b977](https://github.com/Blaise1030/CMS/commit/759b977))
- **settings:** Read and save orso.json over HTTP ([6db7b82](https://github.com/Blaise1030/CMS/commit/6db7b82))
- **settings:** Resolve content under the configured root ([c32db36](https://github.com/Blaise1030/CMS/commit/c32db36))
- **web:** Project settings tab ([1d16a2c](https://github.com/Blaise1030/CMS/commit/1d16a2c))
- **web:** Show the orso logo on the splash and welcome screens ([6ee15a6](https://github.com/Blaise1030/CMS/commit/6ee15a6))
- **chat:** Collapse each run of agent steps into one expandable row ([5441e8e](https://github.com/Blaise1030/CMS/commit/5441e8e))
- **astro:** Add orso-astro package and orsoGlob ([39d72fb](https://github.com/Blaise1030/CMS/commit/39d72fb))
- **astro:** Generate content manifest from content.config ([e5aaceb](https://github.com/Blaise1030/CMS/commit/e5aaceb))
- **astro:** Move source-preserving content patching into package ([1ec086d](https://github.com/Blaise1030/CMS/commit/1ec086d))
- **astro:** Add dev-only content endpoint ([3933bb6](https://github.com/Blaise1030/CMS/commit/3933bb6))
- **template:** Use orsoAstro integration for content config ([a3e47d2](https://github.com/Blaise1030/CMS/commit/a3e47d2))
- **scaffold:** Copy orso-astro package into projects ([3d4e6a3](https://github.com/Blaise1030/CMS/commit/3d4e6a3))
- **content:** Read collection catalog from integration manifest ([3591c8d](https://github.com/Blaise1030/CMS/commit/3591c8d))
- **web:** Watch integration config and package changes ([842e0a1](https://github.com/Blaise1030/CMS/commit/842e0a1))
- **devserver:** Inject content endpoint token ([f563dfd](https://github.com/Blaise1030/CMS/commit/f563dfd))
- **content:** Call integration save endpoint ([c1de7bf](https://github.com/Blaise1030/CMS/commit/c1de7bf))
- **content:** Save through orsoAstro endpoint ([10dff2a](https://github.com/Blaise1030/CMS/commit/10dff2a))
- **web:** Refresh content when preview becomes ready ([86d7c54](https://github.com/Blaise1030/CMS/commit/86d7c54))
- **web:** Explain an empty Content panel ([777151a](https://github.com/Blaise1030/CMS/commit/777151a))
- Replace the bear logo with Lucide's paw-print ([780ddbf](https://github.com/Blaise1030/CMS/commit/780ddbf))
- **web:** Give the paw-print its cast-silver finish ([9344471](https://github.com/Blaise1030/CMS/commit/9344471))
- **daemon:** Expose each repository's last push time ([22ccd4b](https://github.com/Blaise1030/CMS/commit/22ccd4b))
- **web:** Format repository push times relatively ([cae8440](https://github.com/Blaise1030/CMS/commit/cae8440))
- **web:** Browse and open repositories on the main page ([ebcd6f7](https://github.com/Blaise1030/CMS/commit/ebcd6f7))
- **web:** Add the template gallery card ([b93294a](https://github.com/Blaise1030/CMS/commit/b93294a))
- **web:** Describe the template card ([3779ef9](https://github.com/Blaise1030/CMS/commit/3779ef9))
- **web:** Lay the main page out as open, template, recent ([26f7894](https://github.com/Blaise1030/CMS/commit/26f7894))
- **web:** Lead with recent projects, capped at five ([edd7136](https://github.com/Blaise1030/CMS/commit/edd7136))
- **web:** Add Open actions to recent rows and cap the repository list ([74246f2](https://github.com/Blaise1030/CMS/commit/74246f2))
- **web:** Drop the page mark, narrow the column, tighten sections ([f26b692](https://github.com/Blaise1030/CMS/commit/f26b692))
- **agent:** Block git checkout unless app switches drafts ([7af25c7](https://github.com/Blaise1030/CMS/commit/7af25c7))
- **preview:** Plain toasts when a draft needs tool updates ([92fdc1d](https://github.com/Blaise1030/CMS/commit/92fdc1d))
- **changes:** Publish merges the change PR on GitHub ([3b2c505](https://github.com/Blaise1030/CMS/commit/3b2c505))
- **changes:** Publish control for anyone-publishes teams ([87b4bc8](https://github.com/Blaise1030/CMS/commit/87b4bc8))
- **projects:** Opening toast and invite checklist for teammates ([6f1ef74](https://github.com/Blaise1030/CMS/commit/6f1ef74))
- **chat:** Port ACP client and fake agent ([39b5cde](https://github.com/Blaise1030/CMS/commit/39b5cde))
- **chat:** Tabsh-shaped ACP sessions per chat id ([521c083](https://github.com/Blaise1030/CMS/commit/521c083))
- **chat:** ACP HTTP routes and SSE stream ([842c9aa](https://github.com/Blaise1030/CMS/commit/842c9aa))
- **chat:** ACP provider commands and checkpoint chunks ([44150bc](https://github.com/Blaise1030/CMS/commit/44150bc))
- **chat:** Per-chat message queue and permission prompts ([da7de2e](https://github.com/Blaise1030/CMS/commit/da7de2e))
- **chat:** Sync chat records ([f424b23](https://github.com/Blaise1030/CMS/commit/f424b23))
- **chat:** Sync_status chunk ([de247dd](https://github.com/Blaise1030/CMS/commit/de247dd))
- **changes:** Start a sync chat in a merge worktree ([cac9ef1](https://github.com/Blaise1030/CMS/commit/cac9ef1))
- **changes:** Verify a sync chat after every turn ([7bbfade](https://github.com/Blaise1030/CMS/commit/7bbfade))
- **changes:** Build and land a verified sync ([1f21be0](https://github.com/Blaise1030/CMS/commit/1f21be0))
- **changes:** End, delete, and expire sync chats ([c75fa90](https://github.com/Blaise1030/CMS/commit/c75fa90))
- **changes:** Recover sync chats after a restart ([3cdbbec](https://github.com/Blaise1030/CMS/commit/3cdbbec))
- **web:** Start and follow sync chats ([33c6f06](https://github.com/Blaise1030/CMS/commit/33c6f06))
- **web:** Render sync chats in the sidebar ([07fcd19](https://github.com/Blaise1030/CMS/commit/07fcd19))
- Sync chats replace the combine dialog ([a03635a](https://github.com/Blaise1030/CMS/commit/a03635a))
- **web:** Badge the sync phase and alert on the outcome ([95085c7](https://github.com/Blaise1030/CMS/commit/95085c7))
- **content:** Entry list helpers ([975f793](https://github.com/Blaise1030/CMS/commit/975f793))
- **content:** Entry list view ([dd1dfcb](https://github.com/Blaise1030/CMS/commit/dd1dfcb))
- **content:** Drill down from collections to entries ([0315130](https://github.com/Blaise1030/CMS/commit/0315130))
- **content:** Sentence-case content names ([4ff6c20](https://github.com/Blaise1030/CMS/commit/4ff6c20))
- **content:** Create an entry straight into the editor ([cca404f](https://github.com/Blaise1030/CMS/commit/cca404f))
- **content:** Label and filter the collection list; icons in search fields ([e9ecab8](https://github.com/Blaise1030/CMS/commit/e9ecab8))
- **content:** Show the entry's slug with its fields ([a321380](https://github.com/Blaise1030/CMS/commit/a321380))
- **content:** Call the entry's title its display title ([ed87b83](https://github.com/Blaise1030/CMS/commit/ed87b83))
- **content:** Mark the slug field required ([45174f2](https://github.com/Blaise1030/CMS/commit/45174f2))
- **content:** Narrower collection sidebar without row create buttons ([a609088](https://github.com/Blaise1030/CMS/commit/a609088))
- **content:** Create entries as an unsaved draft form ([1d43f45](https://github.com/Blaise1030/CMS/commit/1d43f45))
- **content:** Always show entry actions and drop kind labels ([630b521](https://github.com/Blaise1030/CMS/commit/630b521))
- **content:** Remove entry rename from the editor ([09df0a6](https://github.com/Blaise1030/CMS/commit/09df0a6))
- **changes:** Use status icons in the pull request menu ([c3356b2](https://github.com/Blaise1030/CMS/commit/c3356b2))
- **content:** Inline slug rename in the fields sidebar ([63fee86](https://github.com/Blaise1030/CMS/commit/63fee86))
- **changes:** Wait for the deploy before claiming a change is live ([e074b03](https://github.com/Blaise1030/CMS/commit/e074b03))
- **skills:** Add setup-orso for non-template Astro sites ([c5ddab8](https://github.com/Blaise1030/CMS/commit/c5ddab8))

### Fixes

- Harden daemon auth and error envelope ([c232617](https://github.com/Blaise1030/CMS/commit/c232617))
- Harden project delete and registry quarantine ([ec2fdda](https://github.com/Blaise1030/CMS/commit/ec2fdda))
- Harden file sandbox against nested VCS dirs and TOCTOU races ([f36a001](https://github.com/Blaise1030/CMS/commit/f36a001))
- Harden ACP turn lifecycle and checkpoint settle ([a8f9618](https://github.com/Blaise1030/CMS/commit/a8f9618))
- Harden devserver create and port persistence ([59e4e3b](https://github.com/Blaise1030/CMS/commit/59e4e3b))
- Accept null turnId on chat.error events ([d91e69d](https://github.com/Blaise1030/CMS/commit/d91e69d))
- Resync modules on event lag and dead sessions ([3459f99](https://github.com/Blaise1030/CMS/commit/3459f99))
- Precache app shell only, exclude shiki packs ([acb81ba](https://github.com/Blaise1030/CMS/commit/acb81ba))
- Share PWA shell-selection helpers ([5e87a44](https://github.com/Blaise1030/CMS/commit/5e87a44))
- Bound fs watch queue and defer perf targets ([aa231f3](https://github.com/Blaise1030/CMS/commit/aa231f3))
- Add CF Pages deploy to template, fail-closed shell auth allowlist, explain cross-site preview ([7c9bdc4](https://github.com/Blaise1030/CMS/commit/7c9bdc4))
- Identity check needs name and email; serialize identity writes ([d3a0196](https://github.com/Blaise1030/CMS/commit/d3a0196))
- Harden GitHub session storage, sign-out race and git auth env ([eaa1ea4](https://github.com/Blaise1030/CMS/commit/eaa1ea4))
- Bound and isolate git clone; skip npm for non-Node repos ([9f25a9b](https://github.com/Blaise1030/CMS/commit/9f25a9b))
- Finish project start-up even if the client disconnects ([5a955ea](https://github.com/Blaise1030/CMS/commit/5a955ea))
- Move clone endpoint to /api/github/clone; harden sign-in edges ([01cc238](https://github.com/Blaise1030/CMS/commit/01cc238))
- Expiry sign-out only clears the rejected session ([506c2a7](https://github.com/Blaise1030/CMS/commit/506c2a7))
- **web:** Ignore stale GitHub sign-in flows ([623134c](https://github.com/Blaise1030/CMS/commit/623134c))
- **web:** GitHub UI review fixes ([a88eae0](https://github.com/Blaise1030/CMS/commit/a88eae0))
- **web:** Load vue-sonner styles so toasts render as toasts ([1992b97](https://github.com/Blaise1030/CMS/commit/1992b97))
- A transient gh failure is not a logout; serialize identity updates ([aa578b2](https://github.com/Blaise1030/CMS/commit/aa578b2))
- **web:** Re-check GitHub status when opening the dialog signed out; docs on PATH ([9797d91](https://github.com/Blaise1030/CMS/commit/9797d91))
- **e2e:** Run workbench binary directly for stable daemon ([fbbbd31](https://github.com/Blaise1030/CMS/commit/fbbbd31))
- **changes:** Address Slice 1 review findings ([2426f46](https://github.com/Blaise1030/CMS/commit/2426f46))
- **web:** Keep Changes menu open on failed switch ([04d72cc](https://github.com/Blaise1030/CMS/commit/04d72cc))
- **changes:** Start a change in local-only projects ([9c3c1fe](https://github.com/Blaise1030/CMS/commit/9c3c1fe))
- **changes:** Best-effort, paginated, concurrent PR status lookups; http-only preview URLs ([2b0127e](https://github.com/Blaise1030/CMS/commit/2b0127e))
- **web:** Single PR-status poll timer, stop on leave/switch, http-only preview link ([8402b6c](https://github.com/Blaise1030/CMS/commit/8402b6c))
- **template:** Preview deploys build the PR head SHA and sanitise the branch name ([a51465d](https://github.com/Blaise1030/CMS/commit/a51465d))
- **changes:** Only clean up what the merged PR merged ([2036d11](https://github.com/Blaise1030/CMS/commit/2036d11))
- **changes:** Ready-for-review only for this project's changes; accurate mutation errors ([a58db57](https://github.com/Blaise1030/CMS/commit/a58db57))
- **web:** Trust the ready-for-review result; prompt sign-in on an expired session ([19123c8](https://github.com/Blaise1030/CMS/commit/19123c8))
- **changes:** Make get latest atomic, authenticated and guarded ([edff288](https://github.com/Blaise1030/CMS/commit/edff288))
- **web:** Stop PR polling during cleanup; warn when main wasn't updated ([9b49144](https://github.com/Blaise1030/CMS/commit/9b49144))
- **web:** Get latest names conflicts, refreshes the change list, waits for switch/create ([98b905b](https://github.com/Blaise1030/CMS/commit/98b905b))
- **changes:** Review fixes for the branch protection hint ([2b51321](https://github.com/Blaise1030/CMS/commit/2b51321))
- **terminal:** Validate cwd and tear down PTY after child exit ([259047c](https://github.com/Blaise1030/CMS/commit/259047c))
- **terminal:** Isolate session kill, OpenCode config, and end state ([edd29af](https://github.com/Blaise1030/CMS/commit/edd29af))
- **conflicts:** Validate results and isolate previews ([526dc27](https://github.com/Blaise1030/CMS/commit/526dc27))
- Preserve content selection during refresh ([2e54f0b](https://github.com/Blaise1030/CMS/commit/2e54f0b))
- **preview:** Wait for result page before finishing ([dbda0e3](https://github.com/Blaise1030/CMS/commit/dbda0e3))
- Refuse YAML patches that would discard comments ([c70176e](https://github.com/Blaise1030/CMS/commit/c70176e))
- Constrain scoped checkpoints and retain lock ownership ([50d9d0f](https://github.com/Blaise1030/CMS/commit/50d9d0f))
- Keep in-flight edits and resume conflicts on new change ([0e93cef](https://github.com/Blaise1030/CMS/commit/0e93cef))
- Block rename and delete while a draft is unsaved ([3ff6166](https://github.com/Blaise1030/CMS/commit/3ff6166))
- Keep drafts on their branch, create entries, show saved images ([a1e8213](https://github.com/Blaise1030/CMS/commit/a1e8213))
- Retarget resumed drafts and keep written image links ([7b97480](https://github.com/Blaise1030/CMS/commit/7b97480))
- Preserve list formatting and keep date-like strings in content patches ([ba40212](https://github.com/Blaise1030/CMS/commit/ba40212))
- Throttle content refreshes, validate references, add Discard ([e7c67cc](https://github.com/Blaise1030/CMS/commit/e7c67cc))
- **terminal:** Keep CLI output visible after exit and proxy terminal websocket in dev ([867b193](https://github.com/Blaise1030/CMS/commit/867b193))
- **web:** Wrap and describe version restore reason, focus ring on version rows ([02b74be](https://github.com/Blaise1030/CMS/commit/02b74be))
- **content:** Reload history only on real branch/hash change; keep JSON form first ([6d5f12d](https://github.com/Blaise1030/CMS/commit/6d5f12d))
- **content-history:** Clear stale selection, skip deletion commits, narrow path guard ([4c1b26a](https://github.com/Blaise1030/CMS/commit/4c1b26a))
- **content:** Version diff spans full editor width ([1074de4](https://github.com/Blaise1030/CMS/commit/1074de4))
- **terminal:** Let Cursor and Codex start on main and branch themselves ([af71c1c](https://github.com/Blaise1030/CMS/commit/af71c1c))
- **changes:** Narrow auto-resolve verification ([7ad9577](https://github.com/Blaise1030/CMS/commit/7ad9577))
- **web:** Reset sync answers per round, surface advanced errors ([b5d1d34](https://github.com/Blaise1030/CMS/commit/b5d1d34))
- **web:** Plain copy for unsynced drafts toast ([45fdb6e](https://github.com/Blaise1030/CMS/commit/45fdb6e))
- **sync:** Time out unanswered questions, authorise via job after session ends, fail fast on moved draft ([1660e34](https://github.com/Blaise1030/CMS/commit/1660e34))
- **sync:** Plain sync error sentences; retry after moved draft syncs again ([bf6b634](https://github.com/Blaise1030/CMS/commit/bf6b634))
- **desktop:** Use com.workbench.desktop bundle identifier ([366c8e4](https://github.com/Blaise1030/CMS/commit/366c8e4))
- Gate setup check before shell and scope desktop new-window policy ([aded55b](https://github.com/Blaise1030/CMS/commit/aded55b))
- **desktop:** Open daemon-origin new windows in a managed secondary window ([817907a](https://github.com/Blaise1030/CMS/commit/817907a))
- **devserver:** Stop restarting dev servers of packages without dependencies ([0f72ad8](https://github.com/Blaise1030/CMS/commit/0f72ad8))
- **desktop:** Scope window drag to the daemon origin ([185e2eb](https://github.com/Blaise1030/CMS/commit/185e2eb))
- **web:** Keep the home page drag strip off the scrolling content ([bfa0313](https://github.com/Blaise1030/CMS/commit/bfa0313))
- **ci:** Rustfmt, clippy, and GitGuardian false positive ([cbc1012](https://github.com/Blaise1030/CMS/commit/cbc1012))
- **ci:** Install template deps; stop GG false positives in log tests ([c42178a](https://github.com/Blaise1030/CMS/commit/c42178a))
- **ci:** Split token markers so GitGuardian ignores log tests ([06c03e1](https://github.com/Blaise1030/CMS/commit/06c03e1))
- **e2e:** Select fake provider with exact radio name ([2b57480](https://github.com/Blaise1030/CMS/commit/2b57480))
- **chat:** Cap Codex MCP output at 16 KB ([0f933a3](https://github.com/Blaise1030/CMS/commit/0f933a3))
- **chat:** Finish stopped turns only after the process group exits; stop chats on shutdown ([357f17f](https://github.com/Blaise1030/CMS/commit/357f17f))
- **chat:** Validate chat id on GET routes ([0566b2f](https://github.com/Blaise1030/CMS/commit/0566b2f))
- **web:** Do not render raw HTML from agent replies ([0881fbd](https://github.com/Blaise1030/CMS/commit/0881fbd))
- **web:** Reload reopened chats and queue sends while history loads ([8957790](https://github.com/Blaise1030/CMS/commit/8957790))
- **web:** Terminal offers Continue for the shared conversation ([e014749](https://github.com/Blaise1030/CMS/commit/e014749))
- **web:** Don't send while a chat turn runs; hold outbox requests until the chat is free ([b095a8e](https://github.com/Blaise1030/CMS/commit/b095a8e))
- **web:** Reload the chat when its turn ends elsewhere (Stop checkpoint, terminal marker) ([c1fd0c9](https://github.com/Blaise1030/CMS/commit/c1fd0c9))
- **chat:** End chat turns when shutdown starts so watched SSE streams don't block it ([df96464](https://github.com/Blaise1030/CMS/commit/df96464))
- **web:** Post only the new chat message, not the whole conversation ([cf68186](https://github.com/Blaise1030/CMS/commit/cf68186))
- **chat:** Forget a session id the CLI never confirmed so the next turn starts fresh ([32e7031](https://github.com/Blaise1030/CMS/commit/32e7031))
- **chat:** A top-level Codex error only explains a failed exit ([d41a947](https://github.com/Blaise1030/CMS/commit/d41a947))
- **web:** Stop the terminal from a blocked chat; disable terminal Start during a chat turn ([67e7e9c](https://github.com/Blaise1030/CMS/commit/67e7e9c))
- **chat:** Pad a prompt starting with '-' so CLIs don't parse it as a flag ([a870e78](https://github.com/Blaise1030/CMS/commit/a870e78))
- **web:** Follow new chat output and keep the last line clear of the working indicator ([a747e09](https://github.com/Blaise1030/CMS/commit/a747e09))
- **chat:** Tell expired logins to log in from the terminal ([1445d92](https://github.com/Blaise1030/CMS/commit/1445d92))
- **web:** Element picker tooltip points to the chat ([896ee60](https://github.com/Blaise1030/CMS/commit/896ee60))
- **chat:** Treat bash 3.2's exit 126 for a missing program as not installed ([38f8e8d](https://github.com/Blaise1030/CMS/commit/38f8e8d))
- **ctl:** Report the crash output; guide no longer calls turn edits unsaved ([c41c08e](https://github.com/Blaise1030/CMS/commit/c41c08e))
- **web:** Spot Shiki packs by content, not by the ambiguous chunk name ([36c2bd2](https://github.com/Blaise1030/CMS/commit/36c2bd2))
- **settings:** Key the content catalog cache on the site prefix ([447889d](https://github.com/Blaise1030/CMS/commit/447889d))
- **settings:** Restart a dev server parked on a bad orso.json once it is fixed ([b19d3a1](https://github.com/Blaise1030/CMS/commit/b19d3a1))
- **settings:** Open a cloned repo whose orso.json is invalid ([7fd8b5f](https://github.com/Blaise1030/CMS/commit/7fd8b5f))
- **settings:** Allow saving a repair over a broken orso.json ([544b92a](https://github.com/Blaise1030/CMS/commit/544b92a))
- **settings:** Keep empty unknown keys and hide the _file key in messages ([443a5b9](https://github.com/Blaise1030/CMS/commit/443a5b9))
- **settings:** Show starting after a save until the dev server reports ([be3a4a2](https://github.com/Blaise1030/CMS/commit/be3a4a2))
- **devserver:** Reinstall and retry a crashed dev server once its packages change ([23ae590](https://github.com/Blaise1030/CMS/commit/23ae590))
- **preview:** Open in new tab loads the site's dev server in the default browser ([1a75498](https://github.com/Blaise1030/CMS/commit/1a75498))
- **web:** Downscale the orso logo so the PWA precache fits its budget ([898163d](https://github.com/Blaise1030/CMS/commit/898163d))
- **astro:** Give isSupportedPattern a single two-argument signature ([f0d5dfa](https://github.com/Blaise1030/CMS/commit/f0d5dfa))
- **astro:** Preserve JSONC comments and JSON insertion formatting ([c01c31b](https://github.com/Blaise1030/CMS/commit/c01c31b))
- **astro:** Cover the streamed body cap and sanitize endpoint error logs ([729ee60](https://github.com/Blaise1030/CMS/commit/729ee60))
- **astro:** Run orso setup only for astro dev; serialize template tests ([721e93a](https://github.com/Blaise1030/CMS/commit/721e93a))
- **web:** Keep unsaved drafts while the preview is unavailable ([27ec873](https://github.com/Blaise1030/CMS/commit/27ec873))
- **web:** Refresh content when the preview stops being ready ([e989ef0](https://github.com/Blaise1030/CMS/commit/e989ef0))
- **web:** Keep supported collections listed while the preview is down ([a1476dc](https://github.com/Blaise1030/CMS/commit/a1476dc))
- **desktop:** Show only the loader on the splash screen ([39044bf](https://github.com/Blaise1030/CMS/commit/39044bf))
- **dev:** Stop a leftover orso daemon before desktop-dev starts ([bba43d1](https://github.com/Blaise1030/CMS/commit/bba43d1))
- **web:** Align the account avatar with the traffic lights ([e12f066](https://github.com/Blaise1030/CMS/commit/e12f066))
- **web:** No signed-out flash, separate load and clone errors ([cca5f2e](https://github.com/Blaise1030/CMS/commit/cca5f2e))
- **agent:** Block checkout - and allow path restores via -- ([1d8c652](https://github.com/Blaise1030/CMS/commit/1d8c652))
- **changes:** Confirm draft switch during active chat ([34c7520](https://github.com/Blaise1030/CMS/commit/34c7520))
- **agent:** Block checkout behind global options and trailing -- ([d756a44](https://github.com/Blaise1030/CMS/commit/d756a44))
- **changes:** Mark chat running when a turn is sent ([5e258b7](https://github.com/Blaise1030/CMS/commit/5e258b7))
- **changes:** Plain publish copy for pre-merge failures ([7b13967](https://github.com/Blaise1030/CMS/commit/7b13967))
- **changes:** Refresh content and preview after deps install finishes ([5346dc6](https://github.com/Blaise1030/CMS/commit/5346dc6))
- **changes:** Reload preview even when a switch refresh fails ([c2230c7](https://github.com/Blaise1030/CMS/commit/c2230c7))
- **preview:** Restart dev server after change checkout ([21ffce5](https://github.com/Blaise1030/CMS/commit/21ffce5))
- **chat:** Reap overlapping prompts and close the stop_project race ([419dbc6](https://github.com/Blaise1030/CMS/commit/419dbc6))
- **chat:** Drop in-flight handshakes and keep both first messages ([2d2972d](https://github.com/Blaise1030/CMS/commit/2d2972d))
- **chat:** Only in-flight turns block get-latest ([79ce3d8](https://github.com/Blaise1030/CMS/commit/79ce3d8))
- **web:** Drop Terminal client; stub chat until ACP UI ([9f71cdb](https://github.com/Blaise1030/CMS/commit/9f71cdb))
- **web:** Group Publish with Share preview and show preview loading ([edfbc17](https://github.com/Blaise1030/CMS/commit/edfbc17))
- **web:** Accept empty chat command responses ([d1baf8b](https://github.com/Blaise1030/CMS/commit/d1baf8b))
- **chat:** Guard GitHub projects on main; fix fmt and clippy ([4dfda4f](https://github.com/Blaise1030/CMS/commit/4dfda4f))
- **content:** Wait for a restarting preview before saving ([3d7b32a](https://github.com/Blaise1030/CMS/commit/3d7b32a))
- **changes:** Plain copy for sync start failures ([5bba3b6](https://github.com/Blaise1030/CMS/commit/5bba3b6))
- **changes:** Keep an ended sync terminal under racing writes ([c1eb4f0](https://github.com/Blaise1030/CMS/commit/c1eb4f0))
- **changes:** Scope the sync watchdog to its turn ([f8f8c13](https://github.com/Blaise1030/CMS/commit/f8f8c13))
- **changes:** End stale checks and resume syncs in their worktree ([4601fff](https://github.com/Blaise1030/CMS/commit/4601fff))
- **web:** Forget a pending publish when ending a sync ([59e4453](https://github.com/Blaise1030/CMS/commit/59e4453))
- **web:** Drive sync actions from the chat summary ([a9e6a8a](https://github.com/Blaise1030/CMS/commit/a9e6a8a))
- End terminal sync streams so the daemon can shut down ([561b2f6](https://github.com/Blaise1030/CMS/commit/561b2f6))
- Make sync checks atomic and land only a live record ([a575f45](https://github.com/Blaise1030/CMS/commit/a575f45))
- **preview:** Keep the reader's page when the preview reloads ([74ae196](https://github.com/Blaise1030/CMS/commit/74ae196))
- **content:** Let the collection sidebar shrink ([81b322e](https://github.com/Blaise1030/CMS/commit/81b322e))
- **content:** Fill a schema slug when creating; show the failing fields ([5523429](https://github.com/Blaise1030/CMS/commit/5523429))
- **changes:** Name post-merge edits when GitHub is unavailable ([03ef26d](https://github.com/Blaise1030/CMS/commit/03ef26d))
- **preview:** Make back and forward work in a cross-origin frame ([b02441b](https://github.com/Blaise1030/CMS/commit/b02441b))
- **web:** Keep the preview laid out while another tab shows ([aedab68](https://github.com/Blaise1030/CMS/commit/aedab68))
