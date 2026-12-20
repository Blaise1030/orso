package changes

// Combines live in git: a worktree per change under {StateDir}/combine/{project}/{id},
// mid-merge, so a restart loses nothing (#493).

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// newSessions is a ConflictSessions for project "site" at dir, with its own state folder.
func newSessions(t *testing.T, dir string) *ConflictSessions {
	return &ConflictSessions{StateDir: t.TempDir(), Projects: platform.ProjectMap{"site": {Dir: dir}}}
}

func combineDir(c *ConflictSessions, id string) string {
	return filepath.Join(c.StateDir, "combine", "site", id)
}

// twoFileFixture: a.md and b.md both conflict between content/page and main.
func twoFileFixture(t *testing.T) (dir, tip, incoming string) {
	dir, tip, incoming = conflictFixture(t, "old\n", "mine\n", "latest\n")
	gitq(t, dir, "checkout", "-q", "main")
	gitq(t, dir, "mv", "page.md", "a.md")
	write(t, filepath.Join(dir, "b.md"), "latest b\n")
	gitq(t, dir, "add", ".")
	gitq(t, dir, "commit", "-q", "-m", "latest two")
	incoming = gitq(t, dir, "rev-parse", "HEAD")
	gitq(t, dir, "checkout", "-q", "content/page")
	gitq(t, dir, "mv", "page.md", "a.md")
	write(t, filepath.Join(dir, "b.md"), "mine b\n")
	gitq(t, dir, "add", ".")
	gitq(t, dir, "commit", "-q", "-m", "mine two")
	tip = gitq(t, dir, "rev-parse", "HEAD")
	return
}

func TestStartMakesADetachedMidMergeWorktreeAndLeavesTheProjectAlone(t *testing.T) {
	dir, tip, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	gitq(t, dir, "branch", "content/a-b", tip)
	c := newSessions(t, dir)
	s := must(c.Start(dir, "site", "content/a-b", incoming))
	if strings.Contains(s.ID, "/") || url.PathEscape(s.ID) != s.ID {
		t.Fatal("id is not URL- and path-safe:", s.ID)
	}
	wt := combineDir(c, s.ID)
	if s.Worktree != wt || s.Dir != dir {
		t.Fatal(s.Worktree, s.Dir)
	}
	if gitq(t, wt, "rev-parse", "--abbrev-ref", "HEAD") != "HEAD" || gitq(t, wt, "rev-parse", "HEAD") != tip ||
		gitq(t, wt, "rev-parse", "MERGE_HEAD") != incoming {
		t.Fatal("worktree is not detached at the tip mid-merge")
	}
	restarted := &ConflictSessions{StateDir: c.StateDir, Projects: c.Projects}
	got := must(restarted.Get("site", s.ID))
	if got.Branch != "content/a-b" || got.Tip != tip || got.Incoming != incoming {
		t.Fatal("id does not round-trip to the branch:", got)
	}
	if gitq(t, dir, "branch", "--show-current") != "content/page" || gitq(t, dir, "status", "--porcelain") != "" ||
		read(t, filepath.Join(dir, "page.md")) != "mine\n" || gitq(t, dir, "rev-parse", "content/a-b") != tip {
		t.Fatal("project folder touched")
	}
	if names(t, c.StateDir) != "combine" || names(t, filepath.Join(c.StateDir, "combine")) != "site" || names(t, filepath.Join(c.StateDir, "combine", "site")) != s.ID {
		t.Fatal("something besides the worktree was recorded")
	}
}

func names(t *testing.T, dir string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return strings.Join(out, ",")
}

// worktrees is how many worktrees dir's repository has, its own checkout included.
func worktrees(t *testing.T, dir string) int {
	return strings.Count(gitq(t, dir, "worktree", "list", "--porcelain"), "worktree ")
}

// offlineWorktree gives repo a worktree of the user's on an unplugged drive: git keeps its
// entry, its folder is gone. Returns the path git lists for it.
func offlineWorktree(t *testing.T, repo string) string {
	drive := t.TempDir()
	gitq(t, repo, "worktree", "add", "--detach", "-q", filepath.Join(drive, "mine"), "HEAD")
	real := filepath.Join(must(filepath.EvalSymlinks(drive)), "mine")
	os.RemoveAll(drive)
	return real
}

// listsWorktree is whether git lists a worktree of repo at path (a real path, as git gives it).
func listsWorktree(t *testing.T, repo, path string) bool {
	return strings.Contains(gitq(t, repo, "worktree", "list", "--porcelain")+"\n", "worktree "+path+"\n")
}

