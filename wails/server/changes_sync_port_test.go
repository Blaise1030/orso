package server

// Ports of tests/changes/sync_chat.rs rows that go through the real wails/chat routes (delete,
// message) of the composed daemon, with the fake ACP agent of chat/testdata as the assistant.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/chat"
	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/projects"
)

// changesSync is Rust SyncSetup: a project whose content/page draft conflicts with main in
// page.md, with a conflict session opened by Get latest.
type changesSync struct {
	d                                       *Daemon
	tmp, projectsDir, project, dir, session string
}

func changesNoGithub() github.Config {
	gh := github.DefaultConfig()
	gh.APIURL, gh.WebURL, gh.GhPath = "http://127.0.0.1:1", "http://127.0.0.1:1", ""
	return gh
}

func changesNewSync(t *testing.T, build string) *changesSync {
	t.Helper()
	tmp := t.TempDir()
	h := &changesSync{tmp: tmp, projectsDir: filepath.Join(tmp, "projects")}
	h.d = changesDaemon(t, h.projectsDir, changesNoGithub())
	info, err := h.d.registry.Create("Site")
	if err != nil {
		t.Fatal(err)
	}
	h.project, h.dir = info.ID, filepath.Join(h.projectsDir, info.ID)
	changesGit(t, h.dir, "config", "user.name", "Ada")
	changesGit(t, h.dir, "config", "user.email", "ada@example.com")
	changesWrite(t, filepath.Join(h.dir, "page.md"), "old\n")
	changesWrite(t, filepath.Join(h.dir, "package.json"), `{"name":"site","private":true,"scripts":{"build":"`+build+`"}}`)
	changesGit(t, h.dir, "add", "-A")
	changesGit(t, h.dir, "commit", "-q", "-m", "base")
	changesGit(t, h.dir, "checkout", "-q", "-b", "content/page")
	changesWrite(t, filepath.Join(h.dir, "page.md"), "mine\n")
	changesGit(t, h.dir, "commit", "-q", "-am", "mine")
	changesGit(t, h.dir, "checkout", "-q", "main")
	changesWrite(t, filepath.Join(h.dir, "page.md"), "latest\n")
	changesGit(t, h.dir, "commit", "-q", "-am", "latest")
	changesGit(t, h.dir, "checkout", "-q", "content/page")
	s, v := changesCall(t, h.d, "POST", "/api/changes/update", map[string]any{"project": h.project})
	sessions, _ := v["conflictSessions"].(map[string]any)
	h.session, _ = sessions["content/page"].(string)
	if s != 200 || h.session == "" {
		t.Fatal("no conflict session:", s, v)
	}
	return h
}

func (h *changesSync) stateDir() string { return filepath.Join(h.projectsDir, projects.StateDir) }

// site is where a sync chat works: its combine's worktree (#496).
func (h *changesSync) site(string) string {
	return filepath.Join(h.stateDir(), "combine", h.project, h.session)
}

// provider registers id as the fake ACP agent that runs script in its cwd before each reply.
func (h *changesSync) provider(t *testing.T, id, script string) {
	path := filepath.Join(h.tmp, id+".sh")
	changesWrite(t, path, script)
	agent, err := filepath.Abs("../chat/testdata/fake_agent.py")
	if err != nil {
		t.Fatal(err)
	}
	assistant.SetTestACPArgv(id, []string{"python3", agent, "sync:" + path})
}

// start opens a sync chat through the web client's route and returns its id.
func (h *changesSync) start(t *testing.T, provider string) string {
	t.Helper()
	s, v := changesCall(t, h.d, "POST", "/api/changes/conflicts/"+h.session+"/sync", map[string]any{"project": h.project, "provider": provider})
	id, _ := v["chatId"].(string)
	if s != 200 || id == "" {
		t.Fatal(s, v)
	}
	return id
}

func changesWaitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for !done() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for " + what)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (h *changesSync) phase(chatID string) string {
	rec, ok := chat.GetRecord(h.stateDir(), h.project, chatID)
	if !ok || rec.Sync == nil {
		return ""
	}
	return rec.Sync.Phase
}

func (h *changesSync) hasNote(chatID, text string) bool {
	for _, c := range h.d.chats.History(h.project, chatID) {
		if c.Type == chat.SyncStatus && c.Text == text {
			return true
		}
	}
	return false
}

// changesAssertPlain: writer-visible copy carries no git vocabulary (Rust assert_plain).
func changesAssertPlain(t *testing.T, text string) {
	t.Helper()
	lower := strings.ToLower(text)
	for _, w := range []string{"branch", "commit", "merge", "conflict", "worktree", "checkout", "clone", "git", "origin",
		"main", "markers", "npm", "<<<<<<<"} {
		if strings.Contains(lower, w) {
			t.Fatalf("%q in writer-visible %q", w, text)
		}
	}
}

func changesErrorMessage(v map[string]any) string {
	e, _ := v["error"].(map[string]any)
	m, _ := e["message"].(string)
	return m
}

