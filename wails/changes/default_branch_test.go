package changes

// Port of tests/changes/default_branch.rs (the review half is in review/default_branch_test.go).
// The live site is the repo's default branch, read from origin/HEAD (set by `git clone`), not
// always main: a clone of a repo whose default branch is master creates tasks from
// origin/master, treats master as the live site, diffs, syncs, cleans up and opens pull
// requests against it. A repo without origin/HEAD keeps using main.

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// seedRepoOn is seedRepo on branch.
func seedRepoOn(t *testing.T, dir, branch string) {
	os.MkdirAll(dir, 0o755)
	gitCLI(t, dir, "init", "-q", "-b", branch)
	gitCLI(t, dir, "config", "user.name", "Ada")
	gitCLI(t, dir, "config", "user.email", "ada@example.com")
	commitFile(t, dir, "README.md", "hello\n", "edit README.md")
}

// masterClone: tmp/work cloned from the bare tmp/remote.git whose default branch is master.
func masterClone(t *testing.T, tmp string) string {
	seedRepoOn(t, filepath.Join(tmp, "src"), "master")
	gitCLI(t, tmp, "clone", "-q", "--bare", "src", "remote.git")
	gitCLI(t, tmp, "clone", "-q", "remote.git", "work")
	work := filepath.Join(tmp, "work")
	gitCLI(t, work, "config", "user.name", "Ada")
	gitCLI(t, work, "config", "user.email", "ada@example.com")
	return work
}

// teammate: tmp/teammate, a second clone of remote.git (made once).
func teammate(t *testing.T, tmp string) string {
	push := filepath.Join(tmp, "teammate")
	if !exists(push) {
		gitCLI(t, tmp, "clone", "-q", "remote.git", "teammate")
		gitCLI(t, push, "config", "user.name", "Bob")
		gitCLI(t, push, "config", "user.email", "bob@example.com")
	}
	return push
}

// pushToRemoteMaster: a teammate lands name on the remote master; returns the new remote tip.
func pushToRemoteMaster(t *testing.T, tmp, name string) string {
	push := teammate(t, tmp)
	gitCLI(t, push, "pull", "-q", "--ff-only", "origin", "master")
	commitFile(t, push, name, name+"\n", "edit "+name)
	gitCLI(t, push, "push", "-q", "origin", "master")
	return gitCLI(t, filepath.Join(tmp, "remote.git"), "rev-parse", "refs/heads/master")
}

// ---------- the resolver ----------

func TestDefaultBranchIsWhatOriginHeadNames(t *testing.T) {
	work := masterClone(t, t.TempDir())
	if got := platform.DefaultBranch(work); got != "master" {
		t.Fatal(got)
	}
	if got := DefaultBranch(work); got != "master" {
		t.Fatal(got)
	}
}

func TestDefaultBranchIsMainWithoutOriginHead(t *testing.T) {
	tmp := t.TempDir()
	local := filepath.Join(tmp, "local")
	seedRepoOn(t, local, "main")
	if got := DefaultBranch(local); got != "main" {
		t.Fatal(got)
	}
	// An origin added after the project was made has no origin/HEAD.
	seedRepoOn(t, filepath.Join(tmp, "other"), "master")
	gitCLI(t, local, "remote", "add", "origin", "../other")
	gitCLI(t, local, "fetch", "-q", "origin")
	// Git 2.48+ records origin/HEAD on a full fetch (remote.origin.followRemoteHEAD); older git,
	// and fetches of one branch, don't.
	cmd := exec.Command("git", "remote", "set-head", "origin", "--delete")
	cmd.Dir = local
	_ = cmd.Run()
	if refExists(local, "refs/remotes/origin/HEAD") {
		t.Fatal("origin/HEAD should be gone")
	}
	if got := DefaultBranch(local); got != "main" {
		t.Fatal(got)
	}
}

// ---------- tasks ----------

func TestATaskStartsFromTheLatestOriginMaster(t *testing.T) {
	tmp := t.TempDir()
	work := masterClone(t, tmp)
	remoteTip := pushToRemoteMaster(t, tmp, "news.md")

	c := must(Create(work, "New post: Hello"))

	if c.Branch != "content/hello" || current(t, work) != "content/hello" ||
		gitCLI(t, work, "rev-parse", "HEAD") != remoteTip || !exists(filepath.Join(work, "news.md")) ||
		refExists(work, "refs/heads/main") {
		t.Fatal(c)
	}
}

