package chat

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Blaise1030/orso/wails/checkpoints"
	"github.com/Blaise1030/orso/wails/platform"
)

// Manager (src/chat/manager.rs): one long-lived ACP agent per (project, chat). Two chats in the
// same project are two processes. Project delete uses AnyLive; Get latest waits only for
// AnyRunning, since an idle agent edits nothing.

const (
	handshakeTimeout = 30 * time.Second
	busyRetryFirst   = 100 * time.Millisecond
	busyRetryMax     = time.Second
	broadcastCap     = 256
	// busyMessage is what the writer sees when the agent never lets go of its previous prompt.
	busyMessage = "The assistant is still finishing the previous request. Try again in a moment."
)

// Shortened by the package tests, like the Rust #[cfg(test)] constants.
var (
	draftSubjectTimeout = 20 * time.Second // a turn-end commit-subject draft before falling back
	busyRetryBudget     = 10 * time.Second // retrying while the agent says it is still busy
)

// errNotLive is Rust ChatError::NotLive.
func errNotLive() *platform.Error { return platform.Conflict("no live chat for this session") }

// TurnEnded fires after a turn_end chunk is recorded; the daemon hooks checkpointing on it.
type TurnEnded struct {
	ProjectID, ChatID, SessionID, StopReason string
	Summary                                  *string // the turn's last agent text
	Cwd                                      string
}

// Subscription is replay of the chunks already recorded, then the live ones on C. C closes
// when the chat goes away or the subscriber falls broadcastCap chunks behind.
type Subscription struct {
	Replay []Chunk
	C      <-chan Wired
	Cancel func()
}

type key struct{ project, chat string }

type subscriber struct {
	ch     chan Wired
	closed bool
}

type liveChat struct {
	client       *acpClient
	acpSessionID string
	hookToken    string // given to the agent as ORSO_HOOK_TOKEN; `orso ctl` presents it
	running      atomic.Bool
	// generation is bumped for every prompt, so a timer armed for one turn can tell a newer one began.
	generation atomic.Uint64
	project    string
	chat       string
	cwd        string
	cancel     *atomic.Bool // shared with the starting entry so a stop during handshake sticks
	exited     atomic.Bool
	closed     atomic.Bool

	mu      sync.Mutex // history + subscribers: a chunk is in exactly one of replay or live
	history []Chunk
	subs    map[*subscriber]struct{}

	modelsMu sync.Mutex
	models   *ModelConfig

	promptsMu sync.Mutex
	prompts   []*promptTask

	drafting atomic.Bool
	draftMu  sync.Mutex
	draftBuf strings.Builder

	durableMu sync.Mutex
	durable   durableBatch
}

type promptTask struct {
	cancel context.CancelFunc
	done   atomic.Bool
}

// record keeps the chunk for replay, sends it to live subscribers, then queues it for disk.
func (l *liveChat) record(c Chunk) {
	wired := wireChunk(c)
	l.mu.Lock()
	l.history = append(l.history, c)
	for s := range l.subs {
		select {
		case s.ch <- wired:
		default: // lagged: end its stream; the client reconnects and replays
			delete(l.subs, s)
			s.closed = true
			close(s.ch)
		}
	}
	l.mu.Unlock()
	l.durableMu.Lock()
	l.durable.note(c)
	l.durableMu.Unlock()
}

// close is Rust's drop: abort prompt tasks, kill the agent, flush, end every stream.
func (l *liveChat) close() {
	if l.closed.Swap(true) {
		return
	}
	l.promptsMu.Lock()
	for _, t := range l.prompts {
		t.cancel()
	}
	l.prompts = nil
	l.promptsMu.Unlock()
	l.client.shutdown()
	l.durableMu.Lock()
	l.durable.flush()
	l.durableMu.Unlock()
	l.mu.Lock()
	for s := range l.subs {
		s.closed = true
		close(s.ch)
	}
	l.subs = nil
	l.mu.Unlock()
}

// lastTurnText is the agent text since the last user message, for the checkpoint subject.
func (l *liveChat) lastTurnText() *string {
	l.mu.Lock()
	defer l.mu.Unlock()
	start := 0
	for i := len(l.history) - 1; i >= 0; i-- {
		if l.history[i].Type == UserText {
			start = i + 1
			break
		}
	}
	var b strings.Builder
	for _, c := range l.history[start:] {
		if c.Type == TextDelta {
			b.WriteString(c.Text)
		}
	}
	text := strings.TrimSpace(b.String())
	if text == "" {
		return nil
	}
	return &text
}

