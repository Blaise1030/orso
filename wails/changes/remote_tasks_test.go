package changes

// Port of tests/changes/remote_tasks.rs. The fake GitHub stands in for the Rust fake API
// server: it filters task PRs the way src/github open_task_pulls does.

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// workAndRemote: tmp/work cloned from the bare tmp/remote.git, with content/fix-typo on the
// remote only.
func workAndRemote(t *testing.T, tmp string) (work, remote string) {
	seedRepo(t, filepath.Join(tmp, "src"))
	gitCLI(t, tmp, "clone", "-q", "--bare", filepath.Join(tmp, "src"), "remote.git")
	remote = filepath.Join(tmp, "remote.git")
	pushTeammateBranch(t, tmp, remote, "content/fix-typo", "typo.md")
	gitCLI(t, tmp, "clone", "-q", "remote.git", "work")
	work = filepath.Join(tmp, "work")
	gitCLI(t, work, "config", "user.name", "Ada")
	gitCLI(t, work, "config", "user.email", "ada@example.com")
	gitCLI(t, work, "update-ref", "-d", "refs/remotes/origin/content/fix-typo")
	return
}

func edit(t *testing.T, dir, name, content string) { commitFile(t, dir, name, content, "edit "+name) }

func TestPickUpChecksOutATrackingBranchAndListsItAsLocal(t *testing.T) {
	work, _ := workAndRemote(t, t.TempDir())
	c := must(PickUp(work, "content/fix-typo", nil))
	if c.Branch != "content/fix-typo" || current(t, work) != "content/fix-typo" ||
		gitCLI(t, work, "rev-parse", "--abbrev-ref", "content/fix-typo@{upstream}") != "origin/content/fix-typo" || !exists(filepath.Join(work, "typo.md")) {
		t.Fatal(c)
	}
	if got := listed(t, work); !slices.Equal(got, []string{"content/fix-typo"}) {
		t.Fatal(got)
	}
	if a := must(Active(work)); a == nil || a.Branch != "content/fix-typo" {
		t.Fatal(a)
	}
}

func TestPickUpFetchesWithTheGivenEnv(t *testing.T) {
	work, remote := workAndRemote(t, t.TempDir())
	fake := "file:///nonexistent/acme/site.git"
	gitCLI(t, work, "remote", "set-url", "origin", fake)
	if _, err := PickUp(work, "content/fix-typo", nil); err == nil || code(err) == "BADREQ" || current(t, work) != "main" {
		t.Fatal(err)
	}
	env := []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=url.file://" + remote + ".insteadOf", "GIT_CONFIG_VALUE_0=" + fake}
	must(PickUp(work, "content/fix-typo", env))
	if current(t, work) != "content/fix-typo" {
		t.Fatal(current(t, work))
	}
}

func TestPickUpOfAMissingRemoteBranchNamesItAndLeavesHead(t *testing.T) {
	work, _ := workAndRemote(t, t.TempDir())
	start := must(Create(work, "New post: Mine"))
	_, err := PickUp(work, "content/gone", nil)
	if err == nil || !strings.Contains(err.Error(), "content/gone") || current(t, work) != start.Branch || refExists(work, "refs/heads/content/gone") {
		t.Fatal(err)
	}
}

func TestPickUpRefusesADirtyTreeBeforeFetching(t *testing.T) {
	work, _ := workAndRemote(t, t.TempDir())
	write(t, filepath.Join(work, "README.md"), "unsaved\n")
	if _, err := PickUp(work, "content/fix-typo", nil); code(err) != "CONFLICT" || current(t, work) != "main" || refExists(work, "refs/remotes/origin/content/fix-typo") {
		t.Fatal(err)
	}
}

func TestPickUpRefusesANonTaskBranch(t *testing.T) {
	work, _ := workAndRemote(t, t.TempDir())
	for _, b := range []string{"main", "content/../main"} {
		if _, err := PickUp(work, b, nil); code(err) != "BADREQ" {
			t.Fatal(b, err)
		}
	}
	if current(t, work) != "main" {
		t.Fatal(current(t, work))
	}
}