// Port of tests/changes/sync_chat.rs::deleting_a_sync_chat_ends_it.
func TestRealChatDeletingASyncChatEndsIt(t *testing.T) {
	h := changesNewSync(t, "true")
	h.provider(t, "changes-slow-delete", "sleep 5\n")
	id := h.start(t, "changes-slow-delete")
	if !h.d.chats.IsRunning(h.project, id) {
		t.Fatal("the sync's first turn is not running")
	}
	if s, v := changesCall(t, h.d, "DELETE", "/api/chat/"+h.project+"/"+id, nil); s != 200 {
		t.Fatal(s, v)
	}
	if _, ok := chat.GetRecord(h.stateDir(), h.project, id); ok {
		t.Fatal("the record is still there")
	}
	if h.d.chats.IsLive(h.project, id) {
		t.Fatal("the agent is still live")
	}
	if _, err := os.Stat(filepath.Join(h.stateDir(), "sync", id)); err == nil {
		t.Fatal("the worktree is still there")
	}
}

// Port of tests/changes/sync_chat.rs::post_message_after_restart_uses_the_sync_worktree.
func TestRealChatPostMessageAfterRestartUsesTheSyncWorktree(t *testing.T) {
	h := changesNewSync(t, "true")
	seen := filepath.Join(h.tmp, "agent-cwd")
	h.provider(t, "changes-cwd", "pwd > '"+seen+"'\n")
	id := h.start(t, "changes-cwd")
	changesWaitFor(t, "the first turn's note", func() bool { return h.hasNote(id, "1 page still needs a decision.") })
	site, err := filepath.EvalSymlinks(h.site(id))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(seen)
	if got, _ := filepath.EvalSymlinks(strings.TrimSpace(string(b))); got != site {
		t.Fatalf("the first agent ran in %q, not %q", got, site)
	}
	_ = os.Remove(seen)
	h.d.Close()

	// A restart: a new daemon over the same directory, no live chats or conflict sessions.
	restarted := changesDaemon(t, h.projectsDir, changesNoGithub())
	if s, v := changesCall(t, restarted, "POST", "/api/chat/"+h.project+"/"+id+"/message", map[string]any{"text": "hello"}); s != 202 {
		t.Fatal(s, v)
	}
	changesWaitFor(t, "the resumed agent", func() bool {
		b, _ := os.ReadFile(seen)
		return strings.TrimSpace(string(b)) != ""
	})
	b, _ = os.ReadFile(seen)
	if got, _ := filepath.EvalSymlinks(strings.TrimSpace(string(b))); got != site {
		t.Fatalf("the resumed agent ran in %q, not the combine's worktree %q", got, site)
	}
	if !restarted.chats.IsLive(h.project, id) {
		t.Fatal("the resumed agent is not live")
	}
}

// Port of tests/changes/sync_chat.rs::a_sync_chat_without_a_worktree_never_uses_the_project_checkout.
func TestRealChatASyncChatWithoutAWorktreeNeverUsesTheProjectCheckout(t *testing.T) {
	h := changesNewSync(t, "true")
	h.provider(t, "changes-noworktree", "true\n")
	const id = "noworktree"
	now := chat.NowMs()
	rec := chat.SessionRecord{ID: id, Provider: "changes-noworktree", CreatedAt: now, UpdatedAt: now, Kind: chat.KindSync,
		Sync: &chat.SyncState{ConflictSessionID: "session", Branch: "content/page", Tip: "tip", Incoming: "incoming",
			Files: []string{"page.md"}, Phase: chat.PhaseWorking, StartedAt: now}}
	if err := chat.InsertRecord(h.stateDir(), h.project, rec); err != nil {
		t.Fatal(err)
	}
	s, v := changesCall(t, h.d, "POST", "/api/chat/"+h.project+"/"+id+"/message", map[string]any{"text": "hello"})
	if s != 409 || changesErrorMessage(v) != "I couldn't finish combining. Nothing changed." {
		t.Fatal(s, v)
	}
	changesAssertPlain(t, changesErrorMessage(v))
	if h.d.chats.IsLive(h.project, id) {
		t.Fatal("an assistant runs in the project checkout")
	}
}

// Port of tests/changes/sync_chat.rs::message_during_checking_is_rejected.
func TestRealChatMessageDuringCheckingIsRejected(t *testing.T) {
	h := changesNewSync(t, "sleep 2")
	// The agent's PATH leads to the daemon's git launcher; this test is not about it.
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	h.provider(t, "changes-resolve-slow", git+" checkout --theirs -- $("+git+" diff --name-only --diff-filter=U) && "+git+" add -A\n")
	id := h.start(t, "changes-resolve-slow")
	before, _ := chat.GetRecord(h.stateDir(), h.project, id)

	changesWaitFor(t, "checking", func() bool { return h.phase(id) == chat.PhaseChecking })
	s, v := changesCall(t, h.d, "POST", "/api/chat/"+h.project+"/"+id+"/message", map[string]any{"text": "hello"})
	if s != 409 || changesErrorMessage(v) != "Checking the site still works." {
		t.Fatal(s, v)
	}
	changesAssertPlain(t, changesErrorMessage(v))

	changesWaitFor(t, "combined", func() bool { return h.phase(id) == chat.PhaseCombined })
	tip := changesGit(t, h.dir, "rev-parse", "content/page")
	if n := changesGit(t, h.dir, "rev-list", "--first-parent", "--count", before.Sync.Tip+".."+tip); n != "1" {
		t.Fatalf("the draft moved %s times, want once", n)
	}
	users := 0
	for _, c := range h.d.chats.History(h.project, id) {
		if c.Type == chat.UserText {
			users++
		}
	}
	if users != 1 {
		t.Fatalf("%d user messages, want only the intro", users)
	}
}
