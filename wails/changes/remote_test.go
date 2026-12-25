package changes

// Ports of tests/changes/change_guard.rs, the remote half of tests/changes/changes.rs and
// leave_is_a_no_op_when_already_on_main (tests/changes/changes_leave.rs).

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func seedBare(t *testing.T, tmp string) string {
	src := filepath.Join(tmp, "src")
	os.MkdirAll(src, 0o755)
	gitCLI(t, src, "init", "-q", "-b", "main")
	gitCLI(t, src, "config", "user.name", "Ada")
	gitCLI(t, src, "config", "user.email", "ada@example.com")
	write(t, filepath.Join(src, "package.json"), "{}\n")
	gitCLI(t, src, "add", "-A")
	gitCLI(t, src, "commit", "-q", "-m", "init")
	gitCLI(t, tmp, "clone", "-q", "--bare", src, "remote.git")
	return filepath.Join(tmp, "remote.git")
}

func guardWork(t *testing.T) string {
	tmp := t.TempDir()
	bare := seedBare(t, tmp)
	gitCLI(t, tmp, "clone", "-q", bare, "work")
	work := filepath.Join(tmp, "work")
	gitCLI(t, work, "config", "user.name", "Ada")
	gitCLI(t, work, "config", "user.email", "ada@example.com")
	return work
}

// A project that may be on GitHub (orso couldn't tell) isn't saved to on main; a draft is.
func TestRequireOpenedBlocksMainWhenTheRepoIsUnknown(t *testing.T) {
	work := guardWork(t)
	unknown := platform.Project{Dir: work, RepoErr: platform.GitErr("can't tell")}
	if _, err := RequireOpened(unknown, "main"); err != unknown.RepoErr {
		t.Fatalf("on main: %v, want RepoErr", err)
	}
	if b, err := RequireOpened(platform.Project{Dir: work}, "main"); err != nil || b != "main" {
		t.Fatalf("a local site saves on main: %q, %v", b, err)
	}
	gitCLI(t, work, "switch", "-q", "-c", "content/post")
	if b, err := RequireOpened(unknown, "content/post"); err != nil || b != "content/post" {
		t.Fatalf("on a draft: %q, %v", b, err)
	}
}

func TestRequireChangeBlocksGithubOnMainAllowsLocalAndBranches(t *testing.T) {
	work := guardWork(t)
	if err := RequireChange(work, "acme/site"); code(err) != "CHANGE_REQUIRED" {
		t.Fatal(err)
	}
	if err := RequireChange(work, ""); err != nil {
		t.Fatal(err)
	}
	must(Create(work, "New post: Launch week"))
	if err := RequireChange(work, "acme/site"); err != nil {
		t.Fatal(err)
	}
}

func TestCheckpointGuardBlocksMainForGithubViaRequireChange(t *testing.T) {
	work := guardWork(t)
	write(t, filepath.Join(work, "notes.txt"), "dirty\n")
	if err := RequireChange(work, "acme/site"); code(err) != "CHANGE_REQUIRED" {
		t.Fatal(err)
	}
	if err := RequireChange(work, ""); err != nil {
		t.Fatal(err)
	}
	if !must(platform.Checkpoint(work, "local edit")) {
		t.Fatal("no checkpoint")
	}
}

func TestLeaveIsANoOpWhenAlreadyOnMain(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	must(0, LeaveToMain(dir))
	if current(t, dir) != "main" {
		t.Fatal(current(t, dir))
	}
}

func TestPushSendsBranchToOrigin(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	c := must(Create(work, "New post: Launch week"))
	commitFile(t, work, "notes.md", "hi\n", "checkpoint: notes")
	tip := gitCLI(t, work, "rev-parse", "HEAD")
	if err := Push(work, c.Branch, c.Branch, nil); err != nil {
		t.Fatal(err)
	}
	if got := gitCLI(t, filepath.Join(tmp, "remote.git"), "rev-parse", "refs/heads/content/launch-week"); got != tip {
		t.Fatal(got, tip)
	}
}

var ada = Identity{Name: "Ada", Email: "ada@example.com"}

func rev(t *testing.T, dir, r string) string { return gitCLI(t, dir, "rev-parse", r) }

func isAncestorCLI(dir, a, b string) bool {
	cmd := exec.Command("git", "merge-base", "--is-ancestor", a, b)
	cmd.Dir = dir
	return cmd.Run() == nil
}

// teammatePush: another writer pushes name on branch to the shared remote; the new remote tip.
func teammatePush(t *testing.T, tmp, branch, name, content string) string {
	mate := filepath.Join(tmp, "mate")
	if !exists(mate) {
		gitCLI(t, tmp, "clone", "-q", "remote.git", "mate")
		gitCLI(t, mate, "config", "user.name", "Grace")
		gitCLI(t, mate, "config", "user.email", "grace@example.com")
	}
	gitCLI(t, mate, "fetch", "-q", "origin")
	gitCLI(t, mate, "checkout", "-q", "-B", branch, "origin/"+branch)
	commitFile(t, mate, name, content, "add "+name)
	gitCLI(t, mate, "push", "-q", "origin", branch)
	return rev(t, filepath.Join(tmp, "remote.git"), "refs/heads/"+branch)
}