// taskPR is an open PR labelled orso on branch in acme/site.
func taskPR(n uint64, title, branch, sha string) fakePR {
	return fakePR{Number: n, Title: title, Branch: branch, SHA: sha}
}

func labelledPR(n uint64, branch string, labels ...string) fakePR {
	p := taskPR(n, "PR "+itoa(n), branch, "s")
	p.Labels = append([]string{}, labels...)
	return p
}

func itoa(n uint64) string { return strconv.FormatUint(n, 10) }

// taskProject: newGHProject plus a teammate's content/fix-typo on the remote only.
func taskProject(t *testing.T) *ghProject {
	p := newGHProject(t)
	pushTeammateBranch(t, p.tmp, p.remote, "content/fix-typo", "typo.md")
	return p
}

func rowBranches(v map[string]any) []string {
	out := []string{}
	for _, c := range v["changes"].([]any) {
		out = append(out, c.(map[string]any)["branch"].(string))
	}
	return out
}

func row(v map[string]any, i int) map[string]any { return v["changes"].([]any)[i].(map[string]any) }

func findRow(v map[string]any, branch string) map[string]any {
	for _, c := range v["changes"].([]any) {
		if c.(map[string]any)["branch"] == branch {
			return c.(map[string]any)
		}
	}
	return nil
}

const fixSwitch = "/api/changes/content%2Ffix-typo/switch"
const featureSwitch = "/api/changes/feature%2Fx/switch"

var remoteBody = map[string]any{"project": "site", "remote": true}

func TestListAddsARemoteRowForEachTaskPRWithNoLocalBranch(t *testing.T) {
	p := taskProject(t)
	draft := taskPR(3, "Draft notes", "content/draft-notes", "d")
	draft.Draft = true
	p.gh.set("", taskPR(1, "Fix the typo", "content/fix-typo", "f"), taskPR(2, "Launch", "content/launch", rev(t, p.dir, "content/launch")),
		draft, taskPR(4, "Feature", "feature/x", "x"))
	s, v := p.call("GET", "/api/changes?project=site", nil)
	if s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch", "content/fix-typo", "content/draft-notes", "feature/x"}) {
		t.Fatal(s, v)
	}
	if _, has := row(v, 0)["remote"]; row(v, 0)["prState"] != "open" || has {
		t.Fatal(v)
	}
	if toJSON(row(v, 1)) != `{"branch":"content/fix-typo","prState":"open","remote":true,"title":"Fix the typo"}` {
		t.Fatal(row(v, 1))
	}
	if row(v, 2)["remote"] != true || row(v, 2)["prState"] != "draft" {
		t.Fatal(row(v, 2))
	}
}

func TestListWithoutGithubAnswersListsLocalTasksOnlyAndNoError(t *testing.T) {
	p := taskProject(t)
	uri := "/api/changes?project=site"
	p.gh.set("fail")
	if s, v := p.call("GET", uri, nil); s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch"}) || v["prsPending"] != true {
		t.Fatal(s, v)
	}
	p.gh.set("hang")
	started := time.Now()
	if s, v := p.call("GET", uri, nil); time.Since(started) > 4*time.Second || s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch"}) || v["prsPending"] != true {
		t.Fatal(s, v, time.Since(started))
	}
	// Signed out: GitHub is not asked at all.
	p.gh.set("", taskPR(1, "Fix the typo", "content/fix-typo", "f"))
	p.gh.signOut()
	before := p.gh.hits.Load()
	if s, v := p.call("GET", uri, nil); s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch"}) || p.gh.hits.Load() != before || v["prsPending"] != nil {
		t.Fatal(s, v)
	}
	// The GitHub CLI couldn't say whether anyone is signed in: not known yet, rather than signed out.
	p.gh.set("fail")
	if s, v := p.call("GET", uri, nil); s != 200 || v["prsPending"] != true {
		t.Fatal(s, v)
	}
}

