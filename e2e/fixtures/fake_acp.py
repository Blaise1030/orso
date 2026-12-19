#!/usr/bin/env python3
"""A minimal ACP agent for e2e tests.

`chat` mode replays the final assistant text of the Cursor stream-json fixture,
edits `about.md`, and reports one edit step. `edit` mode edits `notes.md` and
replies with one short line. `sync` mode takes the latest side of every collided
file, stages everything, and replies; `garbage` mode leaves the collision for the
writer; `screenshot` mode runs `"$ORSO_HOOK_EXE" ctl screenshot` with the hook token it was given
(plus whatever follows "screenshot" in the prompt, as arguments) and replies with what the
command printed; `commit` mode edits `notes.md`, then runs
`git add` and `git commit` from its `PATH` (the git shim), as an assistant does, and replies
with what git printed and every `git` on its `PATH`; it answers the daemon's hidden checkpoint
title prompt with one `COMMIT:` line. Every mode ends the turn normally so the daemon
checkpoints, except a prompt that contains "[hold]": that turn keeps running until it is stopped.
A prompt with "[wait:<path>]" touches `<path>.started`, then runs as usual once `<path>` exists,
so a spec can act while a turn is running and then end it normally (it ignores a cancel while
it waits; use "[hold]" for a turn that gets stopped).
"""

import json
import os
import shlex
import subprocess
import sys
import time

mode = sys.argv[1] if len(sys.argv) > 1 else "edit"
fixture = sys.argv[2] if len(sys.argv) > 2 else ""


def send(obj):
    sys.stdout.write(json.dumps(obj) + "\n")
    sys.stdout.flush()


def update(session_id, upd):
    send(
        {
            "jsonrpc": "2.0",
            "method": "session/update",
            "params": {"sessionId": session_id, "update": upd},
        }
    )


def fixture_reply():
    with open(fixture, encoding="utf-8") as handle:
        entries = [json.loads(line) for line in handle if line.strip()]
    assistant = [e for e in entries if e.get("type") == "assistant"][-1]
    return "".join(part.get("text", "") for part in assistant["message"]["content"])


def append(path, line):
    with open(path, "a", encoding="utf-8") as handle:
        handle.write(line + "\n")


def edit(target, session_id):
    append(target, "Hello from the agent.")
    update(
        session_id,
        {
            "sessionUpdate": "tool_call",
            "toolCallId": "call-edit",
            "title": f"Edit {target}",
            "kind": "edit",
            "status": "completed",
            "locations": [{"path": target}],
            "rawInput": {"path": target},
        },
    )


def reply(session_id, text):
    update(
        session_id,
        {
            "sessionUpdate": "agent_message_chunk",
            "content": {"type": "text", "text": text},
        },
    )


while True:
    line = sys.stdin.readline()
    if not line:
        break
    line = line.strip()
    if not line:
        continue
    msg = json.loads(line)
    method = msg.get("method")
    mid = msg.get("id")
    params = msg.get("params") or {}
    if method == "initialize":
        send(
            {
                "jsonrpc": "2.0",
                "id": mid,
                "result": {
                    "protocolVersion": 1,
                    "agentCapabilities": {},
                    "agentInfo": {"name": "fake-acp-e2e", "version": "0.1.0"},
                    "authMethods": [],
                },
            }
        )
    elif method == "session/new":
        send(
            {
                "jsonrpc": "2.0",
                "id": mid,
                "result": {"sessionId": "fake-session-1"},
            }
        )
    elif method == "session/set_config_option":
        send({"jsonrpc": "2.0", "id": mid, "result": {}})
    elif method == "session/prompt":
        session_id = params.get("sessionId", "")
        # The person's message; the daemon's guide block (first turn of a chat) is not theirs.
        text = " ".join(
            block.get("text", "")
            for block in params.get("prompt") or []
            if isinstance(block, dict) and not block.get("text", "").startswith("<orso-app-instructions>")
        )
        if "[hold]" in text:
            # A turn still running: no reply until the daemon cancels it.
            continue
        wait = text.split("[wait:", 1)[1].split("]", 1)[0] if "[wait:" in text else ""
        if wait:
            open(wait + ".started", "a").close()
            deadline = time.time() + 120  # a spec that failed before ending the turn
            while not os.path.exists(wait) and time.time() < deadline:
                time.sleep(0.05)
        if mode == "chat":
            edit("about.md", session_id)
            reply(session_id, fixture_reply())
        elif mode == "screenshot":
            # What an agent does: run the CLI from its environment and read what it prints.
            words = shlex.split(text)
            args = words[words.index("screenshot") + 1 :] if "screenshot" in words else []
            ran = subprocess.run(
                [os.environ["ORSO_HOOK_EXE"], "ctl", "screenshot", *args],
                capture_output=True,
                text=True,
                check=False,
            )
            reply(session_id, f"exit {ran.returncode}\n{ran.stdout}{ran.stderr}")
        elif mode == "commit" and "COMMIT: <" in text:
            # The daemon's hidden prompt for a checkpoint title: one line, no tools.
            reply(session_id, "COMMIT: Add a note")
        elif mode == "commit":
            edit("notes.md", session_id)
            subprocess.run(["git", "add", "notes.md"], check=False)
            ran = subprocess.run(
                ["git", "commit", "-m", "Add a note from the assistant"],
                capture_output=True,
                text=True,
                check=False,
            )
            # Every `git` its PATH could reach, in order, so a spec can see what a stray call would run.
            found = [
                os.path.join(folder, "git")
                for folder in os.environ.get("PATH", "").split(os.pathsep)
                if folder and os.access(os.path.join(folder, "git"), os.X_OK)
            ]
            reply(
                session_id,
                f"git commit exited {ran.returncode}\n{ran.stdout}{ran.stderr}\ngit on PATH: {os.pathsep.join(found)}",
            )
        elif mode == "sync":
            # Resolve the merge the daemon left in the worktree: keep the latest
            # side of each collided page and stage the result.
            subprocess.run(
                ["sh", "-c", "git checkout --theirs -- $(git diff --name-only --diff-filter=U) && git add -A"],
                check=False,
            )
            reply(session_id, "I kept both changes and the site still works.")
        elif mode == "garbage":
            # Give up mid-way: every collided page still visibly needs a decision.
            unmerged = subprocess.run(
                ["git", "diff", "--name-only", "--diff-filter=U"],
                capture_output=True,
                text=True,
                check=False,
            ).stdout
            for path in unmerged.splitlines():
                with open(path, "a", encoding="utf-8") as handle:
                    handle.write("<<<<<<< yours\n=======\n>>>>>>> latest\n")
            reply(session_id, "I couldn't settle these pages.")
        else:
            edit("notes.md", session_id)
            reply(session_id, "Updated the notes.")
        send({"jsonrpc": "2.0", "id": mid, "result": {"stopReason": "end_turn"}})
    elif method == "session/cancel":
        # Notification: no response. A real agent would abort the prompt.
        pass
    elif mid is not None:
        send({"jsonrpc": "2.0", "id": mid, "result": {}})