// starting is a handshake in flight; waiters park on done until it publishes or fails.
type starting struct {
	done      chan struct{}
	doneOnce  sync.Once
	cancel    *atomic.Bool
	abandoned atomic.Bool // forget dropped this reservation: never publish, never replace
}

func (s *starting) finish() { s.doneOnce.Do(func() { close(s.done) }) }

type entry struct {
	live     *liveChat
	starting *starting
}

// stopGate is the test seam inside StopProject: entered closes after the project is marked and
// its entries taken, then StopProject waits on release.
type stopGate struct{ entered, release chan struct{} }

// Manager holds every live chat. It is safe for concurrent use.
type Manager struct {
	// Guide is what every agent is told about working in orso (assistant.AgentGuide); the daemon
	// sets it. Empty sends nothing.
	Guide string

	mu       sync.Mutex
	chats    map[key]*entry
	stopping map[string]bool // projects inside StopProject; cleared only once they have no entries

	stateDir string
	events   *platform.EventBus

	hookMu    sync.Mutex
	onTurnEnd func(TurnEnded)

	autoMu      sync.Mutex
	autoApprove map[string]bool

	shut atomic.Bool

	wakeMu sync.Mutex
	wake   map[key]chan struct{}

	gateMu   sync.Mutex
	stopGate *stopGate
}

func NewManager(events *platform.EventBus, stateDir string) *Manager {
	if events == nil {
		events = &platform.EventBus{}
	}
	return &Manager{chats: map[key]*entry{}, stopping: map[string]bool{}, stateDir: stateDir,
		events: events, autoApprove: map[string]bool{}, wake: map[key]chan struct{}{}}
}

// SetAutoApprove turns auto-approval of permission requests on or off for a project.
func (m *Manager) SetAutoApprove(project string, on bool) {
	m.autoMu.Lock()
	defer m.autoMu.Unlock()
	if on {
		m.autoApprove[project] = true
	} else {
		delete(m.autoApprove, project)
	}
}

func (m *Manager) autoApproves(project string) bool {
	m.autoMu.Lock()
	defer m.autoMu.Unlock()
	return m.autoApprove[project]
}

// PendingPermissions are the requests the live chat's agent is still waiting on.
func (m *Manager) PendingPermissions(project, chat string) []string {
	if l := m.live(project, chat); l != nil {
		return l.client.pendingPermissionIDs()
	}
	return []string{}
}

// SetOnTurnEnd installs the synchronous turn-end hook (checkpoint, preview refresh).
func (m *Manager) SetOnTurnEnd(hook func(TurnEnded)) {
	m.hookMu.Lock()
	m.onTurnEnd = hook
	m.hookMu.Unlock()
}

// Start starts the chat's ACP agent. A second call for the same key reuses the process already
// live or still handshaking. env entries are "K=V".
func (m *Manager) Start(project, chat, cwd string, argv, env []string) error {
	_, err := m.start(project, chat, cwd, argv, env)
	return err
}

func errStartCancelled() error { return platform.AgentErr("chat start was cancelled") }

func (m *Manager) start(project, chat, cwd string, argv, env []string) (*liveChat, error) {
	if err := checkIDs(project, chat); err != nil {
		return nil, err
	}
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		return nil, platform.BadReq("cwd is not a directory: " + cwd)
	}
	if m.shut.Load() {
		return nil, platform.AgentErr("chat manager is shut down")
	}
	k := key{project, chat}
	var mine *starting
	for mine == nil {
		m.mu.Lock()
		// Re-checked under the map lock: StopProject marks stopping before it waits.
		if m.shut.Load() || m.stopping[project] {
			m.mu.Unlock()
			return nil, errStartCancelled()
		}
		e := m.chats[k]
		switch {
		case e != nil && e.live != nil:
			m.mu.Unlock()
			return e.live, nil
		case e != nil:
			wait := e.starting
			m.mu.Unlock()
			<-wait.done
			if wait.abandoned.Load() {
				return nil, errStartCancelled()
			}
		default:
			mine = &starting{done: make(chan struct{}), cancel: &atomic.Bool{}}
			m.chats[k] = &entry{starting: mine}
			m.mu.Unlock()
		}
	}

	client, sid, models, token, err := handshake(cwd, argv, env)
	if err != nil {
		m.noteError(project, chat, err.Error())
		m.clearReservation(k, mine)
		return nil, err
	}
	// Every agent hears how to work in orso (and its `orso ctl` commands) with its first prompt;
	// this replaces the Cursor-only project rule, which was never written.
	client.guide = m.Guide

	l := &liveChat{client: client, acpSessionID: sid, hookToken: token, project: project, chat: chat,
		cwd: cwd, cancel: mine.cancel, history: LoadTranscript(m.stateDir, project, chat),
		subs: map[*subscriber]struct{}{}, models: models,
		durable: durableBatch{stateDir: m.stateDir, project: project, chat: chat}}

	m.mu.Lock()
	e := m.chats[k]
	publish := !m.shut.Load() && !m.stopping[project] && e != nil && e.starting == mine
	if publish {
		if l.cancel.Load() {
			client.markCancelled()
		}
		m.chats[k] = &entry{live: l}
	}
	m.mu.Unlock()
	if !publish {
		l.close()
		mine.finish()
		m.wakeStream(k)
		return nil, errStartCancelled()
	}
	m.wakeStream(k)
	go m.pump(l)
	mine.finish()
	return l, nil
}

