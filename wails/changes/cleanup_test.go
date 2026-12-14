package changes

// Port of tests/changes/changes_cleanup.rs (the three discard_* tests are in changes_test.go).

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

// sharedChange: a change with file committed on it, pushed to origin.
func sharedChange(t *testing.T, work, title, file string) string {
	c := must(Create(work, title))
	commitFile(t, work, file, title+"\n", "checkpoint: "+file)
	must(0, Push(work, c.Branch, nil))
	return c.Branch
}

// mergeOnRemote: what merging the PR on GitHub does to the remote's main.
func mergeOnRemote(t *testing.T, tmp, branch string, squash bool) {
	reviewer := filepath.Join(tmp, "reviewer")
	if !exists(reviewer) {
		gitCLI(t, tmp, "clone", "-q", "remote.git", "reviewer")
		gitCLI(t, reviewer, "config", "user.name", "Ada")
		gitCLI(t, reviewer, "config", "user.email", "ada@example.com")
	}
	gitCLI(t, reviewer, "fetch", "-q", "origin")
	gitCLI(t, reviewer, "checkout", "-q", "main")
	gitCLI(t, reviewer, "merge", "-q", "--ff-only", "origin/main")
	if squash {
		gitCLI(t, reviewer, "merge", "-q", "--squash", "origin/"+branch)
		gitCLI(t, reviewer, "commit", "-q", "-m", branch+" (#1)")
	} else {
		gitCLI(t, reviewer, "merge", "-q", "--no-ff", "origin/"+branch, "-m", "merge")
	}
	gitCLI(t, reviewer, "push", "-q", "origin", "main")
}

func mergedPR(head string) PRMerge { return PRMerge{Merged: true, HeadSHA: head} }

var notMerged = PRMerge{}

func listed(t *testing.T, dir string) []string { return branchesOf(must(List(dir))) }

func TestCleanupRefusesUnmergedBranch(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	branch := sharedChange(t, work, "New post: Draft", "draft.md")
	_, err := Cleanup(work, branch, notMerged, nil)
	if code(err) != "CONFLICT" || !strings.Contains(strings.ToLower(err.Error()), "isn't published yet") {
		t.Fatal(err)
	}
	if !localBranchExists(t, work, branch) || current(t, work) != branch {
		t.Fatal("moved")
	}
}

func TestCleanupFastForwardsMainAndDeletesOnlyTheLocalBranch(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	remote := filepath.Join(tmp, "remote.git")
	merged := sharedChange(t, work, "New post: Merged", "merged.md")
	gitCLI(t, work, "checkout", "-q", "main")
	other := sharedChange(t, work, "New post: Other", "other.md")
	gitCLI(t, work, "checkout", "-q", merged)
	mergeOnRemote(t, tmp, merged, false)
	must(Cleanup(work, merged, notMerged, nil))
	if current(t, work) != "main" || rev(t, work, "main") != rev(t, remote, "main") || read(t, filepath.Join(work, "merged.md")) != "New post: Merged\n" {
		t.Fatal("main")
	}
	if localBranchExists(t, work, merged) || !localBranchExists(t, work, other) || localBranchExists(t, remote, merged) || !localBranchExists(t, remote, other) {
		t.Fatal("branches")
	}
	if got := listed(t, work); !slices.Equal(got, []string{other}) {
		t.Fatal(got)
	}
}

func TestCleanupTrustsAMergedPRForSquashMerges(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	branch := sharedChange(t, work, "New post: Squashed", "squashed.md")
	mergeOnRemote(t, tmp, branch, true)
	if _, err := Cleanup(work, branch, notMerged, nil); code(err) != "CONFLICT" {
		t.Fatal(err)
	}
	if !must(Cleanup(work, branch, mergedPR(rev(t, work, branch)), nil)) {
		t.Fatal("main not updated")
	}
	if current(t, work) != "main" || !exists(filepath.Join(work, "squashed.md")) || localBranchExists(t, work, branch) {
		t.Fatal("state")
	}
}