func TestEditsOnMasterMoveIntoANewTask(t *testing.T) {
	work := masterClone(t, t.TempDir())
	write(t, filepath.Join(work, "README.md"), "edited on the live site\n")

	c := must(Create(work, "New post: Carry"))

	got, _ := os.ReadFile(filepath.Join(work, "README.md"))
	if current(t, work) != c.Branch || string(got) != "edited on the live site\n" {
		t.Fatal(string(got))
	}
}

func TestMasterIsTheLiveSiteAndNeverATask(t *testing.T) {
	work := masterClone(t, t.TempDir())

	if a := must(Active(work)); a != nil {
		t.Fatal(a)
	}
	for _, name := range []string{"master", "Master", "MASTER"} {
		if IsTaskBranch(work, name) {
			t.Fatal(name)
		}
		if _, err := PickUp(work, name, nil); code(err) != "BADREQ" {
			t.Fatal(name, err)
		}
	}
	// A GitHub project can't be edited on its live branch.
	if err := RequireChange(work, "acme/site"); code(err) != "CHANGE_REQUIRED" {
		t.Fatal(err)
	}

	c := must(Create(work, "New post: Draft"))
	if err := RequireChange(work, "acme/site"); err != nil {
		t.Fatal(err)
	}
	if a := must(Active(work)); a == nil || a.Branch != c.Branch {
		t.Fatal(a)
	}
}

func TestATaskMergedIntoMasterLeavesTheList(t *testing.T) {
	work := masterClone(t, t.TempDir())
	open := must(Create(work, "New post: Open"))
	commitFile(t, work, "open.md", "open\n", "edit open.md")
	must(0, LeaveToMain(work))
	merged := must(Create(work, "New post: Merged"))
	commitFile(t, work, "merged.md", "merged\n", "edit merged.md")
	must(0, LeaveToMain(work))
	gitCLI(t, work, "merge", "-q", "--no-edit", merged.Branch)

	if got := listed(t, work); !slices.Equal(got, []string{open.Branch}) {
		t.Fatal(got)
	}
}

func TestLeavingATaskChecksOutMaster(t *testing.T) {
	work := masterClone(t, t.TempDir())
	c := must(Create(work, "New post: Leave"))
	commitFile(t, work, "leave.md", "leave\n", "edit leave.md")

	must(0, LeaveToMain(work))

	if current(t, work) != "master" || !refExists(work, "refs/heads/"+c.Branch) {
		t.Fatal(current(t, work))
	}
}

func TestDiscardingTheCheckedOutTaskLandsOnMaster(t *testing.T) {
	work := masterClone(t, t.TempDir())
	c := must(Create(work, "New post: Gone"))
	commitFile(t, work, "gone.md", "gone\n", "edit gone.md")

	if left := must(Discard(work, c.Branch)); !left || current(t, work) != "master" {
		t.Fatal(left, current(t, work))
	}
}

// ---------- diff, edits, sync ----------

func TestBranchDiffComparesAgainstOriginMaster(t *testing.T) {
	tmp := t.TempDir()
	work := masterClone(t, tmp)
	must(Create(work, "New post: Diff"))
	commitFile(t, work, "mine.md", "mine\n", "edit mine.md")
	// Later work on master is not part of this task's changes.
	pushToRemoteMaster(t, tmp, "theirs.md")
	gitCLI(t, work, "fetch", "-q", "origin")

	out := must(platform.GetBranchDiff(work))

	if out.Base == nil || *out.Base != "origin/master" || !strings.Contains(out.Diff, "b/mine.md") || strings.Contains(out.Diff, "theirs.md") {
		t.Fatal(out.Base, out.Diff)
	}
}

func TestHasEditsComparesAgainstOriginMaster(t *testing.T) {
	work := masterClone(t, t.TempDir())
	c := must(Create(work, "New post: Edits"))
	if HasEdits(work, c.Branch) {
		t.Fatal("a new task has no edits")
	}
	commitFile(t, work, "edit.md", "edit\n", "edit edit.md")
	if !HasEdits(work, c.Branch) {
		t.Fatal("a committed edit is an edit")
	}
}