// handshake spawns the agent with a fresh hook token and runs initialize + session/new.
func handshake(cwd string, argv, env []string) (*acpClient, string, *ModelConfig, string, error) {
	if len(argv) == 0 || argv[0] == "" {
		return nil, "", nil, "", platform.BadReq("empty ACP command")
	}
	ctx, cancel := context.WithTimeout(context.Background(), handshakeTimeout)
	defer cancel()
	token := platform.RandomToken()[:32]
	childEnv := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, "ORSO_HOOK_TOKEN=") {
			childEnv = append(childEnv, kv)
		}
	}
	childEnv = append(childEnv, "ORSO_HOOK_TOKEN="+token)
	client, err := spawnACP(argv[0], argv[1:], cwd, childEnv)
	if err != nil {
		return nil, "", nil, "", platform.AgentErr(err.Error())
	}
	fail := func(err error) (*acpClient, string, *ModelConfig, string, error) {
		client.shutdown()
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, "", nil, "", platform.AgentErr("ACP agent handshake timed out")
		}
		return nil, "", nil, "", platform.AgentErr(err.Error())
	}
	if err := client.initialize(ctx); err != nil {
		return fail(err)
	}
	sid, models, err := client.sessionNew(ctx, cwd)
	if err != nil {
		return fail(err)
	}
	// A resumed backend session can still hold a prompt from a prior process; clear it.
	_ = client.cancel(sid)
	client.clearCancelled()
	return client, sid, models, token, nil
}

// pump applies the agent's events to the live chat until the agent exits.
func (m *Manager) pump(l *liveChat) {
	k := key{l.project, l.chat}
	for {
		ev, _ := l.client.events.recv(0)
		if ev.Kind != evAgentExited {
			if l.closed.Load() {
				return
			}
			m.applyEvent(l, ev)
			continue
		}
		// Events that raced the exit (a prompt_ended) still land first.
		deadline := time.Now().Add(50 * time.Millisecond)
		for {
			left := time.Until(deadline)
			if left <= 0 {
				break
			}
			ev, ok := l.client.events.recv(left)
			if !ok {
				break
			}
			if ev.Kind != evAgentExited {
				m.applyEvent(l, ev)
			}
		}
		m.noteAgentExit(k)
		return
	}
}

func checkIDs(project, chat string) error {
	if !ValidProjectID(project) {
		return platform.BadReq("invalid project id: " + project)
	}
	if !ValidChatID(chat) {
		return platform.BadReq("invalid chat id: " + chat)
	}
	return nil
}

func (m *Manager) clearReservation(k key, s *starting) {
	m.mu.Lock()
	if e := m.chats[k]; e != nil && e.starting == s {
		delete(m.chats, k)
	}
	m.mu.Unlock()
	s.finish()
}

// noteError: a failed spawn or handshake is an error chunk in the transcript, not a hung entry.
func (m *Manager) noteError(project, chat, message string) {
	if err := AppendChunk(m.stateDir, project, chat, Chunk{Type: ErrorChunk, Message: message}); err != nil {
		fmt.Fprintf(os.Stderr, "orso: failed to write chat error for %s/%s: %v\n", project, chat, err)
	}
}

