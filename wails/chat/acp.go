package chat

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// ACP client (src/chat/acp.rs): newline-delimited JSON-RPC 2.0 over the agent's stdio.
// client→agent: initialize, session/new, session/prompt, session/set_config_option,
// session/cancel (notification); agent→client: session/update and session/request_permission.

// errAgentExited is what every call still waiting gets once the agent's stdout closes.
var errAgentExited = errors.New("ACP agent exited")

// Event kinds besides the ACP sessionUpdate names (agent_message_chunk, tool_call, plan, …).
const (
	evSessionEnded = "session_end"
	evPermission   = "permission"
	evQuestion     = "question"
	evPromptEnded  = "prompt_ended"
	evAgentExited  = "agent_exited"
	evUnknown      = "unknown"
)

// acpEvent is an agent→client occurrence (Rust AcpEvent), queued while a turn runs.
type acpEvent struct {
	Kind       string
	SessionID  string
	Text       string
	Update     json.RawMessage
	RequestID  string
	ToolCall   json.RawMessage
	Options    json.RawMessage
	StopReason string
}

// eventQueue is an unbounded FIFO: the stdout reader must never block on a slow consumer.
type eventQueue struct {
	mu    sync.Mutex
	items []acpEvent
	ready chan struct{}
}

func newEventQueue() *eventQueue { return &eventQueue{ready: make(chan struct{}, 1)} }

func (q *eventQueue) push(ev acpEvent) {
	q.mu.Lock()
	q.items = append(q.items, ev)
	q.mu.Unlock()
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

// recv waits up to timeout (forever when <= 0); ok=false on timeout.
func (q *eventQueue) recv(timeout time.Duration) (acpEvent, bool) {
	var deadline <-chan time.Time
	if timeout > 0 {
		t := time.NewTimer(timeout)
		defer t.Stop()
		deadline = t.C
	}
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			ev := q.items[0]
			q.items = q.items[1:]
			more := len(q.items) > 0
			q.mu.Unlock()
			if more {
				select {
				case q.ready <- struct{}{}:
				default:
				}
			}
			return ev, true
		}
		q.mu.Unlock()
		select {
		case <-q.ready:
		case <-deadline:
			return acpEvent{}, false
		}
	}
}

type rpcResult struct {
	val json.RawMessage
	err error
}

type openPermission struct {
	rpcID   json.RawMessage
	options json.RawMessage
	// question: an elicitation/create, answered with {action, content} instead of an outcome.
	question bool
}

// cancelReply is how an open request is answered when the turn is stopped.
func (p openPermission) cancelReply() map[string]any {
	if p.question {
		return map[string]any{"action": "cancel"}
	}
	return map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}
}

// acpClient is safe for concurrent use: a caller can cancel while a prompt is in flight.
// Lock order is stdinMu then rpcMu, in both prompt and cancel.
type acpClient struct {
	proc    *os.Process
	stdinMu sync.Mutex
	stdin   *os.File

	rpcMu   sync.Mutex
	pending map[uint64]chan rpcResult
	prompts map[uint64]bool // every session/prompt still waiting; cancel completes them all
	// cancelled is set by stop: a later prompt ends cancelled without writing session/prompt
	// until a new user message clears it.
	cancelled bool
	exited    bool
	// guide is what the app tells every agent (orso ctl, changes, words to use); it goes ahead of
	// this process's first prompt that completes, so new and resumed sessions both have it.
	guide  string
	guided bool

	permMu      sync.Mutex
	permissions map[string]openPermission

	events *eventQueue
	nextID atomic.Uint64
}

func chunkText(update map[string]json.RawMessage) string {
	var content any
	_ = json.Unmarshal(update["content"], &content)
	switch c := content.(type) {
	case map[string]any:
		s, _ := c["text"].(string)
		return s
	case string:
		return c
	}
	return ""
}

