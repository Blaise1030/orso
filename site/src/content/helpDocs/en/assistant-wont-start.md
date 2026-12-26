---
title: The assistant won't start
description: Fix problems starting or running the AI assistant.
category: troubleshooting
order: 3
---

## Check that it's installed and signed in

1. Open **Settings → Assistant**.
2. Look at the assistant's status. If it says **Sign-in required**, choose **Sign in**. If it says **Not ready**, or shows no status, choose **Set up**. Then follow the steps it shows: run the install or sign-in command in Terminal, then choose **Check again**.
3. If it asks you to set up the site builder, open **Settings → Site builder** and download it. Claude Code and Codex need it to chat.

![The Assistant settings: OpenCode is Connected, and Codex, Claude Code and Cursor each have a Set up button](../../../assets/helpDocs/choose-an-assistant/providers.webp)

![The Site builder settings, with a Download button](../../../assets/helpDocs/assistant-wont-start/site-builder.webp)

orso doesn't install or update the assistants for you. To reinstall or update one, run its install command again, or follow the vendor's own instructions (the "Other ways to install" link under the install command).

## Check your account

Claude Code, Codex and Cursor need an account with that provider. Make sure you are signed in and your plan includes access. Claude Code uses your existing Claude Code subscription. If you don't have a plan, try **OpenCode**, which runs free models without an account. See [Choose an assistant](/help/choose-an-assistant/).

## Where orso keeps its tools

orso keeps the site builder (Node and Git) and the small adapters that connect some assistants to orso in `~/Library/Application Support/orso/runtimes`. The assistants themselves are installed wherever their own installer puts them.

## Downloads keep failing

orso needs internet access to download the site builder and adapters the first time. If you are behind a proxy or firewall, check it allows downloads from nodejs.org, npm and GitHub.
