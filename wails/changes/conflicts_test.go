package changes

// Port of tests/changes/changes_conflicts.rs.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func gitq(t *testing.T, dir string, args ...string) string {
	return gitCLI(t, dir, append([]string{"-c", "core.hooksPath=/dev/null"}, args...)...)
}

// conflictFixture: page.md base → yours on content/page, latest (plus other.md) on main;
// content/page checked out.
func conflictFixture(t *testing.T, base, yours, latest string) (dir, tip, incoming string) {
	dir = filepath.Join(t.TempDir(), "site")
	os.MkdirAll(dir, 0o755)
	gitq(t, dir, "init", "-q", "-b", "main")
	gitq(t, dir, "config", "user.name", "Ada")
	gitq(t, dir, "config", "user.email", "ada@example.com")
	write(t, filepath.Join(dir, "page.md"), base)
	gitq(t, dir, "add", ".")
	gitq(t, dir, "commit", "-q", "-m", "base")
	gitq(t, dir, "checkout", "-q", "-b", "content/page")
	write(t, filepath.Join(dir, "page.md"), yours)
	gitq(t, dir, "commit", "-q", "-am", "mine")
	tip = gitq(t, dir, "rev-parse", "HEAD")
	gitq(t, dir, "checkout", "-q", "main")
	write(t, filepath.Join(dir, "page.md"), latest)
	write(t, filepath.Join(dir, "other.md"), "clean addition\n")
	gitq(t, dir, "add", ".")
	gitq(t, dir, "commit", "-q", "-m", "latest")
	incoming = gitq(t, dir, "rev-parse", "HEAD")
	gitq(t, dir, "checkout", "-q", "content/page")
	return
}

var orsoIdentity = Identity{Name: "orso", Email: "orso@localhost"}

func TestSessionRecordsThreeVersionsWithoutTouchingBranch(t *testing.T) {
	dir, tip, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	sessions := newSessions(t, dir)
	s := must(sessions.Start(dir, "site", "content/page", incoming))
	if s.Tip != tip || s.Incoming != incoming || len(s.Files) != 1 {
		t.Fatal(s)
	}
	f := s.Files[0]
	if f.Path != "page.md" || f.Binary || gitq(t, dir, "cat-file", "blob", f.OursOID) != "mine" ||
		gitq(t, dir, "cat-file", "blob", f.TheirsOID) != "latest" || gitq(t, dir, "cat-file", "blob", *f.BaseOID) != "old" {
		t.Fatal(f)
	}
	if gitq(t, dir, "rev-parse", "content/page") != tip || read(t, filepath.Join(dir, "page.md")) != "mine\n" {
		t.Fatal("touched")
	}
}

func TestChoiceKeepsCleanIncomingEditsAndFinishAuthorsMerge(t *testing.T) {
	dir, tip, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	sessions := newSessions(t, dir)
	s := must(sessions.Start(dir, "site", "content/page", incoming))
	must(sessions.Choose("site", s.ID, "page.md", Yours))
	merged := must(sessions.Finish("site", s.ID, Identity{Name: "Grace", Email: "grace@example.com"}))
	if gitq(t, dir, "rev-parse", "content/page") != merged ||
		gitq(t, dir, "rev-list", "--parents", "-n", "1", merged) != merged+" "+tip+" "+incoming ||
		gitq(t, dir, "show", merged+":page.md") != "mine" || gitq(t, dir, "show", merged+":other.md") != "clean addition" ||
		gitq(t, dir, "show", "-s", "--format=%an <%ae>", merged) != "Grace <grace@example.com>" {
		t.Fatal("merge")
	}
}