func parseUpdate(sid string, update json.RawMessage) acpEvent {
	var fields map[string]json.RawMessage
	_ = json.Unmarshal(update, &fields)
	var kind string
	_ = json.Unmarshal(fields["sessionUpdate"], &kind)
	ev := acpEvent{SessionID: sid, Kind: kind}
	switch kind {
	case "agent_message_chunk", "agent_thought_chunk", "user_message_chunk":
		ev.Text = chunkText(fields)
	case "tool_call", "tool_call_update", "plan":
		ev.Update = update
	case evSessionEnded:
	default:
		ev.Kind, ev.Update = evUnknown, update
	}
	return ev
}

// permissionOutcome prefers allow_once over allow_always (reject_once over reject_always),
// whatever order the agent listed them. No matching option cancels the request.
func permissionOutcome(allow bool, options json.RawMessage) map[string]any {
	kinds := []string{"reject_once", "reject_always"}
	if allow {
		kinds = []string{"allow_once", "allow_always"}
	}
	var opts []map[string]json.RawMessage
	_ = json.Unmarshal(options, &opts)
	for _, kind := range kinds {
		for _, o := range opts {
			var k string
			if json.Unmarshal(o["kind"], &k) == nil && k == kind {
				if id, ok := o["optionId"]; ok {
					return map[string]any{"outcome": "selected", "optionId": id}
				}
			}
		}
	}
	return map[string]any{"outcome": "cancelled"}
}

// spawnACP starts cmd with args in cwd; env ("K=V") overrides the inherited environment.
func spawnACP(name string, args []string, cwd string, env []string) (*acpClient, error) {
	inR, inW, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		inR.Close()
		inW.Close()
		return nil, err
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = inR, outW, os.Stderr
	err = cmd.Start()
	inR.Close()
	outW.Close()
	if err != nil {
		inW.Close()
		outR.Close()
		return nil, fmt.Errorf("failed to spawn ACP agent `%s`: %v", name, err)
	}
	// Reap as soon as it exits, so a killed agent never lingers as a zombie.
	go func() { _, _ = cmd.Process.Wait() }()
	c := &acpClient{
		proc: cmd.Process, stdin: inW,
		pending: map[uint64]chan rpcResult{}, prompts: map[uint64]bool{},
		permissions: map[string]openPermission{}, events: newEventQueue(),
	}
	go c.read(outR)
	return c, nil
}

func (c *acpClient) read(stdout *os.File) {
	defer stdout.Close()
	r := bufio.NewReader(stdout)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			c.handle(line)
		}
		if err != nil {
			break
		}
	}
	// Agent exited: a late approve is a no-op and every call still waiting fails.
	c.permMu.Lock()
	clear(c.permissions)
	c.permMu.Unlock()
	c.rpcMu.Lock()
	c.exited = true
	for id, ch := range c.pending {
		ch <- rpcResult{err: errAgentExited}
		delete(c.pending, id)
	}
	c.rpcMu.Unlock()
	time.Sleep(time.Millisecond) // let a prompt that already has its result emit prompt_ended first
	c.events.push(acpEvent{Kind: evAgentExited})
}