// toChunks maps an ACP event to the chunks the browser renders (src/chat/normalize.rs).
func toChunks(ev acpEvent) []Chunk {
	c := Chunk{SessionID: ev.SessionID}
	switch ev.Kind {
	case "agent_message_chunk":
		c.Type, c.Text = TextDelta, ev.Text
	case "agent_thought_chunk":
		c.Type, c.Text = ThoughtDelta, ev.Text
	case "user_message_chunk":
		c.Type, c.Text = UserText, ev.Text
	case "tool_call", "tool_call_update":
		c.Type, c.ToolCall = ToolCall, withoutDiscriminator(ev.Update)
		if ev.Kind == "tool_call_update" {
			c.Type = ToolCallUpdate
		}
	case "plan":
		var u map[string]json.RawMessage
		_ = json.Unmarshal(ev.Update, &u)
		c.Type, c.Entries = Plan, u["entries"]
	case evPermission:
		c.Type, c.RequestID, c.ToolCall, c.Options = Permission, ev.RequestID, ev.ToolCall, ev.Options
	case evQuestion:
		c.Type, c.RequestID, c.Message, c.Update = Question, ev.RequestID, ev.Text, ev.Update
	case evPromptEnded:
		c.Type, c.StopReason = TurnEnd, ev.StopReason
	case evUnknown:
		c.Type, c.Update = Unknown, ev.Update
	default: // session_end and agent_exited feed status, not the transcript
		return nil
	}
	return []Chunk{c}
}

// withoutDiscriminator is the ACP update minus its sessionUpdate key, other keys in order.
func withoutDiscriminator(update json.RawMessage) json.RawMessage {
	dec := json.NewDecoder(strings.NewReader(string(update)))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return update
	}
	out := []byte{'{'}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return update
		}
		var val json.RawMessage
		if dec.Decode(&val) != nil {
			return update
		}
		if tok == "sessionUpdate" {
			continue
		}
		if len(out) > 1 {
			out = append(out, ',')
		}
		k, _ := marshal(tok)
		out = append(append(append(out, k...), ':'), val...)
	}
	return append(out, '}')
}

func (m *Manager) applyEvent(l *liveChat, ev acpEvent) {
	if l.closed.Load() {
		return
	}
	drafting := l.drafting.Load()
	chunks := toChunks(ev)
	if ev.Kind == evPromptEnded && !drafting {
		// Clear before turn_end is recorded so no reader sees turn_end with running still true.
		l.running.Store(false)
	}
	for _, c := range chunks {
		if drafting {
			if c.Type == TextDelta {
				l.draftMu.Lock()
				l.draftBuf.WriteString(c.Text)
				l.draftMu.Unlock()
			}
			continue
		}
		l.record(c)
	}
	if ev.Kind == evQuestion {
		if drafting { // nobody sees a draft ask's chat
			go func() { _ = l.client.answerPermission(ev.RequestID, false) }()
		} else {
			m.events.Emit("chat.permission", map[string]any{"projectId": l.project, "chatId": l.chat})
		}
	}
	if ev.Kind == evPermission {
		switch {
		case drafting: // draft asks must not edit; refuse tools so the agent only answers
			go func() { _ = l.client.answerPermission(ev.RequestID, false) }()
		case m.autoApproves(l.project):
			go func() { _ = l.client.answerPermission(ev.RequestID, true) }()
		default:
			m.events.Emit("chat.permission", map[string]any{"projectId": l.project, "chatId": l.chat})
		}
	}
	if ev.Kind == evPromptEnded {
		if drafting {
			l.running.Store(false)
		} else {
			m.noteTurnEnd(l, ev.SessionID, ev.StopReason)
		}
	}
}

// noteTurnEnd emits chat.turn and runs the hook; shared by prompt_ended and the cancel latch.
func (m *Manager) noteTurnEnd(l *liveChat, sid, reason string) {
	l.running.Store(false)
	ended := TurnEnded{ProjectID: l.project, ChatID: l.chat, SessionID: sid, StopReason: reason,
		Summary: l.lastTurnText(), Cwd: l.cwd}
	m.hookMu.Lock()
	hook := m.onTurnEnd
	m.hookMu.Unlock()
	m.events.Emit("chat.turn", map[string]any{"projectId": l.project, "chatId": l.chat})
	if hook != nil {
		hook(ended)
	}
}

