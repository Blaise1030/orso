package changes

// Ports of the src/changes/sync_chat.rs unit tests.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func sh(t *testing.T, dir string, args ...string) string {
	return gitq(t, dir, append([]string{"-c", "user.name=T", "-c", "user.email=t@e"}, args...)...)
}

// conflicted: a repo mid-merge with a conflict in page.md; live adds files on the incoming side.
func conflicted(t *testing.T, live func(dir string)) (dir, tip, incoming string) {
	dir = t.TempDir()
	sh(t, dir, "init", "-q", "-b", "main")
	// The merge below needs an identity, and a CI runner has none.
	sh(t, dir, "config", "user.name", "T")
	sh(t, dir, "config", "user.email", "t@e")
	write(t, filepath.Join(dir, "page.md"), "title: base\n")
	write(t, filepath.Join(dir, "notes.md"), "Notes\n=======\n")
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-qm", "base")
	sh(t, dir, "checkout", "-qb", "draft")
	write(t, filepath.Join(dir, "page.md"), "title: draft\n")
	sh(t, dir, "commit", "-qam", "draft")
	tip = sh(t, dir, "rev-parse", "HEAD")
	sh(t, dir, "checkout", "-q", "main")
	write(t, filepath.Join(dir, "page.md"), "title: live\n")
	if live != nil {
		live(dir)
	}
	sh(t, dir, "add", "-A")
	sh(t, dir, "commit", "-qm", "live")
	incoming = sh(t, dir, "rev-parse", "HEAD")
	sh(t, dir, "checkout", "-q", "draft")
	status, _, _, _ := gitRaw(dir, nil, nil, "merge", "--no-commit", "--no-ff", incoming)
	if status != 1 || !strings.Contains(read(t, filepath.Join(dir, "page.md")), "<<<<<<< ") {
		t.Fatal("fixture must conflict")
	}
	return
}

func resolvePage(t *testing.T, dir string) {
	write(t, filepath.Join(dir, "page.md"), "title: draft and live\n")
}

func stRecord(branch, tip, incoming string, files ...string) SyncState {
	return SyncState{ConflictSessionID: "session", Branch: branch, Tip: tip, Incoming: incoming, Files: files, Phase: PhaseChecking}
}

// stateAt: a sync state whose branch is the fixture's HEAD, the draft it started from.
func stateAt(t *testing.T, dir, tip, incoming string, files ...string) SyncState {
	sh(t, dir, "branch", "-f", "content/page", "HEAD")
	return stRecord("content/page", tip, incoming, files...)
}

func verdictOf(t *testing.T, st SyncState, dir string) (int, int) {
	v, n, err := Verify(st, dir, dir)
	if err != nil {
		t.Fatal(err)
	}
	return v, n
}

func TestRemoveWorktreeForgetsAMissingSiteAndKeepsTheUsersOfflineWorktree(t *testing.T) {
	tmp := t.TempDir()
	project := filepath.Join(tmp, "project")
	os.MkdirAll(project, 0o755)
	sh(t, project, "init", "-q", "-b", "main")
	write(t, filepath.Join(project, "page.md"), "x\n")
	sh(t, project, "add", ".")
	sh(t, project, "commit", "-qm", "base")
	mine := offlineWorktree(t, project)
	chat := filepath.Join(tmp, "chat")
	site := filepath.Join(chat, "site")
	sh(t, project, "worktree", "add", "--detach", "--quiet", site, "HEAD")
	listed := filepath.Join(must(filepath.EvalSymlinks(tmp)), "chat", "site")
	os.RemoveAll(site)
	RemoveWorktree(project, chat)
	if listsWorktree(t, project, listed) || exists(chat) {
		t.Fatal("the sync worktree is left")
	}
	if !listsWorktree(t, project, mine) {
		t.Fatal("removing a sync worktree forgot the user's offline worktree")
	}
}

func unitService(t *testing.T) (*Service, *memStore, *fakeChats) {
	store, chats := newMemStore(), newFakeChats(nil)
	s := New(Deps{Projects: projectsOf(t.TempDir(), ""), StateDir: t.TempDir(), Store: store, Chats: chats})
	chats.svc = s
	return s, store, chats
}

