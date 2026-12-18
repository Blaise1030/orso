package chat

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func spawnFake(t *testing.T, extra ...string) (*acpClient, string) {
	t.Helper()
	argv := fakeArgv(extra...)
	c := must(spawnACP(argv[0], argv[1:], os.TempDir(), nil))
	t.Cleanup(c.shutdown)
	ctx := context.Background()
	must(0, c.initialize(ctx))
	sid, _, err := c.sessionNew(ctx, os.TempDir())
	must(0, err)
	return c, sid
}

// next waits up to 15 s for an event.
func next(t *testing.T, c *acpClient) acpEvent {
	t.Helper()
	ev, ok := c.events.recv(15 * time.Second)
	if !ok {
		t.Fatal("timed out waiting for an ACP event")
	}
	return ev
}

func TestInitializeAndSessionNewAgainstFakeAgent(t *testing.T) {
	_, sid := spawnFake(t)
	if sid == "" {
		t.Fatal("empty session id")
	}
}

func TestACPClientPromptReceivesSessionUpdate(t *testing.T) {
	c, sid := spawnFake(t)
	if sid != "fake-session-1" {
		t.Fatal(sid)
	}
	must(0, c.prompt(context.Background(), sid, "hi"))
	var text strings.Builder
	for {
		ev := next(t, c)
		if ev.Kind == "agent_message_chunk" {
			text.WriteString(ev.Text)
		}
		if ev.Kind == evPromptEnded {
			if ev.StopReason != "end_turn" {
				t.Fatal(ev.StopReason)
			}
			break
		}
	}
	if !strings.Contains(text.String(), "fake reply: hi") {
		t.Fatal(text.String())
	}
}

func promptAndAnswer(t *testing.T, c *acpClient, sid, text string, allow bool) string {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- c.prompt(context.Background(), sid, text) }()
	var body strings.Builder
	requestID := ""
	for requestID == "" {
		ev := next(t, c)
		switch ev.Kind {
		case evPermission:
			requestID = ev.RequestID
		case "agent_message_chunk":
			body.WriteString(ev.Text)
		case evPromptEnded:
			t.Fatal("no permission request")
		}
	}
	must(0, c.answerPermission(requestID, allow))
	for {
		ev := next(t, c)
		if ev.Kind == "agent_message_chunk" {
			body.WriteString(ev.Text)
		}
		if ev.Kind == evPromptEnded {
			break
		}
	}
	must(0, <-done)
	return body.String()
}

func TestACPClientAllowAnswersPermissionWithTheAllowOption(t *testing.T) {
	c, sid := spawnFake(t)
	if text := promptAndAnswer(t, c, sid, "needs permission", true); !strings.Contains(text, "permission outcome: selected:allow") {
		t.Fatal(text)
	}
}

func TestACPClientPrefersOnceOptionsWhateverTheOrder(t *testing.T) { // Go-only: the "ordered" fake
	c, sid := spawnFake(t)
	if text := promptAndAnswer(t, c, sid, "ordered permission", true); !strings.Contains(text, "selected:once") {
		t.Fatal(text)
	}
}

func TestACPClientCancelDuringInFlightPrompt(t *testing.T) {
	c, sid := spawnFake(t)
	done := make(chan error, 1)
	go func() { done <- c.prompt(context.Background(), sid, "slow please") }()
	for ev := next(t, c); !(ev.Kind == "agent_message_chunk" && ev.Text == "slow started"); ev = next(t, c) {
	}
	must(0, c.cancel(sid))
	select {
	case err := <-done:
		must(0, err)
	case <-time.After(10 * time.Second):
		t.Fatal("prompt did not finish after cancel")
	}
	for {
		if ev := next(t, c); ev.Kind == evPromptEnded {
			if ev.StopReason != "cancelled" {
				t.Fatal(ev.StopReason)
			}
			return
		}
	}
}

func TestACPClientPermissionWithoutAllowOptionIsCancelled(t *testing.T) {
	c, sid := spawnFake(t)
	if text := promptAndAnswer(t, c, sid, "no_allow permission please", true); !strings.Contains(text, "permission outcome: cancelled") {
		t.Fatal(text)
	}
}

func TestACPClientCancelIsAccepted(t *testing.T) {
	c, sid := spawnFake(t)
	must(0, c.cancel(sid))
}

func TestCancelCompletesEveryInFlightPrompt(t *testing.T) {
	c, sid := spawnFake(t)
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- c.prompt(context.Background(), sid, "stuck one") }()
	go func() { second <- c.prompt(context.Background(), sid, "stuck two") }()
	deadline := time.Now().Add(2 * time.Second)
	for c.inFlightPromptCount() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("second prompt never registered (in flight: %d)", c.inFlightPromptCount())
		}
		time.Sleep(10 * time.Millisecond)
	}
	must(0, c.cancel(sid))
	for _, ch := range []chan error{first, second} {
		select {
		case err := <-ch:
			must(0, err)
		case <-time.After(2 * time.Second):
			t.Fatal("prompt still waiting after cancel")
		}
	}
	cancelled := 0
	for {
		ev, ok := c.events.recv(200 * time.Millisecond)
		if !ok {
			break
		}
		if ev.Kind == evPromptEnded && ev.StopReason == "cancelled" {
			cancelled++
		}
	}
	if cancelled != 2 {
		t.Fatalf("both prompts must end cancelled, got %d", cancelled)
	}
}

