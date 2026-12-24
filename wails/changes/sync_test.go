package changes

// Port of tests/changes/sync_chat.rs, tests/changes/sync_watchdog.rs and the
// src/changes/sync_chat.rs unit tests, against the fakes in synckit_test.go.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

var forbidden = []string{"branch", "commit", "merge", "conflict", "worktree", "checkout", "clone", "git", "origin", "main", "markers", "npm", "<<<<<<<"}

func assertPlain(t *testing.T, text string) {
	t.Helper()
	lower := strings.ToLower(text)
	for _, w := range forbidden {
		if strings.Contains(lower, w) {
			t.Fatalf("%q in writer-visible %q", w, text)
		}
	}
}

func errMessage(v map[string]any) string {
	e, _ := v["error"].(map[string]any)
	m, _ := e["message"].(string)
	return m
}

const resolveTheirs = "git checkout --theirs -- $(git diff --name-only --diff-filter=U) && git add -A\n"

func TestSyncStartCreatesWorktreeRecordAndIntro(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow", "sleep 2\n")
	events := h.events()
	chat := h.start("fake-slow")
	rec := h.rec(chat)
	if rec.Kind != KindSync || rec.Provider != "fake-slow" || rec.Title == nil || !strings.HasPrefix(*rec.Title, "Combining ") {
		t.Fatal(rec)
	}
	st, site := rec.Sync, h.site(chat)
	if *rec.Cwd != site || exists(filepath.Join(h.stateDir, "sync", chat, "site")) || st.Phase != PhaseWorking || st.ConflictSessionID != h.session || st.Branch != "content/page" ||
		!slices.Equal(st.Files, []string{"page.md"}) || st.EndedAt != nil || st.RepairAttempted {
		t.Fatal(st)
	}
	if gitq(t, site, "rev-parse", "HEAD") != st.Tip || gitq(t, site, "rev-parse", "MERGE_HEAD") != st.Incoming || !strings.Contains(read(t, filepath.Join(site, "page.md")), "<<<<<<< ") {
		t.Fatal("worktree")
	}
	if gitq(t, h.dir, "rev-parse", "content/page") != st.Tip || gitq(t, h.dir, "show", "content/page:page.md") != "mine" {
		t.Fatal("draft moved")
	}
	if u := h.userTexts(chat); len(u) == 0 || !strings.HasPrefix(u[0], "You and a teammate both changed") || strings.Contains(u[0], "git") {
		t.Fatal(u)
	}
	ev := events("sync.changed")
	last := ev[len(ev)-1]
	if last["projectId"] != "site" || last["chatId"] != chat || last["conflictSessionId"] != h.session || last["phase"] != "working" {
		t.Fatal(last)
	}
}

func TestASecondSyncForTheSameProjectIsRefused(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow", "sleep 2\n")
	h.start("fake-slow")
	s, v := h.startWith("fake-ok")
	if s != 409 || errMessage(v) != "Combining is in progress." {
		t.Fatal(s, v)
	}
	assertPlain(t, errMessage(v))
	if len(h.store.List("site")) != 1 || h.svc.activeForProject("site") == nil {
		t.Fatal("syncs")
	}
}

func TestAnUnknownProviderIsABadRequest(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	s, v := h.startWith("nope")
	if s != 400 || errMessage(v) != "unknown provider: nope" {
		t.Fatal(s, v)
	}
	assertPlain(t, errMessage(v))
	if len(h.store.List("site")) != 0 || h.svc.activeForProject("site") != nil {
		t.Fatal("recorded")
	}
}

func TestAMissingSessionReturnsPlainCopy(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	s, v := h.call("POST", "/api/changes/conflicts/no-such-session/sync", map[string]any{"project": "site", "provider": "fake-ok"})
	if s != 404 || errMessage(v) != SyncUnexpected || len(h.store.List("site")) != 0 || exists(filepath.Join(h.stateDir, "sync")) {
		t.Fatal(s, v)
	}
}

func TestAnUnknownProjectIsRefusedBeforeItsChatsAreRead(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	if err := h.store.Insert("../other", SyncRecord{ID: "c", Kind: KindSync, Sync: &SyncState{Phase: PhaseWorking}}); err != nil {
		t.Fatal(err)
	}
	s, v := h.call("POST", "/api/changes/conflicts/"+h.session+"/sync", map[string]any{"project": "../other", "provider": "fake-ok"})
	if s != 404 {
		t.Fatal(s, v)
	}
}

