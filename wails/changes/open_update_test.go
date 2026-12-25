package changes

// Opening a project brings GitHub's main into its drafts (#605), and Undo takes it out.

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// opened is a site cloned to dir from tmp/remote.git, with its daemon.
type opened struct {
	*app
	t        *testing.T
	svc      *Service
	tmp, dir string
}

func openable(t *testing.T) *opened {
	tmp := t.TempDir()
	dir := latestClone(t, tmp)
	a, svc := newServiceApp(t, Deps{Projects: platform.ProjectMap{"site": {Dir: dir}}, StateDir: filepath.Join(tmp, "state")})
	return &opened{a, t, svc, tmp, dir}
}

// open opens the project: the updated drafts, branch → its new commit.
func (o *opened) open() map[string]string { o.t.Helper(); return openProject(o.t, o.app) }

func openProject(t *testing.T, a *app) map[string]string {
	t.Helper()
	s, v := a.call("POST", "/api/changes/pull-main", map[string]any{"project": "site"})
	if s != 200 {
		t.Fatal(s, v)
	}
	got := map[string]string{}
	drafts, _ := v["drafts"].([]any)
	for _, d := range drafts {
		m := d.(map[string]any)
		got[m["branch"].(string)] = m["commit"].(string)
	}
	return got
}

// undo picks Undo on the note about drafts: the branches put back, and those left alone.
func (o *opened) undo(drafts map[string]string) (undone, kept []string) {
	o.t.Helper()
	s, v := o.call("POST", "/api/changes/undo-update", map[string]any{"project": "site", "drafts": drafts})
	if s != 200 {
		o.t.Fatal(s, v)
	}
	list := func(k string) []string {
		out := []string{}
		for _, b := range v[k].([]any) {
			out = append(out, b.(string))
		}
		slices.Sort(out)
		return out
	}
	return list("undone"), list("kept")
}

// holds: branch's tip merges main into its earlier tip.
func holds(t *testing.T, dir, branch, before, main string) bool {
	t.Helper()
	return gitCLI(t, dir, "show", "-s", "--format=%P", branch) == before+" "+main
}

func branchNames(m map[string]string) []string {
	out := []string{}
	for b := range m {
		out = append(out, b)
	}
	slices.Sort(out)
	return out
}

func TestOpeningUpdatesTheOpenDraftAndTheOthers(t *testing.T) {
	o := openable(t)
	first := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	second := changeWithEdit(t, o.dir, "Second", "second.md", "two\n")
	was1, was2 := rev(t, o.dir, first), rev(t, o.dir, second)
	main := pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	got := o.open()
	if !holds(t, o.dir, first, was1, main) || !holds(t, o.dir, second, was2, main) {
		t.Fatal("drafts not updated", got)
	}
	if got[first] != rev(t, o.dir, first) || got[second] != rev(t, o.dir, second) || len(got) != 2 {
		t.Fatal(got)
	}
	if current(t, o.dir) != second || !exists(filepath.Join(o.dir, "news.md")) || gitCLI(t, o.dir, "status", "--porcelain") != "" {
		t.Fatal("the open draft's files don't match it")
	}
}

func TestOpeningLeavesAConflictingDraftAndSaysNothing(t *testing.T) {
	o := openable(t)
	clash := changeWithEdit(t, o.dir, "Clash", "news.md", "mine\n")
	fine := changeWithEdit(t, o.dir, "Fine", "fine.md", "fine\n")
	tip := rev(t, o.dir, clash)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	s, v := o.call("POST", "/api/changes/pull-main", map[string]any{"project": "site"})
	drafts, _ := v["drafts"].([]any)
	if s != 200 || len(drafts) != 1 || drafts[0].(map[string]any)["branch"] != fine || len(v) != 2 {
		t.Fatal(s, v)
	}
	if rev(t, o.dir, clash) != tip || len(o.svc.Conflicts.List("site")) != 0 {
		t.Fatal("the conflicting draft was touched")
	}
	// Get latest still handles it.
	if s, v := o.call("POST", "/api/changes/update", map[string]any{"project": "site"}); s != 200 || len(v["conflictSessions"].(map[string]any)) != 1 {
		t.Fatal(s, v)
	}
}

func TestOpeningLeavesTheOpenDraftWhenItConflicts(t *testing.T) {
	o := openable(t)
	clash := changeWithEdit(t, o.dir, "Clash", "news.md", "mine\n")
	tip := rev(t, o.dir, clash)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	if got := o.open(); len(got) != 0 || rev(t, o.dir, clash) != tip || len(o.svc.Conflicts.List("site")) != 0 {
		t.Fatal(got)
	}
	if read(t, filepath.Join(o.dir, "news.md")) != "mine\n" || gitCLI(t, o.dir, "status", "--porcelain") != "" || exists(filepath.Join(o.dir, ".git", "MERGE_HEAD")) {
		t.Fatal("the open draft's files were touched")
	}
}