func TestPromptAfterCancelEmitsCancelledWithoutSessionPrompt(t *testing.T) {
	c, sid := spawnFake(t)
	must(0, c.cancel(sid))
	done := make(chan error, 1)
	go func() { done <- c.prompt(context.Background(), sid, "stuck after stop") }()
	select {
	case err := <-done:
		must(0, err)
	case <-time.After(2 * time.Second):
		t.Fatal("prompt waited on the agent after cancel")
	}
	sawStuck, sawCancelled := false, false
	for {
		ev, ok := c.events.recv(200 * time.Millisecond)
		if !ok {
			break
		}
		sawStuck = sawStuck || ev.Kind == "agent_message_chunk" && strings.Contains(ev.Text, "stuck")
		sawCancelled = sawCancelled || ev.Kind == evPromptEnded && ev.StopReason == "cancelled"
	}
	if !sawCancelled || sawStuck {
		t.Fatalf("cancelled=%v stuck=%v", sawCancelled, sawStuck)
	}
}

// askAndAnswer prompts "ask me", waits for the question, answers it with answer, and returns
// the agent's reply text.
func askAndAnswer(t *testing.T, c *acpClient, sid string, answer func(requestID string)) string {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- c.prompt(context.Background(), sid, "ask me") }()
	var body strings.Builder
	for {
		ev := next(t, c)
		switch ev.Kind {
		case evQuestion:
			if ev.Text != "Pick a colour" || !strings.Contains(string(ev.Update), `"q0"`) {
				t.Fatalf("question event: %+v", ev)
			}
			answer(ev.RequestID)
		case "agent_message_chunk":
			body.WriteString(ev.Text)
		}
		if ev.Kind == evPromptEnded {
			must(0, <-done)
			return body.String()
		}
	}
}

func TestACPClientAnswersAQuestionWithTheChosenValue(t *testing.T) {
	c, sid := spawnFake(t)
	text := askAndAnswer(t, c, sid, func(id string) {
		must(0, c.answerQuestion(id, "accept", map[string]any{"q0": "Blue"}))
	})
	if !strings.Contains(text, `question answer: accept {"q0": "Blue"}`) {
		t.Fatal(text)
	}
	if ids := c.pendingPermissionIDs(); len(ids) != 0 {
		t.Fatal(ids)
	}
}

func TestACPClientDeclinesAQuestionWithoutContent(t *testing.T) {
	c, sid := spawnFake(t)
	text := askAndAnswer(t, c, sid, func(id string) { must(0, c.answerQuestion(id, "decline", nil)) })
	if !strings.Contains(text, "question answer: decline null") {
		t.Fatal(text)
	}
}

func TestACPClientStopCancelsAnOpenQuestion(t *testing.T) {
	c, sid := spawnFake(t)
	done := make(chan error, 1)
	go func() { done <- c.prompt(context.Background(), sid, "ask me") }()
	for ev := next(t, c); ev.Kind != evQuestion; ev = next(t, c) {
	}
	if ids := c.pendingPermissionIDs(); len(ids) != 1 {
		t.Fatal(ids)
	}
	must(0, c.cancel(sid))
	must(0, <-done)
	if ids := c.pendingPermissionIDs(); len(ids) != 0 {
		t.Fatal(ids)
	}
}

func TestQuestionChunkRoundTrips(t *testing.T) {
	c := Chunk{Type: Question, SessionID: "s", RequestID: "9001", Message: "Pick",
		Update: json.RawMessage(`{"type":"object","properties":{}}`)}
	data := must(marshal(c))
	jsonEq(t, c, `{"type":"question","session_id":"s","request_id":"9001","message":"Pick","requested_schema":{"type":"object","properties":{}}}`)
	var back Chunk
	must(0, json.Unmarshal(data, &back))
	if back.Type != Question || back.Message != "Pick" || string(back.Update) != `{"type":"object","properties":{}}` {
		t.Fatalf("%+v", back)
	}
}

// replyTo sends text and collects the fake agent's reply (it echoes every prompt block).
func replyTo(t *testing.T, c *acpClient, sid, text string) string {
	t.Helper()
	must(0, c.prompt(context.Background(), sid, text))
	var out strings.Builder
	for {
		ev := next(t, c)
		if ev.Kind == "agent_message_chunk" {
			out.WriteString(ev.Text)
		}
		if ev.Kind == evPromptEnded {
			return out.String()
		}
	}
}

func TestTheGuideGoesWithTheFirstTurnOnly(t *testing.T) {
	c, sid := spawnFake(t)
	c.guide = "GUIDE-MARK: run orso ctl"
	// The person's text comes first, so an agent that reads a leading /command still sees it.
	if first := replyTo(t, c, sid, "/review hi"); !strings.Contains(first, "GUIDE-MARK") || strings.Index(first, "/review hi") > strings.Index(first, "GUIDE-MARK") {
		t.Fatalf("first turn should carry the message, then the guide: %q", first)
	}
	if second := replyTo(t, c, sid, "again"); strings.Contains(second, "GUIDE-MARK") {
		t.Fatalf("the guide went again: %q", second)
	}
}

// The Manager hands its guide to every chat's agent, so a chat agent knows the orso ctl commands
// (it never had them before: only the terminal providers were given the guide).
func TestAChatsAgentGetsTheManagersGuide(t *testing.T) {
	e := newEnv(t)
	e.chats.Guide = "GUIDE-MARK: run orso ctl"
	id := e.createChat(t, "")
	e.message(t, id, "hi")
	e.waitText(t, id, "GUIDE-MARK")
}