func TestListOfAProjectNotOnGithubHasNoRemoteRows(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	gh := &fakeGitHub{signedIn: true}
	gh.set("", taskPR(1, "Fix the typo", "content/fix-typo", "f"))
	a, _ := newServiceApp(t, Deps{Projects: projectsOf(dir, ""), GitHub: gh})
	c := must(Create(dir, "New post: Local"))
	edit(t, dir, "local.md", "local\n")
	if s, v := a.call("GET", "/api/changes?project=site", nil); s != 200 || !slices.Equal(rowBranches(v), []string{c.Branch}) {
		t.Fatal(s, v)
	}
}

func TestSwitchRemotePicksUpTheHeadOfAnOpenTaskPR(t *testing.T) {
	p := taskProject(t)
	p.gh.set("", taskPR(1, "Fix the typo", "content/fix-typo", "f"))
	s, v := p.call("POST", fixSwitch, remoteBody)
	if s != 200 || toJSON(v) != `{"branch":"content/fix-typo","title":"Fix the typo"}` || current(t, p.dir) != "content/fix-typo" ||
		gitCLI(t, p.dir, "rev-parse", "--abbrev-ref", "content/fix-typo@{upstream}") != "origin/content/fix-typo" {
		t.Fatal(s, v)
	}
	if _, v := p.call("GET", "/api/changes/active?project=site", nil); v["title"] != "Fix the typo" {
		t.Fatal(v)
	}
	_, v = p.call("GET", "/api/changes?project=site", nil)
	r := findRow(v, "content/fix-typo")
	if _, has := r["remote"]; r == nil || has || len(rowBranches(v)) != 2 {
		t.Fatal(v)
	}
}

// Rust checks the Authorization header the real GitHub git auth sends; here the seam's GitEnv
// carries one, and the fetch must use it. A failed fetch names the branch and changes nothing.
func TestSwitchRemoteFetchesWithTheSignedInToken(t *testing.T) {
	var mu sync.Mutex
	var seen []string
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("Authorization"))
		mu.Unlock()
		w.WriteHeader(404)
	}))
	defer host.Close()
	p := taskProject(t)
	gitCLI(t, p.dir, "remote", "set-url", "origin", host.URL+"/acme/site.git")
	expected := "basic " + base64.StdEncoding.EncodeToString([]byte("x-access-token:tok"))
	p.gh.env = []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=http.extraHeader", "GIT_CONFIG_VALUE_0=Authorization: " + expected, "GIT_TERMINAL_PROMPT=0"}
	p.gh.set("", taskPR(1, "Fix the typo", "content/fix-typo", "f"))
	s, v := p.call("POST", fixSwitch, remoteBody)
	msg, _ := v["error"].(map[string]any)["message"].(string)
	if s == 200 || !strings.Contains(msg, "content/fix-typo") || current(t, p.dir) != "content/launch" || refExists(p.dir, "refs/heads/content/fix-typo") {
		t.Fatal(s, v)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) == 0 {
		t.Fatal("git never reached the host")
	}
	for _, a := range seen {
		if !strings.EqualFold(a, expected) {
			t.Fatal(seen)
		}
	}
}

