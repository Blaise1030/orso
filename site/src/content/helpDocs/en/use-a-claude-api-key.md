---
title: Use Claude with an API key
description: Run the Claude Code assistant on an Anthropic API key instead of a Claude subscription.
category: assistant
order: 5
---

You don't need a Claude subscription to use the Claude Code assistant. Claude Code can run on an Anthropic API key from the [Claude Console](https://platform.claude.com/), and you pay for what you use.

orso starts Claude Code for you, so it doesn't see keys you export in Terminal (for example in `~/.zshrc`). Put the key in Claude Code's own settings file instead. Claude Code reads that file however it's started.

You still need Claude Code installed. See [Choose an assistant](/help/choose-an-assistant/).

## Store the key in your Keychain (recommended)

This keeps the key out of plain-text files.

1. In Terminal, save the key to your Keychain. Paste the key when it asks for a password:

   ```sh
   security add-generic-password -a "$USER" -s anthropic-api-key -w
   ```

2. Open `~/.claude/settings.json` (create it if it doesn't exist) and add `apiKeyHelper`:

   ```json
   {
     "apiKeyHelper": "security find-generic-password -a \"$USER\" -s anthropic-api-key -w"
   }
   ```

   If the file already has settings, add the line inside the existing `{ }`.

3. In orso, open **Settings → Assistant** and choose **Recheck**, the round arrow at the top of the list.

## Or put the key in the settings file

Quicker, but the key is stored as plain text on your Mac.

```json
{
  "env": {
    "ANTHROPIC_API_KEY": "sk-ant-..."
  }
}
```

## Amazon Bedrock, Google Vertex AI or a gateway

The same `env` block works for Claude through your cloud provider or your company's gateway. For example, `"CLAUDE_CODE_USE_BEDROCK": "1"` for Bedrock, `"CLAUDE_CODE_USE_VERTEX": "1"` for Vertex AI, or `"ANTHROPIC_BASE_URL"` for a gateway. Anthropic's [Claude Code settings documentation](https://docs.anthropic.com/en/docs/claude-code/settings) lists every option.

## Go back to your subscription

Remove `apiKeyHelper` or `ANTHROPIC_API_KEY` from `~/.claude/settings.json`, then choose **Recheck** in **Settings → Assistant**.

If the assistant still won't start, see [The assistant won't start](/help/assistant-wont-start/).