func (c *acpClient) handle(line []byte) {
	var msg map[string]json.RawMessage
	if json.Unmarshal(line, &msg) != nil {
		return // not JSON-RPC: agent noise
	}
	var method *string
	_ = json.Unmarshal(msg["method"], &method)
	id := msg["id"]
	hasID := len(id) > 0 && string(id) != "null"
	var params map[string]json.RawMessage
	_ = json.Unmarshal(msg["params"], &params)
	var sid string
	_ = json.Unmarshal(params["sessionId"], &sid)
	switch {
	case method != nil && *method == "session/update":
		c.events.push(parseUpdate(sid, params["update"]))
	case method != nil && *method == "session/request_permission" && hasID:
		var requestID string
		if json.Unmarshal(id, &requestID) != nil {
			requestID = compactJSON(id)
		}
		options := params["options"]
		c.permMu.Lock()
		c.permissions[requestID] = openPermission{rpcID: id, options: options}
		c.permMu.Unlock()
		// The UI answers; the reader keeps going so a cancel can still be written and read.
		c.events.push(acpEvent{Kind: evPermission, SessionID: sid, RequestID: requestID,
			ToolCall: params["toolCall"], Options: options})
	case method != nil && *method == "elicitation/create" && hasID:
		var mode string
		_ = json.Unmarshal(params["mode"], &mode)
		if mode != "form" {
			_ = c.writeLine(map[string]any{"jsonrpc": "2.0", "id": id, "result": map[string]any{"action": "decline"}})
			return
		}
		var requestID string
		if json.Unmarshal(id, &requestID) != nil {
			requestID = compactJSON(id)
		}
		c.permMu.Lock()
		c.permissions[requestID] = openPermission{rpcID: id, question: true}
		c.permMu.Unlock()
		c.events.push(acpEvent{Kind: evQuestion, SessionID: sid, RequestID: requestID,
			Text: rawString(params["message"]), Update: params["requestedSchema"]})
	case method != nil && hasID:
		_ = c.writeLine(map[string]any{"jsonrpc": "2.0", "id": id,
			"error": map[string]any{"code": -32601, "message": "method not found"}})
	case hasID:
		var n uint64
		if json.Unmarshal(id, &n) != nil {
			return
		}
		c.rpcMu.Lock()
		ch, ok := c.pending[n]
		delete(c.pending, n)
		c.rpcMu.Unlock()
		if !ok {
			return
		}
		if e, ok := msg["error"]; ok {
			ch <- rpcResult{err: fmt.Errorf("ACP error: %s", compactJSON(e))}
		} else {
			ch <- rpcResult{val: msg["result"]}
		}
	}
}

func compactJSON(v json.RawMessage) string {
	var x any
	if json.Unmarshal(v, &x) != nil {
		return string(v)
	}
	b, _ := marshal(x)
	return string(b)
}

func (c *acpClient) writeLine(msg any) error {
	c.stdinMu.Lock()
	defer c.stdinMu.Unlock()
	return c.writeLocked(msg)
}

func (c *acpClient) writeLocked(msg any) error {
	line, err := marshal(msg)
	if err != nil {
		return err
	}
	if _, err := c.stdin.Write(append(line, '\n')); err != nil {
		return fmt.Errorf("ACP agent stdin: %w", err) // EPIPE reads "broken pipe": the agent is gone
	}
	return nil
}

// register adds a pending call; it fails at once when the agent is already gone.
func (c *acpClient) register(id uint64, prompt bool) (chan rpcResult, error) {
	c.rpcMu.Lock()
	defer c.rpcMu.Unlock()
	if c.exited {
		return nil, errAgentExited
	}
	ch := make(chan rpcResult, 1)
	c.pending[id] = ch
	if prompt {
		c.prompts[id] = true
	}
	return ch, nil
}

func (c *acpClient) unregister(id uint64) {
	c.rpcMu.Lock()
	delete(c.pending, id)
	delete(c.prompts, id)
	c.rpcMu.Unlock()
}

func (c *acpClient) request(ctx context.Context, method string, params any) (json.RawMessage, error) {
	id := c.nextID.Add(1)
	ch, err := c.register(id, false)
	if err != nil {
		return nil, err
	}
	if err := c.writeLine(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		c.unregister(id)
		return nil, err
	}
	select {
	case r := <-ch:
		return r.val, r.err
	case <-ctx.Done():
		c.unregister(id)
		return nil, ctx.Err()
	}
}

func (c *acpClient) initialize(ctx context.Context) error {
	res, err := c.request(ctx, "initialize", map[string]any{
		"protocolVersion": 1,
		// Form elicitation lets agents ask the person a question (Claude's AskUserQuestion,
		// OpenCode's question tool, Codex's user input); URL mode (out-of-band sign-in) is not shown.
		"clientCapabilities": map[string]any{"elicitation": map[string]any{"form": map[string]any{}}},
		"clientInfo":         map[string]any{"name": "orso", "version": platform.Version},
	})
	if err != nil {
		return err
	}
	var init map[string]json.RawMessage
	_ = json.Unmarshal(raw(res), &init)
	if _, ok := init["protocolVersion"]; !ok {
		return fmt.Errorf("invalid initialize result: missing field `protocolVersion`")
	}
	return nil
}