func TestSwitchRemoteRefusesAnythingButAnOpenTaskPRHead(t *testing.T) {
	p := taskProject(t)
	write(t, filepath.Join(p.dir, "launch.md"), "unsaved\n")
	tip := rev(t, p.dir, "content/launch")
	untouched := func(why string) {
		if current(t, p.dir) != "content/launch" || rev(t, p.dir, "content/launch") != tip || refExists(p.dir, "refs/heads/content/fix-typo") || refExists(p.dir, "refs/remotes/origin/content/fix-typo") {
			t.Fatal(why)
		}
	}
	p.gh.set("", taskPR(1, "Bad", "content/a..b", "f"))
	if s, v := p.call("POST", "/api/changes/content%2Fa..b/switch", remoteBody); s != 400 {
		t.Fatal(s, v)
	}
	untouched("invalid name")
	p.gh.set("", taskPR(2, "Other", "content/other", "o"))
	if s, v := p.call("POST", fixSwitch, remoteBody); s != 400 {
		t.Fatal(s, v)
	}
	untouched("not a task PR head")
	fork := taskPR(3, "Fork", "content/fix-typo", "f")
	fork.Repo = "eve/site"
	p.gh.set("", fork)
	if s, v := p.call("POST", fixSwitch, remoteBody); s != 400 {
		t.Fatal(s, v)
	}
	untouched("fork")
	p.gh.set("fail")
	if s, v := p.call("POST", fixSwitch, remoteBody); s != 400 {
		t.Fatal(s, v)
	}
	untouched("GitHub error")
	p.gh.set("hang")
	defer func(d time.Duration) { pickUpTimeout = d }(pickUpTimeout)
	pickUpTimeout = 500 * time.Millisecond
	started := time.Now()
	if s, v := p.call("POST", fixSwitch, remoteBody); s != 400 || time.Since(started) > 6*time.Second {
		t.Fatal(s, v)
	}
	untouched("GitHub timeout")
	p.gh.set("", taskPR(1, "Fix the typo", "content/fix-typo", "f"))
	p.gh.signOut()
	if s, v := p.call("POST", fixSwitch, remoteBody); s != 400 {
		t.Fatal(s, v)
	}
	untouched("signed out")
}

func marked(dir, branch string) bool {
	return exec.Command("git", "-C", dir, "config", "--get", "branch."+branch+".orsoTask").Run() == nil
}

func workWithFeature(t *testing.T, tmp string) (work, remote, tip string) {
	work, remote = workAndRemote(t, tmp)
	return work, remote, pushTeammateBranch(t, tmp, remote, "feature/x", "feature.md")
}

func TestIsTaskBranchIsContentOrAMarkedBranchNeverMain(t *testing.T) {
	work, _ := workAndRemote(t, t.TempDir())
	gitCLI(t, work, "branch", "fix/foo")
	gitCLI(t, work, "branch", "feature/y")
	gitCLI(t, work, "config", "branch.feature/y.orsoTask", "true")
	gitCLI(t, work, "config", "branch.main.orsoTask", "true")
	if !IsTaskBranch(work, "content/fix-typo") || !IsTaskBranch(work, "feature/y") || IsTaskBranch(work, "fix/foo") || IsTaskBranch(work, "main") || IsTaskBranch(work, "") {
		t.Fatal("task branches")
	}
}

func TestPickUpOfANonContentBranchMarksItAsTheActiveTask(t *testing.T) {
	work, _, _ := workWithFeature(t, t.TempDir())
	c := must(PickUp(work, "feature/x", nil))
	if c.Branch != "feature/x" || current(t, work) != "feature/x" || gitCLI(t, work, "rev-parse", "--abbrev-ref", "feature/x@{upstream}") != "origin/feature/x" || !marked(work, "feature/x") {
		t.Fatal(c)
	}
	if a := must(Active(work)); a.Branch != "feature/x" {
		t.Fatal(a)
	}
	if _, err := PickUp(work, "main", nil); code(err) != "BADREQ" || marked(work, "main") {
		t.Fatal(err)
	}
}

func TestActiveOnAMarkedBranchIsTheTaskWithoutGithub(t *testing.T) {
	work, _ := workAndRemote(t, t.TempDir())
	gitCLI(t, work, "checkout", "-q", "-b", "feature/y")
	if a := must(Active(work)); a != nil {
		t.Fatal(a)
	}
	gitCLI(t, work, "config", "branch.feature/y.orsoTask", "true")
	gitCLI(t, work, "config", "branch.feature/y.description", "Feature Y")
	if a := must(Active(work)); a.Branch != "feature/y" || a.Title != "Feature/y" {
		t.Fatal(a)
	}
}

