package chat

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// fakeAgents is the assistant seam: ACP argv per provider id and a fixed registry.
type fakeAgents struct {
	mu   sync.Mutex
	argv map[string][]string
}

func (f *fakeAgents) ACPArgv(p string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.argv[p], nil
}
func (f *fakeAgents) UnavailableReason(p string) string { return "" }
func (f *fakeAgents) Env(project string) []string       { return []string{"ORSO_PROJECT=" + project} }
func (f *fakeAgents) Providers() ([]Provider, error) {
	var out []Provider
	for _, id := range []string{"cursor", "claude", "codex", "opencode"} {
		// cursor's "CLI" prints one model line; the rest never get asked.
		out = append(out, Provider{ID: id, Command: []string{"echo", "auto - Auto"}, ACP: []string{id, "acp"}})
	}
	return out, nil
}
func (f *fakeAgents) set(p string, argv []string) { f.mu.Lock(); f.argv[p] = argv; f.mu.Unlock() }

type env struct {
	root, project string
	chats         *Manager
	agents        *fakeAgents
	srv           *httptest.Server
}

func newEnv(t *testing.T) *env {
	root := t.TempDir()
	dir := filepath.Join(root, "site")
	must(0, os.MkdirAll(dir, 0o755))
	e := &env{root: root, project: "site", agents: &fakeAgents{argv: map[string][]string{"fake": fakeArgv()}}}
	e.chats = NewManager(&platform.EventBus{}, filepath.Join(root, ".orso"))
	mux := http.NewServeMux()
	Register(mux, Deps{Projects: platform.ProjectMap{"site": {Dir: dir}}, StateDir: filepath.Join(root, ".orso"),
		Chats: e.chats, Agents: e.agents})
	e.srv = httptest.NewServer(mux)
	t.Cleanup(func() { e.srv.CloseClientConnections(); e.srv.Close(); e.chats.Shutdown() })
	return e
}

func (e *env) stateDir() string { return filepath.Join(e.root, ".orso") }

func (e *env) call(t *testing.T, method, path string, body any) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != nil {
		rd = bytes.NewReader(must(json.Marshal(body)))
	}
	req := must(http.NewRequest(method, e.srv.URL+path, rd))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res := must(http.DefaultClient.Do(req))
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *env) createChat(t *testing.T, model string) string {
	t.Helper()
	body := map[string]any{"provider": "fake"}
	if model != "" {
		body["model"] = model
	}
	status, res := e.call(t, "POST", "/api/chat/"+e.project, body)
	if status != 201 || res["provider"] != "fake" || res["live"] != false {
		t.Fatalf("%d %v", status, res)
	}
	return res["id"].(string)
}

func (e *env) insertSync(t *testing.T, id, phase string) {
	must(0, InsertRecord(e.stateDir(), e.project, SessionRecord{ID: id, Provider: "fake", CreatedAt: 1, UpdatedAt: 1,
		Kind: KindSync, Sync: &SyncState{ConflictSessionID: "cs1", Branch: "content/page", Tip: "tip",
			Incoming: "incoming", Files: []string{}, Phase: phase, StartedAt: 1}}))
}

func chunkTextOf(body map[string]any) string {
	var b strings.Builder
	chunks, _ := body["chunks"].([]any)
	for _, c := range chunks {
		if s, ok := c.(map[string]any)["text"].(string); ok {
			b.WriteString(s)
		}
	}
	return b.String()
}

func hasChunk(body map[string]any, pred func(map[string]any) bool) bool {
	chunks, _ := body["chunks"].([]any)
	for _, c := range chunks {
		if pred(c.(map[string]any)) {
			return true
		}
	}
	return false
}