func TestMissingCLIIsUnavailable(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	tip := gitq(t, h.dir, "rev-parse", "content/page")
	h.chats.providers["fake-missing"] = "/nonexistent/orso-agent"
	s, v := h.startWith("fake-missing")
	chat, _ := v["chatId"].(string)
	if s != 200 || chat == "" {
		t.Fatal(s, v)
	}
	if st := h.rec(chat).Sync; st.Phase != PhaseEnded || st.EndedAt == nil {
		t.Fatal(st)
	}
	if n := h.notes(chat); !slices.Equal(n, []string{SyncUnavailable}) {
		t.Fatal("one plain line and nothing else:", n)
	}
	if !exists(h.site(chat)) || exists(filepath.Join(h.stateDir, "sync", chat)) {
		t.Fatal("the combine must stay and the chat's own files go")
	}
	if gitq(t, h.dir, "rev-parse", "content/page") != tip || gitq(t, h.dir, "show", "content/page:page.md") != "mine" {
		t.Fatal("draft moved")
	}
}

func TestHTTPStartReturnsAChatID(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow-http", "sleep 2\n")
	events := h.events()
	s, v := h.startWith("fake-slow-http")
	chat, _ := v["chatId"].(string)
	if s != 200 || len(v) != 1 || chat == "" {
		t.Fatal(s, v)
	}
	if r := h.rec(chat); r.Kind != KindSync || r.Sync.Phase != PhaseWorking {
		t.Fatal(r)
	}
	ev := events("sync.changed")
	if len(ev) != 1 || ev[0]["projectId"] != "site" || ev[0]["conflictSessionId"] != h.session || ev[0]["chatId"] != chat || ev[0]["phase"] != "working" {
		t.Fatal(ev)
	}
}

func TestHTTPSyncStatusIsScopedToTheProject(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	get := func(project string) (int, map[string]any) { return h.call("GET", h.url("?project="+project), nil) }
	if s, v := get("site"); s != 404 {
		t.Fatal(s, v)
	}
	h.provider("fake-slow-status", "sleep 2\n")
	chat := h.start("fake-slow-status")
	if s, v := get("site"); s != 200 || toJSON(v) != `{"chatId":"`+chat+`","phase":"working"}` {
		t.Fatal(s, v)
	}
	s, v := get("other")
	if s != 404 {
		t.Fatal(s, v)
	}
	assertPlain(t, errMessage(v))
	if s, v := get("no-such-project"); s != 404 {
		t.Fatal(s, v)
	}
	if s, v := h.call("POST", h.url("/"+chat+"/end"), map[string]any{"project": "site"}); s != 204 {
		t.Fatal(s, v)
	}
	if s, v := get("site"); s != 404 {
		t.Fatal(s, v)
	}
}

func TestHTTPEndRequiresTheProjectAndSession(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow-end-http", "sleep 2\n")
	chat := h.start("fake-slow-end-http")
	if s, v := h.call("POST", h.url("/"+chat+"/end"), map[string]any{"project": "other"}); s != 404 {
		t.Fatal(s, v)
	}
	s, v := h.call("POST", "/api/changes/conflicts/some-other-session/sync/"+chat+"/end", map[string]any{"project": "site"})
	if s != 404 {
		t.Fatal(s, v)
	}
	assertPlain(t, errMessage(v))
	if h.rec(chat).Sync.Phase != PhaseWorking || !exists(h.site(chat)) {
		t.Fatal("a refused end leaves it live")
	}
	if s, v := h.call("POST", h.url("/"+chat+"/end"), map[string]any{"project": "site"}); s != 204 || h.rec(chat).Sync.Phase != PhaseEnded {
		t.Fatal(s, v)
	}
}

func TestHTTPAutoRouteIsGone(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	if s, _ := h.call("GET", "/api/changes/conflicts/"+h.session+"/auto?project=site", nil); s != 404 {
		t.Fatal(s)
	}
	if s, _ := h.call("POST", "/api/changes/conflicts/"+h.session+"/auto", map[string]any{"project": "site", "provider": "fake-ok"}); s != 404 && s != 405 {
		t.Fatal(s)
	}
}

func TestHTTPFinishChoiceAbandonBlockedWhileCombining(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow-block", "sleep 5\n")
	h.start("fake-slow-block")
	for suffix, body := range map[string]map[string]any{
		"/finish":  {"project": "site"},
		"/choice":  {"project": "site", "path": "page.md", "choice": "yours"},
		"/abandon": {"project": "site"},
	} {
		s, v := h.call("POST", "/api/changes/conflicts/"+h.session+suffix, body)
		if s != 409 || errMessage(v) != "Combining is in progress." {
			t.Fatal(suffix, s, v)
		}
	}
}