func TestOpeningUpdatesOnlyDrafts(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	gitCLI(t, o.dir, "branch", "feature/x", draft)
	tip := rev(t, o.dir, "feature/x")
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	if got := o.open(); !slices.Equal(branchNames(got), []string{draft}) || rev(t, o.dir, "feature/x") != tip {
		t.Fatal(got)
	}
}

func TestOpeningLeavesTheOpenDraftWithUnsavedEdits(t *testing.T) {
	for name, file := range map[string]string{"an edited entry": "open.md", "a new entry": "new.md"} {
		t.Run(name, func(t *testing.T) {
			o := openable(t)
			other := changeWithEdit(t, o.dir, "Other", "other.md", "other\n")
			draft := changeWithEdit(t, o.dir, "Open", "open.md", "saved\n")
			tip := rev(t, o.dir, draft)
			write(t, filepath.Join(o.dir, file), "unsaved\n")
			status := gitCLI(t, o.dir, "status", "--porcelain")
			main := pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
			got := o.open()
			if !slices.Equal(branchNames(got), []string{other}) || !isAncestorCLI(o.dir, main, other) {
				t.Fatal("the other draft wasn't updated", got)
			}
			if rev(t, o.dir, draft) != tip || read(t, filepath.Join(o.dir, file)) != "unsaved\n" ||
				gitCLI(t, o.dir, "status", "--porcelain") != status || exists(filepath.Join(o.dir, "news.md")) {
				t.Fatal("the open draft was touched")
			}
		})
	}
}

func TestOpeningLeavesTheOpenDraftDuringAnAgentTurn(t *testing.T) {
	o := openable(t)
	chats := newFakeChats(nil)
	chats.chats["site/c1"] = &fakeChat{live: true, running: true}
	o.svc.Chats = chats
	other := changeWithEdit(t, o.dir, "Other", "other.md", "other\n")
	draft := changeWithEdit(t, o.dir, "Open", "open.md", "saved\n")
	tip := rev(t, o.dir, draft)
	main := pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	got := o.open()
	if !slices.Equal(branchNames(got), []string{other}) || !isAncestorCLI(o.dir, main, other) {
		t.Fatal("the other draft wasn't updated", got)
	}
	if rev(t, o.dir, draft) != tip || exists(filepath.Join(o.dir, "news.md")) {
		t.Fatal("the open draft was touched")
	}
}

func TestOpeningUpdatesNoDraftWhileACombineIsInProgress(t *testing.T) {
	o := openable(t)
	clash := changeWithEdit(t, o.dir, "Clash", "news.md", "mine\n")
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	if s, v := o.call("POST", "/api/changes/update", map[string]any{"project": "site"}); s != 200 || len(o.svc.Conflicts.List("site")) != 1 {
		t.Fatal(s, v)
	}
	fine := changeWithEdit(t, o.dir, "Fine", "fine.md", "fine\n")
	tips := []string{rev(t, o.dir, clash), rev(t, o.dir, fine)}
	main := pushToRemoteMain(t, o.tmp, "more.md", "more\n")
	if got := o.open(); len(got) != 0 || !slices.Equal([]string{rev(t, o.dir, clash), rev(t, o.dir, fine)}, tips) {
		t.Fatal("a draft moved during a combine", got)
	}
	// Once the combine is gone, opening updates them again.
	for _, c := range o.svc.Conflicts.List("site") {
		must(0, o.svc.Conflicts.Abandon("site", c.ID))
	}
	if got := o.open(); !slices.Equal(branchNames(got), []string{fine}) || !holds(t, o.dir, fine, tips[1], main) {
		t.Fatal(got)
	}
}

func TestOpeningChangesNoDraftWhenGitHubIsUnreachable(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	tip := rev(t, o.dir, draft)
	// The clone already knows a newer main than the draft has.
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	gitCLI(t, o.dir, "fetch", "-q", "origin")
	gitCLI(t, o.dir, "remote", "set-url", "origin", filepath.Join(o.tmp, "gone.git"))
	s, v := o.call("POST", "/api/changes/pull-main", map[string]any{"project": "site"})
	if s != 200 || v["reason"] != "unreachable" || v["drafts"] != nil || rev(t, o.dir, draft) != tip {
		t.Fatal(s, v)
	}
}

func TestOpeningUpdatesDraftsWhenLocalMainDiverged(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	tip := rev(t, o.dir, draft)
	gitCLI(t, o.dir, "checkout", "-q", "main")
	commitFile(t, o.dir, "mine.md", "local\n", "local only")
	local := rev(t, o.dir, "main")
	main := pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	s, v := o.call("POST", "/api/changes/pull-main", map[string]any{"project": "site"})
	if s != 200 || v["reason"] != "diverged" || !holds(t, o.dir, draft, tip, main) {
		t.Fatal(s, v)
	}
	if rev(t, o.dir, "main") != local || current(t, o.dir) != "main" || exists(filepath.Join(o.dir, "news.md")) {
		t.Fatal("local main moved")
	}
}