func TestListShowsMarkedBranchesAndUnmarksOneWhoseTipIsInMain(t *testing.T) {
	work, _ := workAndRemote(t, t.TempDir())
	gitCLI(t, work, "checkout", "-q", "-b", "fix/foo")
	edit(t, work, "foo.md", "foo\n")
	gitCLI(t, work, "checkout", "-q", "-b", "feature/y", "main")
	edit(t, work, "y.md", "y\n")
	gitCLI(t, work, "config", "branch.feature/y.orsoTask", "true")
	gitCLI(t, work, "checkout", "-q", "-b", "feature/done", "main")
	edit(t, work, "done.md", "done\n")
	gitCLI(t, work, "config", "branch.feature/done.orsoTask", "true")
	gitCLI(t, work, "checkout", "-q", "main")
	gitCLI(t, work, "merge", "-q", "--no-ff", "-m", "Merge feature/done", "feature/done")
	if got := listed(t, work); !slices.Equal(got, []string{"feature/y"}) {
		t.Fatal(got)
	}
	if !marked(work, "feature/y") || marked(work, "feature/done") || IsTaskBranch(work, "feature/done") {
		t.Fatal("markers")
	}
}

func TestPushSendsAMarkedBranchAndRefusesAnUnmarkedOne(t *testing.T) {
	work, remote, _ := workWithFeature(t, t.TempDir())
	must(PickUp(work, "feature/x", nil))
	edit(t, work, "more.md", "more\n")
	must(0, Push(work, "feature/x", "feature/x", nil))
	if rev(t, remote, "refs/heads/feature/x") != rev(t, work, "feature/x") {
		t.Fatal("not pushed")
	}
	gitCLI(t, work, "checkout", "-q", "-b", "fix/foo", "main")
	if err := Push(work, "fix/foo", "fix/foo", nil); code(err) != "BADREQ" || refExists(remote, "refs/heads/fix/foo") {
		t.Fatal(err)
	}
}

func TestGetLatestAndDeleteLeaveAMarkedBranchAlone(t *testing.T) {
	tmp := t.TempDir()
	work, remote, tip := workWithFeature(t, tmp)
	must(PickUp(work, "feature/x", nil))
	mate := filepath.Join(tmp, "mate-main")
	gitCLI(t, tmp, "clone", "-q", remote, mate)
	gitCLI(t, mate, "config", "user.name", "Bob")
	gitCLI(t, mate, "config", "user.email", "bob@example.com")
	edit(t, mate, "feature.md", "main's version\n")
	gitCLI(t, mate, "push", "-q", "origin", "HEAD:main")
	u := must(GetLatest(work, nil))
	if len(u.Conflicts) != 0 || slices.Contains(branchesOf(u.Updated), "feature/x") || rev(t, work, "feature/x") != tip {
		t.Fatal(u)
	}
	if err := checkDiscard(work, "feature/x"); code(err) != "BADREQ" {
		t.Fatal(err)
	}
	if CheckCleanup(work, "feature/x") == nil {
		t.Fatal("cleanup allowed")
	}
}

func setPRLabels(t *testing.T, dir string, labels ...string) {
	write(t, filepath.Join(dir, "orso.yml"), "prLabels: ["+strings.Join(labels, ", ")+"]\n")
}

func TestListOffersPRsWithTheProjectsLabelsOnAnyBranch(t *testing.T) {
	p := taskProject(t)
	setPRLabels(t, p.dir, "content", "review")
	p.gh.set("", labelledPR(1, "feature/a", "Content"), labelledPR(2, "feature/b", "REVIEW"), labelledPR(3, "feature/c", "orso"), labelledPR(4, "main", "content"))
	if s, v := p.call("GET", "/api/changes?project=site", nil); s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch", "feature/a", "feature/b"}) {
		t.Fatal(s, v)
	}
}