// F2.9: ending a chat never removes the combine's worktree.
func TestEndMarksTheChatAndKeepsTheCombine(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow", "sleep 3\n")
	chat := h.start("fake-slow")
	if !exists(h.site(chat)) || !h.chats.isLive("site", chat) {
		t.Fatal("not started")
	}
	events := h.events()
	if s, v := h.call("POST", h.url("/"+chat+"/end"), map[string]any{"project": "site"}); s != 204 {
		t.Fatal(s, v)
	}
	st := h.rec(chat).Sync
	if st.Phase != PhaseEnded || st.EndedAt == nil || h.chats.isLive("site", chat) || !exists(h.site(chat)) || exists(filepath.Join(h.stateDir, "sync", chat)) {
		t.Fatal(st)
	}
	if _, err := h.svc.Conflicts.Get("site", h.session); err != nil {
		t.Fatal("the conflict session must survive:", err)
	}
	found := false
	for _, c := range h.chats.history("site", chat) {
		found = found || c.kind == "status" && c.phase == "ended" && c.text == SyncEnded
	}
	ev := events("sync.changed")
	if !found || len(ev) == 0 || ev[len(ev)-1]["chatId"] != chat || ev[len(ev)-1]["phase"] != "ended" || ev[len(ev)-1]["projectId"] != "site" {
		t.Fatal(found, ev)
	}
	if s, _ := h.call("POST", h.url("/"+chat+"/end"), map[string]any{"project": "site"}); s != 204 || len(h.notes(chat)) != 1 {
		t.Fatal("ending twice is a no-op", s, h.notes(chat))
	}
}

func TestEndCancelsAndForgetsButKeepsTheCombine(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow-end", "sleep 5\n")
	chat := h.start("fake-slow-end")
	if !exists(h.site(chat)) || !h.chats.isLive("site", chat) || !h.chats.IsRunning("site", chat) {
		t.Fatal("not running")
	}
	if s, v := h.call("POST", h.url("/"+chat+"/end"), map[string]any{"project": "site"}); s != 204 {
		t.Fatal(s, v)
	}
	st := h.rec(chat).Sync
	if st.Phase != PhaseEnded || st.EndedAt == nil || h.chats.isLive("site", chat) || !exists(h.site(chat)) {
		t.Fatal(st)
	}
	h.waitForNote(chat, SyncEnded)
	assertPlain(t, SyncEnded)
}

// Rust deletes through DELETE /api/chat (wails/chat); here through Service.End, the hook that
// route calls before it removes the record.
func TestDeletingASyncChatEndsIt(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow-delete", "sleep 5\n")
	chat := h.start("fake-slow-delete")
	if err := h.svc.End("site", chat); err != nil {
		t.Fatal(err)
	}
	h.store.remove("site", chat)
	if _, ok := h.store.Get("site", chat); ok || h.chats.isLive("site", chat) || exists(filepath.Join(h.stateDir, "sync", chat)) {
		t.Fatal("left behind")
	}
}

func TestEndRefusesAnUnsafeChatID(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	victim := filepath.Join(h.stateDir, "victim")
	os.MkdirAll(victim, 0o755)
	write(t, filepath.Join(victim, "keep"), "keep")
	h.store.Insert("site", syncRecord("../../victim", nowMs(), PhaseWorking, nil))
	err := h.svc.EndSync("site", "../../victim", PhaseEnded, SyncEnded)
	if code(err) != "BADREQ" {
		t.Fatal(err)
	}
	assertPlain(t, message(err))
	if !exists(filepath.Join(victim, "keep")) || h.rec("../../victim").Sync.Phase != PhaseWorking {
		t.Fatal("touched")
	}
}

func TestSweepExpiresAfterAnHour(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow-sweep", "sleep 5\n")
	chat := must(h.svc.StartSync("site", h.session, "fake-slow-sweep"))
	h.store.Update("site", chat, func(r *SyncRecord) { r.Sync.StartedAt = nowMs() - 3_601_000 })
	h.svc.Sweep()
	st := h.rec(chat).Sync
	if st.Phase != PhaseExpired || st.EndedAt == nil || h.chats.isLive("site", chat) || exists(filepath.Join(h.stateDir, "sync", chat)) || !slices.Contains(h.notes(chat), SyncExpired) {
		t.Fatal(st, h.notes(chat))
	}
	if _, err := h.svc.Conflicts.Get("site", h.session); err != nil || !exists(h.site(chat)) {
		t.Fatal("F2.9: expiring the chat must keep the combine:", err)
	}
	assertPlain(t, SyncExpired)
}