func TestGetLatestBringsMasterIntoMasterAndEveryTask(t *testing.T) {
	tmp := t.TempDir()
	work := masterClone(t, tmp)
	c := must(Create(work, "New post: Sync"))
	commitFile(t, work, "mine.md", "mine\n", "edit mine.md")
	remoteTip := pushToRemoteMaster(t, tmp, "news.md")
	if !NeedsLatest(work, remoteTip) {
		t.Fatal("needs latest")
	}

	u := must(GetLatest(work, nil))

	if !u.MainUpdated || u.MainDiverged || len(u.Updated) != 1 {
		t.Fatal(toJSON(u))
	}
	if gitCLI(t, work, "rev-parse", "refs/heads/master") != remoteTip || !isAncestor(work, remoteTip, c.Branch) {
		t.Fatal("master and the task include the remote tip")
	}
	if got := gitCLI(t, work, "log", "-1", "--format=%s", c.Branch); got != "Get latest from master" {
		t.Fatal(got)
	}
	if NeedsLatest(work, remoteTip) {
		t.Fatal("nothing left to get")
	}
}

func TestCleanupOfAMergedTaskReturnsToTheUpdatedMaster(t *testing.T) {
	tmp := t.TempDir()
	work := masterClone(t, tmp)
	c := must(Create(work, "New post: Ship"))
	commitFile(t, work, "ship.md", "ship\n", "edit ship.md")
	must(0, Push(work, c.Branch, c.Branch, nil))
	// Merged on GitHub: the remote master takes the branch.
	push := teammate(t, tmp)
	gitCLI(t, push, "fetch", "-q", "origin")
	gitCLI(t, push, "merge", "-q", "--no-ff", "--no-edit", "origin/"+c.Branch)
	gitCLI(t, push, "push", "-q", "origin", "master")
	remoteTip := gitCLI(t, filepath.Join(tmp, "remote.git"), "rev-parse", "refs/heads/master")

	updated := must(Cleanup(work, c.Branch, PRMerge{}, nil))

	if !updated || current(t, work) != "master" || gitCLI(t, work, "rev-parse", "HEAD") != remoteTip ||
		refExists(work, "refs/heads/"+c.Branch) {
		t.Fatal(updated, current(t, work))
	}
}

// ---------- a repo without origin keeps main ----------

func TestARepoWithoutOriginStillUsesMain(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepoOn(t, dir, "main")

	c := must(Create(dir, "New post: Local"))
	commitFile(t, dir, "local.md", "local\n", "edit local.md")
	if out := must(platform.GetBranchDiff(dir)); out.Base == nil || *out.Base != "main" {
		t.Fatal(out.Base)
	}
	if IsTaskBranch(dir, "main") {
		t.Fatal("main is never a task")
	}
	must(0, LeaveToMain(dir))
	if current(t, dir) != "main" {
		t.Fatal(current(t, dir))
	}
	if got := listed(t, dir); !slices.Equal(got, []string{c.Branch}) {
		t.Fatal(got)
	}
}

// ---------- routes ----------

// recordingGitHub is the fake GitHub that also records which live branch each call named, and
// opens the draft PR (recording its base), like the Rust fake API server.
type recordingGitHub struct {
	fakeGitHub
	mu    sync.Mutex
	calls []string
}

func (g *recordingGitHub) record(s string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls = append(g.calls, s)
}

func (g *recordingGitHub) seen() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.calls)
}

func (g *recordingGitHub) CreateDraftPR(repo, branch, base, title, body string, labels []string) (*PullRequest, error) {
	g.record("CreateDraftPR " + repo + " " + branch + " base=" + base)
	return &PullRequest{Number: 1, HTMLURL: "https://github.com/" + repo + "/pull/1", Title: title, Draft: true}, nil
}

func (g *recordingGitHub) MainProtection(repo, live string) BranchProtection {
	g.record("MainProtection " + repo + " " + live)
	return ProtectionUnknown
}