// sessionNew returns the session id and the model list from configOptions, if any.
// mcpServers must be an array: ACP adapters reject an omitted field with -32602.
func (c *acpClient) sessionNew(ctx context.Context, cwd string) (string, *ModelConfig, error) {
	res, err := c.request(ctx, "session/new", map[string]any{"cwd": cwd, "mcpServers": []any{}})
	if err != nil {
		return "", nil, err
	}
	var out struct {
		SessionID     *string `json:"sessionId"`
		ConfigOptions any     `json:"configOptions"`
	}
	if json.Unmarshal(raw(res), &out) != nil || out.SessionID == nil {
		return "", nil, errors.New("ACP session/new gave no sessionId")
	}
	return *out.SessionID, parseModelConfig(out.ConfigOptions), nil
}

// setConfigOption changes a session option; returns the refreshed model list when echoed.
func (c *acpClient) setConfigOption(ctx context.Context, sid, configID, value string) (*ModelConfig, error) {
	res, err := c.request(ctx, "session/set_config_option",
		map[string]any{"sessionId": sid, "configId": configID, "value": value})
	if err != nil {
		return nil, err
	}
	var out struct {
		ConfigOptions any `json:"configOptions"`
	}
	_ = json.Unmarshal(raw(res), &out)
	return parseModelConfig(out.ConfigOptions), nil
}

func (c *acpClient) emitPromptEnd(sid, reason string) {
	c.events.push(acpEvent{Kind: evPromptEnded, SessionID: sid, StopReason: reason})
}

// markCancelled: stop already won; later prompts end cancelled and are not written.
func (c *acpClient) markCancelled() { c.rpcMu.Lock(); c.cancelled = true; c.rpcMu.Unlock() }

// clearCancelled lets a new user message run; prompts in flight are untouched.
func (c *acpClient) clearCancelled() { c.rpcMu.Lock(); c.cancelled = false; c.rpcMu.Unlock() }

// prompt sends the prompt and waits for the turn; a synthesised prompt_ended (from the
// response stopReason) closes it. ctx abandons the wait without emitting anything.
func (c *acpClient) prompt(ctx context.Context, sid, text string) error {
	c.stdinMu.Lock()
	id := c.nextID.Add(1)
	c.rpcMu.Lock()
	if c.cancelled {
		c.rpcMu.Unlock()
		c.stdinMu.Unlock()
		c.emitPromptEnd(sid, "cancelled")
		return nil
	}
	if c.exited {
		c.rpcMu.Unlock()
		c.stdinMu.Unlock()
		return errAgentExited
	}
	ch := make(chan rpcResult, 1)
	c.pending[id] = ch
	c.prompts[id] = true
	blocks := []any{map[string]any{"type": "text", "text": text}}
	withGuide := c.guide != "" && !c.guided
	if withGuide {
		// After the person's text, so an agent that reads a leading /command still sees it first.
		blocks = append(blocks, map[string]any{"type": "text", "text": "<orso-app-instructions>\n" + c.guide + "\n</orso-app-instructions>"})
	}
	c.rpcMu.Unlock()
	err := c.writeLocked(map[string]any{"jsonrpc": "2.0", "id": id, "method": "session/prompt",
		"params": map[string]any{"sessionId": sid, "prompt": blocks}})
	c.stdinMu.Unlock()
	if err != nil {
		c.unregister(id)
		return err
	}
	var r rpcResult
	select {
	case r = <-ch:
	case <-ctx.Done():
		return ctx.Err() // like an aborted task: the id stays until cancel or the reply drains it
	}
	if r.err != nil {
		return r.err
	}
	c.rpcMu.Lock()
	delete(c.prompts, id)
	// Only a turn that ran used the guide up; a busy or failed prompt sends it again.
	if withGuide {
		c.guided = true
	}
	c.rpcMu.Unlock()
	var out struct {
		StopReason any `json:"stopReason"`
	}
	_ = json.Unmarshal(raw(r.val), &out)
	reason, ok := out.StopReason.(string)
	if !ok {
		reason = "end_turn"
	}
	c.emitPromptEnd(sid, reason)
	return nil
}

