# Copied from src/chat/acp.rs FAKE_AGENT_PY: the fake ACP agent the chat tests spawn.
import json, os, subprocess, sys, time

# Tests pass hold:<path> to pause before initialize so a stop can land
# while the card is still starting.
if len(sys.argv) > 1 and sys.argv[1].startswith("hold:"):
    hold = sys.argv[1][5:]
    open(hold + ".ready", "a").close()
    while not os.path.exists(hold + ".go"):
        time.sleep(0.02)

def send(obj):
    sys.stdout.write(json.dumps(obj) + "\n")
    sys.stdout.flush()

def update(session_id, upd):
    send({"jsonrpc": "2.0", "method": "session/update",
          "params": {"sessionId": session_id, "update": upd}})

MODEL = {"current": "fast"}

# Like OpenCode: after a cancel, a `linger` prompt stays active for a while,
# and any `session/prompt` until then fails with the busy error.
BUSY = {"until": 0.0}

def model_options():
    return [{
        "id": "model", "name": "Model", "category": "model",
        "currentValue": MODEL["current"],
        "options": [
            {"value": "fast", "name": "Fast"},
            {"value": "smart", "name": "Smart"},
        ],
    }]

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
        FORM = ((params.get("clientCapabilities") or {}).get("elicitation") or {}).get("form") is not None
        send({"jsonrpc": "2.0", "id": mid, "result": {
            "protocolVersion": 1, "agentCapabilities": {},
            "agentInfo": {"name": "fake-agent", "version": "0.1.0"},
            "authMethods": []}})
    elif method == "session/new":
        send({"jsonrpc": "2.0", "id": mid, "result": {
            "sessionId": "fake-session-1",
            "configOptions": model_options()}})
    elif method == "session/set_config_option":
        if params.get("configId") == "model":
            MODEL["current"] = params.get("value") or MODEL["current"]
        send({"jsonrpc": "2.0", "id": mid, "result": {
            "configOptions": model_options()}})
    elif method == "session/prompt":
        sid = params.get("sessionId", "")
        text = "".join(c.get("text", "") for c in params.get("prompt", [])
                       if c.get("type") == "text")
        if time.time() < BUSY["until"]:
            send({"jsonrpc": "2.0", "id": mid, "error": {
                "code": -32603,
                "message": "Internal error: Session already has an active ACP prompt: " + sid,
                "data": {"service": "session"}}})
            continue
        # A sync chat's provider runs a shell script in the worktree first, so a
        # test can leave the merge untouched or move git the way a wrong agent would.
        if len(sys.argv) > 1 and sys.argv[1].startswith("sync:"):
            subprocess.run(["sh", sys.argv[1][5:]], check=False)
        if "stuck" in text:
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text", "text": "stuck started"}})
            while True:
                nxt = sys.stdin.readline()
                if not nxt:
                    break
            continue
        if "linger" in text:
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text", "text": "linger started"}})
            while True:
                nxt = sys.stdin.readline()
                if not nxt:
                    break
                if json.loads(nxt).get("method") == "session/cancel":
                    BUSY["until"] = time.time() + (30 if "linger-long" in text else 0.3)
                    break
            send({"jsonrpc": "2.0", "id": mid, "result": {"stopReason": "cancelled"}})
            continue
        if "hold" in text:
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text", "text": "holding"}})
            time.sleep(0.4)
            send({"jsonrpc": "2.0", "id": mid, "result": {"stopReason": "end_turn"}})
            continue
        if "report-env" in text:
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text",
                                     "text": "env:" + os.environ.get("TABSH_SESSION_ID", "")
                                              + " url:" + os.environ.get("TABSH_URL", "")}})
        if "show-pid" in text:
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text", "text": "pid:" + str(os.getpid())}})
        if "exit-after-turn" in text:
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text", "text": "exiting"}})
            send({"jsonrpc": "2.0", "id": mid, "result": {"stopReason": "end_turn"}})
            sys.stdout.flush()
            os._exit(0)
        if "end session" in text:
            update(sid, {"sessionUpdate": "session_end"})
        if "slow" in text:
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text", "text": "slow started"}})
            cancelled = False
            while True:
                nxt = sys.stdin.readline()
                if not nxt:
                    break
                if json.loads(nxt).get("method") == "session/cancel":
                    cancelled = True
                    break
            send({"jsonrpc": "2.0", "id": mid, "result": {
                "stopReason": "cancelled" if cancelled else "end_turn"}})
            continue
        # Turn-end checkpoint subject ask (see ChatManager::draft_checkpoint_subject).
        if "Reply with only one line in this exact form" in text and "COMMIT:" in text:
            if "- timeout-me.md" in text:
                time.sleep(2)
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text",
                                     "text": "COMMIT: Add sitemap and robots"}})
            send({"jsonrpc": "2.0", "id": mid, "result": {"stopReason": "end_turn"}})
            continue
        if "ask me" in text:
            if not FORM:
                outcome_text = "no form elicitation"
            else:
                send({"jsonrpc": "2.0", "id": 9001, "method": "elicitation/create",
                      "params": {"sessionId": sid, "mode": "form", "message": "Pick a colour",
                                 "requestedSchema": {"type": "object", "properties": {
                                     "q0": {"type": "string", "title": "Colour",
                                            "oneOf": [{"const": "Red", "title": "Red"},
                                                      {"const": "Blue", "title": "Blue"}]}}}}})
                resp = json.loads(sys.stdin.readline())  # elicitation response
                result = resp.get("result") or {}
                outcome_text = result.get("action", "unknown") + " " + json.dumps(result.get("content"))
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text", "text": "question answer: " + outcome_text}})
        if "permission" in text:
            if "ordered" in text:
                opts = [{"optionId": "always", "name": "Always", "kind": "allow_always"},
                        {"optionId": "once", "name": "Once", "kind": "allow_once"},
                        {"optionId": "no-always", "name": "Never", "kind": "reject_always"},
                        {"optionId": "no-once", "name": "No", "kind": "reject_once"}]
            elif "no_allow" in text:
                opts = [{"optionId": "deny", "name": "Deny", "kind": "reject_once"}]
            else:
                opts = [{"optionId": "allow", "name": "Allow", "kind": "allow_once"},
                        {"optionId": "deny", "name": "Deny", "kind": "reject_once"}]
            send({"jsonrpc": "2.0", "id": 9000,
                  "method": "session/request_permission",
                  "params": {"sessionId": sid,
                             "toolCall": {"toolCallId": "tc-1", "title": "Fake tool"},
                             "options": opts}})
            resp = json.loads(sys.stdin.readline())  # permission response
            outcome = (resp.get("result") or {}).get("outcome") or {}
            if outcome.get("outcome") == "selected":
                outcome_text = "selected:" + str(outcome.get("optionId"))
            else:
                outcome_text = str(outcome.get("outcome", "unknown"))
            update(sid, {"sessionUpdate": "agent_message_chunk",
                         "content": {"type": "text",
                                     "text": "permission outcome: " + outcome_text}})
        update(sid, {"sessionUpdate": "agent_message_chunk",
                     "content": {"type": "text", "text": "fake reply: " + text}})
        update(sid, {"sessionUpdate": "agent_message_chunk",
                     "content": {"type": "text", "text": " (done)"}})
        send({"jsonrpc": "2.0", "id": mid, "result": {"stopReason": "end_turn"}})
    elif method == "session/cancel":
        pass
    elif mid is not None:
        send({"jsonrpc": "2.0", "id": mid,
              "error": {"code": -32601, "message": "unknown method"}})