func TestBothCombinesEachConflictRegionOnceAndAbandonChangesNothing(t *testing.T) {
	seps := "separator 1\nseparator 2\nseparator 3\nseparator 4\nseparator 5\n"
	dir, tip, incoming := conflictFixture(t, "start\nold a\n"+seps+"old b\nend\n", "start\nmine a\n"+seps+"mine b\nend\n", "start\nlatest a\n"+seps+"latest b\nend\n")
	sessions := newSessions(t, dir)
	s := must(sessions.Start(dir, "site", "content/page", incoming))
	c := must(sessions.Choose("site", s.ID, "page.md", Both))
	content := gitq(t, dir, "show", c.Tree+":page.md")
	if !strings.Contains(content, "mine a\nlatest a") || !strings.Contains(content, "mine b\nlatest b") || !strings.Contains(content, "separator") {
		t.Fatal(content)
	}
	if gitq(t, dir, "show", c.Tree+":other.md") != "clean addition" {
		t.Fatal("other")
	}
	must(0, sessions.Abandon("site", s.ID))
	if gitq(t, dir, "rev-parse", "content/page") != tip || gitq(t, dir, "rev-parse", "main") != incoming || gitq(t, dir, "status", "--porcelain") != "" {
		t.Fatal("changed")
	}
}

func TestBinaryConflictRejectsBothAndStaleTipRejectsFinish(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "\x00old", "\x00mine", "\x00latest")
	sessions := newSessions(t, dir)
	s := must(sessions.Start(dir, "site", "content/page", incoming))
	if !s.Files[0].Binary {
		t.Fatal("not binary")
	}
	if _, err := sessions.Choose("site", s.ID, "page.md", Both); err == nil {
		t.Fatal("both on binary")
	}
	must(sessions.Choose("site", s.ID, "page.md", Latest))
	if got := must(sessions.Get("site", s.ID)); got.Choices["page.md"] != Latest {
		t.Fatal(got.Choices)
	}
	commitFile(t, dir, "new.md", "later\n", "later")
	newer := gitq(t, dir, "rev-parse", "HEAD")
	if _, err := sessions.Finish("site", s.ID, orsoIdentity); err == nil {
		t.Fatal("finished on a stale tip")
	}
	if gitq(t, dir, "rev-parse", "content/page") != newer {
		t.Fatal("moved")
	}
}

func TestAdvanceBranchRefusesMovedTip(t *testing.T) {
	dir, tip, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	commitFile(t, dir, "new.md", "later\n", "later")
	newer := gitq(t, dir, "rev-parse", "HEAD")
	err := AdvanceBranch(dir, "content/page", tip, incoming)
	var e *platform.Error
	if !asErr(err, &e) || e.Status != 409 || gitq(t, dir, "rev-parse", "content/page") != newer {
		t.Fatal(err)
	}
}

func TestBinaryChoicePreservesExactBytes(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "\x00old", "\x00mine", "\x00latest")
	sessions := newSessions(t, dir)
	s := must(sessions.Start(dir, "site", "content/page", incoming))
	must(sessions.Choose("site", s.ID, "page.md", Latest))
	commit := must(sessions.Finish("site", s.ID, orsoIdentity))
	out, err := exec.Command("git", "-C", dir, "show", commit+":page.md").Output()
	if err != nil || !bytes.Equal(out, []byte("\x00latest")) {
		t.Fatal(err, out)
	}
}

func TestLatestChoiceUsesLatestFileMode(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	gitq(t, dir, "update-index", "--chmod=+x", "page.md")
	gitq(t, dir, "commit", "-q", "-m", "make executable")
	sessions := newSessions(t, dir)
	s := must(sessions.Start(dir, "site", "content/page", incoming))
	c := must(sessions.Choose("site", s.ID, "page.md", Latest))
	if got := gitq(t, dir, "ls-tree", c.Tree, "page.md"); !strings.HasPrefix(got, "100644 ") {
		t.Fatal(got)
	}
}

func TestDeletionConflictCanKeepDeletedOrModifiedFile(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	gitq(t, dir, "rm", "-q", "page.md")
	gitq(t, dir, "commit", "-q", "-m", "delete page")
	sessions := newSessions(t, dir)
	s := must(sessions.Start(dir, "site", "content/page", incoming))
	if !s.Files[0].OursDeleted || s.Files[0].TheirsDeleted {
		t.Fatal(s.Files[0])
	}
	if _, err := sessions.Choose("site", s.ID, "page.md", Both); err == nil {
		t.Fatal("both on a deletion")
	}
	if c := must(sessions.Choose("site", s.ID, "page.md", Yours)); gitq(t, dir, "ls-tree", c.Tree, "page.md") != "" {
		t.Fatal("not deleted")
	}
	if c := must(sessions.Choose("site", s.ID, "page.md", Latest)); !strings.Contains(gitq(t, dir, "show", c.Tree+":page.md"), "latest") {
		t.Fatal("not modified")
	}
	merged := must(sessions.Finish("site", s.ID, orsoIdentity))
	if gitq(t, dir, "show", merged+":page.md") != "latest" {
		t.Fatal("merge")
	}
}

