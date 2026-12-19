package changes

// Fakes for the sync chat: an in-memory chat history (SyncStore) and a chat manager (Chats)
// whose "agent" runs a provider's shell script in its cwd and ends the turn, like the Rust
// fake_agent_sync.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

type memStore struct {
	mu   sync.Mutex
	recs map[string][]SyncRecord
}

func newMemStore() *memStore { return &memStore{recs: map[string][]SyncRecord{}} }

func (m *memStore) List(project string) []SyncRecord {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]SyncRecord(nil), m.recs[project]...)
}

func (m *memStore) Get(project, id string) (SyncRecord, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range m.recs[project] {
		if r.ID == id {
			return cloneRecord(r), true
		}
	}
	return SyncRecord{}, false
}

func (m *memStore) Insert(project string, r SyncRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recs[project] = append(m.recs[project], cloneRecord(r))
	return nil
}

func (m *memStore) Update(project, id string, change func(*SyncRecord)) (SyncRecord, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.recs[project] {
		if m.recs[project][i].ID == id {
			r := cloneRecord(m.recs[project][i])
			change(&r)
			m.recs[project][i] = r
			return cloneRecord(r), true, nil
		}
	}
	return SyncRecord{}, false, nil
}

func (m *memStore) Projects() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []string{}
	for p := range m.recs {
		out = append(out, p)
	}
	return out
}

func (m *memStore) remove(project, id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i, r := range m.recs[project] {
		if r.ID == id {
			m.recs[project] = append(m.recs[project][:i], m.recs[project][i+1:]...)
			return
		}
	}
}

// cloneRecord deep-copies through JSON, as a store on disk would.
func cloneRecord(r SyncRecord) SyncRecord {
	b, _ := json.Marshal(r)
	var out SyncRecord
	_ = json.Unmarshal(b, &out)
	return out
}

type chunk struct{ kind, phase, text string } // kind: "user" or "status"

// transcripts outlive a chat manager, as the transcript files do across a restart.
type transcripts struct {
	mu     sync.Mutex
	chunks map[string][]chunk
}

type fakeChat struct {
	live, running bool
	gen           uint64
	cwd, script   string
	cancel        context.CancelFunc
}

type fakeChats struct {
	mu        sync.Mutex
	providers map[string]string // provider → script ("" replies at once)
	chats     map[string]*fakeChat
	log       *transcripts
	svc       *Service
}

func newFakeChats(log *transcripts) *fakeChats {
	if log == nil {
		log = &transcripts{chunks: map[string][]chunk{}}
	}
	return &fakeChats{providers: map[string]string{"fake-ok": ""}, chats: map[string]*fakeChat{}, log: log}
}

func key(project, chat string) string { return project + "/" + chat }

func (f *fakeChats) record(project, chat string, c chunk) {
	f.log.mu.Lock()
	defer f.log.mu.Unlock()
	f.log.chunks[key(project, chat)] = append(f.log.chunks[key(project, chat)], c)
}

func (f *fakeChats) history(project, chat string) []chunk {
	f.log.mu.Lock()
	defer f.log.mu.Unlock()
	return append([]chunk(nil), f.log.chunks[key(project, chat)]...)
}

func (f *fakeChats) KnownProvider(p string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.providers[p]
	return ok, nil
}

func (f *fakeChats) EnsureAgent(project, chat, cwd string, r SyncRecord) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	script, ok := f.providers[r.Provider]
	if !ok {
		return errors.New("unknown provider")
	}
	if script != "" && !exists(script) {
		return errors.New("cannot start the agent: no such file")
	}
	c := f.chats[key(project, chat)]
	if c == nil {
		c = &fakeChat{}
		f.chats[key(project, chat)] = c
	}
	if !c.live {
		c.live, c.cwd, c.script = true, cwd, script
	}
	return nil
}

// turn starts a prompt: the script runs in the agent's cwd, then the turn ends.
func (f *fakeChats) turn(project, chat string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.chats[key(project, chat)]
	if c == nil || !c.live {
		return errors.New("no live agent")
	}
	if c.cancel != nil {
		c.cancel()
	}
	c.gen++
	c.running = true
	ctx, cancel := context.WithCancel(context.Background())
	c.cancel = cancel
	gen, cwd, script := c.gen, c.cwd, c.script
	go func() {
		reason := "end_turn"
		if script != "" {
			cmd := exec.CommandContext(ctx, "sh", script)
			cmd.Dir = cwd
			_ = cmd.Run()
		}
		if ctx.Err() != nil {
			reason = "cancelled"
		}
		f.mu.Lock()
		if c.gen != gen {
			f.mu.Unlock()
			return
		}
		c.running = false
		f.mu.Unlock()
		if f.svc != nil {
			f.svc.OnTurnEnd(project, chat, reason)
		}
	}()
	return nil
}