func TestListWithNoLabelsOffersContentHeadsOnly(t *testing.T) {
	p := taskProject(t)
	setPRLabels(t, p.dir)
	p.gh.set("", labelledPR(1, "feature/a", "orso"), labelledPR(2, "content/fix-typo"))
	if s, v := p.call("GET", "/api/changes?project=site", nil); s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch", "content/fix-typo"}) {
		t.Fatal(s, v)
	}
}

func (p *ghProject) pickUpFeatureX(t *testing.T) {
	pushTeammateBranch(t, p.tmp, p.remote, "feature/x", "feature.md")
	p.gh.set("", taskPR(7, "Feature X", "feature/x", "x"))
	if s, v := p.call("POST", featureSwitch, remoteBody); s != 200 {
		t.Fatal(s, v)
	}
}

func TestSwitchRemotePicksUpALabelledPROnAnyBranch(t *testing.T) {
	p := taskProject(t)
	pushTeammateBranch(t, p.tmp, p.remote, "feature/x", "feature.md")
	p.gh.set("", taskPR(7, "Feature X", "feature/x", "x"))
	if s, v := p.call("POST", featureSwitch, remoteBody); s != 200 || toJSON(v) != `{"branch":"feature/x","title":"Feature X"}` || current(t, p.dir) != "feature/x" {
		t.Fatal(s, v)
	}
	active := "/api/changes/active?project=site"
	if s, v := p.call("GET", active, nil); s != 200 || v["title"] != "Feature X" {
		t.Fatal(s, v)
	}
	p.gh.set("fail")
	if s, v := p.call("GET", active, nil); s != 200 || v["branch"] != "feature/x" {
		t.Fatal(s, v)
	}
	p.gh.set("", taskPR(7, "Feature X", "feature/x", "x"))
	_, v := p.call("GET", "/api/changes?project=site", nil)
	r := findRow(v, "feature/x")
	if _, has := r["remote"]; r == nil || has {
		t.Fatal(v)
	}
}

func TestSwitchRefusesAnUnmarkedBranchAndMain(t *testing.T) {
	p := taskProject(t)
	gitCLI(t, p.dir, "checkout", "-q", "-b", "fix/foo")
	edit(t, p.dir, "foo.md", "foo\n")
	gitCLI(t, p.dir, "checkout", "-q", "content/launch")
	p.gh.set("", taskPR(5, "Main", "main", "m"))
	if s, v := p.call("GET", "/api/changes?project=site", nil); s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch"}) {
		t.Fatal(s, v)
	}
	if s, v := p.call("POST", "/api/changes/fix%2Ffoo/switch", map[string]any{"project": "site"}); s != 400 {
		t.Fatal(s, v)
	}
	if s, v := p.call("POST", "/api/changes/main/switch", remoteBody); s != 400 {
		t.Fatal(s, v)
	}
	if current(t, p.dir) != "content/launch" || marked(p.dir, "fix/foo") || marked(p.dir, "main") {
		t.Fatal("moved or marked")
	}
}

func TestListUnmarksAPickedUpBranchWhosePRIsNoLongerATask(t *testing.T) {
	p := taskProject(t)
	p.pickUpFeatureX(t)
	list := "/api/changes?project=site"
	p.gh.set("fail")
	if _, v := p.call("GET", list, nil); !slices.Contains(rowBranches(v), "feature/x") || !marked(p.dir, "feature/x") {
		t.Fatal(v)
	}
	closed := taskPR(7, "Feature X", "feature/x", "x")
	closed.State = "closed"
	merged := closed
	merged.Merged = true
	for why, pr := range map[string]fakePR{"closed": closed, "merged": merged, "unlabelled": labelledPR(7, "feature/x")} {
		gitCLI(t, p.dir, "config", "branch.feature/x.orsoTask", "true")
		p.gh.set("", pr)
		if s, v := p.call("GET", list, nil); s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch"}) || marked(p.dir, "feature/x") {
			t.Fatal(why, s, v)
		}
		if s, _ := p.call("GET", "/api/changes/active?project=site", nil); s != 404 {
			t.Fatal(why, "still the active task")
		}
	}
}