func TestOpeningLeavesADraftOpenInAnotherWorktree(t *testing.T) {
	o := openable(t)
	elsewhere := changeWithEdit(t, o.dir, "Elsewhere", "first.md", "one\n")
	other := changeWithEdit(t, o.dir, "Other", "other.md", "other\n")
	wt := filepath.Join(o.tmp, "wt")
	gitCLI(t, o.dir, "worktree", "add", "-q", wt, elsewhere)
	tip := rev(t, o.dir, elsewhere)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	if got := o.open(); !slices.Equal(branchNames(got), []string{other}) {
		t.Fatal(got)
	}
	if rev(t, o.dir, elsewhere) != tip || gitCLI(t, wt, "status", "--porcelain") != "" {
		t.Fatal("moved a branch without its files")
	}
}

func TestOpeningNeverOverwritesAnIgnoredFile(t *testing.T) {
	o := openable(t)
	other := changeWithEdit(t, o.dir, "Other", "other.md", "other\n")
	draft := changeWithEdit(t, o.dir, "Open", ".gitignore", "secret.txt\n")
	tip := rev(t, o.dir, draft)
	write(t, filepath.Join(o.dir, "secret.txt"), "mine\n")
	pushToRemoteMain(t, o.tmp, "secret.txt", "theirs\n")
	if got := o.open(); !slices.Equal(branchNames(got), []string{other}) {
		t.Fatal(got)
	}
	if read(t, filepath.Join(o.dir, "secret.txt")) != "mine\n" || rev(t, o.dir, draft) != tip {
		t.Fatal("the ignored file was overwritten")
	}
	// It wasn't updated, so nothing remembers it as done: once the file is gone it updates.
	os.Remove(filepath.Join(o.dir, "secret.txt"))
	if got := o.open(); !slices.Equal(branchNames(got), []string{draft}) {
		t.Fatal(got)
	}
}

func TestUndoPutsEachUpdatedDraftBack(t *testing.T) {
	o := openable(t)
	first := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	second := changeWithEdit(t, o.dir, "Second", "second.md", "two\n")
	was1, was2 := rev(t, o.dir, first), rev(t, o.dir, second)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	undone, kept := o.undo(o.open())
	if !slices.Equal(undone, []string{first, second}) || len(kept) != 0 {
		t.Fatal(undone, kept)
	}
	if rev(t, o.dir, first) != was1 || rev(t, o.dir, second) != was2 || current(t, o.dir) != second ||
		exists(filepath.Join(o.dir, "news.md")) || gitCLI(t, o.dir, "status", "--porcelain") != "" {
		t.Fatal("drafts not back where they were")
	}
}

func TestUndoLeavesADraftThatChangedSinceTheUpdate(t *testing.T) {
	o := openable(t)
	first := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	second := changeWithEdit(t, o.dir, "Second", "second.md", "two\n")
	was1 := rev(t, o.dir, first)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	drafts := o.open()
	commitFile(t, o.dir, "second.md", "more\n", "more work")
	tip := rev(t, o.dir, second)
	undone, kept := o.undo(drafts)
	if !slices.Equal(undone, []string{first}) || !slices.Equal(kept, []string{second}) || rev(t, o.dir, first) != was1 {
		t.Fatal(undone, kept)
	}
	if rev(t, o.dir, second) != tip || read(t, filepath.Join(o.dir, "second.md")) != "more\n" || !exists(filepath.Join(o.dir, "news.md")) {
		t.Fatal("the changed draft was touched")
	}
}

func TestUndoLeavesTheOpenDraftWithUnsavedEditsOrDuringATurn(t *testing.T) {
	for _, name := range []string{"edits", "new entry", "turn"} {
		t.Run(name, func(t *testing.T) {
			o := openable(t)
			draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
			pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
			drafts := o.open()
			switch name {
			case "edits":
				write(t, filepath.Join(o.dir, "first.md"), "unsaved\n")
			case "new entry":
				write(t, filepath.Join(o.dir, "new.md"), "unsaved\n")
			case "turn":
				chats := newFakeChats(nil)
				chats.chats["site/c1"] = &fakeChat{live: true, running: true}
				o.svc.Chats = chats
			}
			status := gitCLI(t, o.dir, "status", "--porcelain")
			undone, kept := o.undo(drafts)
			if len(undone) != 0 || !slices.Equal(kept, []string{draft}) || rev(t, o.dir, draft) != drafts[draft] ||
				gitCLI(t, o.dir, "status", "--porcelain") != status || !exists(filepath.Join(o.dir, "news.md")) {
				t.Fatal(undone, kept)
			}
		})
	}
}

