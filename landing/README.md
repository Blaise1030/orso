# orso landing page

A standalone Astro 7 + Tailwind CSS v4 landing page for Project Orso. It sits beside `site/` (the full marketing site with blog, help and i18n), which it does not touch.

```sh
npm install
npm run dev      # http://localhost:4321
npm run build    # static output in dist/
```

Set `PUBLIC_SITE_URL` at build time for canonical and Open Graph URLs.

## Where things are

| Path | What |
| --- | --- |
| `src/pages/index.astro` | The page: the sections in order |
| `src/components/` | Header, Hero, Stack, Steps, Thesis (with "What you keep"), Setup, Faq, Closing, Footer; `Shot.astro` renders a light/dark product capture in its frame |
| `src/site.ts` | Repo, release and download links, the setup command |
| `src/styles/global.css` | Design tokens (light and dark), fonts, the few shared classes and the hero highlight motion |
| `src/assets/app/` | Product captures copied from `site/src/assets/app/`; `review-diff-*` and `setup-crop-*` are crops of them |
| `public/logos/` | Integration marks (see `CREDITS.md`) |
| `design-plan.md` | The design direction, tokens and review decisions |

## Notes

- Copy comes from `site/src/i18n/messages/en.json`. Change it in both places if the product story changes.
- Downloads link to `releases/latest/download/orso-{aarch64,x86_64}-apple-darwin.dmg`, the versionless aliases `site/src/site.ts` also relies on.
- Colours, fonts, radii and shadows are tokens in `global.css`; components use the token utilities (`bg-paper`, `text-ink-muted`, `text-insert`, `bg-night`). Dark mode redefines the variables under `prefers-color-scheme: dark`.