func TestSessionsOnDifferentBranchesCoexist(t *testing.T) {
	dir, tip, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	gitq(t, dir, "branch", "content/other", tip)
	sessions := newSessions(t, dir)
	first := must(sessions.Start(dir, "site", "content/page", incoming))
	second := must(sessions.Start(dir, "site", "content/other", incoming))
	if first.ID == second.ID || len(sessions.List("site")) != 2 {
		t.Fatal("sessions")
	}
	if _, err := sessions.Start(dir, "site", "content/page", incoming); err == nil {
		t.Fatal("second session on one branch")
	}
	if must(sessions.Get("site", first.ID)).Tip != tip {
		t.Fatal("tip")
	}
}

func TestFinishChecksResultBuildEvenWhenPreviewWasNeverOpened(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	write(t, filepath.Join(dir, "package.json"), `{"scripts":{"build":"echo 'SyntaxError: broken page' >&2; exit 1"}}`)
	gitq(t, dir, "add", "package.json")
	gitq(t, dir, "commit", "-q", "-m", "broken build")
	tip := gitq(t, dir, "rev-parse", "HEAD")
	sessions := newSessions(t, dir)
	s := must(sessions.Start(dir, "site", "content/page", incoming))
	must(sessions.Choose("site", s.ID, "page.md", Yours))
	previews := NewConflictPreviews(t.TempDir(), shBuilder, httptestOpener)
	if _, err := sessions.FinishValidated("site", s.ID, orsoIdentity, previews); err == nil {
		t.Fatal("an invalid result must prevent a merge")
	}
	if gitq(t, dir, "rev-parse", "HEAD") != tip || !previews.IsInvalid(previewID("site", s.ID), SourceResult) {
		t.Fatal("merged or not invalid")
	}
	previews.RemoveSession(previewID("site", s.ID))
}

func TestConflictAPIListsChoicesAndFinishesOnlyItsProject(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	a, svc := newServiceApp(t, Deps{StateDir: t.TempDir(), Projects: platform.ProjectMap{"site": {Dir: dir}}})
	s := must(svc.Conflicts.Start(dir, "site", "content/page", incoming))
	if code, v := a.call("GET", "/api/changes/conflicts?project=site", nil); code != 200 || v["sessions"].([]any)[0].(map[string]any)["id"] != s.ID {
		t.Fatal(code, v)
	}
	if code, v := a.call("POST", "/api/changes/update", map[string]any{"project": "site"}); code != 409 {
		t.Fatal(code, v)
	}
	detail := "/api/changes/conflicts/" + s.ID + "?project=site"
	code, v := a.call("GET", detail, nil)
	f := v["files"].([]any)[0].(map[string]any)
	if code != 200 || f["path"] != "page.md" || !strings.Contains(f["patch"].(string), "+latest") {
		t.Fatal(code, v)
	}
	if code, v := a.call("GET", "/api/changes/conflicts/"+s.ID+"?project=other", nil); code != 404 {
		t.Fatal(code, v)
	}
	choice := "/api/changes/conflicts/" + s.ID + "/choice"
	if code, v := a.call("POST", choice, map[string]any{"project": "site", "path": "../other.md", "choice": "yours"}); code != 400 {
		t.Fatal(code, v)
	}
	if code, v := a.call("POST", choice, map[string]any{"project": "site", "path": "page.md", "choice": "yours"}); code != 200 || v["complete"] != true {
		t.Fatal(code, v)
	}
	code, v = a.call("GET", detail, nil)
	if code != 200 || v["choices"].(map[string]any)["page.md"] != "yours" || v["candidate"].(map[string]any)["complete"] != true {
		t.Fatal(code, v)
	}
	if code, v := a.call("POST", "/api/changes/conflicts/"+s.ID+"/finish", map[string]any{"project": "site"}); code != 200 {
		t.Fatal(code, v)
	}
	if gitq(t, dir, "show", "HEAD:page.md") != "mine" {
		t.Fatal("not finished")
	}
}