func (c *acpClient) pendingPermissionIDs() []string {
	c.permMu.Lock()
	defer c.permMu.Unlock()
	ids := make([]string, 0, len(c.permissions))
	for id := range c.permissions {
		ids = append(ids, id)
	}
	return ids
}

// answerPermission picks an allow (or reject) option. An unknown id is a no-op, so a repeated
// approve still acknowledges.
func (c *acpClient) answerPermission(requestID string, allow bool) error {
	c.permMu.Lock()
	p, ok := c.permissions[requestID]
	delete(c.permissions, requestID)
	c.permMu.Unlock()
	if !ok {
		return nil
	}
	if p.question { // a refused question (draft asks) is declined
		return c.writeLine(map[string]any{"jsonrpc": "2.0", "id": p.rpcID, "result": map[string]any{"action": "decline"}})
	}
	return c.writeLine(map[string]any{"jsonrpc": "2.0", "id": p.rpcID,
		"result": map[string]any{"outcome": permissionOutcome(allow, p.options)}})
}

// answerQuestion replies to an elicitation/create: action is accept, decline or cancel, and
// content (accept only) holds the person's answers keyed by the schema's property names.
func (c *acpClient) answerQuestion(requestID, action string, content map[string]any) error {
	c.permMu.Lock()
	p, ok := c.permissions[requestID]
	if ok && p.question {
		delete(c.permissions, requestID)
	}
	c.permMu.Unlock()
	if !ok || !p.question {
		return nil
	}
	result := map[string]any{"action": action}
	if action == "accept" {
		result["content"] = content
	}
	return c.writeLine(map[string]any{"jsonrpc": "2.0", "id": p.rpcID, "result": result})
}

func rawString(v json.RawMessage) string {
	var s string
	_ = json.Unmarshal(v, &s)
	return s
}

// cancel answers open permission requests as cancelled (or the agent would read the cancel
// line as the answer), latches cancelled, ends every waiting prompt, then sends session/cancel.
func (c *acpClient) cancel(sid string) error {
	c.permMu.Lock()
	open := make([]openPermission, 0, len(c.permissions))
	for _, p := range c.permissions {
		open = append(open, p)
	}
	clear(c.permissions)
	c.permMu.Unlock()
	c.stdinMu.Lock()
	defer c.stdinMu.Unlock()
	for _, p := range open {
		if err := c.writeLocked(map[string]any{"jsonrpc": "2.0", "id": p.rpcID,
			"result": p.cancelReply()}); err != nil {
			return err
		}
	}
	c.rpcMu.Lock()
	c.cancelled = true
	for id := range c.prompts {
		if ch, ok := c.pending[id]; ok {
			ch <- rpcResult{val: json.RawMessage(`{"stopReason":"cancelled"}`)}
			delete(c.pending, id)
		}
		delete(c.prompts, id)
	}
	c.rpcMu.Unlock()
	return c.writeLocked(map[string]any{"jsonrpc": "2.0", "method": "session/cancel",
		"params": map[string]any{"sessionId": sid}})
}

func (c *acpClient) inFlightPromptCount() int {
	c.rpcMu.Lock()
	defer c.rpcMu.Unlock()
	return len(c.prompts)
}

// shutdown kills the agent (Rust kill_on_drop); the reaper goroutine collects it.
func (c *acpClient) shutdown() {
	_ = c.proc.Kill()
	c.stdinMu.Lock()
	_ = c.stdin.Close()
	c.stdinMu.Unlock()
}

// agentGone: the error means the process is gone, not that the prompt failed.
func agentGone(err string) bool {
	lower := strings.ToLower(err)
	return strings.Contains(lower, "acp agent exited") || strings.Contains(lower, "broken pipe") ||
		strings.Contains(lower, "os error 32") || strings.Contains(lower, "file already closed")
}