func (g *recordingGitHub) MainHead(repo, live string) (string, error) {
	g.record("MainHead " + repo + " " + live)
	return strings.Repeat("0", 40), nil
}

func TestRoutesNameMasterAsTheLiveBranch(t *testing.T) {
	tmp := t.TempDir()
	gitRoot := filepath.Join(tmp, "git")
	os.MkdirAll(filepath.Join(gitRoot, "acme"), 0o755)
	seedRepoOn(t, filepath.Join(gitRoot, "src"), "master")
	gitCLI(t, gitRoot, "clone", "-q", "--bare", "src", "acme/site.git")
	dir := filepath.Join(tmp, "projects", "site")
	gitCLI(t, tmp, "clone", "-q", "file://"+filepath.Join(gitRoot, "acme/site.git"), dir)
	gitCLI(t, dir, "config", "user.name", "Ada")
	gitCLI(t, dir, "config", "user.email", "ada@example.com")
	gh := &recordingGitHub{fakeGitHub: fakeGitHub{signedIn: true}}
	a, _ := newServiceApp(t, Deps{Projects: platform.ProjectMap{"site": {Dir: dir, Repo: "acme/site"}},
		GitHub: gh, Settings: yamlSettings{}, StateDir: filepath.Join(tmp, "state")})
	if current(t, dir) != "master" {
		t.Fatal(current(t, dir))
	}

	if s, v := a.call("GET", "/api/changes?project=site", nil); s != 200 || v["defaultBranch"] != "master" {
		t.Fatal(s, v)
	}
	if s, v := a.call("POST", "/api/changes", map[string]any{"project": "site", "title": "New post: Launch"}); s != 201 {
		t.Fatal(s, v)
	}
	commitFile(t, dir, "launch.md", "launch\n", "edit launch.md")

	if s, v := a.call("GET", "/api/branch-diff?project=site", nil); s != 200 || v["base"] != "origin/master" {
		t.Fatal(s, v)
	}

	// Sharing opens the pull request into master and checks master's protection.
	if s, v := a.call("POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": "site"}); s != 200 {
		t.Fatal(s, v)
	}
	seen := gh.seen()
	if !slices.Contains(seen, "CreateDraftPR acme/site content/launch base=master") ||
		!slices.Contains(seen, "MainProtection acme/site master") {
		t.Fatal(seen)
	}

	// Get latest's "anything new?" asks GitHub for master's tip.
	if s, v := a.call("GET", "/api/changes/sync?project=site", nil); s != 200 {
		t.Fatal(s, v)
	}
	seen = gh.seen()
	if !slices.Contains(seen, "MainHead acme/site master") {
		t.Fatal(seen)
	}
	for _, c := range seen {
		if strings.HasSuffix(c, " main") || strings.Contains(c, "base=main") {
			t.Fatal(seen)
		}
	}

	s, v := a.call("POST", "/api/changes/leave", map[string]any{"project": "site"})
	if s != 200 || toJSON(v) != `{"branch":"master"}` || current(t, dir) != "master" {
		t.Fatal(s, v)
	}

	// Go-only: deleting the checked-out task also answers the live branch by name.
	c := must(Create(dir, "New post: Gone"))
	commitFile(t, dir, "gone.md", "gone\n", "edit gone.md")
	gh.signOut() // nothing on GitHub to close; the branch was never pushed
	s, v = a.call("DELETE", "/api/changes/"+strings.ReplaceAll(c.Branch, "/", "%2F")+"?project=site", nil)
	if s != 200 || v["branch"] != "master" || current(t, dir) != "master" {
		t.Fatal(s, v)
	}
}

func TestATemplateProjectListsMainAsTheLiveBranch(t *testing.T) {
	// Template projects are made with `init -b main` and no origin (projects/registry.go).
	dir := filepath.Join(t.TempDir(), "site")
	seedRepoOn(t, dir, "main")
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})

	if s, v := a.call("GET", "/api/changes?project=site", nil); s != 200 || v["defaultBranch"] != "main" {
		t.Fatal(s, v)
	}
	if s, v := a.call("POST", "/api/changes/leave", map[string]any{"project": "site"}); s != 200 || toJSON(v) != `{"branch":"main"}` {
		t.Fatal(s, v)
	}
}