func TestTerminalSyncIgnoresLaterPhaseWrites(t *testing.T) {
	s, store, chats := unitService(t)
	events, cancel := s.Events.Subscribe()
	defer cancel()
	rec := syncRecord("c1", 0, PhaseEnded, nil)
	one := uint64(1)
	rec.Sync.EndedAt = &one
	store.Insert("site", rec)
	if r, err := s.setPhase("site", "c1", PhaseChecking); r != nil || err != nil {
		t.Fatal(r, err)
	}
	got, _ := store.Get("site", "c1")
	s.note(got, SyncAgentMoved)
	got, _ = store.Get("site", "c1")
	if got.Sync.Phase != PhaseEnded || *got.Sync.EndedAt != 1 || got.UpdatedAt != 0 || len(chats.history("site", "c1")) != 0 || len(events) != 0 {
		t.Fatal(got)
	}
}

func TestNoteDoesNotReopenACheckingSync(t *testing.T) {
	s, store, chats := unitService(t)
	events, cancel := s.Events.Subscribe()
	defer cancel()
	store.Insert("site", syncRecord("c1", 0, PhaseChecking, nil))
	got, _ := store.Get("site", "c1")
	s.note(got, SyncTooLong)
	got, _ = store.Get("site", "c1")
	if got.Sync.Phase != PhaseChecking || got.UpdatedAt != 0 || len(chats.history("site", "c1")) != 0 || len(events) != 0 {
		t.Fatal(got)
	}
}

// The refused chat message is wails/chat's; here: with the check lock held elsewhere, the turn
// end still flips the sync to checking at once.
func TestTurnEndLocksTheComposerBeforeWaitingForTheCheckLock(t *testing.T) {
	s, store, _ := unitService(t)
	store.Insert("site", syncRecord("c1", 0, PhaseWorking, nil))
	advanceLock.Lock()
	done := s.OnTurnEnd("site", "c1", "end_turn")
	got, _ := store.Get("site", "c1")
	phase := got.Sync.Phase
	store.Update("site", "c1", func(r *SyncRecord) { r.Sync.Phase = PhaseEnded })
	advanceLock.Unlock()
	<-done
	if phase != PhaseChecking {
		t.Fatal(phase)
	}
}

func TestRepairRefusesWhileATurnIsRunning(t *testing.T) {
	s, store, chats := unitService(t)
	defer chats.shutdown()
	cwd := t.TempDir()
	store.Insert("site", syncRecord("c1", 0, PhaseWorking, &cwd))
	script := filepath.Join(t.TempDir(), "slow.sh")
	write(t, script, "sleep 5\n")
	chats.providers["slow"] = script
	rec, _ := store.Get("site", "c1")
	rec.Provider = "slow"
	must(0, chats.EnsureAgent("site", "c1", cwd, rec))
	must(0, chats.sendMessage("site", "c1", "hello"))
	gen, _ := chats.Generation("site", "c1")
	s.repair("site", "c1")
	if g, _ := chats.Generation("site", "c1"); g != gen || !chats.IsRunning("site", "c1") {
		t.Fatal("the repair prompt dispatched over a running turn")
	}
}

func TestVerifyRejectsMarkers(t *testing.T) {
	dir, tip, incoming := conflicted(t, nil)
	if v, n := verdictOf(t, stateAt(t, dir, tip, incoming, "page.md"), dir); v != VerdictMarkers || n != 1 {
		t.Fatal(v, n)
	}
}

func TestVerifyIgnoresMarkersOutsideConflictedFiles(t *testing.T) {
	dir, tip, incoming := conflicted(t, nil)
	st := stateAt(t, dir, tip, incoming, "page.md")
	resolvePage(t, dir)
	if v, _ := verdictOf(t, st, dir); v != VerdictPass {
		t.Fatal(v)
	}
}

func TestVerifyRejectsAgentCommit(t *testing.T) {
	dir, tip, incoming := conflicted(t, nil)
	st := stateAt(t, dir, tip, incoming, "page.md")
	resolvePage(t, dir)
	sh(t, dir, "commit", "-qam", "agent")
	if v, _ := verdictOf(t, st, dir); v != VerdictAgentMovedGit {
		t.Fatal(v)
	}
}