func TestSwitchRemoteRefusesABranchWhosePRLacksTheProjectsLabels(t *testing.T) {
	p := taskProject(t)
	pushTeammateBranch(t, p.tmp, p.remote, "feature/z", "z.md")
	p.gh.set("", labelledPR(9, "feature/z", "wip"))
	if s, v := p.call("POST", "/api/changes/feature%2Fz/switch", remoteBody); s != 400 {
		t.Fatal(s, v)
	}
	if current(t, p.dir) != "content/launch" || refExists(p.dir, "refs/heads/feature/z") || refExists(p.dir, "refs/remotes/origin/feature/z") || marked(p.dir, "feature/z") {
		t.Fatal("touched")
	}
}

func TestShareNeverOpensAConflictToResolveOnAPickedUpBranch(t *testing.T) {
	p := taskProject(t)
	p.pickUpFeatureX(t)
	edit(t, p.dir, "feature.md", "mine\n")
	local := rev(t, p.dir, "feature/x")
	mate := filepath.Join(p.tmp, "mate-feature")
	gitCLI(t, p.tmp, "clone", "-q", "--branch", "feature/x", p.remote, mate)
	gitCLI(t, mate, "config", "user.name", "Bob")
	gitCLI(t, mate, "config", "user.email", "bob@example.com")
	edit(t, mate, "feature.md", "theirs\n")
	gitCLI(t, mate, "push", "-q", "origin", "HEAD:feature/x")
	if s, v := p.call("POST", "/api/changes/feature%2Fx/share", map[string]any{"project": "site"}); v["conflict"] != nil {
		t.Fatal(s, v)
	}
	if _, v := p.call("GET", "/api/changes/conflicts?project=site", nil); toJSON(v["sessions"]) != "[]" {
		t.Fatal(v)
	}
	if rev(t, p.dir, "feature/x") != local {
		t.Fatal("moved")
	}
}

func TestListOffersATaskPRWhoseLocalBranchIsNotATask(t *testing.T) {
	p := taskProject(t)
	gitCLI(t, p.dir, "checkout", "-q", "-b", "fix/foo")
	edit(t, p.dir, "foo.md", "foo\n")
	gitCLI(t, p.dir, "checkout", "-q", "content/launch")
	p.gh.set("", taskPR(8, "Fix foo", "fix/foo", "f"))
	list := "/api/changes?project=site"
	if s, v := p.call("GET", list, nil); s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch", "fix/foo"}) || row(v, 1)["remote"] != true {
		t.Fatal(s, v)
	}
	if s, v := p.call("POST", "/api/changes/fix%2Ffoo/switch", remoteBody); s != 200 || toJSON(v) != `{"branch":"fix/foo","title":"Fix foo"}` || current(t, p.dir) != "fix/foo" {
		t.Fatal(s, v)
	}
	_, v := p.call("GET", list, nil)
	got := rowBranches(v)
	slices.Sort(got)
	if !slices.Equal(got, []string{"content/launch", "fix/foo"}) {
		t.Fatal(v)
	}
	for _, c := range v["changes"].([]any) {
		if _, has := c.(map[string]any)["remote"]; has {
			t.Fatal(v)
		}
	}
}