func TestSweepRemovesOrphanWorktrees(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	chatDir := filepath.Join(h.stateDir, "sync", "orphan1")
	os.MkdirAll(filepath.Join(chatDir, "site"), 0o755)
	write(t, filepath.Join(chatDir, "site", "page.md"), "left\n")
	site := filepath.Join(chatDir, "site")
	rec := syncRecord("orphan1", 1000, PhaseEnded, &site)
	h.store.Insert("site", rec)
	h.svc.Sweep()
	if exists(chatDir) || toJSON(h.rec("orphan1")) != toJSON(rec) || len(h.notes("orphan1")) != 0 {
		t.Fatal("sweep")
	}
}

// startLeft starts a sync whose agent leaves the conflict alone, and waits for its first note.
func (h *syncSetup) startLeft(provider string) string {
	h.provider(provider, "exit 0\n")
	chat := must(h.svc.StartSync("site", h.session, provider))
	h.waitForNote(chat, "1 page still needs a decision.")
	return chat
}

func TestRecoverKeepsAMatchingWorktree(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	chat := h.startLeft("fake-leave-recover")
	svc, chats := h.restarted()
	svc.Recover()
	st := h.rec(chat).Sync
	notes := notesOf(chats, chat)
	if st.Phase != PhaseWorking || st.EndedAt != nil || !exists(h.site(chat)) || !slices.Contains(notes, "1 page still needs a decision.") || slices.Contains(notes, SyncRecoveryFail) {
		t.Fatal(st, notes)
	}
}

func TestRecoverEndsABrokenSync(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	chat := h.startLeft("fake-leave-broken")
	site, tip := h.site(chat), h.rec(chat).Sync.Tip
	gitq(t, site, "reset", "-q", "--hard", "HEAD")
	svc, chats := h.restarted()
	svc.Recover()
	st := h.rec(chat).Sync
	// No longer mid-merge, so no longer a combine, but ending the chat never removes it (F2.9).
	if st.Phase != PhaseEnded || st.EndedAt == nil || !slices.Contains(notesOf(chats, chat), SyncRecoveryFail) || !exists(site) ||
		gitq(t, h.dir, "rev-parse", "content/page") != tip || gitq(t, h.dir, "show", "content/page:page.md") != "mine" {
		t.Fatal(st)
	}
	assertPlain(t, SyncRecoveryFail)
}

func TestRecoverEndsACheckingSync(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	chat := h.startLeft("fake-leave-checking")
	h.store.Update("site", chat, func(r *SyncRecord) { r.Sync.Phase = PhaseChecking })
	site, tip := h.site(chat), h.rec(chat).Sync.Tip
	h.chats.shutdown()
	svc, chats := h.restarted()
	svc.Recover()
	st := h.rec(chat).Sync
	if st.Phase != PhaseEnded || st.EndedAt == nil || !slices.Contains(notesOf(chats, chat), SyncRecoveryFail) || !exists(site) ||
		gitq(t, h.dir, "rev-parse", "content/page") != tip || gitq(t, h.dir, "show", "content/page:page.md") != "mine" {
		t.Fatal(st)
	}
	if _, err := svc.Conflicts.Get("site", h.session); err != nil {
		t.Fatal("the combine must survive its chat:", err)
	}
}

// F2.8: a chat recorded before combines had worktrees (a random session id, a worktree of its
// own) still matches its old worktree, but has no combine to work in: it is ended.
func TestRecoverEndsAChatFromBeforeCombineWorktrees(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	session, _ := h.svc.Conflicts.Get("site", h.session)
	chat := "0123456789abcdef"
	site := filepath.Join(h.stateDir, "sync", chat, "site")
	gitq(t, h.dir, "worktree", "add", "-q", "--detach", site, session.Tip)
	gitRaw(site, nil, nil, "merge", "--no-commit", "--no-ff", session.Incoming)
	rec := syncRecord(chat, nowMs(), PhaseWorking, &site)
	rec.Sync.ConflictSessionID, rec.Sync.Tip, rec.Sync.Incoming = "9f8e7d6c5b4a3210", session.Tip, session.Incoming
	h.store.Insert("site", rec)
	svc, chats := h.restarted()
	svc.Recover()
	if st := h.rec(chat).Sync; st.Phase != PhaseEnded || !slices.Contains(notesOf(chats, chat), SyncRecoveryFail) || exists(site) {
		t.Fatal(st, notesOf(chats, chat), exists(site))
	}
	if _, err := svc.Conflicts.Get("site", h.session); err != nil {
		t.Fatal("the combine must survive:", err)
	}
}