func TestCleanupAfterGetLatestOnASquashMergedChange(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	branch := sharedChange(t, work, "New post: Squashed", "squashed.md")
	head := rev(t, work, branch)
	mergeOnRemote(t, tmp, branch, true)
	must(GetLatest(work, nil))
	if rev(t, work, branch) == head || !slices.Equal(listed(t, work), []string{branch}) {
		t.Fatal("listed until cleaned up")
	}
	if !must(Cleanup(work, branch, mergedPR(head), nil)) || localBranchExists(t, work, branch) || len(listed(t, work)) != 0 {
		t.Fatal("cleanup")
	}
}

func TestCleanupRefusesEditsAfterGetLatestOnASquashMergedChange(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	branch := sharedChange(t, work, "New post: Squashed", "squashed.md")
	head := rev(t, work, branch)
	mergeOnRemote(t, tmp, branch, true)
	must(GetLatest(work, nil))
	commitFile(t, work, "later.md", "later\n", "checkpoint: later.md")
	if _, err := Cleanup(work, branch, mergedPR(head), nil); err == nil || !strings.Contains(err.Error(), "after it was published") {
		t.Fatal(err)
	}
	if !localBranchExists(t, work, branch) {
		t.Fatal("deleted")
	}
	if _, err := Cleanup(work, branch, notMerged, nil); code(err) != "CONFLICT" {
		t.Fatal(err)
	}
}

func TestCleanupKeepsTheBranchWhenMainCannotFastForward(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	branch := sharedChange(t, work, "New post: Merged", "merged.md")
	gitCLI(t, work, "checkout", "-q", "main")
	commitFile(t, work, "local.md", "local only\n", "checkpoint: local.md")
	gitCLI(t, work, "checkout", "-q", branch)
	mergeOnRemote(t, tmp, branch, false)
	localMain := rev(t, work, "main")
	if _, err := Cleanup(work, branch, mergedPR(rev(t, work, branch)), nil); code(err) != "CONFLICT" {
		t.Fatal(err)
	}
	if !localBranchExists(t, work, branch) || current(t, work) != branch || rev(t, work, "main") != localMain {
		t.Fatal("moved")
	}
}

func TestCleanupRefusesDirtyTreeAndNonChangeBranches(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	branch := sharedChange(t, work, "New post: Merged", "merged.md")
	mergeOnRemote(t, tmp, branch, false)
	write(t, filepath.Join(work, "merged.md"), "unsaved\n")
	head := rev(t, work, branch)
	if _, err := Cleanup(work, branch, mergedPR(head), nil); code(err) != "CONFLICT" || !localBranchExists(t, work, branch) {
		t.Fatal(err)
	}
	if _, err := Cleanup(work, "main", mergedPR(head), nil); code(err) != "BADREQ" {
		t.Fatal(err)
	}
}

func TestCleanupRefusesEditsMadeAfterThePRMerged(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	branch := sharedChange(t, work, "New post: Squashed", "squashed.md")
	head := rev(t, work, branch)
	mergeOnRemote(t, tmp, branch, true)
	commitFile(t, work, "later.md", "later\n", "checkpoint: later.md")
	_, err := Cleanup(work, branch, mergedPR(head), nil)
	if code(err) != "CONFLICT" || !strings.Contains(err.Error(), "after it was published") {
		t.Fatal(err)
	}
	if !localBranchExists(t, work, branch) || current(t, work) != branch {
		t.Fatal("moved")
	}
}

func TestCleanupRefusesEditsMadeAfterTheMergeWithoutGithub(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	branch := sharedChange(t, work, "New post: Merged", "merged.md")
	mergeOnRemote(t, tmp, branch, false)
	commitFile(t, work, "later.md", "later\n", "checkpoint: later.md")
	_, err := Cleanup(work, branch, notMerged, nil)
	if code(err) != "CONFLICT" || !strings.Contains(err.Error(), "after it was published") || !localBranchExists(t, work, branch) {
		t.Fatal(err)
	}
}

func TestCleanupIgnoresAMergedPRFromAnEarlierChangeWithTheSameName(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	branch := sharedChange(t, work, "New post: Squashed", "squashed.md")
	old := rev(t, work, branch)
	mergeOnRemote(t, tmp, branch, true)
	must(Cleanup(work, branch, mergedPR(old), nil))
	if WasPushed(work, branch) {
		t.Fatal("still pushed")
	}
	if again := must(Create(work, "New post: Squashed")); again.Branch != branch {
		t.Fatal(again)
	}
	commitFile(t, work, "new.md", "new work\n", "checkpoint: new.md")
	if PRMatches(work, branch, old) {
		t.Fatal("matches an old PR")
	}
	if _, err := Cleanup(work, branch, mergedPR(old), nil); code(err) != "CONFLICT" || !localBranchExists(t, work, branch) {
		t.Fatal(err)
	}
}