func TestRemovingACombineLeftoverKeepsTheUsersOfflineWorktree(t *testing.T) {
	dir, _, _ := twoFileFixture(t)
	mine := offlineWorktree(t, dir)
	// A leftover folder git doesn't list as a worktree.
	wt := filepath.Join(t.TempDir(), "combine", "site", "abc")
	os.MkdirAll(wt, 0o755)
	write(t, filepath.Join(wt, "a.md"), "x\n")

	removeCombine(dir, wt)

	if !listsWorktree(t, dir, mine) {
		t.Fatal("removing a combine forgot the user's offline worktree")
	}
	if exists(wt) {
		t.Fatal("the leftover folder is still there")
	}
}

func TestRemovingACombineWhoseFolderIsGoneForgetsOnlyItsEntry(t *testing.T) {
	dir, _, _ := twoFileFixture(t)
	mine := offlineWorktree(t, dir)
	root := t.TempDir()
	wt := filepath.Join(root, "combine", "site", "abc")
	gitq(t, dir, "worktree", "add", "--detach", "-q", wt, "HEAD")
	listed := filepath.Join(must(filepath.EvalSymlinks(root)), "combine", "site", "abc")
	os.RemoveAll(filepath.Join(root, "combine"))

	removeCombine(dir, wt)

	if listsWorktree(t, dir, listed) {
		t.Fatal("the combine's entry is still listed")
	}
	if !listsWorktree(t, dir, mine) {
		t.Fatal("removing a combine forgot the user's offline worktree")
	}
}

func TestListIsTheWorktreesWithMergeHeadAndFilesComeFromMergeTree(t *testing.T) {
	dir, _, incoming := twoFileFixture(t)
	c := newSessions(t, dir)
	s := must(c.Start(dir, "site", "content/page", incoming))
	if !exists(filepath.Join(s.Worktree, "a.md")) {
		t.Fatal("no combine worktree")
	}
	gitq(t, s.Worktree, "add", "a.md") // resolved by hand, conflict markers and all
	list := c.List("site")
	if len(list) != 1 || list[0].ID != s.ID || len(list[0].Files) != 2 || list[0].Files[0].Path != "a.md" || list[0].Files[1].Path != "b.md" {
		t.Fatal("files are not merge-tree's:", list)
	}
	if _, chosen := list[0].Choices["a.md"]; !chosen {
		t.Fatal("a file ls-files -u no longer lists is still unresolved")
	}
	if _, chosen := list[0].Choices["b.md"]; chosen {
		t.Fatal("an unmerged file has a choice")
	}
	if len(c.List("other")) != 0 {
		t.Fatal("listed under another project")
	}
}

func TestEachChoiceIsStagedInTheWorktreeAndReadBack(t *testing.T) {
	seps := "separator 1\nseparator 2\nseparator 3\nseparator 4\nseparator 5\n"
	dir, _, incoming := conflictFixture(t, "start\nold a\n"+seps+"end\n", "start\nmine a\n"+seps+"end\n", "start\nlatest a\n"+seps+"end\n")
	c := newSessions(t, dir)
	s := must(c.Start(dir, "site", "content/page", incoming))
	for _, choice := range []Choice{Latest, Yours, Both} {
		must(c.Choose("site", s.ID, "page.md", choice))
		staged := gitq(t, s.Worktree, "ls-files", "-s", "page.md")
		if !strings.HasSuffix(staged, " 0\tpage.md") || gitq(t, s.Worktree, "ls-files", "-u") != "" {
			t.Fatal(choice, "not staged:", staged)
		}
		content := read(t, filepath.Join(s.Worktree, "page.md"))
		want := map[Choice]string{Latest: "start\nlatest a\n" + seps + "end\n", Yours: "start\nmine a\n" + seps + "end\n",
			Both: "start\nmine a\nlatest a\n" + seps + "end\n"}[choice]
		if content != want || gitq(t, s.Worktree, "show", ":page.md")+"\n" != want || gitq(t, s.Worktree, "diff", "--name-only") != "" {
			t.Fatal(choice, "file:", content)
		}
		if got := must(c.Get("site", s.ID)).Choices["page.md"]; got != choice {
			t.Fatal("read back", got, "want", choice)
		}
	}
}

func TestChoosingADeletedSideRemovesTheFile(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	gitq(t, dir, "rm", "-q", "page.md")
	gitq(t, dir, "commit", "-q", "-m", "delete page")
	c := newSessions(t, dir)
	s := must(c.Start(dir, "site", "content/page", incoming))
	if _, err := c.Choose("site", s.ID, "page.md", Both); err == nil {
		t.Fatal("both on a deletion")
	}
	must(c.Choose("site", s.ID, "page.md", Yours))
	if gitq(t, s.Worktree, "ls-files", "-s", "page.md") != "" || exists(filepath.Join(s.Worktree, "page.md")) {
		t.Fatal("not removed")
	}
	if got := must(c.Get("site", s.ID)).Choices["page.md"]; got != Yours {
		t.Fatal(got)
	}
	must(c.Choose("site", s.ID, "page.md", Latest))
	if !exists(filepath.Join(s.Worktree, "page.md")) {
		t.Fatal("latest not restored")
	}
	if read(t, filepath.Join(s.Worktree, "page.md")) != "latest\n" || gitq(t, s.Worktree, "show", ":page.md") != "latest" ||
		must(c.Get("site", s.ID)).Choices["page.md"] != Latest {
		t.Fatal("latest not restored")
	}
}