func (f *fakeChats) SendMessageDisplayed(project, chat, _, shown string) error {
	if err := f.turn(project, chat); err != nil {
		return err
	}
	f.record(project, chat, chunk{kind: "user", text: shown})
	return nil
}

func (f *fakeChats) SendMessageHidden(project, chat, _ string) error { return f.turn(project, chat) }

// sendMessage is the writer typing in the chat.
func (f *fakeChats) sendMessage(project, chat, text string) error {
	return f.SendMessageDisplayed(project, chat, text, text)
}

func (f *fakeChats) RecordSyncStatus(project, chat, phase, text string) {
	f.record(project, chat, chunk{kind: "status", phase: phase, text: text})
}

func (f *fakeChats) Cancel(project, chat string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c := f.chats[key(project, chat)]; c != nil && c.cancel != nil {
		c.cancel()
	}
	return nil
}

func (f *fakeChats) Forget(project, chat string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c := f.chats[key(project, chat)]; c != nil {
		if c.cancel != nil {
			c.cancel()
		}
		c.live, c.running = false, false
		c.gen++
	}
}

func (f *fakeChats) IsRunning(project, chat string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.chats[key(project, chat)]
	return c != nil && c.running
}

func (f *fakeChats) isLive(project, chat string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.chats[key(project, chat)]
	return c != nil && c.live
}

func (f *fakeChats) AnyRunning(project string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, c := range f.chats {
		if c.running && filepath.Dir(k) == project {
			return true
		}
	}
	return false
}

func (f *fakeChats) Generation(project, chat string) (uint64, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c := f.chats[key(project, chat)]
	if c == nil || !c.live {
		return 0, false
	}
	return c.gen, true
}

func (f *fakeChats) shutdown() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.chats {
		if c.cancel != nil {
			c.cancel()
		}
		c.live, c.running = false, false
		c.gen++
	}
}

// fakeNPM puts an `npm` on PATH whose `run build` runs package.json's scripts.build with sh.
func fakeNPM(t *testing.T) {
	bin := t.TempDir()
	write(t, filepath.Join(bin, "npm"), `#!/bin/sh
[ "$1" = run ] && [ "$2" = build ] || exit 2
script=$(sed -n 's/.*"build":"\(.*\)"}}.*/\1/p' package.json)
exec sh -c "$script"
`)
	os.Chmod(filepath.Join(bin, "npm"), 0o755)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// orsoSettings reads root and installDir from orso.json, prLabels from orso.yml.
type orsoSettings struct{ yamlSettings }

func (orsoSettings) Folders(dir string) (string, string) {
	var s struct{ Root, InstallDir string }
	raw, _ := os.ReadFile(filepath.Join(dir, "orso.json"))
	_ = json.Unmarshal(raw, &s)
	if s.Root == "" {
		s.Root = "."
	}
	if s.InstallDir == "" {
		s.InstallDir = "."
	}
	return s.Root, s.InstallDir
}

// syncSetup: a project whose content/page draft conflicts with main in page.md, with a
// conflict session opened by Get latest.
type syncSetup struct {
	*app
	t        *testing.T
	tmp      string
	dir      string
	stateDir string
	svc      *Service
	store    *memStore
	chats    *fakeChats
	session  string
}

func newSyncSetup(t *testing.T, folder, build string) *syncSetup {
	fakeNPM(t)
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "projects", "site")
	os.MkdirAll(dir, 0o755)
	gitq(t, dir, "init", "-q", "-b", "main")
	gitq(t, dir, "config", "user.name", "Ada")
	gitq(t, dir, "config", "user.email", "ada@example.com")
	write(t, filepath.Join(dir, "page.md"), "old\n")
	site := dir
	if folder != "" {
		site = filepath.Join(dir, folder)
		os.MkdirAll(site, 0o755)
		write(t, filepath.Join(site, "astro.config.mjs"), "export default {};\n")
		write(t, filepath.Join(dir, "orso.json"), `{"root":"`+folder+`","installDir":"`+folder+`"}`)
	}
	pkg, _ := json.Marshal(map[string]any{"name": "site", "private": true, "scripts": map[string]string{"build": build}})
	write(t, filepath.Join(site, "package.json"), string(pkg))
	gitq(t, dir, "add", "-A")
	gitq(t, dir, "commit", "-q", "-m", "base")
	gitq(t, dir, "checkout", "-q", "-b", "content/page")
	write(t, filepath.Join(dir, "page.md"), "mine\n")
	gitq(t, dir, "commit", "-q", "-am", "mine")
	gitq(t, dir, "checkout", "-q", "main")
	write(t, filepath.Join(dir, "page.md"), "latest\n")
	gitq(t, dir, "commit", "-q", "-am", "latest")
	gitq(t, dir, "checkout", "-q", "content/page")
	h := &syncSetup{t: t, tmp: tmp, dir: dir, stateDir: filepath.Join(tmp, "projects", ".orso"), store: newMemStore(), chats: newFakeChats(nil)}
	h.app, h.svc = newServiceApp(t, h.deps(h.chats))
	h.chats.svc = h.svc
	t.Cleanup(h.chats.shutdown)
	s, v := h.call("POST", "/api/changes/update", map[string]any{"project": "site"})
	id, _ := v["conflictSessions"].(map[string]any)["content/page"].(string)
	if s != 200 || id == "" {
		t.Fatal("no conflict session:", s, v)
	}
	h.session = id
	return h
}