// dispatch records shown (or text) as the user's chunk and runs text as an ACP prompt.
func (m *Manager) dispatch(l *liveChat, text, shown string, recordUser bool) {
	l.generation.Add(1)
	l.running.Store(true)
	if recordUser {
		if shown == "" {
			shown = text
		}
		l.record(Chunk{Type: UserText, SessionID: l.acpSessionID, Text: shown})
	}
	if l.cancel.Load() {
		l.record(Chunk{Type: TurnEnd, SessionID: l.acpSessionID, StopReason: "cancelled"})
		m.noteTurnEnd(l, l.acpSessionID, "cancelled")
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	task := &promptTask{cancel: cancel}
	l.promptsMu.Lock()
	if l.closed.Load() {
		l.promptsMu.Unlock()
		cancel()
		return
	}
	replaced := false
	kept := l.prompts[:0]
	for _, t := range l.prompts {
		if !t.done.Load() {
			replaced = true
			t.cancel()
			kept = append(kept, t)
		}
	}
	l.prompts = append(kept, task)
	l.promptsMu.Unlock()

	stopped := func() bool { return l.closed.Load() || l.cancel.Load() }
	go func() {
		defer task.done.Store(true)
		if replaced {
			// The previous prompt may still sit in the agent; cancel it before writing another.
			_ = l.client.cancel(l.acpSessionID)
			if !stopped() {
				l.client.clearCancelled()
			}
		}
		err := promptWhenFree(ctx, l.client, l.acpSessionID, text, stopped)
		if err == nil || ctx.Err() != nil || l.closed.Load() {
			return
		}
		fmt.Fprintf(os.Stderr, "orso: ACP prompt failed: %v\n", err)
		if agentGone(err.Error()) {
			m.noteAgentExit(key{l.project, l.chat})
		} else {
			l.record(Chunk{Type: ErrorChunk, Message: err.Error()})
		}
	}()
}

// noteAgentExit: process death is one error chunk, then the live entry is dropped.
func (m *Manager) noteAgentExit(k key) {
	l := m.live(k.project, k.chat)
	if l == nil || l.exited.Swap(true) {
		return
	}
	l.record(Chunk{Type: ErrorChunk, Message: "ACP agent exited"})
	m.Forget(k.project, k.chat)
}

func (m *Manager) liveOrErr(project, chat string) (*liveChat, error) {
	l := m.live(project, chat)
	if l == nil {
		return nil, errNotLive()
	}
	// A stop latches the chat until the user sends again.
	l.cancel.Store(false)
	l.client.clearCancelled()
	return l, nil
}

func (m *Manager) SendMessage(project, chat, text string) error {
	l, err := m.liveOrErr(project, chat)
	if err == nil {
		m.dispatch(l, text, "", true)
	}
	return err
}

// SendMessageDisplayed records shown instead of prompt: a sync chat sends the agent its full
// instructions and shows the writer only the plain-language intro.
func (m *Manager) SendMessageDisplayed(project, chat, prompt, shown string) error {
	l, err := m.liveOrErr(project, chat)
	if err == nil {
		m.dispatch(l, prompt, shown, true)
	}
	return err
}

// SendMessageHidden records no user chunk at all: the prompt is the daemon's.
func (m *Manager) SendMessageHidden(project, chat, prompt string) error {
	l, err := m.liveOrErr(project, chat)
	if err == nil {
		m.dispatch(l, prompt, "", false)
	}
	return err
}

// DraftCheckpointSubject asks the live agent for a one-line checkpoint subject after a dirty
// turn, hidden from the transcript and the turn-end hook. ok=false when the chat is busy or
// gone, the ask times out, or the reply has no usable subject.
func (m *Manager) DraftCheckpointSubject(project, chat string, files []string) (string, bool) {
	if len(files) == 0 {
		return "", false
	}
	l := m.live(project, chat)
	if l == nil || l.exited.Load() || l.running.Load() || l.drafting.Swap(true) {
		return "", false
	}
	l.draftMu.Lock()
	l.draftBuf.Reset()
	l.draftMu.Unlock()
	l.generation.Add(1)
	l.running.Store(true)
	l.cancel.Store(false)
	l.client.clearCancelled()

	ctx, cancel := context.WithTimeout(context.Background(), draftSubjectTimeout)
	err := promptWhenFree(ctx, l.client, l.acpSessionID, draftSubjectPrompt(files), l.cancel.Load)
	cancel()
	if err == nil {
		// prompt can return before the pump has applied the text and turn_end.
		for deadline := time.Now().Add(time.Second); l.running.Load() && time.Now().Before(deadline); {
			time.Sleep(10 * time.Millisecond)
		}
	} else {
		_ = l.client.cancel(l.acpSessionID)
		l.client.clearCancelled()
	}
	l.draftMu.Lock()
	text := l.draftBuf.String()
	l.draftMu.Unlock()
	l.drafting.Store(false)
	l.running.Store(false)
	if err != nil {
		return "", false
	}
	return checkpoints.CheckpointSubjectFromDraft(text)
}

// Cancel latches cancel for a live chat or one still handshaking; a live agent's in-flight
// prompts end cancelled. With no chat this is a no-op.
func (m *Manager) Cancel(project, chat string) error {
	m.mu.Lock()
	e := m.chats[key{project, chat}]
	var l *liveChat
	switch {
	case e != nil && e.live != nil:
		l = e.live
		l.cancel.Store(true)
	case e != nil:
		e.starting.cancel.Store(true)
	}
	m.mu.Unlock()
	if l != nil {
		if err := l.client.cancel(l.acpSessionID); err != nil {
			return platform.AgentErr(err.Error())
		}
	}
	return nil
}

// Answer replies to a session/request_permission; an id that is not pending still succeeds.
func (m *Manager) Answer(project, chat, requestID string, allow bool) error {
	l := m.live(project, chat)
	if l == nil {
		return errNotLive()
	}
	if err := l.client.answerPermission(requestID, allow); err != nil {
		return platform.AgentErr(err.Error())
	}
	return nil
}

// AnswerQuestion replies to an elicitation/create; an id that is not pending still succeeds.
func (m *Manager) AnswerQuestion(project, chat, requestID, action string, content map[string]any) error {
	l := m.live(project, chat)
	if l == nil {
		return errNotLive()
	}
	if err := l.client.answerQuestion(requestID, action, content); err != nil {
		return platform.AgentErr(err.Error())
	}
	return nil
}

// Models the live session advertises; nil when not live or empty.
func (m *Manager) Models(project, chat string) *ModelConfig {
	l := m.live(project, chat)
	if l == nil {
		return nil
	}
	l.modelsMu.Lock()
	defer l.modelsMu.Unlock()
	if l.models == nil {
		return nil
	}
	cfg := *l.models
	return &cfg
}

// SetModel selects a model on the live ACP session; refused while a turn is open.
func (m *Manager) SetModel(project, chat, modelID string) error {
	waitModelGate(project, chat)
	l := m.live(project, chat)
	if l == nil {
		return errNotLive()
	}
	l.modelsMu.Lock()
	cfg := l.models
	l.modelsMu.Unlock()
	// Already selected: a second cold start can observe the first message's open turn.
	if cfg != nil && cfg.Current == modelID {
		return nil
	}
	l.mu.Lock()
	open := turnOpen(l.history)
	l.mu.Unlock()
	if open {
		return platform.BadReq("Wait for the current turn to finish before changing the model.")
	}
	if cfg == nil {
		return platform.BadReq("This agent does not expose a model list.")
	}
	known := false
	for _, o := range cfg.Options {
		known = known || o.ID == modelID
	}
	if !known {
		return platform.BadReq("Unknown model: " + modelID)
	}
	refreshed, err := l.client.setConfigOption(context.Background(), l.acpSessionID, cfg.ConfigID, modelID)
	if err != nil {
		return platform.AgentErr(err.Error())
	}
	l.modelsMu.Lock()
	defer l.modelsMu.Unlock()
	if refreshed != nil {
		l.models = refreshed
	} else if l.models != nil {
		next := *l.models
		next.Current = modelID
		l.models = &next
	}
	return nil
}

// Forget drops a live chat (killing its agent) or a handshake still starting, which then
// does not publish.
func (m *Manager) Forget(project, chat string) {
	k := key{project, chat}
	m.mu.Lock()
	e := m.chats[k]
	delete(m.chats, k)
	m.mu.Unlock()
	switch {
	case e != nil && e.live != nil:
		e.live.close()
	case e != nil:
		e.starting.abandoned.Store(true)
		e.starting.cancel.Store(true)
		e.starting.finish()
	}
	m.wakeStream(k)
}

// streamWaiter is closed the next time this chat becomes live or is forgotten. Take it before
// re-checking, so a publish between the check and the wait is not missed.
func (m *Manager) streamWaiter(project, chat string) <-chan struct{} {
	m.wakeMu.Lock()
	defer m.wakeMu.Unlock()
	k := key{project, chat}
	ch, ok := m.wake[k]
	if !ok {
		ch = make(chan struct{})
		m.wake[k] = ch
	}
	return ch
}

func (m *Manager) wakeStream(k key) {
	m.wakeMu.Lock()
	defer m.wakeMu.Unlock()
	if ch, ok := m.wake[k]; ok {
		close(ch)
		delete(m.wake, k)
	}
}

// History is the live history when a chat is running, otherwise the transcript file.
func (m *Manager) History(project, chat string) []Chunk {
	if l := m.live(project, chat); l != nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		return append([]Chunk{}, l.history...)
	}
	return LoadTranscript(m.stateDir, project, chat)
}