func TestUndoLeavesADraftInACombine(t *testing.T) {
	o := openable(t)
	other := changeWithEdit(t, o.dir, "Other", "other.md", "other\n")
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	drafts := o.open()
	clash := pushToRemoteMain(t, o.tmp, "first.md", "theirs\n")
	gitCLI(t, o.dir, "fetch", "-q", "origin")
	must(o.svc.Conflicts.Start(o.dir, "site", draft, clash))
	undone, kept := o.undo(drafts)
	if !slices.Equal(undone, []string{other}) || !slices.Equal(kept, []string{draft}) || rev(t, o.dir, draft) != drafts[draft] {
		t.Fatal(undone, kept)
	}
}

func TestUndoLeavesADraftOpenInAnotherWorktree(t *testing.T) {
	o := openable(t)
	elsewhere := changeWithEdit(t, o.dir, "Elsewhere", "first.md", "one\n")
	changeWithEdit(t, o.dir, "Other", "other.md", "other\n")
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	drafts := o.open()
	wt := filepath.Join(o.tmp, "wt")
	gitCLI(t, o.dir, "worktree", "add", "-q", wt, elsewhere)
	_, kept := o.undo(drafts)
	if !slices.Equal(kept, []string{elsewhere}) || rev(t, o.dir, elsewhere) != drafts[elsewhere] || gitCLI(t, wt, "status", "--porcelain") != "" {
		t.Fatal(kept)
	}
}

func TestAnUndoneUpdateIsNotRedoneAfterMoreWork(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	main := pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	o.undo(o.open())
	commitFile(t, o.dir, "first.md", "more\n", "more work")
	tip := rev(t, o.dir, draft)
	if got := o.open(); len(got) != 0 || rev(t, o.dir, draft) != tip {
		t.Fatal("redid an undone update", got)
	}
	// Get latest is the writer asking, so it isn't held back.
	if s, v := o.call("POST", "/api/changes/update", map[string]any{"project": "site"}); s != 200 || !holds(t, o.dir, draft, tip, main) {
		t.Fatal(s, v)
	}
}

func TestAnUndoneUpdateIsNotRedoneUntilMainMoves(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	was := rev(t, o.dir, draft)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	o.undo(o.open())
	// A daemon started again, with nothing kept but the project and the state folder.
	again, _ := newServiceApp(t, Deps{Projects: platform.ProjectMap{"site": {Dir: o.dir}}, StateDir: o.svc.StateDir})
	if got := openProject(t, again); len(got) != 0 || rev(t, o.dir, draft) != was {
		t.Fatal("redid an undone update", got)
	}
	main := pushToRemoteMain(t, o.tmp, "more.md", "more\n")
	if got := openProject(t, again); len(got) != 1 || !holds(t, o.dir, draft, was, main) {
		t.Fatal(got)
	}
}

func TestUndoOnlyMovesDraftsTheUpdateMoved(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	tip, main := rev(t, o.dir, draft), rev(t, o.dir, "main")
	undone, kept := o.undo(map[string]string{draft: tip, "main": main, "content/nope": tip, "--all": tip})
	if len(undone) != 0 || !slices.Equal(kept, []string{"--all", draft, "content/nope", "main"}) || rev(t, o.dir, draft) != tip || rev(t, o.dir, "main") != main {
		t.Fatal(undone, kept)
	}
	for _, c := range []struct {
		body any
		want int
	}{
		{map[string]any{"drafts": map[string]string{}}, 400},
		{map[string]any{"project": "site"}, 400},
		{map[string]any{"project": "nope", "drafts": map[string]string{}}, 404},
	} {
		if s, v := o.call("POST", "/api/changes/undo-update", c.body); s != c.want || v["error"] == nil {
			t.Fatal(c.body, s, v)
		}
	}
}

// Owner's decision 1: a draft sent for review is left to Get latest.
func TestOpeningSkipsOnlyDraftsSentForReview(t *testing.T) {
	const branch = "content/launch"
	for _, c := range []struct {
		name   string
		pull   *fakePR
		mode   string
		out    bool // signed out
		ahead  bool // the draft has work the pull request lacks
		update bool
	}{
		{name: "no pull request", update: true},
		{name: "a GitHub draft", pull: &fakePR{Draft: true}, update: true},
		{name: "closed", pull: &fakePR{State: "closed"}, update: true},
		{name: "ready for review", pull: &fakePR{}},
		{name: "ready for review, with newer work here", pull: &fakePR{}, ahead: true},
		{name: "published", pull: &fakePR{Merged: true}},
		{name: "GitHub failing", mode: "fail"},
		{name: "signed out", out: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := newGHProject(t)
			tip := rev(t, p.dir, branch)
			if c.ahead {
				commitFile(t, p.dir, "launch.md", "more\n", "more work")
			}
			unshared := changeWithEdit(t, p.dir, "Unshared", "unshared.md", "mine\n")
			main := pushTeammateMain(t, p.tmp, p.remote)
			pulls := []fakePR{}
			if c.pull != nil {
				c.pull.Number, c.pull.Branch, c.pull.SHA = 7, branch, tip
				pulls = append(pulls, *c.pull)
			}
			p.gh.set(c.mode, pulls...)
			if c.out {
				p.gh.signOut()
			}
			got := openProject(t, p.app)
			if _, ok := got[branch]; ok != c.update || isAncestorCLI(p.dir, main, branch) != c.update {
				t.Fatal("updated:", ok, "want", c.update)
			}
			// One that never left this computer can't be in review.
			if got[unshared] == "" || !isAncestorCLI(p.dir, main, unshared) {
				t.Fatal("the unshared draft wasn't updated", got)
			}
		})
	}
}