// F2.9: ending a chat leaves the combine as the writer left it: what the agent staged, edited
// or added is undone, and nothing is decided that the writer didn't decide.
func TestEndingAChatPutsBackTheCombine(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	before := read(t, filepath.Join(h.site(""), "page.md"))
	h.provider("fake-scribble", "echo scribble >> page.md\necho x > stray.md\n")
	chat := must(h.svc.StartSync("site", h.session, "fake-scribble"))
	h.waitForNote(chat, "1 page still needs a decision.")
	if err := h.svc.End("site", chat); err != nil {
		t.Fatal(err)
	}
	session, err := h.svc.Conflicts.Get("site", h.session)
	if err != nil || len(session.Choices) != 0 {
		t.Fatal(err, session)
	}
	if got := gitq(t, h.site(""), "status", "--porcelain"); got != "UU page.md" {
		t.Fatal(got)
	}
	if got := read(t, filepath.Join(h.site(""), "page.md")); strings.Contains(got, "scribble") || !strings.Contains(got, "<<<<<<< ") || !strings.Contains(before, "<<<<<<< ") {
		t.Fatal(got)
	}
}

// F2.8: a chat whose combine worktree is gone has nothing to work in after a restart.
func TestRecoverEndsAChatWhoseCombineIsGone(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	chat := h.startLeft("fake-leave-gone")
	h.chats.shutdown()
	gitq(t, h.dir, "worktree", "remove", "--force", h.site(chat))
	svc, chats := h.restarted()
	svc.Recover()
	if st := h.rec(chat).Sync; st.Phase != PhaseEnded || !slices.Contains(notesOf(chats, chat), SyncRecoveryFail) {
		t.Fatal(st, notesOf(chats, chat))
	}
}

// F2.9: a choice the writer made before the chat survives it, whatever the agent staged.
func TestEndingAChatKeepsTheWritersChoices(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	if _, err := h.svc.Conflicts.Choose("site", h.session, "page.md", Latest); err != nil {
		t.Fatal(err)
	}
	h.provider("fake-restage", "printf 'mine\\n' > page.md\ngit add -A\nsleep 5\n")
	chat := must(h.svc.StartSync("site", h.session, "fake-restage"))
	h.waitFor("the agent to stage", func() bool { return gitq(t, h.site(""), "show", ":page.md") == "mine" })
	if err := h.svc.End("site", chat); err != nil {
		t.Fatal(err)
	}
	session, err := h.svc.Conflicts.Get("site", h.session)
	if err != nil || session.Choices["page.md"] != Latest || read(t, filepath.Join(h.site(""), "page.md")) != "latest\n" {
		t.Fatal(err, session)
	}
}

// Restoring cleans a folder: never one the agent swapped the combine for, such as the
// writer's own checkout mid-merge.
func TestEndingAChatNeverRestoresOutsideTheCombine(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	chat := h.startLeft("fake-leave-swap")
	h.chats.shutdown()
	session, _ := h.svc.Conflicts.Get("site", h.session)
	if err := os.Rename(h.site(chat), filepath.Join(h.tmp, "moved")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(h.dir, h.site(chat)); err != nil {
		t.Fatal(err)
	}
	gitRaw(h.dir, nil, nil, "merge", "--no-commit", "--no-ff", session.Incoming)
	write(t, filepath.Join(h.dir, "keep.txt"), "keep\n")
	if err := h.svc.End("site", chat); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(h.dir, "keep.txt")) || !strings.Contains(read(t, filepath.Join(h.dir, "page.md")), "<<<<<<< ") {
		t.Fatal("the writer's checkout was restored over")
	}
}

// A chat outlived its combine (abandoned around it) and a new combine took the same folder:
// ending the old chat must not put its saved state over the new one.
func TestEndingAChatLeavesANewerCombineAlone(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	chat := h.startLeft("fake-leave-newer")
	h.chats.shutdown()
	if err := h.svc.Conflicts.Abandon("site", h.session); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(h.dir, "other.md"), "more of mine\n")
	gitq(t, h.dir, "add", "other.md")
	gitq(t, h.dir, "commit", "-q", "-m", "more")
	incoming := gitq(t, h.dir, "rev-parse", "main")
	if _, err := h.svc.Conflicts.Start(h.dir, "site", "content/page", incoming); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(h.site(chat), "note.md"), "the writer's\n")
	if err := h.svc.End("site", chat); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(h.site(chat), "note.md")) {
		t.Fatal("the newer combine was restored over")
	}
}

func TestMarkersLeaveANoteAndKeepWorking(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-leave", "exit 0\n")
	chat := must(h.svc.StartSync("site", h.session, "fake-leave"))
	before := h.rec(chat).Sync
	h.waitForNote(chat, "1 page still needs a decision.")
	if h.rec(chat).Sync.Phase != PhaseWorking || gitq(t, h.dir, "rev-parse", "content/page") != before.Tip ||
		gitq(t, h.dir, "show", "content/page:page.md") != "mine" || !exists(h.site(chat)) {
		t.Fatal("state")
	}
}