// F2.6 (#495): a combine whose branch already holds its incoming commit is removed when listed.
func TestListRemovesACombineWhoseBranchAlreadyHoldsIncoming(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	a, svc := newServiceApp(t, Deps{StateDir: t.TempDir(), Projects: platform.ProjectMap{"site": {Dir: dir}}})
	s := must(svc.Conflicts.Start(dir, "site", "content/page", incoming))
	if len(svc.Conflicts.List("site")) != 1 {
		t.Fatal("a live combine was dropped")
	}
	// Combined another way: the branch now holds incoming.
	gitq(t, dir, "merge", "-q", "-s", "ours", "-m", "combined", incoming)
	if l := svc.Conflicts.List("site"); len(l) != 0 {
		t.Fatal("a stale combine is still listed:", l)
	}
	if exists(s.Worktree) || strings.Contains(gitq(t, dir, "worktree", "list"), s.Worktree) {
		t.Fatal("the stale combine's worktree was kept")
	}
	if code, v := a.call("POST", "/api/changes/update", map[string]any{"project": "site"}); code != 200 {
		t.Fatal("Get latest still blocked:", code, v)
	}
}

// F2.6 (#495): a combine whose branch was deleted is removed when listed.
func TestListRemovesACombineWhoseBranchWasDeleted(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	sessions := newSessions(t, dir)
	s := must(sessions.Start(dir, "site", "content/page", incoming))
	gitq(t, dir, "checkout", "-q", "main")
	gitq(t, dir, "branch", "-q", "-D", "content/page")
	if l := sessions.List("site"); len(l) != 0 {
		t.Fatal("a combine for a deleted branch is still listed:", l)
	}
	if exists(s.Worktree) || strings.Contains(gitq(t, dir, "worktree", "list"), s.Worktree) {
		t.Fatal("the stale combine's worktree was kept")
	}
}

// F2.6 (#495): removing a stale combine ends the combine chat opened for it.
func TestListEndsTheChatOfAStaleCombine(t *testing.T) {
	h := newSyncSetup(t, "", "true")
	h.provider("fake-slow", "sleep 3\n")
	chat := h.start("fake-slow")
	// Combine ids repeat across projects and other combines may have chats: only this one ends.
	others := map[string]SyncRecord{
		"other": {ID: "aaaaaaaaaaaaaaaa", Kind: KindSync, Sync: &SyncState{ConflictSessionID: h.session, Phase: PhaseWorking}},
		"site":  {ID: "bbbbbbbbbbbbbbbb", Kind: KindSync, Sync: &SyncState{ConflictSessionID: "636f6e74656e742f6f74686572", Phase: PhaseWorking}},
	}
	for project, r := range others {
		must(0, h.store.Insert(project, r))
	}
	if len(h.svc.Conflicts.List("site")) != 1 {
		t.Fatal("a live combine was dropped")
	}
	gitq(t, h.dir, "merge", "-q", "-s", "ours", "-m", "combined", h.rec(chat).Sync.Incoming)
	if s, v := h.call("GET", "/api/changes/conflicts?project=site", nil); s != 200 || len(v["sessions"].([]any)) != 0 {
		t.Fatal(s, v)
	}
	st := h.rec(chat).Sync
	if !phaseTerminal(st.Phase) || st.EndedAt == nil || h.chats.isLive("site", chat) || exists(h.site(chat)) {
		t.Fatal("the stale combine's chat is still open:", st)
	}
	for project, r := range others {
		if got, _ := h.store.Get(project, r.ID); !isActive(got) {
			t.Fatal("another combine's chat was ended:", project, got.Sync)
		}
	}
}

// #495 review: a git failure is not a deleted branch, so it never throws a combine away.
func TestStalenessKeepsACombineWhenGitCannotAnswer(t *testing.T) {
	s := &ConflictSession{Dir: filepath.Join(t.TempDir(), "missing"), Branch: "content/page", Incoming: strings.Repeat("a", 40)}
	if stale, _ := staleness(s); stale {
		t.Fatal("a failed git call counted as a deleted branch")
	}
}
