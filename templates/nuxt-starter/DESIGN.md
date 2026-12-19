---
version: alpha
name: Starter
description: Your Nuxt site, editable in Orso
colors:
  surface: "#f6f4ef"
  ink: "#2a2e33"
  muted: "#5b6269"
  line: "#ddd7cb"
  accent: "#3b5a72"
  on-accent: "#f6f4ef"
  surface-dark: "#25272a"
  ink-dark: "#eae6de"
  muted-dark: "#a9adb0"
  line-dark: "#3c3f43"
  accent-dark: "#a3bdd1"
  on-accent-dark: "#1d2023"
typography:
  h1:
    fontFamily: system-ui
    fontSize: 2.5rem
    fontWeight: 300
    lineHeight: 1.1
  body-md:
    fontFamily: system-ui
    fontSize: 1.0625rem
    fontWeight: 400
    lineHeight: 1.7
rounded:
  md: 0.5rem
spacing:
  width: 42rem
  gutter: 1.25rem
---

## Overview

Calm and plain: one narrow column, light by default, dark when the system is. Type does the work;
there are no images or cards.

## Tokens

The colours, the font and the column width are CSS variables at the top of `src/assets/main.css`
(`--surface`, `--ink`, `--muted`, `--line`, `--accent`, `--on-accent`, `--font`, `--width`). Use
`var(--…)` in new rules, and change a value there and here together. A `-dark` key is the dark-mode
value of the same variable (`surface-dark` is `--surface` in the `prefers-color-scheme: dark`
block). The type sizes, `rounded.md` and `spacing.gutter` are written into their rules (`h1`,
`body`, `.button`).

## Pages

- Home: the site name, one line about it, and a button to the posts.
- Posts: a plain list of titles with their dates.
- Post: the title, the date and the Markdown body.
