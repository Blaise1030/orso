---
name: finding-help-docs-drift
description: Use when the orso app has changed (new features, renamed buttons, moved controls, new flows) and the help centre in site/src/content/helpDocs may describe the product wrongly, or when asked to compare the product with the help documentation, audit the docs, or suggest which help articles to edit.
---

# Finding help docs drift

## Overview

The help centre (`site/src/content/helpDocs/en/*.md`) explains the app (`web/src/**`, `src/**`). This skill compares the two and produces a list of suggested edits. **The code is the source of truth.** Every claim you make about the product must cite a `file:line`.

By default the output is a report. Edit the docs only when the user asks.

## Where things live

| What | Path |
|---|---|
| Help articles (English, the only files to edit) | `site/src/content/helpDocs/en/*.md`. Frontmatter: `title`, `description`, `category`, `order`, `status` |
| Help categories | `site/src/content/helpCategories/en/*.md` |
| Translations | Crowdin writes `helpDocs/<locale>/`. Never edit those by hand. |
| App UI copy | `web/src/**/*.vue`: `label=`, `title=`, `placeholder=`, text nodes, toasts in `*.ts` |
| First-run tour | `TOUR` in `web/src/app/ProjectPage.vue` |
| Feature areas | `web/src/modules/*` (review, changes, chat, checkpoints, content, preview, settings, projects…) |
| Daemon behaviour | `src/http/*.rs`, `src/*.rs` |
| Recent product changes | `git log --oneline -30` **and** `git status` / `git diff --stat`, because uncommitted work counts |

## Steps

1. **List what changed in the product.** Read the recent commits and the uncommitted diff. Write down each feature, renamed term and moved control, together with the file that shows it.
2. **List what the docs claim.** For each article, pull out its claims: button names, menu paths, steps, nouns ("change", "task", "draft"), and limits. `grep -n` the article rather than reading every one in full.
3. **Check each claim against the code.** Grep `web/src` for the exact button or label text. It isn't in the code → stale. It's in the code but in a different place or flow → wrong steps.
4. **Look for gaps.** A feature from step 1 that no article mentions is a missing-doc finding.
5. **Check the vocabulary.** The nouns and verbs the UI uses most often (for example Task, Approve, Send back, Publish, Share preview) must be the ones the docs use. List every place where the docs use a different word.
6. **Check the app against itself.** Tooltips, the tour, and empty states that disagree with the UI's own labels are findings too. Mark them **in-app**.

## Report format

Group the findings, putting the ones with the most reader impact first:

```
### Wrong (docs contradict the product)
1. <article>.md:<line> says "<quote>". The app does <X> (<code file:line>). Suggested edit: "<new text>".
### Missing (feature with no article or section)
2. <feature> (<code file:line>). Suggest: new section in <article>.md, or a new article <slug>.md in category <id>.
### Wording (same thing, different word)
3. Docs say "<term>"; the UI says "<term>" (<file:line>). Articles affected: a.md, b.md.
### In-app inconsistencies
4. <file:line> says "<x>" but the button is "<y>".
### Still accurate
One line listing what you verified and found correct.
```

Close with a question: which groups should be applied.

## Common mistakes

- **Reading only committed history.** Large UI changes are often uncommitted, so check `git status`.
- **Trusting the docs' wording over the code.** If a label can't be found with grep, it doesn't exist in the UI.
- **Editing `helpDocs/<locale>/`.** Those files are machine-translated by Crowdin, so edit only `en/`.
- **Calling a gap without checking the other articles.** Grep all of `helpDocs/en` for the feature before saying it's undocumented.
- **Suggesting edits without quoting the current text.** Every finding needs the old text, the new text, and a code citation.