func TestCreateAvoidsNamesStillOnOrigin(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	branch := sharedChange(t, work, "New post: Launch", "launch.md")
	gitCLI(t, work, "checkout", "-q", "main")
	gitCLI(t, work, "branch", "-q", "-D", branch)
	if again := must(Create(work, "New post: Launch")); again.Branch != "content/launch-2" {
		t.Fatal(again)
	}
}

func TestPRMatchesTheTipOrItsAncestorsOnly(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	branch := sharedChange(t, work, "New post: Launch", "launch.md")
	pushed := rev(t, work, branch)
	commitFile(t, work, "more.md", "more\n", "checkpoint: more.md")
	if !PRMatches(work, branch, pushed) || !PRMatches(work, branch, rev(t, work, branch)) || PRMatches(work, branch, "") || PRMatches(work, branch, strings.Repeat("0", 40)) {
		t.Fatal("matches")
	}
	gitCLI(t, work, "checkout", "-q", "main")
	commitFile(t, work, "main.md", "main\n", "checkpoint: main.md")
	if PRMatches(work, branch, rev(t, work, "main")) {
		t.Fatal("main matches")
	}
}

func TestCleanupRefusesAChangeWithoutCommitsOfItsOwn(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	c := must(Create(work, "New post: Empty"))
	if _, err := Cleanup(work, c.Branch, notMerged, nil); code(err) != "CONFLICT" || !localBranchExists(t, work, c.Branch) {
		t.Fatal(err)
	}
}

func TestCleanupNeedsGithubOnlyWhenGitCannotTell(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	squashed := sharedChange(t, work, "New post: Squashed", "squashed.md")
	mergeOnRemote(t, tmp, squashed, true)
	unknown := PRMerge{Unknown: githubErr("GitHub is down")}
	_, err := Cleanup(work, squashed, unknown, nil)
	if code(err) != "GITHUB_ERR" || !strings.Contains(err.Error(), "GitHub is down") || !localBranchExists(t, work, squashed) {
		t.Fatal(err)
	}
	gitCLI(t, work, "checkout", "-q", "main")
	merged := sharedChange(t, work, "New post: Merged", "merged.md")
	mergeOnRemote(t, tmp, merged, false)
	must(Cleanup(work, merged, unknown, nil))
	if localBranchExists(t, work, merged) {
		t.Fatal("kept")
	}
}

func TestCleanupWithoutReachingOrigin(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	branch := sharedChange(t, work, "New post: Squashed", "squashed.md")
	head := rev(t, work, branch)
	mergeOnRemote(t, tmp, branch, true)
	mainBefore := rev(t, work, "main")
	gitCLI(t, work, "remote", "set-url", "origin", "/nonexistent/remote.git")
	if _, err := Cleanup(work, branch, notMerged, nil); err == nil || !strings.Contains(err.Error(), "Couldn't get the latest main") || !localBranchExists(t, work, branch) {
		t.Fatal(err)
	}
	if must(Cleanup(work, branch, mergedPR(head), nil)) {
		t.Fatal("main updated")
	}
	if current(t, work) != "main" || rev(t, work, "main") != mainBefore || localBranchExists(t, work, branch) {
		t.Fatal("state")
	}
}

func TestCleanupKeepsARemoteBranchSomeonePushedToSince(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	remote := filepath.Join(tmp, "remote.git")
	branch := sharedChange(t, work, "New post: Merged", "merged.md")
	mergeOnRemote(t, tmp, branch, false)
	reviewer := filepath.Join(tmp, "reviewer")
	gitCLI(t, reviewer, "checkout", "-q", "-b", "late", "origin/"+branch)
	commitFile(t, reviewer, "late.md", "late\n", "checkpoint: late.md")
	gitCLI(t, reviewer, "push", "-q", "origin", "late:"+branch)
	must(Cleanup(work, branch, notMerged, nil))
	if localBranchExists(t, work, branch) || !localBranchExists(t, remote, branch) {
		t.Fatal("the lease keeps a branch that moved since we last saw it")
	}
}