func TestAgentCommitKeepsWorking(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-commit", "git checkout --ours -- $(git diff --name-only --diff-filter=U); git add -A; git -c commit.gpgsign=false commit -qm x\n")
	chat := must(h.svc.StartSync("site", h.session, "fake-commit"))
	before := h.rec(chat).Sync
	h.waitForNote(chat, SyncAgentMoved)
	if h.rec(chat).Sync.Phase != PhaseWorking || gitq(t, h.dir, "rev-parse", "content/page") != before.Tip ||
		gitq(t, h.dir, "show", "content/page:page.md") != "mine" || !exists(h.site(chat)) || slices.Contains(h.notes(chat), SyncOneFile) {
		t.Fatal(h.notes(chat))
	}
	assertPlain(t, SyncAgentMoved)
}

func TestDraftMovedEnds(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	chat := h.startLeft("fake-leave-draft")
	gitq(t, h.dir, "commit", "-q", "--allow-empty", "-m", "x")
	if err := h.chats.sendMessage("site", chat, "please continue"); err != nil {
		t.Fatal(err)
	}
	h.waitForPhase(chat, PhaseEnded)
	// The chat's own folder goes last, so EndSync is done once it is gone.
	h.waitFor("the end", func() bool { return !exists(filepath.Join(h.stateDir, "sync", chat)) })
	if st := h.rec(chat).Sync; st.EndedAt == nil || !slices.Contains(h.notes(chat), SyncDraftMoved) {
		t.Fatal(st, h.notes(chat))
	}
	if gitq(t, h.dir, "show", "content/page:page.md") != "mine" || !exists(h.site(chat)) {
		t.Fatal("landed, or the combine went")
	}
	assertPlain(t, SyncDraftMoved)
}

func TestResolvedTurnBuildsAndLands(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-resolve", resolveTheirs)
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve"))
	h.waitForPhase(chat, PhaseCombined)
	h.waitForGone(chat)
	st := h.rec(chat).Sync
	if st.EndedAt == nil {
		t.Fatal(st)
	}
	tip := gitq(t, h.dir, "rev-parse", "content/page")
	if got := gitq(t, h.dir, "rev-list", "--parents", "-n", "1", tip); got != tip+" "+st.Tip+" "+st.Incoming {
		t.Fatal(got)
	}
	if gitq(t, h.dir, "show", "content/page:page.md") != "latest" {
		t.Fatal("not landed")
	}
	h.waitFor("the conflict session to finish", func() bool { _, err := h.svc.Conflicts.Get("site", h.session); return err != nil })
	chunks := h.chats.history("site", chat)
	if last := chunks[len(chunks)-1]; last.kind != "status" || last.phase != "combined" || last.text != SyncDone {
		t.Fatal(chunks)
	}
}

func TestSiteInAFolderBuildsThereAndLands(t *testing.T) {
	h := newSyncSetup(t, "site", "test -f ../orso.json")
	h.provider("fake-resolve-folder", resolveTheirs)
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve-folder"))
	h.waitForPhase(chat, PhaseCombined)
	if gitq(t, h.dir, "show", "content/page:page.md") != "latest" {
		t.Fatal("not landed")
	}
}

func TestMergeCommitExcludesNodeModulesLink(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	os.MkdirAll(filepath.Join(h.dir, "node_modules"), 0o755)
	write(t, filepath.Join(h.dir, "node_modules/x.js"), "<<<<<<< x\n")
	h.provider("fake-resolve-deps", resolveTheirs)
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve-deps"))
	h.waitForPhase(chat, PhaseCombined)
	tree := gitq(t, h.dir, "ls-tree", "-r", "--name-only", "content/page")
	if strings.Contains(tree, "node_modules") || !strings.Contains(tree, "page.md") || gitq(t, h.dir, "show", "content/page:page.md") != "latest" {
		t.Fatal(tree)
	}
}

func resolveOnSecondRun(runs, okPath string) string {
	return "n=0\n[ -f " + runs + " ] && n=$(cat " + runs + ")\nn=$((n+1))\necho $n > " + runs + "\n" +
		"[ \"$n\" -ge 2 ] && touch " + okPath + "\n" +
		"paths=$(git diff --name-only --diff-filter=U)\n" +
		"[ -n \"$paths\" ] && git checkout --theirs -- $paths\n" +
		"git add -A\n"
}

