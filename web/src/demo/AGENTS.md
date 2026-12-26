# Web demo (`web/src/demo/`)

The whole app running with no daemon, for the marketing site's "Edit this page" demo (the `/try` page) (`demo.html`, built with `vite build --mode demo`). Nothing here is imported by the real app (`main.ts`).

- `main.ts` installs the fake daemon, then boots the real `App` with a memory router.
- `daemon.ts` replaces `window.fetch` and `window.WebSocket` for the daemon's `/api` and `/ws` paths, so the app's own client code (`createApi`, `daemonJson`, the chat stream, the event socket) runs unchanged against in-memory fixtures. Anything it doesn't know answers 404 and logs `[demo] unhandled …`; add the route.
- `review.ts` holds the review inbox (a teammate's change #41) and the publish workflow (share → ask for review → publish → deploy live), in memory.
- `setup.ts` holds first-run setup: a visit from the landing page starts on the setup wizard with nothing installed; any other page skips it and opens its module (`entry.ts`). The terminal (`/ws/terminal`) plays a scripted install or sign-in, the site builder "downloads" with progress events, and GitHub sign-in shows a code that is approved on the second poll. Leaving setup (finished or skipped) fills in whatever was skipped, so the project demo works either way.
- `fixtures.ts` holds the demo data, typed with the app's wire types.

Rules: never reach a real network; no tokens. Keep fixtures believable (one project, the "Launch week" task) and in step with `@/core/types`.