func TestOpeningUpdatesADraftNamedLikeAnOldPublishedOne(t *testing.T) {
	p := newGHProject(t)
	other := pushTeammateBranch(t, p.tmp, p.remote, "content/elsewhere", "elsewhere.md")
	gitCLI(t, p.dir, "fetch", "-q", "origin")
	main := pushTeammateMain(t, p.tmp, p.remote)
	p.gh.set("", fakePR{Number: 3, Branch: "content/launch", SHA: other, Merged: true})
	if got := openProject(t, p.app); len(got) != 1 || !isAncestorCLI(p.dir, main, "content/launch") {
		t.Fatal(got)
	}
}

func TestOpeningWaitsNoLongerThanTheLimitForASilentGitHub(t *testing.T) {
	t.Parallel()
	p := newGHProject(t)
	tip := rev(t, p.dir, "content/launch")
	pushTeammateMain(t, p.tmp, p.remote)
	p.gh.set("hang")
	// The fetch uses up most of the limit; the pull request lookup gets only what is left.
	slow := filepath.Join(p.tmp, "slow-upload-pack")
	if err := os.WriteFile(slow, []byte("#!/bin/sh\nsleep 3\nexec git-upload-pack \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, p.dir, "config", "remote.origin.uploadpack", slow)
	start := time.Now()
	if got := openProject(t, p.app); len(got) != 0 || rev(t, p.dir, "content/launch") != tip {
		t.Fatal(got)
	}
	if d := time.Since(start); d > 6500*time.Millisecond {
		t.Fatal("opening took", d)
	}
}

// Another Get latest or push may hold the updates lock for as long as its fetch takes.
func TestOpeningDoesNotWaitForAnotherUpdate(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	tip := rev(t, o.dir, draft)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	o.svc.updates.Lock()
	defer o.svc.updates.Unlock()
	done := make(chan int, 1)
	go func() {
		s, _ := o.call("POST", "/api/changes/pull-main", map[string]any{"project": "site"})
		done <- s
	}()
	select {
	case s := <-done:
		if s != 200 || rev(t, o.dir, draft) != tip {
			t.Fatal(s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("opening waits for another update")
	}
}

// Opening moves drafts according to which one is checked out, so a checkout must not slip in
// between: the draft switched to would move without its files, and its next commit undo main.
func TestEveryCheckoutWaitsForAnUpdateInProgress(t *testing.T) {
	for name, act := range map[string]func(dir, other, draft string) error{
		"switch":  func(dir, other, _ string) error { _, err := Switch(dir, other); return err },
		"leave":   func(dir, _, _ string) error { return LeaveToMain(dir) },
		"create":  func(dir, _, _ string) error { _, err := Create(dir, "Third"); return err },
		"discard": func(dir, _, draft string) error { _, err := Discard(dir, draft); return err },
		"cleanup": func(dir, _, draft string) error {
			tip, _ := revParse(dir, draft)
			_, err := Cleanup(dir, draft, PRMerge{Merged: true, HeadSHA: tip}, nil)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := openable(t)
			other := changeWithEdit(t, o.dir, "Other", "other.md", "other\n")
			draft := changeWithEdit(t, o.dir, "Open", "open.md", "open\n")
			l := platform.Lock(o.dir)
			l.Lock()
			done := make(chan error, 1)
			go func() { done <- act(o.dir, other, draft) }()
			select {
			case err := <-done:
				t.Error("didn't wait:", err)
			case <-time.After(1500 * time.Millisecond):
			}
			if current(t, o.dir) != draft {
				t.Error("checked out", current(t, o.dir), "during an update")
			}
			l.Unlock()
			if !t.Failed() {
				if err := <-done; err != nil || current(t, o.dir) == draft {
					t.Fatal(err, current(t, o.dir))
				}
			}
		})
	}
}

func TestUndoNeverOverwritesAnIgnoredFile(t *testing.T) {
	o := openable(t)
	pushToRemoteMain(t, o.tmp, "local.txt", "tracked\n")
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	push := pusher(t, o.tmp)
	gitCLI(t, push, "rm", "-q", "--cached", "local.txt")
	pushToRemoteMain(t, o.tmp, ".gitignore", "local.txt\n")
	drafts := o.open()
	write(t, filepath.Join(o.dir, "local.txt"), "mine\n")
	_, kept := o.undo(drafts)
	if !slices.Equal(kept, []string{draft}) || rev(t, o.dir, draft) != drafts[draft] || read(t, filepath.Join(o.dir, "local.txt")) != "mine\n" {
		t.Fatal(kept)
	}
}

func TestUndoLeavesADraftWhoseUpdateIsAlreadyOnGitHub(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	drafts := o.open()
	must(0, Push(o.dir, draft, drafts[draft], nil))
	if undone, kept := o.undo(drafts); len(undone) != 0 || !slices.Equal(kept, []string{draft}) || rev(t, o.dir, draft) != drafts[draft] {
		t.Fatal(undone, kept)
	}
}

func TestOpeningSeesANewEntryWhateverGitStatusIsSetToShow(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	tip := rev(t, o.dir, draft)
	gitCLI(t, o.dir, "config", "status.showUntrackedFiles", "no")
	write(t, filepath.Join(o.dir, "new.md"), "unsaved\n")
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	if got := o.open(); len(got) != 0 || rev(t, o.dir, draft) != tip {
		t.Fatal(got)
	}
}

// A single-branch clone keeps no origin/<branch>, so only git's upstream shows a push.
func TestOpeningSkipsADraftInReviewInASingleBranchClone(t *testing.T) {
	p := newGHProject(t)
	gitCLI(t, p.dir, "config", "remote.origin.fetch", "+refs/heads/main:refs/remotes/origin/main")
	draft := changeWithEdit(t, p.dir, "Single", "single.md", "one\n")
	tip := rev(t, p.dir, draft)
	must(0, Push(p.dir, draft, tip, nil))
	if refExists(p.dir, "refs/remotes/origin/"+draft) {
		t.Fatal("the clone kept the pushed branch, so this tests nothing")
	}
	pushTeammateMain(t, p.tmp, p.remote)
	p.gh.set("", fakePR{Number: 7, Branch: draft, SHA: tip})
	if got := openProject(t, p.app); got[draft] != "" || rev(t, p.dir, draft) != tip {
		t.Fatal(got)
	}
}

// slowReview runs during while GitHub is being asked about pull requests.
type slowReview struct {
	*fakeGitHub
	during func()
}

func (g slowReview) PRStates(repo string, branches []string, per time.Duration) ([]*PRRef, bool) {
	g.during()
	return g.fakeGitHub.PRStates(repo, branches, per)
}

func TestOpeningLeavesADraftItNeverAskedGitHubAbout(t *testing.T) {
	p := newGHProject(t)
	pushTeammateMain(t, p.tmp, p.remote)
	p.svc.GitHub = slowReview{p.gh, func() {
		gitCLI(t, p.dir, "branch", "content/late", "content/launch")
		gitCLI(t, p.dir, "push", "-q", "-u", "origin", "content/late")
	}}
	got := openProject(t, p.app)
	if !slices.Equal(branchNames(got), []string{"content/launch"}) {
		t.Fatal(got)
	}
}

func TestOpeningWaitsNoLongerThanTheLimitForASigner(t *testing.T) {
	t.Parallel()
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	tip := rev(t, o.dir, draft)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	signer := filepath.Join(o.tmp, "signer")
	if err := os.WriteFile(signer, []byte("#!/bin/sh\nsleep 12\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, o.dir, "config", "commit.gpgsign", "true")
	gitCLI(t, o.dir, "config", "gpg.program", signer)
	gitCLI(t, o.dir, "config", "user.signingkey", "ABC123")
	start := time.Now()
	if got := o.open(); len(got) != 0 || rev(t, o.dir, draft) != tip {
		t.Fatal(got)
	}
	if d := time.Since(start); d > 6500*time.Millisecond {
		t.Fatal("opening took", d)
	}
}

// Merging can take seconds, and the writer keeps typing: the signer here saves an edit meanwhile.
func TestOpeningLeavesAnEditSavedWhileItMerges(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	tip := rev(t, o.dir, draft)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	sign, _ := gittest.FakeSigner(t, true)
	file, signer := filepath.Join(o.dir, "first.md"), filepath.Join(o.tmp, "signer")
	if err := os.WriteFile(signer, []byte("#!/bin/sh\necho unsaved > '"+file+"'\nexec '"+sign+"' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, o.dir, "config", "commit.gpgsign", "true")
	gitCLI(t, o.dir, "config", "gpg.program", signer)
	gitCLI(t, o.dir, "config", "user.signingkey", "ABC123")
	got := o.open()
	if read(t, file) != "unsaved\n" {
		t.Fatal("the signer never ran, or its edit is gone")
	}
	if len(got) != 0 || rev(t, o.dir, draft) != tip || exists(filepath.Join(o.dir, "news.md")) {
		t.Fatal(got)
	}
}

// A terminal knows nothing of orso's lock: the signer here switches drafts while orso merges.
func TestOpeningMovesNothingWhenAnotherDraftIsCheckedOutMeanwhile(t *testing.T) {
	o := openable(t)
	first := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	second := changeWithEdit(t, o.dir, "Second", "second.md", "two\n")
	was1, was2 := rev(t, o.dir, first), rev(t, o.dir, second)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	sign, _ := gittest.FakeSigner(t, true)
	signer := filepath.Join(o.tmp, "signer")
	if err := os.WriteFile(signer, []byte("#!/bin/sh\ngit -C '"+o.dir+"' checkout -q "+first+"\nexec '"+sign+"' \"$@\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, o.dir, "config", "commit.gpgsign", "true")
	gitCLI(t, o.dir, "config", "gpg.program", signer)
	gitCLI(t, o.dir, "config", "user.signingkey", "ABC123")
	got := o.open()
	if current(t, o.dir) != first {
		t.Fatal("the signer never switched drafts")
	}
	if len(got) != 0 || rev(t, o.dir, first) != was1 || rev(t, o.dir, second) != was2 || gitCLI(t, o.dir, "status", "--porcelain") != "" {
		t.Fatal(got, gitCLI(t, o.dir, "status", "--porcelain"))
	}
}

func TestCleanupKeepsWorkSavedWhileItWaits(t *testing.T) {
	o := openable(t)
	draft := changeWithEdit(t, o.dir, "First", "first.md", "one\n")
	pr := PRMerge{Merged: true, HeadSHA: rev(t, o.dir, draft)}
	l := platform.Lock(o.dir)
	l.Lock()
	done := make(chan error, 1)
	go func() { _, err := Cleanup(o.dir, draft, pr, nil); done <- err }()
	time.Sleep(1500 * time.Millisecond) // past its checks, waiting for the lock
	commitFile(t, o.dir, "first.md", "more\n", "more work")
	l.Unlock()
	if err := <-done; code(err) != "CONFLICT" || !localBranchExists(t, o.dir, draft) || current(t, o.dir) != draft {
		t.Fatal(err)
	}
}

// The last moment a terminal can switch away: after the other drafts moved, before the open one.
func TestOpeningNeverMovesMainToTheOpenDraft(t *testing.T) {
	o := openable(t)
	other := changeWithEdit(t, o.dir, "Other", "other.md", "other\n")
	draft := changeWithEdit(t, o.dir, "Open", "open.md", "open\n")
	tip := rev(t, o.dir, draft)
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	gitCLI(t, o.dir, "fetch", "-q", "origin")
	remote, local := rev(t, o.dir, "origin/main"), rev(t, o.dir, "main")
	switched := false
	agentIn := func() bool {
		if isAncestorCLI(o.dir, remote, other) {
			gitCLI(t, o.dir, "checkout", "-q", "main")
			switched = true
		}
		return false
	}
	updated, _ := updateDrafts(o.dir, remote, map[string]bool{other: true, draft: true}, agentIn, time.Now().Add(time.Minute))
	if !switched || len(updated) != 1 || updated[0].Branch != other || rev(t, o.dir, "main") != local || rev(t, o.dir, draft) != tip {
		t.Fatal(switched, updated, rev(t, o.dir, "main"), local)
	}
}

// A draft with nothing in it yet stays in the list wherever orso moves it: opening, Undo and Get latest.
func TestAnEmptyDraftStaysListedWhenItCatchesUp(t *testing.T) {
	o := openable(t)
	empty := must(Create(o.dir, "New draft")).Branch
	inList := func(when, tip string) {
		t.Helper()
		if l := must(List(o.dir)); len(l) != 1 || l[0].Branch != empty || rev(t, o.dir, empty) != tip {
			t.Fatal(when, l, rev(t, o.dir, empty), tip)
		}
	}
	start := rev(t, o.dir, empty)
	news := pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	moved := o.open()
	inList("after opening", news)
	o.undo(moved)
	inList("after Undo", start)
	must(GetLatest(o.dir, nil))
	inList("after Get latest", news)
}

// The assistant and a terminal get the latest with git itself, not through orso.
func TestAnEmptyDraftStaysListedWhenGitMergesTheLatest(t *testing.T) {
	o := openable(t)
	empty := must(Create(o.dir, "New draft")).Branch
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	gitCLI(t, o.dir, "fetch", "-q", "origin", "main")
	gitCLI(t, o.dir, "merge", "-q", "origin/main")
	pushToRemoteMain(t, o.tmp, "more.md", "more\n")
	gitCLI(t, o.dir, "fetch", "-q", "origin", "main:main")
	gitCLI(t, o.dir, "merge", "-q", "main")
	pushToRemoteMain(t, o.tmp, "last.md", "last\n")
	gitCLI(t, o.dir, "fetch", "-q", "origin", "main:main")
	if l := must(List(o.dir)); len(l) != 1 || l[0].Branch != empty {
		t.Fatal(l)
	}
}

// The merged pull request of an earlier draft with the same name is in main, so in every new draft too.
func TestAnEmptyDraftHasNoPullRequest(t *testing.T) {
	dir := latestClone(t, t.TempDir())
	b := must(Create(dir, "New draft")).Branch
	if PRMatches(dir, b, rev(t, dir, "main")) {
		t.Fatal("an empty draft took over an old pull request")
	}
	commitFile(t, dir, "post.md", "post\n", "first save")
	if !PRMatches(dir, b, rev(t, dir, b)) {
		t.Fatal("a draft's own pull request doesn't match")
	}
}

func TestAnEmptyDraftStaysListedAfterRestoringAnOlderCheckpoint(t *testing.T) {
	dir := latestClone(t, t.TempDir())
	commitFile(t, dir, "live.md", "live\n", "main moves on")
	gitCLI(t, dir, "push", "-q", "origin", "main")
	empty := must(Create(dir, "New draft")).Branch
	gitCLI(t, dir, "reset", "-q", "--hard", "HEAD~1") // as checkpoints.Restore does
	if l := must(List(dir)); len(l) != 1 || l[0].Branch != empty {
		t.Fatal(l)
	}
}

// A published draft that then catches up with main sits exactly on it, like an empty one.
func TestAPublishedDraftThatGetsTheLatestIsNotEmpty(t *testing.T) {
	o := openable(t)
	b := changeWithEdit(t, o.dir, "Launch", "launch.md", "launch\n")
	work := rev(t, o.dir, b)
	push := pusher(t, o.tmp)
	gitCLI(t, push, "pull", "-q", "--ff-only", "origin", "main")
	gitCLI(t, push, "fetch", "-q", o.dir, b)
	gitCLI(t, push, "merge", "-q", "--no-ff", "-m", "Merge launch", "FETCH_HEAD")
	gitCLI(t, push, "push", "-q", "origin", "main")
	must(GetLatest(o.dir, nil))
	if rev(t, o.dir, b) != rev(t, o.dir, "origin/main") {
		t.Fatal("the draft didn't catch up")
	}
	if l := must(List(o.dir)); len(l) != 0 || !PRMatches(o.dir, b, work) {
		t.Fatal("a published draft counts as empty", l)
	}
}

// Work can also arrive by fast-forward: a teammate's commit on the same draft, or another draft merged in.
func TestADraftThatFastForwardedToWorkIsNotEmpty(t *testing.T) {
	o := openable(t)
	b := must(Create(o.dir, "New draft")).Branch
	gitCLI(t, o.dir, "push", "-q", "origin", b)
	push := pusher(t, o.tmp)
	gitCLI(t, push, "fetch", "-q", "origin", b)
	gitCLI(t, push, "checkout", "-q", "-b", "theirs", "FETCH_HEAD")
	commitFile(t, push, "theirs.md", "theirs\n", "teammate's work")
	gitCLI(t, push, "push", "-q", "origin", "HEAD:"+b)
	must(IntegrateRemote(o.dir, b, nil, Identity{}))
	work := rev(t, o.dir, b)
	if work != rev(t, push, "theirs") {
		t.Fatal("the draft didn't take the teammate's commit")
	}
	if !PRMatches(o.dir, b, work) {
		t.Fatal("the draft's own pull request doesn't match")
	}
	gitCLI(t, push, "checkout", "-q", "main")
	gitCLI(t, push, "merge", "-q", "--no-ff", "-m", "Merge theirs", "theirs")
	gitCLI(t, push, "push", "-q", "origin", "main")
	must(GetLatest(o.dir, nil))
	if l := must(List(o.dir)); len(l) != 0 {
		t.Fatal("published, but still listed as empty", l)
	}
}

func TestAnEmptyDraftStaysListedWhenUndoneFromTheLiveSite(t *testing.T) {
	o := openable(t)
	empty := must(Create(o.dir, "New draft")).Branch
	pushToRemoteMain(t, o.tmp, "news.md", "fresh\n")
	o.open()
	pushToRemoteMain(t, o.tmp, "more.md", "more\n")
	moved := o.open()
	must(0, LeaveToMain(o.dir))
	if undone, _ := o.undo(moved); !slices.Equal(undone, []string{empty}) {
		t.Fatal(undone)
	}
	if l := must(List(o.dir)); len(l) != 1 || l[0].Branch != empty {
		t.Fatal(l)
	}
}