func TestACombineSurvivesARestartWithItsChoices(t *testing.T) {
	dir, tip, incoming := twoFileFixture(t)
	state := t.TempDir()
	deps := Deps{StateDir: state, Projects: platform.ProjectMap{"site": {Dir: dir}}}
	_, before := newServiceApp(t, deps)
	s := must(before.Conflicts.Start(dir, "site", "content/page", incoming))
	must(before.Conflicts.Choose("site", s.ID, "a.md", Yours))
	must(before.Conflicts.Choose("site", s.ID, "b.md", Latest))

	a, _ := newServiceApp(t, deps) // the restarted daemon
	code, v := a.call("GET", "/api/changes/conflicts?project=site", nil)
	sessions, _ := v["sessions"].([]any)
	if code != 200 || len(sessions) != 1 {
		t.Fatal(code, v)
	}
	got := sessions[0].(map[string]any)
	choices, _ := got["choices"].(map[string]any)
	if got["id"] != s.ID || got["branch"] != "content/page" || choices["a.md"] != "yours" || choices["b.md"] != "latest" {
		t.Fatal(got)
	}
	if _, has := got["expiresAt"]; has {
		t.Fatal("expiresAt is still sent")
	}
	if code, v := a.call("POST", "/api/changes/conflicts/"+s.ID+"/finish", map[string]any{"project": "site"}); code != 200 {
		t.Fatal(code, v)
	}
	merged := gitq(t, dir, "rev-parse", "content/page")
	if gitq(t, dir, "rev-list", "--parents", "-n", "1", merged) != merged+" "+tip+" "+incoming ||
		gitq(t, dir, "show", merged+":a.md") != "mine" || gitq(t, dir, "show", merged+":b.md") != "latest b" {
		t.Fatal("not finished")
	}
}

func TestFinishMovesTheBranchAndRemovesTheWorktreeOnlyFromTheOldTip(t *testing.T) {
	dir, tip, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	c := newSessions(t, dir)
	s := must(c.Start(dir, "site", "content/page", incoming))
	must(c.Choose("site", s.ID, "page.md", Latest))
	commitFile(t, dir, "new.md", "later\n", "later")
	newer := gitq(t, dir, "rev-parse", "HEAD")
	if _, err := c.Finish("site", s.ID, orsoIdentity); err == nil || gitq(t, dir, "rev-parse", "content/page") != newer {
		t.Fatal("finished on a moved branch", err)
	}
	if !exists(s.Worktree) || len(c.List("site")) != 1 {
		t.Fatal("a refused finish dropped the combine")
	}
	gitq(t, dir, "reset", "-q", "--hard", tip)
	merged := must(c.Finish("site", s.ID, orsoIdentity))
	if gitq(t, dir, "rev-parse", "content/page") != merged || gitq(t, dir, "rev-list", "--parents", "-n", "1", merged) != merged+" "+tip+" "+incoming ||
		read(t, filepath.Join(dir, "page.md")) != "latest\n" {
		t.Fatal("branch not moved to the merge")
	}
	if exists(s.Worktree) || worktrees(t, dir) != 1 || len(c.List("site")) != 0 {
		t.Fatal("worktree left behind")
	}
}

func TestAbandonAbortsAndRemovesTheWorktree(t *testing.T) {
	dir, tip, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	c := newSessions(t, dir)
	s := must(c.Start(dir, "site", "content/page", incoming))
	must(c.Choose("site", s.ID, "page.md", Latest))
	must(0, c.Abandon("site", s.ID))
	if gitq(t, dir, "rev-parse", "content/page") != tip || gitq(t, dir, "status", "--porcelain") != "" {
		t.Fatal("branch changed")
	}
	if exists(s.Worktree) || worktrees(t, dir) != 1 || len(c.List("site")) != 0 {
		t.Fatal("worktree left behind")
	}
	if _, err := c.Get("site", s.ID); err == nil {
		t.Fatal("abandoned combine still found")
	}
}