func TestVerifyRejectsNewSymlink(t *testing.T) {
	dir, tip, incoming := conflicted(t, nil)
	st := stateAt(t, dir, tip, incoming, "page.md")
	resolvePage(t, dir)
	os.Symlink("/etc/passwd", filepath.Join(dir, "link"))
	if v, _ := verdictOf(t, st, dir); v != VerdictSymlink {
		t.Fatal(v)
	}
}

func TestVerifyAllowsSymlinkFromIncoming(t *testing.T) {
	dir, tip, incoming := conflicted(t, func(dir string) { os.Symlink("page.md", filepath.Join(dir, "link")) })
	st := stateAt(t, dir, tip, incoming, "page.md")
	resolvePage(t, dir)
	if v, _ := verdictOf(t, st, dir); v != VerdictPass {
		t.Fatal(v)
	}
}

func TestMovedDraftIsReported(t *testing.T) {
	dir, tip, incoming := conflicted(t, nil)
	if v, _ := verdictOf(t, stateAt(t, dir, tip+"0", incoming, "page.md"), dir); v != VerdictDraftMoved {
		t.Fatal(v)
	}
}

func TestMarkerVerdictCountsFiles(t *testing.T) {
	dir, tip, incoming := conflicted(t, nil)
	if v, n := verdictOf(t, stateAt(t, dir, tip, incoming, "page.md", "other.md"), dir); v != VerdictMarkers || n != 1 {
		t.Fatal(v, n)
	}
}

func TestLabelsFromFileStems(t *testing.T) {
	for in, want := range map[string]string{"src/content/pricing-plans.md": "Pricing plans", "about_us.yaml": "About us", ".md": ".md"} {
		if got := Label(in); got != want {
			t.Fatal(in, got)
		}
	}
}

func TestTitleNamesUpToThreeFilesWithin72Chars(t *testing.T) {
	if got := Title(stRecord("content/page", "tip", "incoming", "src/content/pricing-plans.md", "about_us.md", "home.md", "extra.md")); got != "Combining Pricing plans, About us, Home" {
		t.Fatal(got)
	}
	long := strings.Repeat("x", 60) + ".md"
	got := Title(stRecord("content/page", "tip", "incoming", long, long))
	if utf8.RuneCountInString(got) != 72 || !strings.HasPrefix(got, "Combining ") {
		t.Fatal(got)
	}
}

func TestIntroNamesThePagesAndPromisesToKeepBoth(t *testing.T) {
	if got := Intro(stRecord("content/page", "tip", "incoming", "src/content/about.md")); got != "You and a teammate both changed About. I'll keep both changes and check the site still works." {
		t.Fatal(got)
	}
	if got := Intro(stRecord("content/page", "tip", "incoming", "about.md", "pricing.md", "home.md")); got != "You and a teammate both changed About, Pricing and Home. I'll keep both changes and check the site still works." {
		t.Fatal(got)
	}
}

func TestVisibleCopyHasNoGitVocabulary(t *testing.T) {
	st := stRecord("content/page", "tip", "incoming", "about.md", "pricing.md")
	intro, prompt := Intro(st), OpeningPrompt(st)
	if !strings.Contains(prompt, intro) || SyncUnexpected != "I couldn't finish combining. Nothing changed." {
		t.Fatal(prompt)
	}
	one, many := PagesNeedingDecision(1), PagesNeedingDecision(2)
	if one != "1 page still needs a decision." || many != "2 pages still need a decision." {
		t.Fatal(one, many)
	}
	for _, text := range []string{SyncIntro, SyncDone, SyncMarkers, SyncMarkersOne, SyncOneFile, SyncBuildRetry, SyncBuildFailed,
		SyncDraftMoved, SyncEnded, SyncExpired, SyncUnavailable, SyncTooLong, SyncRecoveryFail, SyncUnexpected, SyncAgentMoved,
		intro, prompt, one, many} {
		assertPlain(t, text)
	}
}

// Rust maps SyncPhase to its wire name; in Go the phases are their wire names.
func TestEveryWirePhaseIsANonemptyName(t *testing.T) {
	for phase, wire := range map[string]string{PhaseWorking: "working", PhaseChecking: "checking", PhaseCombined: "combined", PhaseEnded: "ended", PhaseExpired: "expired"} {
		if phase != wire {
			t.Fatal(phase, wire)
		}
	}
}