func TestBuildFailureRepairsOnce(t *testing.T) {
	h := newSyncSetup(t, "", "test -f ok")
	h.provider("fake-resolve-once", resolveOnSecondRun(filepath.Join(h.tmp, "runs"), "ok"))
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve-once"))
	h.waitForPhase(chat, PhaseCombined)
	retries := 0
	for _, n := range h.notes(chat) {
		if n == SyncBuildRetry {
			retries++
		}
	}
	if !h.rec(chat).Sync.RepairAttempted || retries != 1 || len(h.userTexts(chat)) != 1 {
		t.Fatal(h.notes(chat), h.userTexts(chat))
	}
}

func TestRepairInASiteFolderIgnoresTheDependencyLink(t *testing.T) {
	h := newSyncSetup(t, "site", "test -f ok")
	os.MkdirAll(filepath.Join(h.dir, "site/node_modules/dep"), 0o755)
	h.provider("fake-resolve-folder-once", resolveOnSecondRun(filepath.Join(h.tmp, "runs"), "site/ok"))
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve-folder-once"))
	h.waitForPhase(chat, PhaseCombined)
	tree := gitq(t, h.dir, "ls-tree", "-r", "--name-only", "content/page")
	if strings.Contains(tree, "node_modules") || !strings.Contains(tree, "site/ok") || slices.Contains(h.notes(chat), SyncOneFile) {
		t.Fatal(tree, h.notes(chat))
	}
}

func TestSecondBuildFailureEnds(t *testing.T) {
	h := newSyncSetup(t, "", "false")
	h.provider("fake-resolve-bad", "paths=$(git diff --name-only --diff-filter=U)\n[ -n \"$paths\" ] && git checkout --theirs -- $paths\ngit add -A\n")
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve-bad"))
	h.waitForPhase(chat, PhaseEnded)
	h.waitForNote(chat, SyncBuildFailed)
	st := h.rec(chat).Sync
	if !slices.Contains(h.notes(chat), SyncBuildFailed) || gitq(t, h.dir, "rev-parse", "content/page") != st.Tip || gitq(t, h.dir, "show", "content/page:page.md") != "mine" {
		t.Fatal(h.notes(chat))
	}
	if _, err := h.svc.Conflicts.Get("site", h.session); err != nil {
		t.Fatal("the writer can still pick the changes themselves:", err)
	}
}

// The refused /api/chat message is wails/chat's; here the check is that the slow build runs
// under `checking` and the draft moves exactly once.
func TestMessageDuringCheckingIsRejected(t *testing.T) {
	h := newSyncSetup(t, "", "sleep 2")
	h.provider("fake-resolve-slow", resolveTheirs)
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve-slow"))
	before := h.rec(chat).Sync.Tip
	h.waitForPhase(chat, PhaseChecking)
	h.waitForPhase(chat, PhaseCombined)
	tip := gitq(t, h.dir, "rev-parse", "content/page")
	if n := gitq(t, h.dir, "rev-list", "--first-parent", "--count", before+".."+tip); n != "1" || len(h.userTexts(chat)) != 1 {
		t.Fatal(n, h.userTexts(chat))
	}
}

// F2.8: landing finishes the combine in the same step: B holds the merge and the combine's
// worktree is gone, so the combine is never seen as left behind in between.
func TestLandFinishesTheCombine(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	session, _ := h.svc.Conflicts.Get("site", h.session)
	gitq(t, session.Worktree, "checkout", "--theirs", "--", "page.md")
	gitq(t, session.Worktree, "add", "-A")
	tree := gitq(t, session.Worktree, "write-tree")
	commit, err := MergeCommit(h.dir, tree, session.Tip, session.Incoming, Identity{"Ada", "ada@example.com"}, "x")
	if err != nil {
		t.Fatal(err)
	}
	site := session.Worktree
	rec := syncRecord("landing", nowMs(), PhaseChecking, &site)
	rec.Sync.ConflictSessionID, rec.Sync.Tip, rec.Sync.Incoming = h.session, session.Tip, session.Incoming
	h.store.Insert("site", rec)
	if err := h.svc.Land(rec, commit); err != nil {
		t.Fatal(err)
	}
	if gitq(t, h.dir, "rev-parse", "content/page") != commit || exists(site) || len(h.svc.Conflicts.List("site")) != 0 {
		t.Fatal("B must hold the merge and the combine be finished")
	}
}

func TestLandRefusesASyncThatEndedWhileTheCommitWasBuilt(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	tip, other := gitq(t, h.dir, "rev-parse", "content/page"), gitq(t, h.dir, "rev-parse", "main")
	rec := syncRecord("ended-land", nowMs(), PhaseEnded, nil)
	rec.Sync.Tip, rec.Sync.Incoming = tip, other
	one := uint64(1)
	rec.Sync.EndedAt = &one
	h.store.Insert("site", rec)
	if err := h.svc.Land(rec, other); err != errLandStale {
		t.Fatal(err)
	}
	if gitq(t, h.dir, "rev-parse", "content/page") != tip || toJSON(h.rec("ended-land")) != toJSON(rec) {
		t.Fatal("moved or overwritten")
	}
}

