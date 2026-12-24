package chat

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

func newManager(t *testing.T) *Manager {
	m := NewManager(&platform.EventBus{}, filepath.Join(t.TempDir(), "state"))
	t.Cleanup(m.Shutdown)
	return m
}

func waitUntil(t *testing.T, m *Manager, project, chat string, pred func([]Chunk) bool) []Chunk {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		h := m.History(project, chat)
		if pred(h) {
			return h
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for chat history: %+v", h)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

func pidOf(h []Chunk) string {
	for _, c := range h {
		if pid, ok := strings.CutPrefix(c.Text, "pid:"); c.Type == TextDelta && ok && strings.TrimSpace(pid) != "" {
			return strings.TrimSpace(pid)
		}
	}
	return ""
}

func replied(h []Chunk, needle string) bool {
	for _, c := range h {
		if c.Type == TextDelta && strings.Contains(c.Text, needle) {
			return true
		}
	}
	return false
}

func ended(reason string) func([]Chunk) bool {
	return func(h []Chunk) bool {
		for _, c := range h {
			if c.Type == TurnEnd && (reason == "" || c.StopReason == reason) {
				return true
			}
		}
		return false
	}
}

func errorsOf(h []Chunk) []string {
	out := []string{}
	for _, c := range h {
		if c.Type == ErrorChunk {
			out = append(out, c.Message)
		}
	}
	return out
}

func start(t *testing.T, m *Manager, chat string) {
	t.Helper()
	must(0, m.Start("proj", chat, os.TempDir(), fakeArgv(), nil))
}

func TestStreamWaiterWakesWithoutPolling(t *testing.T) {
	m := newManager(t)
	began := time.Now()
	wake := m.streamWaiter("proj", "chat-1")
	go m.wakeStream(key{"proj", "chat-1"})
	select {
	case <-wake:
	case <-time.After(80 * time.Millisecond):
		t.Fatal("waiter should wake well under 100ms")
	}
	if time.Since(began) >= 100*time.Millisecond {
		t.Fatal("idle wake waited out the old 100ms poll")
	}
}

func TestTwoChatsSameProjectAreBothLive(t *testing.T) {
	m := newManager(t)
	var wg sync.WaitGroup
	for _, c := range []string{"chat-a", "chat-b"} {
		wg.Add(1)
		go func() { defer wg.Done(); start(t, m, c) }()
	}
	wg.Wait()
	if !m.IsLive("proj", "chat-a") || !m.IsLive("proj", "chat-b") || !m.AnyLive("proj") {
		t.Fatal("not live")
	}
	must(0, m.SendMessage("proj", "chat-a", "show-pid one"))
	must(0, m.SendMessage("proj", "chat-b", "show-pid two"))
	a := pidOf(waitUntil(t, m, "proj", "chat-a", func(h []Chunk) bool { return pidOf(h) != "" }))
	b := pidOf(waitUntil(t, m, "proj", "chat-b", func(h []Chunk) bool { return pidOf(h) != "" }))
	if a == b {
		t.Fatal("the two chats shared one ACP process")
	}
}

func TestSendMessageStreamsTextDeltaThenTurnEnd(t *testing.T) {
	m := newManager(t)
	start(t, m, "chat-1")
	must(0, m.SendMessage("proj", "chat-1", "hi"))
	h := waitUntil(t, m, "proj", "chat-1", func(h []Chunk) bool { return replied(h, "fake reply: hi") && ended("end_turn")(h) })
	deltaAt, endAt := -1, -1
	for i, c := range h {
		if deltaAt < 0 && c.Type == TextDelta && strings.Contains(c.Text, "fake reply: hi") {
			deltaAt = i
		}
		if endAt < 0 && c.Type == TurnEnd && c.StopReason == "end_turn" {
			endAt = i
		}
	}
	if deltaAt >= endAt {
		t.Fatalf("%+v", h)
	}
	// The process stays up, but nothing runs until the next prompt.
	if !m.AnyLive("proj") || m.AnyRunning("proj") {
		t.Fatal("live/running")
	}
}

func TestCancelEndsTurn(t *testing.T) {
	m := newManager(t)
	start(t, m, "chat-1")
	must(0, m.SendMessage("proj", "chat-1", "slow please"))
	waitUntil(t, m, "proj", "chat-1", func(h []Chunk) bool { return replied(h, "slow started") })
	must(0, m.Cancel("proj", "chat-1"))
	h := waitUntil(t, m, "proj", "chat-1", ended("cancelled"))
	if !replied(h, "slow started") {
		t.Fatalf("%+v", h)
	}
}

// lingering starts chat-1 and leaves a linger turn running in the fake agent.
func lingering(t *testing.T, m *Manager, text string) {
	start(t, m, "chat-1")
	must(0, m.SendMessage("proj", "chat-1", text))
	waitUntil(t, m, "proj", "chat-1", func(h []Chunk) bool { return replied(h, "linger started") })
}

func nextOrError(h []Chunk) bool { return replied(h, "fake reply: next") || len(errorsOf(h)) > 0 }

func TestSendWhilePreviousPromptLingersWaitsForTheAgent(t *testing.T) {
	m := newManager(t)
	lingering(t, m, "linger")
	must(0, m.SendMessage("proj", "chat-1", "next"))
	if h := waitUntil(t, m, "proj", "chat-1", nextOrError); len(errorsOf(h)) > 0 {
		t.Fatalf("%+v", h)
	}
}

func TestSendAfterStopWaitsForTheAgentToFinishCancelling(t *testing.T) {
	m := newManager(t)
	lingering(t, m, "linger")
	must(0, m.Cancel("proj", "chat-1"))
	waitUntil(t, m, "proj", "chat-1", ended("cancelled"))
	must(0, m.SendMessage("proj", "chat-1", "next"))
	if h := waitUntil(t, m, "proj", "chat-1", nextOrError); len(errorsOf(h)) > 0 {
		t.Fatalf("%+v", h)
	}
}

func TestDraftWhileAgentIsBusyDoesNotBreakTheNextSend(t *testing.T) {
	m := newManager(t)
	lingering(t, m, "linger")
	must(0, m.Cancel("proj", "chat-1"))
	waitUntil(t, m, "proj", "chat-1", ended("cancelled"))
	// Still busy for the whole (test) draft timeout: the ask gives up.
	if s, ok := m.DraftCheckpointSubject("proj", "chat-1", []string{"a.md"}); ok {
		t.Fatal(s)
	}
	must(0, m.SendMessage("proj", "chat-1", "next"))
	if h := waitUntil(t, m, "proj", "chat-1", nextOrError); len(errorsOf(h)) > 0 {
		t.Fatalf("%+v", h)
	}
}

func TestSendGivesUpWithAFriendlyErrorWhenTheAgentStaysBusy(t *testing.T) {
	m := newManager(t)
	lingering(t, m, "linger-long")
	must(0, m.SendMessage("proj", "chat-1", "next"))
	h := waitUntil(t, m, "proj", "chat-1", func(h []Chunk) bool { return len(errorsOf(h)) > 0 })
	if !reflect.DeepEqual(errorsOf(h), []string{busyMessage}) || replied(h, "fake reply: next") {
		t.Fatalf("%+v", h)
	}
}

func TestMissingBinaryNotesErrorChunk(t *testing.T) {
	m := newManager(t)
	err := m.Start("proj", "chat-1", os.TempDir(), []string{"/nonexistent-orso-acp-bin"}, nil)
	if err == nil || m.IsLive("proj", "chat-1") || m.AnyLive("proj") {
		t.Fatalf("%v", err)
	}
	h := m.History("proj", "chat-1")
	if last := h[len(h)-1]; last.Type != ErrorChunk || !strings.Contains(last.Message, "nonexistent-orso-acp-bin") {
		t.Fatalf("%v; %+v", err, h)
	}
}

func pidAlive(pid string) bool {
	n, err := strconv.Atoi(pid)
	if err != nil {
		return false
	}
	err = syscall.Kill(n, 0)
	return err == nil || !errors.Is(err, syscall.ESRCH)
}

// A second send used to detach the first prompt task, and forget left the child alive.
func TestForgetReapsChildWhenAPreviousPromptIsStillRunning(t *testing.T) {
	m := newManager(t)
	start(t, m, "chat-1")
	must(0, m.SendMessage("proj", "chat-1", "show-pid"))
	pid := pidOf(waitUntil(t, m, "proj", "chat-1", func(h []Chunk) bool { return pidOf(h) != "" }))
	must(0, m.SendMessage("proj", "chat-1", "stuck"))
	waitUntil(t, m, "proj", "chat-1", func(h []Chunk) bool { return replied(h, "stuck started") })
	must(0, m.SendMessage("proj", "chat-1", "second"))
	m.Forget("proj", "chat-1")
	deadline := time.Now().Add(2 * time.Second)
	for pidAlive(pid) {
		if time.Now().After(deadline) {
			t.Fatalf("pid %s still alive after forget", pid)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(path); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for " + path)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// The first message waits for its agent to start, so a starting agent has work to lose; an idle one hasn't.
func TestAStartingAgentIsWorking(t *testing.T) {
	m := newManager(t)
	gate := filepath.Join(t.TempDir(), "hold")
	started := make(chan error, 1)
	go func() { started <- m.Start("proj", "chat-1", os.TempDir(), fakeArgv("hold:"+gate), nil) }()
	waitFile(t, gate+".ready")
	if !m.AnyWorking("proj") || m.AnyWorking("other") {
		t.Errorf("while starting: AnyWorking = %v here and %v in another project, want true and false", m.AnyWorking("proj"), m.AnyWorking("other"))
	}
	must(0, os.WriteFile(gate+".go", nil, 0o644))
	if err := <-started; err != nil {
		t.Fatal(err)
	}
	if m.AnyWorking("proj") {
		t.Error("an idle agent counts as working")
	}
}

// Forget while session/new is in flight drops the reservation, and the handshake never publishes.
func TestForgetDuringHandshakeDoesNotPublish(t *testing.T) {
	m := newManager(t)
	gate := filepath.Join(t.TempDir(), "hold")
	started := make(chan error, 1)
	go func() { started <- m.Start("proj", "chat-1", os.TempDir(), fakeArgv("hold:"+gate), nil) }()
	waitFile(t, gate+".ready")
	if !m.AnyLive("proj") || m.IsLive("proj", "chat-1") {
		t.Fatal("handshake should count as live for terminal")
	}
	m.Forget("proj", "chat-1")
	if m.AnyLive("proj") {
		t.Fatal("forget left the handshake reservation in place")
	}
	must(0, os.WriteFile(gate+".go", nil, 0o644))
	if err := <-started; err == nil || m.IsLive("proj", "chat-1") || m.AnyLive("proj") {
		t.Fatalf("published after forget: %v", err)
	}
}

// A start that arrives while StopProject is cancelling is rejected.
func TestStopProjectRejectsAStartThatArrivesWhileStopping(t *testing.T) {
	m := newManager(t)
	start(t, m, "chat-a")
	gate := &stopGate{entered: make(chan struct{}), release: make(chan struct{})}
	m.gateMu.Lock()
	m.stopGate = gate
	m.gateMu.Unlock()
	stopped := make(chan struct{})
	go func() { m.StopProject("proj"); close(stopped) }()
	select {
	case <-gate.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("StopProject did not reach its cancel window")
	}
	err := m.Start("proj", "sneak", os.TempDir(), fakeArgv(), nil)
	var pe *platform.Error
	if !errors.As(err, &pe) || pe.Code != "AGENT_ERR" {
		t.Fatalf("start during StopProject should fail, got %v", err)
	}
	close(gate.release)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Fatal("StopProject hung")
	}
	if m.AnyLive("proj") || m.IsLive("proj", "sneak") {
		t.Fatal("still live")
	}
	start(t, m, "after")
	if !m.IsLive("proj", "after") {
		t.Fatal("start after StopProject should work")
	}
}

// The cancel latch records turn_end without an ACP response; it must fire the hook and chat.turn.
func TestCancelLatchEmitsTurnEndHookAndEvent(t *testing.T) {
	m := newManager(t)
	start(t, m, "chat-1")
	var mu sync.Mutex
	var reasons [][2]string
	m.SetOnTurnEnd(func(e TurnEnded) {
		mu.Lock()
		reasons = append(reasons, [2]string{e.ChatID, e.StopReason})
		mu.Unlock()
	})
	events, cancel := m.events.Subscribe()
	defer cancel()
	l := m.live("proj", "chat-1")
	l.cancel.Store(true)
	m.dispatch(l, "nope", "", true)
	mu.Lock()
	got := reasons
	mu.Unlock()
	if !reflect.DeepEqual(got, [][2]string{{"chat-1", "cancelled"}}) {
		t.Fatal(got)
	}
	if !ended("cancelled")(m.History("proj", "chat-1")) {
		t.Fatal("no cancelled turn_end")
	}
	saw := false
	for len(events) > 0 {
		frame := <-events
		saw = saw || strings.Contains(frame, `"type":"chat.turn"`) && strings.Contains(frame, "chat-1")
	}
	if !saw {
		t.Fatal("cancel latch did not emit chat.turn")
	}
}

func TestDraftCheckpointSubjectReturnsCommitLineWithoutUIOrHook(t *testing.T) {
	m := newManager(t)
	var hooks atomic.Int32
	m.SetOnTurnEnd(func(TurnEnded) { hooks.Add(1) })
	start(t, m, "chat-1")
	must(0, m.SendMessage("proj", "chat-1", "hi"))
	waitUntil(t, m, "proj", "chat-1", ended(""))
	if hooks.Load() != 1 {
		t.Fatal(hooks.Load())
	}
	before := m.History("proj", "chat-1")
	m.draftTimeoutForTest(t, 20*time.Second)
	s, ok := m.DraftCheckpointSubject("proj", "chat-1", []string{"src/pages/sitemap.xml.ts"})
	if !ok || s != "Add sitemap and robots" {
		t.Fatal(s, ok)
	}
	if hooks.Load() != 1 {
		t.Fatal("draft must not re-enter turn-end hook")
	}
	after := m.History("proj", "chat-1")
	if len(before) != len(after) || replied(after, "COMMIT:") {
		t.Fatalf("draft leaked into history: %+v", after)
	}
}

// draftTimeoutForTest widens the draft timeout for one test (python start-up on a loaded
// machine can exceed the Rust 250 ms test value).
func (m *Manager) draftTimeoutForTest(t *testing.T, d time.Duration) {
	old := draftSubjectTimeout
	draftSubjectTimeout = d
	t.Cleanup(func() { draftSubjectTimeout = old })
}

func TestDraftCheckpointSubjectTimesOutToNone(t *testing.T) {
	m := newManager(t)
	start(t, m, "chat-1")
	if s, ok := m.DraftCheckpointSubject("proj", "chat-1", []string{"timeout-me.md"}); ok {
		t.Fatal(s)
	}
	if replied(m.History("proj", "chat-1"), "COMMIT:") {
		t.Fatal("draft text leaked")
	}
}

func TestDraftCheckpointSubjectSkipsWhenTurnRunning(t *testing.T) {
	m := newManager(t)
	start(t, m, "chat-1")
	must(0, m.SendMessage("proj", "chat-1", "slow please"))
	waitUntil(t, m, "proj", "chat-1", func(h []Chunk) bool { return replied(h, "slow started") })
	if !m.AnyRunning("proj") {
		t.Fatal("not running")
	}
	if s, ok := m.DraftCheckpointSubject("proj", "chat-1", []string{"a.md"}); ok {
		t.Fatal(s)
	}
	must(0, m.Cancel("proj", "chat-1"))
}

// A sync chat's transcript shows only the intro while the agent receives the full prompt.
func TestDisplayedMessageRecordsShownTextOnly(t *testing.T) {
	m := newManager(t)
	start(t, m, "chat-1")
	must(0, m.SendMessageDisplayed("proj", "chat-1", "SECRET INSTRUCTIONS", "You and a teammate both changed About."))
	h := waitUntil(t, m, "proj", "chat-1", ended(""))
	var users []string
	for _, c := range h {
		if c.Type == UserText {
			users = append(users, c.Text)
		}
	}
	if !reflect.DeepEqual(users, []string{"You and a teammate both changed About."}) {
		t.Fatal(users)
	}
	if !replied(h, "fake reply: SECRET INSTRUCTIONS") {
		t.Fatalf("the agent did not receive the prompt: %+v", h)
	}
}
