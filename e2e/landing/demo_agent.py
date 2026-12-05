#!/usr/bin/env python3
"""The assistant in the landing-page demo (an ACP agent, like e2e/fixtures/fake_acp.py).

A request to make something "shorter" (the hero clip, about an element picked in the preview)
rewrites the landing page's intro; any other prompt appends a "Launch timeline" section to the
Launch week post. Either way it reports the edit and streams a short reply a few words at a
time so a recording shows it arriving. It never calls a model; the landing page shows the flow,
not a real answer.
"""
import glob
import json
import sys
import time

POST_GLOB = "src/content/blog/en/launch-week.md"
SECTION = """
## Launch timeline

- **Monday:** the Mac app goes public, with release notes on the blog.
- **Wednesday:** a live walkthrough of tasks, reviews and Publish.
- **Friday:** office hours for teams moving their content into Git.
"""
MESSAGES = "src/i18n/messages/en.json"
INTRO = (
    "Orso lets your content team edit the site in your repo. "
    "Every edit is a pull request you review."
)
INTRO_REPLY = (
    "Cut the intro to two short sentences: who edits, and how every edit is reviewed. "
    "Check the preview, then send the task for review when it reads right."
)
REPLY = (
    "Added a **Launch timeline** section after the intro: Monday's release, "
    "Wednesday's walkthrough and Friday's office hours. Check the preview, "
    "then send the task for review when it reads right."
)


def send(obj):
    sys.stdout.write(json.dumps(obj) + "\n")
    sys.stdout.flush()


def update(session_id, upd):
    send({"jsonrpc": "2.0", "method": "session/update", "params": {"sessionId": session_id, "update": upd}})


def tool(session_id, target, status):
    update(
        session_id,
        {
            "sessionUpdate": "tool_call" if status == "in_progress" else "tool_call_update",
            "toolCallId": "call-edit",
            "title": f"Edit {target}",
            "kind": "edit",
            "status": status,
            "locations": [{"path": target}],
            "rawInput": {"path": target},
        },
    )


def text_of(params):
    """The prompt's text blocks, joined (an element mention arrives as its own block)."""
    blocks = params.get("prompt") or []
    return " ".join(b.get("text", "") for b in blocks if isinstance(b, dict))


def shorten_intro():
    with open(MESSAGES, encoding="utf-8") as handle:
        messages = json.load(handle)
    messages["home"]["hero"]["body"] = INTRO
    with open(MESSAGES, "w", encoding="utf-8") as handle:
        json.dump(messages, handle, ensure_ascii=False, indent=2)
        handle.write("\n")


def add_timeline(target):
    with open(target, encoding="utf-8") as handle:
        already = "## Launch timeline" in handle.read()
    if not already:
        with open(target, "a", encoding="utf-8") as handle:
            handle.write(SECTION)


def prompt(session_id, params):
    intro = "shorter" in text_of(params).lower()
    if intro:
        target = MESSAGES
    else:
        targets = glob.glob(POST_GLOB)
        target = targets[0] if targets else POST_GLOB
    tool(session_id, target, "in_progress")
    time.sleep(1.2)
    if intro:
        shorten_intro()
    else:
        add_timeline(target)
    tool(session_id, target, "completed")
    time.sleep(0.4)
    words = (INTRO_REPLY if intro else REPLY).split(" ")
    for i in range(0, len(words), 3):
        chunk = " ".join(words[i : i + 3]) + ("" if i + 3 >= len(words) else " ")
        update(session_id, {"sessionUpdate": "agent_message_chunk", "content": {"type": "text", "text": chunk}})
        time.sleep(0.09)


for line in sys.stdin:
    line = line.strip()
    if not line:
        continue
    msg = json.loads(line)
    method, mid, params = msg.get("method"), msg.get("id"), msg.get("params") or {}
    if method == "initialize":
        send(
            {
                "jsonrpc": "2.0",
                "id": mid,
                "result": {
                    "protocolVersion": 1,
                    "agentCapabilities": {},
                    "agentInfo": {"name": "orso-landing-demo", "version": "0.1.0"},
                    "authMethods": [],
                },
            }
        )
    elif method == "session/new":
        send({"jsonrpc": "2.0", "id": mid, "result": {"sessionId": "demo-session-1"}})
    elif method == "session/prompt":
        prompt(params.get("sessionId", ""), params)
        send({"jsonrpc": "2.0", "id": mid, "result": {"stopReason": "end_turn"}})
    elif method == "session/cancel":
        pass
    elif mid is not None:
        send({"jsonrpc": "2.0", "id": mid, "result": {}})