func TestLandRefusesARecordWhoseTipMovedAfterTheBuild(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	tip, other := gitq(t, h.dir, "rev-parse", "content/page"), gitq(t, h.dir, "rev-parse", "main")
	rec := syncRecord("moved-tip", nowMs(), PhaseChecking, nil)
	rec.Sync.Tip, rec.Sync.Incoming = tip, other
	h.store.Insert("site", rec)
	h.store.Update("site", "moved-tip", func(r *SyncRecord) { r.Sync.Tip = other; r.UpdatedAt = 7 })
	if err := h.svc.Land(rec, other); err != errLandStale || gitq(t, h.dir, "rev-parse", "content/page") != tip {
		t.Fatal(err)
	}
}

func TestDecisionLineIsSingularOnlyForOne(t *testing.T) {
	for n, want := range map[int]string{1: "1 page still needs a decision.", 2: "2 pages still need a decision.", 5: "5 pages still need a decision."} {
		if got := PagesNeedingDecision(n); got != want {
			t.Fatal(got)
		}
		assertPlain(t, PagesNeedingDecision(n))
	}
}

// --- sync_watchdog.rs ---

func TestALongTurnIsCancelledAndNoted(t *testing.T) {
	t.Setenv("ORSO_SYNC_TURN_LIMIT_SECS", "1")
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow", "sleep 5\n")
	chat := must(h.svc.StartSync("site", h.session, "fake-slow"))
	deadline := time.Now().Add(10 * time.Second)
	for !slices.Contains(h.notes(chat), SyncTooLong) {
		if time.Now().After(deadline) {
			t.Fatal("no watchdog note:", h.notes(chat))
		}
		time.Sleep(50 * time.Millisecond)
	}
	if h.rec(chat).Sync.Phase != PhaseWorking {
		t.Fatal(h.rec(chat).Sync.Phase)
	}
}

func TestAStaleWatchdogDoesNotCancelANewerTurn(t *testing.T) {
	t.Setenv("ORSO_SYNC_TURN_LIMIT_SECS", "1")
	h := newSyncSetup(t, "", "true")
	h.provider("fake-stale", "sleep 5\n")
	chat := must(h.svc.StartSync("site", h.session, "fake-stale"))
	if !h.chats.IsRunning("site", chat) {
		t.Fatal("not running")
	}
	if err := h.chats.sendMessage("site", chat, "keep going"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1800 * time.Millisecond)
	if !h.chats.IsRunning("site", chat) || slices.Contains(h.notes(chat), SyncTooLong) {
		t.Fatal("the older turn's timer touched the newer turn", h.notes(chat))
	}
}

func TestAChatThatCombinesASharedChangePushesIt(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	remote := filepath.Join(h.tmp, "remote.git")
	gitq(t, h.tmp, "init", "-q", "--bare", remote)
	gitq(t, h.dir, "remote", "add", "origin", remote)
	gitq(t, h.dir, "push", "-q", "-u", "origin", "content/page")
	h.svc.Projects = platform.ProjectMap{"site": {Dir: h.dir, Repo: "acme/site"}, "other": {Dir: h.tmp}}
	h.svc.GitHub = &fakeGitHub{signedIn: true}
	h.provider("fake-resolve-shared", resolveTheirs)
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve-shared"))
	h.waitForPhase(chat, PhaseCombined)
	h.waitFor("the combined change on GitHub", func() bool {
		return gitq(t, remote, "rev-parse", "content/page") == gitq(t, h.dir, "rev-parse", "content/page")
	})
}

func TestAChatThatCombinesAnUnsharedChangePushesNothing(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	remote := filepath.Join(h.tmp, "remote.git")
	gitq(t, h.tmp, "init", "-q", "--bare", remote)
	gitq(t, h.dir, "remote", "add", "origin", remote)
	h.svc.Projects = platform.ProjectMap{"site": {Dir: h.dir, Repo: "acme/site"}, "other": {Dir: h.tmp}}
	h.svc.GitHub = &fakeGitHub{signedIn: true}
	h.provider("fake-resolve-unshared", resolveTheirs)
	chat := must(h.svc.StartSync("site", h.session, "fake-resolve-unshared"))
	h.waitForPhase(chat, PhaseCombined)
	h.waitForGone(chat)
	if out := gitq(t, remote, "branch", "--list", "content/page"); out != "" {
		t.Fatal("an unshared change was pushed:", out)
	}
}
