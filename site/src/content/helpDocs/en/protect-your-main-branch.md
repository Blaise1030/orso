---
title: Protect your main branch
description: Require a review before anything is merged into main.
category: review-publish
order: 5
---

orso publishes every draft as a pull request into `main`. Without branch protection, anyone with push access can merge a pull request, or push to `main` directly, without a review.

orso never changes this for you. A repo admin sets it up once on GitHub.

## Add the rule

1. On GitHub, open the repo's **Settings → Branches**, or **Settings → Rules → Rulesets**. You can also use the **Branch settings** link in orso's hint, or its **How to** link for these steps.
2. Choose **Add branch protection rule**, or **New branch ruleset**, for `main`.
3. Tick **Require a pull request before merging** and **Require approvals**, with at least one approval.
4. Optionally, tick **Do not allow bypassing the above settings**, so admins also need a review.
5. Save.

## orso's hint

After **Share preview** (see [Share a preview](/help/share-a-preview/)), orso checks whether `main` requires a pull request. If it doesn't, a dot appears on the draft's button at the bottom of the window, and the hint, **Protect main so merges need review**, sits at the bottom of its menu. Anyone who shares sees the hint, but only a repo admin can add the rule. Once the rule is in place, the hint goes away the next time you share.

![The hint "Protect main so merges need review", with Branch settings and How to links](../../../assets/helpDocs/protect-your-main-branch/orsos-hint.webp)

To hide the hint for that project for good, close it with the ✕ in its corner. Other projects still show it.
