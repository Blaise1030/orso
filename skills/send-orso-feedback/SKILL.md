---
name: send-orso-feedback
description: Use when the person reports a problem with orso itself (the app, its preview, Content sidebar, publishing, sign-in), suggests an idea for orso, or asks to send feedback to the orso team. Files a GitHub issue on Blaise1030/orso after they approve it. Not for bugs in their own website.
---

# Send orso feedback

orso has no feedback server. Feedback goes to the public issue tracker at
https://github.com/Blaise1030/orso/issues. The person is usually not technical: call it a
**report**, and do the GitHub work yourself.

## 1. Is it about orso?

A broken page, a typo or a layout bug on **their site** is yours to fix, not a report. A report is
about orso: the app misbehaves, a button does nothing, the preview never loads after a restart,
something is confusing, or they want something orso doesn't do. If unsure, ask one short question.

## 2. Draft it

Collect what you can yourself, and ask only for what's missing:

- **Title:** one line, plain words, e.g. `Preview stays blank after switching changes`.
- **What happened** and **what they expected**. For an idea: what they want and why.
- **Steps to see it**, if it's a problem.
- **System:** run `"$ORSO_HOOK_EXE" --version` (or `orso --version`) and `sw_vers -productVersion`,
  and name the assistant you are. If a command fails, write `unknown`.

Never include their site's content, file contents, private URLs, tokens or keys, or personal details,
unless they ask you to. Error messages are fine once you've removed paths and names from them.

## 3. Ask before sending

Show them the title and body, say it will be **public** on GitHub, and wait for a clear yes.
Change it as they ask. No yes, no report.

## 4. Send it

Check for an existing report first: `gh issue list -R Blaise1030/orso --search "<key words>" --state all`.
If one matches, show them the link and ask whether to add a comment there instead
(`gh issue comment <number> -R Blaise1030/orso --body-file -`).

If `gh auth status` succeeds:

```sh
gh issue create -R Blaise1030/orso --title "<title>" --body-file - <<'EOF'
<body>
EOF
```

Then give them the link it prints.

If `gh` is missing or signed out, don't install it or sign them in. Instead, give them this link, with
the title and body URL-encoded:

```
https://github.com/Blaise1030/orso/issues/new?title=<title>&body=<body>
```

It opens the report ready to send. They'll need a GitHub account, and they can also use
**Settings → About → Send feedback** in the app.