// Record appends a daemon-authored chunk (a checkpoint): to the live chat, else the file.
func (m *Manager) Record(project, chat string, c Chunk) {
	if l := m.live(project, chat); l != nil {
		l.record(c)
	} else if err := AppendChunk(m.stateDir, project, chat, c); err != nil {
		fmt.Fprintf(os.Stderr, "orso: failed to write chat chunk for %s/%s: %v\n", project, chat, err)
	}
}

// Subscribe is replay plus the live stream; ok=false when the chat has no process.
func (m *Manager) Subscribe(project, chat string) (Subscription, bool) {
	l := m.live(project, chat)
	if l == nil {
		return Subscription{}, false
	}
	s := &subscriber{ch: make(chan Wired, broadcastCap)}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed.Load() {
		return Subscription{}, false
	}
	l.subs[s] = struct{}{}
	cancel := func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if !s.closed {
			delete(l.subs, s)
			s.closed = true
			close(s.ch)
		}
	}
	return Subscription{Replay: append([]Chunk{}, l.history...), C: s.ch, Cancel: cancel}, true
}

func (m *Manager) IsLive(project, chat string) bool { return m.live(project, chat) != nil }

// AnyLive: any chat of project is live or still handshaking.
func (m *Manager) AnyLive(project string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k := range m.chats {
		if k.project == project {
			return true
		}
	}
	return false
}

