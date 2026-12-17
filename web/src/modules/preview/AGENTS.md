# web module: preview

Site preview frame: fit, element picker, canvas comments (`comments.ts`, pins client in `pinClient.ts`, clicking a pin in `pinMenu.ts`), conflict highlight, checks. `ScreenshotHost.vue` answers an agent's `orso ctl screenshot` (the `preview.capture` event): a hidden frame (a `BrowserFrame`, key `capture`, opened on the asked `path`) loads the page at the asked device size (the preview's widths, the host's own heights: desktop 1440 × 900, tablet 768 × 1024, mobile 390 × 844), the bridge captures it, and the PNG goes back through `api.answerScreenshot`. It is mounted once in `App.vue`, never shows anything, and never touches the visible preview frame.
State lives in the colocated `store.ts` (Pinia) where present; components render store state and dispatch actions — no direct daemon calls (use `@/infrastructure`). Colocated `*.test.ts` files are the contract.

## Autonomous workflow
1. Read this file and the module's store/entry component first.
2. Keep daemon access behind `@/infrastructure` (core/api, core/socket); UI never calls raw `fetch`.
3. Reproduce with a failing vitest, make the smallest change, then verify.
4. Never commit, push, or open a PR unless the user asked in this session.

## Verify
```sh
pnpm -C web test -- <file>.test.ts
pnpm -C web build   # vue-tsc + vite, when types/components change
```
