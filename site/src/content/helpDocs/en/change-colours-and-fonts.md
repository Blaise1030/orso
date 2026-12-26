---
title: Change colours and fonts
description: Adjust your site's look in the Design tab.
category: editing-content
order: 3
---

The **Design** tab holds settings that apply to the whole site, such as colours, fonts and spacing. They are stored in `DESIGN.md` at the root of your repo.

## Change a setting

1. Open the **Design** tab. If your project has no `DESIGN.md` yet, choose **Create design**.
2. Change a colour, font or other value.
3. Choose **Save**. This saves `DESIGN.md`, but your site doesn't change yet.
4. Choose **Apply to site**. orso asks the assistant to update your site's styles to match `DESIGN.md`.
5. When the assistant is done, check the result in the **Preview** tab, in both light and dark mode if your site has both. The assistant checks its work with a rough picture that can miss fonts and background images, so check those yourself.

![The Design tab: colours and other settings on the right, with Discard, Save and Apply to site at the top](../../../assets/helpDocs/change-colours-and-fonts/design-tab.webp)

**Apply to site** only works once your changes are saved. To throw away unsaved changes, choose **Discard**.

Like every edit, design changes go onto your current draft and only reach the live site when you [publish](/help/publish-your-changes/).

## Keep things readable

- Make sure text has enough contrast against its background, especially for small text and buttons.
- Use one or two typefaces at most.

## Bigger redesigns

For larger changes, such as a new layout or a new section style, describe what you want to the assistant. See [Write good requests](/help/write-good-requests/). For example: "make the header sticky and use the accent colour for the active link".

## Sites with Tailwind

If your site uses Tailwind CSS v4, the same values also live in an `@theme` block in your main CSS file. **Apply to site** asks the assistant to update that block to match `DESIGN.md`.