func TestLeftoverWorktreesWithoutMergeHeadAreUnlistedAndReplacedOnStart(t *testing.T) {
	dir, tip, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	for _, leave := range map[string]func(wt string){
		"stopped mid-start":              func(wt string) { gitq(t, wt, "merge", "--abort") },
		"stopped after the merge commit": func(wt string) { gitq(t, wt, "commit", "-q", "-am", "combined") },
		"stopped before worktree add":    func(wt string) { gitq(t, dir, "worktree", "remove", "--force", wt); must(0, os.MkdirAll(wt, 0o755)) },
	} {
		c := newSessions(t, dir)
		s := must(c.Start(dir, "site", "content/page", incoming))
		must(c.Choose("site", s.ID, "page.md", Latest))
		if !exists(s.Worktree) {
			t.Fatal("no combine worktree")
		}
		leave(s.Worktree)
		if len(c.List("site")) != 0 || len(c.ActiveIDs()) != 0 {
			t.Fatal("a worktree without MERGE_HEAD is listed")
		}
		again := must(c.Start(dir, "site", "content/page", incoming))
		if again.ID != s.ID || gitq(t, again.Worktree, "rev-parse", "MERGE_HEAD") != incoming || len(again.Choices) != 0 {
			t.Fatal("start did not replace the leftover")
		}
		if gitq(t, dir, "rev-parse", "content/page") != tip {
			t.Fatal("branch moved")
		}
		must(0, c.Abandon("site", again.ID))
	}
}

func TestCombineIDsDifferOnACaseInsensitiveDisk(t *testing.T) {
	// APFS folds case: two ids that differ only in case would share a folder.
	if id := combineID("content/Page-B"); strings.ToLower(id) != id {
		t.Fatal("id has upper case:", id)
	}
}

func TestStartIgnoresRecordedResolutions(t *testing.T) {
	dir, tip, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	gitq(t, dir, "config", "rerere.enabled", "true")
	gitq(t, dir, "config", "rerere.autoupdate", "true")
	exec.Command("git", "-C", dir, "merge", "-q", incoming).Run() // conflicts; rerere records the resolution below
	write(t, filepath.Join(dir, "page.md"), "resolved earlier\n")
	gitq(t, dir, "commit", "-q", "-am", "resolved")
	gitq(t, dir, "reset", "-q", "--hard", tip)
	c := newSessions(t, dir)
	s := must(c.Start(dir, "site", "content/page", incoming))
	if len(s.Choices) != 0 || gitq(t, s.Worktree, "ls-files", "-u") == "" {
		t.Fatal("a recorded resolution was staged as a choice:", s.Choices)
	}
}

func TestALeftoverFolderNeverReadsAnEnclosingRepository(t *testing.T) {
	dir, _, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
	exec.Command("git", "-C", dir, "merge", "-q", incoming).Run() // conflicts: the enclosing repository is mid-merge
	c := &ConflictSessions{StateDir: filepath.Join(dir, ".orso"), Projects: platform.ProjectMap{"site": {Dir: dir}}}
	must(0, os.MkdirAll(combineDir(c, combineID("content/page")), 0o755))
	if len(c.List("site")) != 0 {
		t.Fatal("a folder with no .git was read as a combine")
	}
}

func TestPreviewsOfTwoProjectsOnTheSameBranchAreKeptApart(t *testing.T) {
	brokenFixture := func() (string, string) {
		dir, _, incoming := conflictFixture(t, "old\n", "mine\n", "latest\n")
		write(t, filepath.Join(dir, "package.json"), `{"scripts":{"build":"echo 'SyntaxError: broken page' >&2; exit 1"}}`)
		gitq(t, dir, "add", "package.json")
		gitq(t, dir, "commit", "-q", "-m", "broken build")
		return dir, incoming
	}
	dirA, incomingA := brokenFixture()
	dirB, incomingB := brokenFixture()
	previews := NewConflictPreviews(t.TempDir(), shBuilder, httptestOpener)
	a, svc := newServiceApp(t, Deps{StateDir: t.TempDir(), Previews: previews,
		Projects: platform.ProjectMap{"a": {Dir: dirA}, "b": {Dir: dirB}}})
	sA := must(svc.Conflicts.Start(dirA, "a", "content/page", incomingA))
	sB := must(svc.Conflicts.Start(dirB, "b", "content/page", incomingB))
	for _, project := range []string{"a", "b"} {
		if code, v := a.call("GET", "/api/changes/conflicts/"+sA.ID+"/previews?project="+project, nil); code != 200 {
			t.Fatal(code, v)
		}
	}
	if !previews.IsInvalid(previewID("b", sB.ID), SourceYours) {
		t.Fatal("b's preview was not built")
	}
	if code, v := a.call("POST", "/api/changes/conflicts/"+sA.ID+"/abandon", map[string]any{"project": "a"}); code != 200 {
		t.Fatal(code, v)
	}
	previews.Prune(svc.Conflicts.ActiveIDs())
	if !previews.IsInvalid(previewID("b", sB.ID), SourceYours) {
		t.Fatal("abandoning a's combine dropped b's preview")
	}
}