func (h *syncSetup) deps(chats *fakeChats) Deps {
	return Deps{Projects: platform.ProjectMap{"site": {Dir: h.dir}, "other": {Dir: h.tmp}}, Settings: orsoSettings{},
		StateDir: h.stateDir, Store: h.store, Chats: chats}
}

// restarted is a second service over the same state and transcripts, as after a daemon
// restart: no live agents, no conflict sessions.
func (h *syncSetup) restarted() (*Service, *fakeChats) {
	chats := newFakeChats(h.chats.log)
	for p, s := range h.chats.providers {
		chats.providers[p] = s
	}
	svc := New(h.deps(chats))
	chats.svc = svc
	h.t.Cleanup(chats.shutdown)
	return svc, chats
}

// site is where a sync chat works: its combine's worktree (#496), whatever the chat.
func (h *syncSetup) site(string) string {
	return filepath.Join(h.stateDir, "combine", "site", h.session)
}

func (h *syncSetup) url(suffix string) string {
	return "/api/changes/conflicts/" + h.session + "/sync" + suffix
}

// provider registers a fake provider whose agent runs body in the worktree.
func (h *syncSetup) provider(id, body string) {
	script := filepath.Join(h.tmp, id+".sh")
	write(h.t, script, body)
	h.chats.mu.Lock()
	h.chats.providers[id] = script
	h.chats.mu.Unlock()
}

func (h *syncSetup) startWith(provider string) (int, map[string]any) {
	return h.call("POST", h.url(""), map[string]any{"project": "site", "provider": provider})
}

func (h *syncSetup) start(provider string) string {
	s, v := h.startWith(provider)
	chat, _ := v["chatId"].(string)
	if s != 200 || chat == "" {
		h.t.Fatal(s, v)
	}
	return chat
}

func (h *syncSetup) rec(chat string) SyncRecord {
	r, ok := h.store.Get("site", chat)
	if !ok {
		h.t.Fatal("no record", chat)
	}
	return r
}

func notesOf(chats *fakeChats, chat string) []string {
	out := []string{}
	for _, c := range chats.history("site", chat) {
		if c.kind == "status" {
			out = append(out, c.text)
		}
	}
	return out
}

func (h *syncSetup) notes(chat string) []string { return notesOf(h.chats, chat) }

func (h *syncSetup) userTexts(chat string) []string {
	out := []string{}
	for _, c := range h.chats.history("site", chat) {
		if c.kind == "user" {
			out = append(out, c.text)
		}
	}
	return out
}

func (h *syncSetup) waitFor(what string, ok func() bool) {
	deadline := time.Now().Add(30 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			h.t.Fatalf("timed out waiting for %s; notes %v", what, h.chats.history("site", ""))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (h *syncSetup) waitForNote(chat, text string) {
	h.waitFor("note "+text, func() bool {
		for _, n := range h.notes(chat) {
			if n == text {
				return true
			}
		}
		return false
	})
}

func (h *syncSetup) waitForPhase(chat, phase string) {
	h.waitFor("phase "+phase, func() bool { r, ok := h.store.Get("site", chat); return ok && r.Sync.Phase == phase })
}

func (h *syncSetup) waitForGone(chat string) {
	h.waitFor("worktree removal", func() bool { return !exists(h.site(chat)) })
}

// events collects emitted events of kind from now on.
func (h *syncSetup) events() func(kind string) []map[string]any {
	ch, cancel := h.svc.Events.Subscribe()
	h.t.Cleanup(cancel)
	return func(kind string) []map[string]any {
		var out []map[string]any
		for {
			select {
			case frame := <-ch:
				var v map[string]any
				_ = json.Unmarshal([]byte(frame), &v)
				if v["type"] == kind {
					out = append(out, v)
				}
			default:
				return out
			}
		}
	}
}

func syncRecord(id string, startedAt uint64, phase string, cwd *string) SyncRecord {
	st := &SyncState{ConflictSessionID: "session", Branch: "content/page", Tip: "tip", Incoming: "incoming",
		Files: []string{"page.md"}, Phase: phase, StartedAt: startedAt}
	if phaseTerminal(phase) {
		st.EndedAt = &startedAt
	}
	return SyncRecord{ID: id, Provider: "fake-ok", CreatedAt: startedAt, UpdatedAt: startedAt, Kind: KindSync, Cwd: cwd, Sync: st}
}