func (e *env) waitDetail(t *testing.T, chat string, pred func(map[string]any) bool, what string) map[string]any {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		status, body := e.call(t, "GET", "/api/chat/"+e.project+"/"+chat, nil)
		if status == 200 && pred(body) {
			return body
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s; last %d %v", what, status, body)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

func (e *env) waitText(t *testing.T, chat, needle string) map[string]any {
	t.Helper()
	return e.waitDetail(t, chat, func(b map[string]any) bool { return strings.Contains(chunkTextOf(b), needle) }, needle)
}

func (e *env) message(t *testing.T, chat, text string) {
	t.Helper()
	if status, body := e.call(t, "POST", "/api/chat/"+e.project+"/"+chat+"/message", map[string]any{"text": text}); status != 202 {
		t.Fatalf("%d %v", status, body)
	}
}

// sse reads a stream body line by line on a goroutine so tests can wait with timeouts.
type sse struct {
	res   *http.Response
	lines chan string
	buf   strings.Builder
}

func (e *env) stream(t *testing.T, chat, query string) *sse {
	t.Helper()
	res := must(http.Get(e.srv.URL + "/api/chat/" + e.project + "/" + chat + "/stream" + query))
	if res.StatusCode != 200 {
		t.Fatalf("stream status %d", res.StatusCode)
	}
	s := &sse{res: res, lines: make(chan string, 1024)}
	go func() {
		sc := bufio.NewScanner(res.Body)
		sc.Buffer(nil, 1<<20)
		for sc.Scan() {
			s.lines <- sc.Text() + "\n"
		}
		close(s.lines)
	}()
	t.Cleanup(func() { res.Body.Close() })
	return s
}

func (s *sse) readUntil(t *testing.T, needle string) {
	t.Helper()
	timeout := time.After(15 * time.Second)
	for !strings.Contains(s.buf.String(), needle) {
		select {
		case l, ok := <-s.lines:
			if !ok {
				t.Fatalf("stream ended; sse so far: %s", s.buf.String())
			}
			s.buf.WriteString(l)
		case <-timeout:
			t.Fatalf("timed out; sse so far: %s", s.buf.String())
		}
	}
}

// quiet: no data line within d (keep-alive comments do not count). false when the stream ended.
func (s *sse) quiet(d time.Duration) (bool, string) {
	timeout := time.After(d)
	for {
		select {
		case l, ok := <-s.lines:
			if !ok {
				return false, "ended"
			}
			if strings.HasPrefix(l, "data:") {
				return false, l
			}
		case <-timeout:
			return true, ""
		}
	}
}

func (s *sse) expectEnds(t *testing.T, d time.Duration, what string) {
	t.Helper()
	timeout := time.After(d)
	for {
		select {
		case _, ok := <-s.lines:
			if !ok {
				return
			}
		case <-timeout:
			t.Fatal(what)
		}
	}
}

func findChat(t *testing.T, list map[string]any, id string) map[string]any {
	chats, _ := list["chats"].([]any)
	for _, c := range chats {
		if c.(map[string]any)["id"] == id {
			return c.(map[string]any)
		}
	}
	t.Fatalf("missing chat in %v", list)
	return nil
}

func TestChatSummaryIncludesKindAndSync(t *testing.T) {
	e := newEnv(t)
	status, body := e.call(t, "POST", "/api/chat/"+e.project, map[string]any{"provider": "fake"})
	if status != 201 || body["kind"] != "chat" || body["sync"] != nil {
		t.Fatalf("%d %v", status, body)
	}
	_, list := e.call(t, "GET", "/api/chat/"+e.project, nil)
	if c := findChat(t, list, body["id"].(string)); c["kind"] != "chat" || c["sync"] != nil {
		t.Fatal(list)
	}
}

func TestChatMessageAgainstFakeACPAppendsTranscript(t *testing.T) {
	e := newEnv(t)
	id := e.createChat(t, "fast")
	e.message(t, id, "hello")
	// The reply text lands before turn_end; running is only false once turn_end is recorded.
	d := e.waitDetail(t, id, func(b map[string]any) bool {
		return hasChunk(b, func(c map[string]any) bool { return c["type"] == "turn_end" })
	}, "turn_end")
	if d["provider"] != "fake" || d["model"] != "fast" || d["running"] != false || !strings.Contains(chunkTextOf(d), "fake reply: hello") {
		t.Fatal(d)
	}
	_, list := e.call(t, "GET", "/api/chat/"+e.project, nil)
	c := findChat(t, list, id)
	if c["provider"] != "fake" || c["model"] != "fast" || c["live"] != true {
		t.Fatal(c)
	}
	if _, ok := c["updatedAt"].(float64); !ok {
		t.Fatal(c)
	}
	// Live history can show turn_end a moment before the deltas reach disk; closing flushes them.
	e.chats.Forget(e.project, id)
	transcript := string(must(os.ReadFile(filepath.Join(e.stateDir(), e.project, "chats", id+".jsonl"))))
	if !strings.Contains(transcript, "fake reply: hello") || !strings.Contains(transcript, `"type":"user_text"`) {
		t.Fatal(transcript)
	}
}

func TestChatStreamReplaysThenLive(t *testing.T) {
	e := newEnv(t)
	id := e.createChat(t, "")
	e.message(t, id, "replay-me")
	e.waitText(t, id, "fake reply: replay-me")
	s := e.stream(t, id, "")
	if ct := s.res.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatal(ct)
	}
	s.readUntil(t, "fake reply: replay-me")
	e.message(t, id, "live-me")
	s.readUntil(t, "fake reply: live-me")
	replayed := strings.Count(s.buf.String(), `"type":"turn_end"`)
	for strings.Count(s.buf.String(), `"type":"turn_end"`) <= replayed {
		s.readUntil(t, `"type":"turn_end"`)
		if strings.Count(s.buf.String(), `"type":"turn_end"`) <= replayed {
			select {
			case l, ok := <-s.lines:
				if !ok {
					t.Fatal("stream ended before live turn_end")
				}
				s.buf.WriteString(l)
			case <-time.After(15 * time.Second):
				t.Fatal("timed out waiting for live turn_end")
			}
		}
	}
	if strings.Contains(s.buf.String(), "[DONE]") {
		t.Fatal(s.buf.String())
	}
	// The turn is finished and the response stays open: no trailer, no close.
	if ok, got := s.quiet(300 * time.Millisecond); !ok {
		t.Fatalf("stream closed or sent more after the live turn: %s", got)
	}
}

func TestStreamAfterSkipsReplayPrefix(t *testing.T) {
	e := newEnv(t)
	id := e.createChat(t, "")
	e.message(t, id, "already-seen")
	e.waitText(t, id, "fake reply: already-seen")
	_, d := e.call(t, "GET", "/api/chat/"+e.project+"/"+id, nil)
	n := len(d["chunks"].([]any))
	if n == 0 {
		t.Fatal(d)
	}
	past := must(http.Get(e.srv.URL + "/api/chat/" + e.project + "/" + id + "/stream?after=999999"))
	if past.StatusCode != 200 {
		t.Fatal("past-end cursor must not 4xx", past.StatusCode)
	}
	past.Body.Close()
	s := e.stream(t, id, fmt.Sprintf("?after=%d", n))
	e.message(t, id, "fresh")
	s.readUntil(t, "fake reply: fresh")
	if strings.Contains(s.buf.String(), "already-seen") {
		t.Fatal(s.buf.String())
	}
}

func TestATerminalSyncStreamEnds(t *testing.T) {
	e := newEnv(t)
	e.insertSync(t, "s-ended", PhaseEnded)
	e.stream(t, "s-ended", "").expectEnds(t, 5*time.Second, "a terminal sync chat's stream must end")
}

func TestAWorkingSyncStreamWaitsAndEndsOnceTerminal(t *testing.T) {
	e := newEnv(t)
	e.insertSync(t, "s-working", PhaseWorking)
	s := e.stream(t, "s-working", "")
	if ok, got := s.quiet(750 * time.Millisecond); !ok {
		t.Fatalf("a working sync chat with no live agent must keep waiting: %s", got)
	}
	s.res.Body.Close()
	if _, ok, err := UpdateRecord(e.stateDir(), e.project, "s-working", func(r *SessionRecord) { r.Sync.Phase = PhaseEnded }); !ok || err != nil {
		t.Fatal(ok, err)
	}
	e.stream(t, "s-working", "").expectEnds(t, 5*time.Second, "the stream ends once its sync is terminal")
}

func TestAStreamEndsWhenItsChatIsDeleted(t *testing.T) {
	// Rust removes the record directly and relies on its lazy SSE stream first polling after the
	// removal. A Go handler is already waiting by then, so this deletes through the route, which
	// wakes it; a bare record removal ends the stream on the 15 s keep-alive tick instead.
	e := newEnv(t)
	must(0, InsertRecord(e.stateDir(), e.project, SessionRecord{ID: "c-gone", Provider: "fake", CreatedAt: 1, UpdatedAt: 1, Kind: KindChat}))
	s := e.stream(t, "c-gone", "")
	if status, body := e.call(t, "DELETE", "/api/chat/"+e.project+"/c-gone", nil); status != 200 {
		t.Fatal(status, body)
	}
	s.expectEnds(t, 5*time.Second, "a stream whose chat was deleted must end")
}

func TestChatStopCancelsTurn(t *testing.T) {
	e := newEnv(t)
	id := e.createChat(t, "")
	e.message(t, id, "slow please")
	e.waitText(t, id, "slow started")
	if status, body := e.call(t, "POST", "/api/chat/"+e.project+"/"+id+"/stop", nil); status != 204 {
		t.Fatal(status, body)
	}
	e.waitDetail(t, id, func(b map[string]any) bool {
		return hasChunk(b, func(c map[string]any) bool { return c["type"] == "turn_end" && c["stop_reason"] == "cancelled" })
	}, "turn_end cancelled")
}

func TestChatApprovePermission(t *testing.T) {
	e := newEnv(t)
	id := e.createChat(t, "")
	e.message(t, id, "permission please")
	var requestID string
	e.waitDetail(t, id, func(b map[string]any) bool {
		return hasChunk(b, func(c map[string]any) bool {
			if c["type"] == "permission" {
				requestID, _ = c["request_id"].(string)
			}
			return requestID != ""
		})
	}, "permission")
	if status, body := e.call(t, "POST", "/api/chat/"+e.project+"/"+id+"/approve",
		map[string]any{"requestId": requestID, "allow": true}); status != 204 {
		t.Fatal(status, body)
	}
	e.waitText(t, id, "permission outcome: selected:allow")
}

func TestChatIDTraversalRejected(t *testing.T) {
	e := newEnv(t)
	p := e.project
	for _, id := range []string{"..%2Fevil", "foo%2Fbar", strings.Repeat("a", 65)} {
		status, body := e.call(t, "POST", "/api/chat/"+p+"/"+id+"/message", map[string]any{"text": "hi"})
		errBody, _ := body["error"].(map[string]any)
		if status != 400 || errBody["code"] != "BADREQ" {
			t.Fatalf("%s: %d %v", id, status, body)
		}
	}
	for _, f := range []string{filepath.Join(e.stateDir(), "evil.jsonl"), filepath.Join(e.stateDir(), p, "evil.jsonl"),
		filepath.Join(e.stateDir(), p, "chats", "..%2Fevil.jsonl"), filepath.Join(e.root, "evil.jsonl")} {
		if _, err := os.Stat(f); err == nil {
			t.Fatal(f)
		}
	}
	// `turn` is an ordinary chat id, not the removed stop-all route.
	status, body := e.call(t, "DELETE", "/api/chat/"+p+"/turn", nil)
	if msg, _ := body["error"].(map[string]any)["message"].(string); status != 404 || !strings.Contains(msg, "no such chat") {
		t.Fatal(status, body)
	}
	status, body = e.call(t, "GET", "/api/chat/"+p+"/turn", nil)
	if status != 404 || body["error"].(map[string]any)["message"] == "route not found" {
		t.Fatal(status, body)
	}
}

func TestDeleteDuringHandshakeDoesNotKeepTerminalBlocked(t *testing.T) {
	e := newEnv(t)
	gate := filepath.Join(e.root, "hold")
	e.agents.set("hold", fakeArgv("hold:"+gate))
	status, body := e.call(t, "POST", "/api/chat/"+e.project, map[string]any{"provider": "hold"})
	if status != 201 {
		t.Fatal(status, body)
	}
	id := body["id"].(string)
	started := make(chan int, 1)
	go func() {
		s, _ := e.call(t, "POST", "/api/chat/"+e.project+"/"+id+"/start", nil)
		started <- s
	}()
	waitFile(t, gate+".ready")
	if !e.chats.AnyLive(e.project) {
		t.Fatal("terminal start would not be blocked yet")
	}
	if status, body := e.call(t, "DELETE", "/api/chat/"+e.project+"/"+id, nil); status != 200 {
		t.Fatal(status, body)
	}
	if e.chats.AnyLive(e.project) {
		t.Fatal("delete left the handshake up")
	}
	must(0, os.WriteFile(gate+".go", nil, 0o644))
	if s := <-started; s == 202 || s == 204 {
		t.Fatal("start published after delete", s)
	}
	if e.chats.AnyLive(e.project) || e.chats.IsLive(e.project, id) {
		t.Fatal("live after delete")
	}
	for _, mp := range [][2]string{{"GET", ""}, {"DELETE", ""}, {"POST", "/stop"}} {
		if status, body := e.call(t, mp[0], "/api/chat/"+e.project+"/"+id+mp[1], nil); status != 404 {
			t.Fatal(mp, status, body)
		}
	}
}

func TestTerminalRoutesAreGone(t *testing.T) {
	e := newEnv(t)
	for _, p := range []string{"/api/terminal/providers", "/api/terminal/providers/cursor/models", "/api/terminal",
		"/api/terminal/turn-end", "/api/terminal/" + e.project, "/api/terminal/" + e.project + "/sessions"} {
		if status, _ := e.call(t, "GET", p, nil); status != 404 {
			t.Fatal(p, status)
		}
	}
}

func TestProvidersAndModelsMoveToChatPaths(t *testing.T) {
	e := newEnv(t)
	status, body := e.call(t, "GET", "/api/chat/providers", nil)
	var ids []string
	for _, p := range body["providers"].([]any) {
		pm := p.(map[string]any)
		ids = append(ids, pm["id"].(string))
		if acp, _ := pm["acp"].([]any); len(acp) == 0 {
			t.Fatal(pm)
		}
	}
	if status != 200 || strings.Join(ids, ",") != "cursor,claude,codex,opencode" {
		t.Fatal(status, body)
	}
	if status, body := e.call(t, "GET", "/api/chat/providers/fake/models", nil); status != 400 {
		t.Fatal(status, body)
	}
	status, body = e.call(t, "GET", "/api/chat/providers/cursor/models", nil)
	if _, ok := body["models"].([]any); status != 200 || !ok {
		t.Fatal(status, body)
	}
}

func TestChatAttachmentsWorkUnderTheChatPath(t *testing.T) {
	e := newEnv(t)
	png := []byte{0x89, 'P', 'N', 'G'}
	res := must(http.Post(e.srv.URL+"/api/chat/"+e.project+"/attachments", "image/png", bytes.NewReader(png)))
	var body map[string]any
	must(0, json.NewDecoder(res.Body).Decode(&body))
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode, body)
	}
	// F1.7 (#248): agents read screenshots from {state dir}/{project}/ too, so they're readable alike.
	if dir := filepath.Dir(filepath.Dir(body["path"].(string))); dir != filepath.Join(e.root, ".orso", "site") {
		t.Fatal(body["path"])
	}
	name := filepath.Base(body["path"].(string))
	got := must(http.Get(e.srv.URL + "/api/chat/" + e.project + "/attachments/" + name))
	defer got.Body.Close()
	if got.StatusCode != 200 || got.Header.Get("Content-Type") != "image/png" || !bytes.Equal(must(io.ReadAll(got.Body)), png) {
		t.Fatal(got.StatusCode, got.Header)
	}
}