func TestDiscardDeletesAnUnpublishedChangeAndItsRemoteBranch(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	remote := filepath.Join(tmp, "remote.git")
	branch := sharedChange(t, work, "New post: Abandoned", "abandoned.md")
	gitCLI(t, work, "checkout", "-q", "main")
	other := sharedChange(t, work, "New post: Other", "other.md")
	gitCLI(t, work, "checkout", "-q", branch)
	must(0, DeleteRemote(work, branch, nil))
	if localBranchExists(t, remote, branch) || WasPushed(work, branch) {
		t.Fatal("still on the remote")
	}
	must(0, DeleteRemote(work, branch, nil)) // already gone: still fine
	if !must(Discard(work, branch)) || current(t, work) != "main" || localBranchExists(t, work, branch) || exists(filepath.Join(work, "abandoned.md")) {
		t.Fatal("discard")
	}
	if !localBranchExists(t, work, other) || !localBranchExists(t, remote, other) {
		t.Fatal("other")
	}
}

func TestHTTPCleanupRoute(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
	c := must(Create(dir, "New post: Launch"))
	commitFile(t, dir, "launch.md", "launch\n", "checkpoint: launch.md")
	uri := "/api/changes/content%2Flaunch/cleanup"
	if s, v := a.call("POST", uri, map[string]any{"project": "site"}); s != 409 {
		t.Fatal(s, v)
	}
	gitCLI(t, dir, "checkout", "-q", "main")
	gitCLI(t, dir, "merge", "-q", "--no-ff", c.Branch, "-m", "merge")
	gitCLI(t, dir, "checkout", "-q", c.Branch)
	s, v := a.call("POST", uri, map[string]any{"project": "site"})
	if s != 200 || toJSON(v) != `{"branch":"main","mainUpdated":true}` || current(t, dir) != "main" || localBranchExists(t, dir, c.Branch) {
		t.Fatal(s, v)
	}
	if s, _ := a.call("POST", uri, map[string]any{"project": "nope"}); s != 404 {
		t.Fatal(s)
	}
}

const launchCleanup = "/api/changes/content%2Flaunch/cleanup"

func TestHTTPCleanupChecksLocallyBeforeAskingGithub(t *testing.T) {
	p := newGHProject(t)
	p.gh.set("hang")
	body := map[string]any{"project": "site"}
	if s, v := p.call("POST", "/api/changes/content%2Fnope/cleanup", body); s != 404 {
		t.Fatal(s, v)
	}
	if s, v := p.call("POST", "/api/changes/main/cleanup", body); s != 400 {
		t.Fatal(s, v)
	}
	write(t, filepath.Join(p.dir, "launch.md"), "unsaved\n")
	if s, v := p.call("POST", launchCleanup, body); s != 409 {
		t.Fatal(s, v)
	}
	if p.gh.hits.Load() != 0 {
		t.Fatal("asked GitHub for a request that fails locally")
	}
}

func TestHTTPCleanupSurfacesGithubErrorsAndTimesOut(t *testing.T) {
	p := newGHProject(t)
	body := map[string]any{"project": "site"}
	p.gh.set("fail")
	if s, v := p.call("POST", launchCleanup, body); errCode(v) != "GITHUB_ERR" {
		t.Fatal(s, v)
	}
	p.gh.set("hang")
	started := time.Now()
	s, v := p.call("POST", launchCleanup, body)
	if time.Since(started) > 10*time.Second || errCode(v) != "GITHUB_ERR" || !localBranchExists(t, p.dir, "content/launch") {
		t.Fatal(s, v)
	}
}

func TestHTTPCleanupDeletesTheBranchItsMergedPRDescribes(t *testing.T) {
	p := newGHProject(t)
	p.gh.set("", fakePR{Number: 7, Branch: "content/launch", Merged: true, State: "closed", SHA: rev(t, p.dir, "content/launch")})
	if s, v := p.call("POST", launchCleanup, map[string]any{"project": "site"}); s != 200 || localBranchExists(t, p.dir, "content/launch") {
		t.Fatal(s, v)
	}
}