// HookToken is the live agent's ORSO_HOOK_TOKEN; ok=false while handshaking.
func (m *Manager) HookToken(project, chat string) (string, bool) {
	if l := m.live(project, chat); l != nil {
		return l.hookToken, true
	}
	return "", false
}

func (m *Manager) IsRunning(project, chat string) bool {
	l := m.live(project, chat)
	return l != nil && l.running.Load()
}

// Generation counts the prompts this chat has dispatched.
func (m *Manager) Generation(project, chat string) (uint64, bool) {
	if l := m.live(project, chat); l != nil {
		return l.generation.Load(), true
	}
	return 0, false
}

// AnyRunning: a prompt is in flight in some chat of project (an idle agent does not count).
func (m *Manager) AnyRunning(project string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.chats {
		if e.live != nil && e.live.project == project && e.live.running.Load() {
			return true
		}
	}
	return false
}

// AnyWorking: closing Orso now would lose an agent's work in project. That is a prompt in flight, or an
// agent still starting: the message that started it is recorded only afterwards.
func (m *Manager) AnyWorking(project string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, e := range m.chats {
		if k.project == project && (e.starting != nil || e.live != nil && e.live.running.Load()) {
			return true
		}
	}
	return false
}

// TokenMatches: token is a live chat agent's hook token in project.
func (m *Manager) TokenMatches(project, token string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, e := range m.chats {
		if e.live != nil && e.live.project == project &&
			subtle.ConstantTimeCompare([]byte(token), []byte(e.live.hookToken)) == 1 {
			return true
		}
	}
	return false
}

// StopProject cancels and drops every chat agent of a project (project delete). The project is
// marked stopping first; a start fails until the mark is cleared, which happens under the map
// lock only once the project has no entries.
func (m *Manager) StopProject(project string) {
	m.mu.Lock()
	m.stopping[project] = true
	m.mu.Unlock()
	for {
		m.mu.Lock()
		var batch []*entry
		for k, e := range m.chats {
			if k.project == project {
				batch = append(batch, e)
				delete(m.chats, k)
			}
		}
		if len(batch) == 0 {
			delete(m.stopping, project)
			m.mu.Unlock()
			return
		}
		m.mu.Unlock()
		m.pauseStopForTest()
		for _, e := range batch {
			m.teardown(e)
		}
	}
}