func TestOverlappingColdMessagesWithStoredModelBothSend(t *testing.T) {
	e := newEnv(t)
	id := e.createChat(t, "smart")
	gate := ArmModelGate(e.project, id)
	defer gate.Close()
	path := "/api/chat/" + e.project + "/" + id + "/message"
	type result struct {
		status int
		body   map[string]any
	}
	alpha, beta := make(chan result, 1), make(chan result, 1)
	// "slow" holds the first turn open so the other SetModel runs mid-turn.
	go func() {
		s, b := e.call(t, "POST", path, map[string]any{"text": "slow alpha-msg"})
		alpha <- result{s, b}
	}()
	go func() { s, b := e.call(t, "POST", path, map[string]any{"text": "slow beta-msg"}); beta <- result{s, b} }()
	deadline := time.Now().Add(15 * time.Second)
	for gate.Entered() < 2 {
		if time.Now().After(deadline) {
			t.Fatalf("both messages did not reach SetModel (entered %d)", gate.Entered())
		}
		time.Sleep(10 * time.Millisecond)
	}
	gate.ReleaseFirst()
	e.waitDetail(t, id, func(b map[string]any) bool {
		text := chunkTextOf(b)
		return strings.Contains(text, "alpha-msg") || strings.Contains(text, "beta-msg")
	}, "first cold message recorded")
	gate.ReleaseRest()
	for _, ch := range []chan result{alpha, beta} {
		if r := <-ch; r.status != 202 {
			t.Fatal(r.status, r.body)
		}
	}
	d := e.waitDetail(t, id, func(b map[string]any) bool {
		text := chunkTextOf(b)
		return strings.Contains(text, "alpha-msg") && strings.Contains(text, "beta-msg")
	}, "both messages recorded")
	if d["model"] != "smart" {
		t.Fatal(d)
	}
}