func TestHTTPStatusAndListIgnoreAPRForOtherCommits(t *testing.T) {
	p := newGHProject(t)
	status, list := "/api/changes/content%2Flaunch/status?project=site", "/api/changes?project=site"
	p.gh.set("", fakePR{Number: 7, Branch: "content/launch", Merged: true, State: "closed", SHA: strings.Repeat("1", 40)})
	if s, v := p.call("GET", status, nil); s != 200 || v["pr"] != nil {
		t.Fatal(s, v)
	}
	_, v := p.call("GET", list, nil)
	row := v["changes"].([]any)[0].(map[string]any)
	if _, has := row["prState"]; row["branch"] != "content/launch" || has {
		t.Fatal(v)
	}
	p.gh.set("", fakePR{Number: 7, Branch: "content/launch", Merged: true, State: "closed", SHA: rev(t, p.dir, "content/launch")})
	if _, v := p.call("GET", status, nil); v["pr"].(map[string]any)["state"] != "merged" {
		t.Fatal(v)
	}
	if _, v := p.call("GET", list, nil); v["changes"].([]any)[0].(map[string]any)["prState"] != "merged" {
		t.Fatal(v)
	}
}

// Rust signs in through a fake `gh`; here that is a GitHub seam signed in without a token.
func TestHTTPCleanupAsksGithubThroughTheCLIAfterASquashMerge(t *testing.T) {
	p := newGHProject(t)
	p.gh.cliOnly = true
	p.gh.set("", fakePR{Number: 7, Branch: "content/launch", Merged: true, State: "closed", SHA: rev(t, p.dir, "content/launch")})
	reviewer := filepath.Join(p.tmp, "reviewer")
	gitCLI(t, p.tmp, "clone", "-q", p.remote, reviewer)
	gitCLI(t, reviewer, "config", "user.name", "Ada")
	gitCLI(t, reviewer, "config", "user.email", "ada@example.com")
	gitCLI(t, reviewer, "merge", "-q", "--squash", "origin/content/launch")
	gitCLI(t, reviewer, "commit", "-q", "-m", "New post: Launch (#7)")
	gitCLI(t, reviewer, "push", "-q", "origin", "main")
	if s, v := p.call("POST", launchCleanup, map[string]any{"project": "site"}); s != 200 || localBranchExists(t, p.dir, "content/launch") || !exists(filepath.Join(p.dir, "launch.md")) {
		t.Fatal(s, v)
	}
}

func onOrigin(t *testing.T, dir, branch string) bool {
	return gitCLI(t, dir, "ls-remote", "origin", "refs/heads/"+branch) != ""
}

func TestHTTPDeleteClosesThePRAndDeletesBothBranches(t *testing.T) {
	p := newGHProject(t)
	p.gh.set("", fakePR{Number: 7, Branch: "content/launch", SHA: rev(t, p.dir, "content/launch")})
	uri := "/api/changes/content%2Flaunch?project=site"
	s, v := p.call("DELETE", uri, nil)
	if s != 200 || toJSON(v) != `{"branch":"main","closedPr":7}` || !slices.Equal(p.gh.closed, []uint64{7}) {
		t.Fatal(s, v, p.gh.closed)
	}
	if current(t, p.dir) != "main" || localBranchExists(t, p.dir, "content/launch") || onOrigin(t, p.dir, "content/launch") {
		t.Fatal("branches")
	}
	if s, _ := p.call("DELETE", uri, nil); s != 404 {
		t.Fatal("already gone", s)
	}
}

func TestHTTPDeleteKeepsTheChangeWhenGithubRefusesToCloseThePR(t *testing.T) {
	p := newGHProject(t)
	p.gh.set("", fakePR{Number: 7, Branch: "content/launch", SHA: rev(t, p.dir, "content/launch")})
	p.gh.closeErr = &platform.Error{Status: 403, Code: "GITHUB_ERR", Message: "forbidden"}
	if s, v := p.call("DELETE", "/api/changes/content%2Flaunch?project=site", nil); s < 300 || !localBranchExists(t, p.dir, "content/launch") || !onOrigin(t, p.dir, "content/launch") {
		t.Fatal(s, v)
	}
}

func errCode(v map[string]any) any {
	e, _ := v["error"].(map[string]any)
	return e["code"]
}