func TestTwoListsAtOnceBothClearTheMarkers(t *testing.T) {
	p := taskProject(t)
	p.pickUpFeatureX(t)
	all := []string{"feature/x", "feature/p", "feature/q", "feature/r"}
	for n := 0; n < 5; n++ {
		for _, b := range all {
			if b != "feature/x" {
				gitCLI(t, p.dir, "branch", "-f", b, "feature/x")
			}
			gitCLI(t, p.dir, "config", "branch."+b+".orsoTask", "true")
		}
		p.gh.set("")
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i := range codes {
			wg.Add(1)
			go func() { defer wg.Done(); codes[i], _ = p.call("GET", "/api/changes?project=site", nil) }()
		}
		wg.Wait()
		if codes[0] != 200 || codes[1] != 200 {
			t.Fatal(n, codes)
		}
		for _, b := range all {
			if marked(p.dir, b) {
				t.Fatal(n, b, "still marked")
			}
		}
	}
}

func TestSharePushesAPickedUpBranchToItsExistingPR(t *testing.T) {
	p := taskProject(t)
	p.pickUpFeatureX(t)
	if s, v := p.call("POST", "/api/changes/feature%2Fx/share", map[string]any{"project": "site"}); s != 200 || v["prUrl"] != "https://github.com/acme/site/pull/7" {
		t.Fatal(s, v)
	}
	if rev(t, p.remote, "refs/heads/feature/x") != rev(t, p.dir, "feature/x") {
		t.Fatal("not pushed")
	}
}

func lockGitConfig(t *testing.T, dir string) string {
	lock := filepath.Join(dir, ".git/config.lock")
	write(t, lock, "")
	return lock
}

func TestListReturnsItsRowsWhenAMarkerCannotBeCleared(t *testing.T) {
	work, _ := workAndRemote(t, t.TempDir())
	gitCLI(t, work, "checkout", "-q", "-b", "feature/y")
	edit(t, work, "y.md", "y\n")
	gitCLI(t, work, "config", "branch.feature/y.orsoTask", "true")
	gitCLI(t, work, "branch", "feature/done", "main")
	gitCLI(t, work, "config", "branch.feature/done.orsoTask", "true")
	lock := lockGitConfig(t, work)
	if got := listed(t, work); !slices.Equal(got, []string{"feature/y"}) || !marked(work, "feature/done") {
		t.Fatal(got)
	}
	os.Remove(lock)
	must(List(work))
	if marked(work, "feature/done") {
		t.Fatal("still marked")
	}
}

func TestListRouteReturnsItsRowsWhenAMarkerCannotBeCleared(t *testing.T) {
	p := taskProject(t)
	p.pickUpFeatureX(t)
	closed := taskPR(7, "Feature X", "feature/x", "x")
	closed.State = "closed"
	p.gh.set("", closed, taskPR(8, "Fix typo", "content/fix-typo", "t"))
	lock := lockGitConfig(t, p.dir)
	s, v := p.call("GET", "/api/changes?project=site", nil)
	os.Remove(lock)
	if s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch", "content/fix-typo"}) {
		t.Fatal(s, v)
	}
}

func TestMainInAnyLetterCaseIsNeverATask(t *testing.T) {
	work, _ := workAndRemote(t, t.TempDir())
	gitCLI(t, work, "config", "branch.Main.orsoTask", "true")
	if IsTaskBranch(work, "Main") || IsTaskBranch(work, "MAIN") {
		t.Fatal("Main is a task")
	}
	if _, err := PickUp(work, "Main", nil); code(err) != "BADREQ" {
		t.Fatal(err)
	}
	p := taskProject(t)
	p.gh.set("", taskPR(5, "Main", "Main", "m"), taskPR(6, "MAIN", "MAIN", "n"))
	if s, v := p.call("GET", "/api/changes?project=site", nil); s != 200 || !slices.Equal(rowBranches(v), []string{"content/launch"}) {
		t.Fatal(s, v)
	}
	if s, v := p.call("POST", "/api/changes/Main/switch", remoteBody); s != 400 || current(t, p.dir) != "content/launch" || marked(p.dir, "Main") {
		t.Fatal(s, v)
	}
}
