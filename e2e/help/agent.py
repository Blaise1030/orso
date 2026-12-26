#!/usr/bin/env python3
"""The assistant in the help docs' screenshots (an ACP agent, like e2e/fixtures/fake_acp.py).

A prompt with "Which" asks two questions back; one with "both of us" (the daemon's request to
combine drafts) leaves the clash for the person; any other rewrites the home page's headline.
It never calls a model.
"""
import json
import sys

HOME = "content/home.json"
HEADLINE = "Walk further, together"


def send(obj):
    sys.stdout.write(json.dumps({"jsonrpc": "2.0", **obj}) + "\n")
    sys.stdout.flush()


def update(session, upd):
    send({"method": "session/update", "params": {"sessionId": session, "update": upd}})


def reply(session, text):
    update(session, {"sessionUpdate": "agent_message_chunk", "content": {"type": "text", "text": text}})


def ask(session):
    send(
        {
            "id": 9001,
            "method": "elicitation/create",
            "params": {
                "sessionId": session,
                "mode": "form",
                "message": "Which page should the new section go on?",
                "requestedSchema": {
                    "type": "object",
                    "properties": {
                        "page": {
                            "type": "string",
                            "title": "Which page should the new section go on?",
                            "oneOf": [
                                {"const": "home", "title": "Home page"},
                                {"const": "walks", "title": "Walks"},
                                {"const": "both", "title": "Both pages"},
                            ],
                        }
                    },
                },
            },
        }
    )


def rewrite(session):
    with open(HOME, encoding="utf-8") as handle:
        home = json.load(handle)
    home["headline"] = HEADLINE
    with open(HOME, "w", encoding="utf-8") as handle:
        json.dump(home, handle, indent=2)
        handle.write("\n")
    update(
        session,
        {
            "sessionUpdate": "tool_call",
            "toolCallId": "call-edit",
            "title": f"Edit {HOME}",
            "kind": "edit",
            "status": "completed",
            "locations": [{"path": HOME}],
            "rawInput": {"path": HOME},
        },
    )
    reply(session, f"The home page headline now reads **{HEADLINE}**. Check it in the preview.")


asked = None
for line in sys.stdin:
    if not line.strip():
        continue
    msg = json.loads(line)
    method, mid, params = msg.get("method"), msg.get("id"), msg.get("params") or {}
    session = params.get("sessionId", "")
    if method == "initialize":
        send(
            {
                "id": mid,
                "result": {
                    "protocolVersion": 1,
                    "agentCapabilities": {},
                    "agentInfo": {"name": "help-shots", "version": "0.1.0"},
                    "authMethods": [],
                },
            }
        )
    elif method == "session/new":
        send({"id": mid, "result": {"sessionId": "help-session-1"}})
    elif method == "session/prompt":
        text = " ".join(
            b.get("text", "") for b in params.get("prompt") or [] if not b.get("text", "").startswith("<orso-app-instructions>")
        )
        if "testimonials" in text:
            asked = mid
            ask(session)
            continue
        if "COMMIT: <" in text:
            reply(session, "COMMIT: Shorten the home page headline")
        elif "headline" in text:
            rewrite(session)
        else:
            reply(session, "Both of you changed the same lines, so this one needs your decision.")
        send({"id": mid, "result": {"stopReason": "end_turn"}})
    elif method is None and mid == 9001 and asked is not None:
        send({"id": asked, "result": {"stopReason": "end_turn"}})
        asked = None
    elif method and mid is not None:
        send({"id": mid, "result": {}})
