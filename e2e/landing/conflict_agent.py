#!/usr/bin/env python3
"""The assistant in the conflict-resolution demo (an ACP agent, like demo_agent.py).

When the daemon hands it a merge with a collided page, it reads the page, joins both writers'
sentences into one paragraph, stages the result and says so a few words at a time. It never calls
a model: the demo shows the flow, not a real answer. Scripted, and the video says so in its notes.
"""
import json
import subprocess
import sys
import time

REPLY = (
    "Both edits touched the opening paragraph of the Launch week post. "
    "I kept your line about the walkthrough and Grace's line about office hours, "
    "and the page still reads as one paragraph. Check the preview, then send it for review."
)
JOINED = (
    "Launch week is here. The Orso Mac app is public, and every day this week brings a walkthrough "
    "for teams who keep their site in Git. Office hours move to Friday."
)


def send(obj):
    sys.stdout.write(json.dumps(obj) + "\n")
    sys.stdout.flush()


def update(session_id, upd):
    send({"jsonrpc": "2.0", "method": "session/update", "params": {"sessionId": session_id, "update": upd}})


def tool(session_id, target, status):
    update(session_id, {
        "sessionUpdate": "tool_call" if status == "in_progress" else "tool_call_update",
        "toolCallId": "call-merge", "title": f"Combine {target}", "kind": "edit", "status": status,
        "locations": [{"path": target}], "rawInput": {"path": target},
    })


def collided():
    out = subprocess.run(["git", "diff", "--name-only", "--diff-filter=U"], capture_output=True, text=True).stdout
    return [p for p in out.splitlines() if p]


def combine(path):
    with open(path, encoding="utf-8") as handle:
        lines = handle.read().split("\n")
    out, skipping = [], False
    for line in lines:
        if line.startswith("<<<<<<<"):
            out.append(JOINED)
            skipping = True
        elif line.startswith(">>>>>>>"):
            skipping = False
        elif not skipping:
            out.append(line)
    with open(path, "w", encoding="utf-8") as handle:
        handle.write("\n".join(out))


def prompt(session_id):
    files = collided()
    for path in files:
        tool(session_id, path, "in_progress")
        time.sleep(1.6)
        combine(path)
        tool(session_id, path, "completed")
    subprocess.run(["git", "add", "-A"], check=False)
    time.sleep(0.4)
    words = REPLY.split(" ")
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
                    "agentInfo": {"name": "orso-conflict-demo", "version": "0.1.0"},
                    "authMethods": [],
                },
            }
        )
    elif method == "session/new":
        send({"jsonrpc": "2.0", "id": mid, "result": {"sessionId": "demo-session-1"}})
    elif method == "session/prompt":
        prompt(params.get("sessionId", ""))
        send({"jsonrpc": "2.0", "id": mid, "result": {"stopReason": "end_turn"}})
    elif method == "session/cancel":
        pass
    elif mid is not None:
        send({"jsonrpc": "2.0", "id": mid, "result": {}})