func read(t *testing.T, path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestIntegrateRemoteMergesATeammatesCommitsIntoTheChange(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	c := must(Create(work, "Launch"))
	must(0, Push(work, c.Branch, c.Branch, nil))
	mate := teammatePush(t, tmp, c.Branch, "theirs.md", "theirs\n")
	commitFile(t, work, "ours.md", "ours\n", "ours")
	if out := must(IntegrateRemote(work, c.Branch, nil, ada)); out.Incoming != "" {
		t.Fatal(out)
	}
	if !isAncestorCLI(work, mate, "refs/heads/"+c.Branch) || read(t, filepath.Join(work, "theirs.md")) != "theirs\n" || read(t, filepath.Join(work, "ours.md")) != "ours\n" {
		t.Fatal("not merged")
	}
	must(0, Push(work, c.Branch, c.Branch, nil))
	if rev(t, filepath.Join(tmp, "remote.git"), "refs/heads/"+c.Branch) != rev(t, work, "refs/heads/"+c.Branch) {
		t.Fatal("not pushed")
	}
}

func TestIntegrateRemoteFastForwardsAChangeWithNoLocalWork(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	c := must(Create(work, "Launch"))
	must(0, Push(work, c.Branch, c.Branch, nil))
	mate := teammatePush(t, tmp, c.Branch, "theirs.md", "theirs\n")
	if out := must(IntegrateRemote(work, c.Branch, nil, ada)); out.Incoming != "" {
		t.Fatal(out)
	}
	if rev(t, work, "refs/heads/"+c.Branch) != mate || !exists(filepath.Join(work, "theirs.md")) {
		t.Fatal("not fast-forwarded")
	}
}

func TestIntegrateRemoteReportsAConflictAndLeavesTheChangeAlone(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	c := must(Create(work, "Launch"))
	must(0, Push(work, c.Branch, c.Branch, nil))
	mate := teammatePush(t, tmp, c.Branch, "README.md", "theirs\n")
	commitFile(t, work, "README.md", "mine\n", "mine")
	tip := rev(t, work, "refs/heads/"+c.Branch)
	if out := must(IntegrateRemote(work, c.Branch, nil, ada)); out.Incoming != mate {
		t.Fatal(out, mate)
	}
	if rev(t, work, "refs/heads/"+c.Branch) != tip || read(t, filepath.Join(work, "README.md")) != "mine\n" {
		t.Fatal("moved")
	}
}

func TestIntegrateRemoteIsANoOpBeforeTheFirstPush(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	c := must(Create(work, "Launch"))
	commitFile(t, work, "notes.md", "hi\n", "notes")
	tip := rev(t, work, "refs/heads/"+c.Branch)
	if out := must(IntegrateRemote(work, c.Branch, nil, ada)); out.Incoming != "" {
		t.Fatal(out)
	}
	if rev(t, work, "refs/heads/"+c.Branch) != tip {
		t.Fatal("moved")
	}
}

func TestHTTPStatusIsNullWithoutAGithubRemote(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
	s, v := a.call("GET", "/api/changes/content%2Flaunch-week/status?project=site", nil)
	if pr, ok := v["pr"]; s != 200 || !ok || pr != nil || len(v) != 1 {
		t.Fatal(s, v)
	}
	if s, _ := a.call("GET", "/api/changes/content%2Fx/status?project=nope", nil); s != 404 {
		t.Fatal(s)
	}
}

func TestHTTPSyncIsNotNeededWhenMainIsAlreadyLatest(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
	if s, v := a.call("GET", "/api/changes/sync?project=site", nil); s != 200 || v["needed"] != false || len(v) != 1 {
		t.Fatal(s, v)
	}
	if s, _ := a.call("GET", "/api/changes/sync?project=nope", nil); s != 404 {
		t.Fatal(s)
	}
}

// ready, draft and publish only accept this project's changes (three Rust tests).
func TestHTTPReadyDraftPublishOnlyAcceptThisProjectsChanges(t *testing.T) {
	for _, action := range []string{"ready", "draft", "publish"} {
		dir := filepath.Join(t.TempDir(), "site")
		seedRepo(t, dir)
		gitCLI(t, dir, "branch", "content/launch-week")
		a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
		post := func(branch, project string) (int, string) {
			s, v := a.call("POST", "/api/changes/"+branch+"/"+action, map[string]any{"project": project})
			return s, toJSON(v)
		}
		for _, b := range []string{"main", "feature%2Fother"} {
			if s, body := post(b, "site"); s != 400 || !strings.Contains(body, "not a change branch") {
				t.Fatal(action, b, s, body)
			}
		}
		if s, body := post("content%2Fnope", "site"); s != 404 {
			t.Fatal(action, s, body)
		}
		if s, body := post("content%2Flaunch-week", "site"); s != 400 || !strings.Contains(body, "no GitHub remote") {
			t.Fatal(action, s, body)
		}
		if s, body := post("content%2Fx", "nope"); s != 404 {
			t.Fatal(action, s, body)
		}
	}
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}