// Shutdown cancels and drops every chat; handshakes in flight do not publish.
func (m *Manager) Shutdown() {
	m.shut.Store(true)
	m.mu.Lock()
	entries := m.chats
	m.chats = map[key]*entry{}
	m.mu.Unlock()
	for _, e := range entries {
		m.teardown(e)
	}
}

func (m *Manager) teardown(e *entry) {
	if e.live != nil {
		e.live.cancel.Store(true)
		_ = e.live.client.cancel(e.live.acpSessionID)
		e.live.close()
		return
	}
	e.starting.cancel.Store(true)
	e.starting.finish()
}

func (m *Manager) pauseStopForTest() {
	m.gateMu.Lock()
	gate := m.stopGate
	m.stopGate = nil
	m.gateMu.Unlock()
	if gate != nil {
		close(gate.entered)
		<-gate.release
	}
}

func (m *Manager) live(project, chat string) *liveChat {
	m.mu.Lock()
	defer m.mu.Unlock()
	if e := m.chats[key{project, chat}]; e != nil {
		return e.live
	}
	return nil
}

// ModelGate is the test seam for two cold POST …/message calls: both block inside SetModel
// until ReleaseFirst / ReleaseRest. Close releases anyone still waiting.
type ModelGate struct {
	project, chat string
	entered       atomic.Int64
	first, rest   chan struct{}
	firstOnce     sync.Once
	restOnce      sync.Once
}

var modelGate struct {
	sync.Mutex
	g *ModelGate
}

// ArmModelGate arms the gate for one chat; a later arm replaces it.
func ArmModelGate(project, chat string) *ModelGate {
	g := &ModelGate{project: project, chat: chat, first: make(chan struct{}), rest: make(chan struct{})}
	modelGate.Lock()
	modelGate.g = g
	modelGate.Unlock()
	return g
}

func (g *ModelGate) Entered() int  { return int(g.entered.Load()) }
func (g *ModelGate) ReleaseFirst() { g.firstOnce.Do(func() { close(g.first) }) }
func (g *ModelGate) ReleaseRest()  { g.restOnce.Do(func() { close(g.rest) }) }
func (g *ModelGate) Close() {
	modelGate.Lock()
	if modelGate.g == g {
		modelGate.g = nil
	}
	modelGate.Unlock()
	g.ReleaseFirst()
	g.ReleaseRest()
}

func waitModelGate(project, chat string) {
	modelGate.Lock()
	g := modelGate.g
	modelGate.Unlock()
	if g == nil || g.project != project || g.chat != chat {
		return
	}
	if g.entered.Add(1) == 1 {
		<-g.first
	} else {
		<-g.rest
	}
}

func promptBusy(err string) bool {
	return strings.Contains(strings.ToLower(err), "already has an active acp prompt")
}

// promptWhenFree is client.prompt, waiting out an agent that still has an earlier prompt
// active. On the first busy reply it sends session/cancel once, then retries with backoff until
// busyRetryBudget runs out (busyMessage). When stopped, the next attempt is latched so the turn
// ends cancelled instead of retrying.
func promptWhenFree(ctx context.Context, c *acpClient, sid, text string, stopped func() bool) error {
	deadline := time.Now().Add(busyRetryBudget)
	delay := busyRetryFirst
	nudged := false
	for {
		err := c.prompt(ctx, sid, text)
		if err == nil || !promptBusy(err.Error()) {
			return err
		}
		if stopped() {
			c.markCancelled()
			continue
		}
		if time.Now().Add(delay).After(deadline) {
			fmt.Fprintf(os.Stderr, "orso: ACP agent stayed busy: %v\n", err)
			return errors.New(busyMessage)
		}
		if !nudged {
			nudged = true
			_ = c.cancel(sid)
			if !stopped() {
				c.clearCancelled()
			}
		}
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
		delay = min(delay*2, busyRetryMax)
	}
}

// draftSubjectPrompt is the hidden ask after a dirty turn: one COMMIT: line, no tools.
func draftSubjectPrompt(files []string) string {
	lines := []string{
		"The app is about to save your edits as a checkpoint.",
		"Reply with only one line in this exact form (no other text):",
		"COMMIT: <short imperative summary of what changed>",
		"Keep it under 72 characters. Do not use tools. Changed files:",
	}
	for i, p := range files {
		if i == 20 {
			lines = append(lines, fmt.Sprintf("- …and %d more", len(files)-20))
			break
		}
		lines = append(lines, "- "+p)
	}
	return strings.Join(lines, "\n")
}

// truncateRunes keeps at most max runes, ending in … when cut.
func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}
