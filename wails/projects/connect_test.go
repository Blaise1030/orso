package projects

import (
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform/gittest"
)

// Connect to GitHub (docs/specs/2026-12-19-github-connect.md): POST /api/projects/{id}/github.

type connectApp struct {
	testApp
	gh     *fakeGitHub
	remote string // the stand-in for GitHub: <remote>/<owner>/<name>.git
}

// connectSetup is the router with a template project "site" and a file:// GitHub at remote.
func connectSetup(t *testing.T) (connectApp, string) {
	t.Helper()
	remote := t.TempDir()
	gitURL := "file://" + remote
	reg := Open(t.TempDir(), Options{Assets: testAssets(t), Settings: fakeSettings{},
		TemplateRepo: TemplateRepo(gittest.SeedTemplates(t, t.TempDir())), GitURL: gitURL})
	gh := &fakeGitHub{identity: OrsoIdentity(), gitURL: gitURL, noPush: map[string]bool{}}
	mux := http.NewServeMux()
	Register(mux, reg, gh, fakeRuntime{reg})
	a := connectApp{testApp{reg, mux}, gh, remote}
	id := a.create(t, "Site")["id"].(string)
	return a, filepath.Join(reg.dir, id)
}

// bare makes an empty bare repo for owner/name, as GitHub's create does: its HEAD names main,
// GitHub's default branch, whatever git's own default is.
func (a connectApp) bare(t *testing.T, repo string) string {
	t.Helper()
	dir := filepath.Join(a.remote, repo+".git")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, dir, "init", "-q", "--bare", "--initial-branch=main")
	return dir
}

func (a connectApp) connect(repo string) (int, map[string]any) {
	return a.call("POST", "/api/projects/site/github", map[string]any{"repo": repo})
}

func reason(body map[string]any) any {
	if e, ok := body["error"].(map[string]any); ok {
		return e["reason"]
	}
	return nil
}

func errMessage(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	m, _ := e["message"].(string)
	return m
}

func originURL(t *testing.T, dir string) string {
	t.Helper()
	out, _ := exec.Command("git", "-C", dir, "config", "--get", "remote.origin.url").Output()
	return strings.TrimSpace(string(out))
}

// F1.4, F2.2, F3.4: an empty repo gets origin, the local main pushed with -u, and origin/HEAD set to it.
func TestConnectToAnEmptyRepoAddsOriginAndUploadsMain(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")

	status, body := a.connect("ada/site")
	if status != http.StatusOK || body["uploaded"] != true {
		t.Fatal(status, body)
	}
	if project, _ := body["project"].(map[string]any); project["repo"] != "ada/site" || project["id"] != "site" {
		t.Fatal("project", body)
	}
	if got := originURL(t, dir); got != "file://"+a.remote+"/ada/site.git" {
		t.Fatal("origin", got)
	}
	if local, remote := gitCLI(t, dir, "rev-parse", "main"), gitCLI(t, bare, "rev-parse", "main"); local != remote {
		t.Fatalf("remote main %s, local main %s", remote, local)
	}
	if got := gitCLI(t, dir, "rev-parse", "--abbrev-ref", "main@{upstream}"); got != "origin/main" {
		t.Fatal("upstream", got)
	}
	if got := gitCLI(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD"); got != "refs/remotes/origin/main" {
		t.Fatal("origin/HEAD", got)
	}
	// The card reads the repo from origin.
	if got := a.list(t)[0].(map[string]any)["repo"]; got != "ada/site" {
		t.Fatal("list", got)
	}
}

// F2.5: a repo the writer can't push to is refused before origin is touched.
func TestConnectRefusesARepoWithoutPushAccess(t *testing.T) {
	a, dir := connectSetup(t)
	a.bare(t, "acme/site")
	a.gh.noPush["acme/site"] = true

	status, body := a.connect("acme/site")
	if status != http.StatusForbidden || reason(body) != "no_push_access" {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != "" {
		t.Fatal("origin added", got)
	}
}

// F2.6: an origin pointing anywhere else is kept as it is; the same repo as origin passes.
func TestConnectRefusesAProjectWithAnotherOrigin(t *testing.T) {
	a, dir := connectSetup(t)
	a.bare(t, "ada/site")
	gitlab := "https://gitlab.com/ada/site.git"
	gitCLI(t, dir, "remote", "add", "origin", gitlab)

	status, body := a.connect("ada/site")
	if status != http.StatusConflict || reason(body) != "has_origin" {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != gitlab {
		t.Fatal("origin changed", got)
	}

	gitCLI(t, dir, "remote", "set-url", "origin", "file://"+a.remote+"/ada/site.git")
	if status, body := a.connect("ada/site"); status != http.StatusOK || body["uploaded"] != true {
		t.Fatal("same repo as origin", status, body)
	}
}

// F2.4: a repo whose history doesn't share a commit with the site (here only a README) is
// refused, nothing is pushed and the origin connect added is removed with its fetched refs.
func TestConnectRefusesANonEmptyRepoAndRemovesTheOriginItAdded(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/other")
	seed := t.TempDir()
	gitCLI(t, seed, "init", "-q", "-b", "main")
	gitCLI(t, seed, "-c", "user.name=G", "-c", "user.email=g@example.com", "commit", "-q", "--allow-empty", "-m", "README")
	gitCLI(t, seed, "push", "-q", bare, "main")
	before := gitCLI(t, bare, "rev-parse", "main")

	status, body := a.connect("ada/other")
	if status != http.StatusConflict || reason(body) != "unrelated_history" {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != "" {
		t.Fatal("origin kept", got)
	}
	if refs := gitCLI(t, dir, "for-each-ref", "refs/remotes/origin"); refs != "" {
		t.Fatal("fetched refs kept", refs)
	}
	if got := gitCLI(t, bare, "rev-parse", "main"); got != before {
		t.Fatal("remote changed", got)
	}
}

// GitHub names ignore case: an origin naming the same repo in other case is the same repo.
func TestConnectTakesAnOriginThatDiffersOnlyInCase(t *testing.T) {
	a, dir := connectSetup(t)
	a.bare(t, "Ada/Site")
	gitCLI(t, dir, "remote", "add", "origin", "file://"+a.remote+"/Ada/Site.git")
	if status, body := a.connect("ada/site"); status != http.StatusOK || body["uploaded"] != true {
		t.Fatal(status, body)
	}
}

// F3.2: a site with no local main can't be uploaded: push_failed, and origin is kept, so
// connecting again retries the upload.
func TestConnectKeepsOriginWhenTheUploadFails(t *testing.T) {
	a, dir := connectSetup(t)
	a.bare(t, "ada/site")
	gitCLI(t, dir, "branch", "-m", "main", "trunk")

	if status, body := a.connect("ada/site"); status != http.StatusInternalServerError || errCode(body) != "GIT_ERR" || reason(body) != "push_failed" {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != "file://"+a.remote+"/ada/site.git" {
		t.Fatal("origin", got)
	}
}

// F3.2: GitHub refusing the push (here: a remote that can't store objects) is push_failed, and
// origin is kept.
func TestConnectKeepsOriginWhenGitHubRejectsThePush(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")
	readOnly(t, filepath.Join(bare, "objects"))

	if status, body := a.connect("ada/site"); status != http.StatusInternalServerError || errCode(body) != "GIT_ERR" || reason(body) != "push_failed" {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != "file://"+a.remote+"/ada/site.git" {
		t.Fatal("origin", got)
	}
	if refs := gitCLI(t, bare, "for-each-ref"); refs != "" {
		t.Fatal("pushed", refs)
	}
}

// Create-repo spec F4.2: GitHub refusing the site's workflow file has its own reason and plain words;
// origin is kept, so connecting again once the writer approved uploads the site.
func TestConnectSaysWhenGitHubRefusesTheWorkflowFile(t *testing.T) {
	long := strings.Repeat("long-name-", 40)
	for name, stderr := range map[string]string{
		"as GitHub words it": gittest.Refused("main -> main", gittest.WorkflowRefusal),
		// The end of git's output, which errors carry, starts after GitHub's sentence does.
		"a long file name": gittest.Refused("main -> main", strings.Replace(gittest.WorkflowRefusal, "deploy", long, 1)),
		"a git in another language": strings.Replace(gittest.Refused("main -> main", gittest.WorkflowRefusal),
			"[remote rejected]", "[vom Remote-Repository zurückgewiesen]", 1),
	} {
		t.Run(name, func(t *testing.T) {
			a, dir := connectSetup(t)
			bare := a.bare(t, "ada/site")
			allow := gittest.RefusePush(t, stderr)

			status, body := a.connect("ada/site")
			if status != http.StatusInternalServerError || errCode(body) != "GIT_ERR" || reason(body) != "workflow_not_allowed" {
				t.Fatal(status, body)
			}
			if got := errMessage(body); got != "orso needs your permission to upload this site's deploy workflow." {
				t.Fatal("message", got)
			}
			if got := originURL(t, dir); got != "file://"+a.remote+"/ada/site.git" {
				t.Fatal("origin", got)
			}

			allow()
			if status, body := a.connect("ada/site"); status != http.StatusOK || body["uploaded"] != true {
				t.Fatal("after approving", status, body)
			}
			if local, remote := gitCLI(t, dir, "rev-parse", "main"), gitCLI(t, bare, "rev-parse", "main"); local != remote {
				t.Fatalf("remote main %s, local main %s", remote, local)
			}
		})
	}
}

// Create-repo spec F4.2: every other refusal stays push_failed, with what git or GitHub said.
func TestConnectKeepsOtherRefusalsAsPushFailed(t *testing.T) {
	for name, c := range map[string]struct{ stderr, says string }{
		"the app isn't installed": {"remote: Write access to repository not granted.\n" +
			"fatal: unable to access 'https://github.com/ada/site.git/': The requested URL returned error: 403\n", "Write access to repository not granted"},
		// gh or an OAuth App: approving orso's app wouldn't help, so GitHub's own message shows.
		"an OAuth sign-in without the workflow scope": {gittest.Refused("main -> main", gittest.OAuthWorkflowRefusal), gittest.OAuthWorkflowRefusal},
		"another rule": {gittest.Refused("main -> main", "push declined due to repository rule violations"), "repository rule violations"},
		// A file named like the refusal, listed by another one.
		"the words in a file name": {"remote: error: File " + gittest.WorkflowRefusal + " is 120.00 MB\n" +
			gittest.Refused("main -> main", "pre-receive hook declined"), "pre-receive hook declined"},
		"the words inside another reason": {gittest.Refused("main -> main", "file ("+gittest.WorkflowRefusal+") is too large"), "is too large"},
	} {
		t.Run(name, func(t *testing.T) {
			a, dir := connectSetup(t)
			a.bare(t, "ada/site")
			gittest.RefusePush(t, c.stderr)

			status, body := a.connect("ada/site")
			if status != http.StatusInternalServerError || errCode(body) != "GIT_ERR" || reason(body) != "push_failed" ||
				!strings.Contains(errMessage(body), c.says) {
				t.Fatal(status, body)
			}
			if got := originURL(t, dir); got != "file://"+a.remote+"/ada/site.git" {
				t.Fatal("origin", got)
			}
		})
	}
}

// F3.3: connecting a repo that is already linked and uploaded succeeds again and uploads nothing.
func TestConnectAgainAfterAnUploadLinksWithoutUploading(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")
	if status, body := a.connect("ada/site"); status != http.StatusOK || body["uploaded"] != true {
		t.Fatal(status, body)
	}
	before := gitCLI(t, bare, "for-each-ref")

	if status, body := a.connect("ada/site"); status != http.StatusOK || body["uploaded"] != false {
		t.Fatal(status, body)
	}
	if after := gitCLI(t, bare, "for-each-ref"); after != before {
		t.Fatalf("remote changed: %s → %s", before, after)
	}
	if got := originURL(t, dir); got != "file://"+a.remote+"/ada/site.git" {
		t.Fatal("origin", got)
	}
}

// readOnly makes dir and the folders in it read-only until the test ends, so git can't write there
// (unless the tests run as root, which ignores the mode).
func readOnly(t *testing.T, dir string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root ignores folder modes")
	}
	var dirs []string
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return err
	})
	for _, d := range dirs {
		if err := os.Chmod(d, 0o555); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, d := range dirs {
			_ = os.Chmod(d, 0o755)
		}
	})
}

// F3.4: picking the same repo again after a failed upload links and uploads it.
func TestConnectAgainAfterAFailedUploadUploads(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")
	gitCLI(t, dir, "branch", "-m", "main", "trunk")
	if status, body := a.connect("ada/site"); status != http.StatusInternalServerError {
		t.Fatal(status, body)
	}
	gitCLI(t, dir, "branch", "-m", "trunk", "main")

	if status, body := a.connect("ada/site"); status != http.StatusOK || body["uploaded"] != true {
		t.Fatal(status, body)
	}
	if local, remote := gitCLI(t, dir, "rev-parse", "main"), gitCLI(t, bare, "rev-parse", "main"); local != remote {
		t.Fatalf("remote main %s, local main %s", remote, local)
	}
}

// A project whose .git is gone must not borrow a repo around it: nothing is added or pushed there.
func TestConnectRefusesAProjectWithoutItsOwnRepo(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")
	// An empty .git folder isn't a repo: git skips it and looks further up.
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	outer := a.reg.dir
	gitCLI(t, outer, "init", "-q", "-b", "main")
	gitCLI(t, outer, "-c", "user.name=G", "-c", "user.email=g@example.com", "commit", "-q", "--allow-empty", "-m", "outer")

	if status, body := a.connect("ada/site"); status != http.StatusBadRequest {
		t.Fatal(status, body)
	}
	if got := originURL(t, outer); got != "" {
		t.Fatal("origin added to the outer repo", got)
	}
	if refs := gitCLI(t, bare, "for-each-ref"); refs != "" {
		t.Fatal("pushed", refs)
	}
}

func TestConnectNeedsARepo(t *testing.T) {
	a, _ := connectSetup(t)
	if status, body := a.call("POST", "/api/projects/site/github", map[string]any{}); status != http.StatusBadRequest {
		t.Fatal(status, body)
	}
	if status, body := a.call("POST", "/api/projects/nope/github", map[string]any{"repo": "ada/site"}); status != http.StatusNotFound {
		t.Fatal(status, body)
	}
}

// commitOn adds an empty commit to branch of the bare repo, as someone pushing to GitHub would.
func commitOn(t *testing.T, bare, branch, from, msg string) {
	t.Helper()
	work := t.TempDir()
	gitCLI(t, work, "clone", "-q", "--branch", from, bare, ".")
	gitCLI(t, work, "checkout", "-q", "-B", branch)
	gitCLI(t, work, "-c", "user.name=G", "-c", "user.email=g@example.com", "commit", "-q", "--allow-empty", "-m", msg)
	gitCLI(t, work, "push", "-q", "origin", branch)
}

// F2.3: a repo whose default branch (here master) contains the site's main is linked as it is:
// origin/HEAD names master, so master becomes the live branch, and nothing is pushed.
func TestConnectLinksARepoThatContainsTheSiteWithoutPushing(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")
	gitCLI(t, dir, "push", "-q", bare, "main:master")
	gitCLI(t, bare, "symbolic-ref", "HEAD", "refs/heads/master")
	commitOn(t, bare, "master", "master", "teammate")
	before := gitCLI(t, bare, "for-each-ref")

	status, body := a.connect("ada/site")
	if status != http.StatusOK || body["uploaded"] != false {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != "file://"+a.remote+"/ada/site.git" {
		t.Fatal("origin", got)
	}
	if got := gitCLI(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD"); got != "refs/remotes/origin/master" {
		t.Fatal("origin/HEAD", got)
	}
	if after := gitCLI(t, bare, "for-each-ref"); after != before {
		t.Fatalf("remote changed:\n%s\nwas\n%s", after, before)
	}
}

// F2.3: a repo whose main shares a commit with the site's main, each with work of its own since,
// is linked without pushing or overwriting either side.
func TestConnectLinksARepoWithACommonCommitWithoutPushing(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")
	gitCLI(t, dir, "push", "-q", bare, "main")
	commitOn(t, bare, "main", "main", "theirs")
	gitCLI(t, dir, "-c", "user.name=G", "-c", "user.email=g@example.com", "commit", "-q", "--allow-empty", "-m", "ours")
	local, before := gitCLI(t, dir, "rev-parse", "main"), gitCLI(t, bare, "rev-parse", "main")

	status, body := a.connect("ada/site")
	if status != http.StatusOK || body["uploaded"] != false {
		t.Fatal(status, body)
	}
	if got := gitCLI(t, dir, "symbolic-ref", "refs/remotes/origin/HEAD"); got != "refs/remotes/origin/main" {
		t.Fatal("origin/HEAD", got)
	}
	if got := gitCLI(t, bare, "rev-parse", "main"); got != before {
		t.Fatal("remote main moved", got)
	}
	if got := gitCLI(t, dir, "rev-parse", "main"); got != local {
		t.Fatal("local main moved", got)
	}
	if got := a.list(t)[0].(map[string]any)["repo"]; got != "ada/site" {
		t.Fatal("list", got)
	}
}

// F2.3: a repo behind the site's main (a push would succeed) is linked without pushing.
func TestConnectLinksARepoBehindTheSiteWithoutPushing(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")
	gitCLI(t, dir, "push", "-q", bare, "main")
	gitCLI(t, dir, "-c", "user.name=G", "-c", "user.email=g@example.com", "commit", "-q", "--allow-empty", "-m", "ours")
	before := gitCLI(t, bare, "rev-parse", "main")

	status, body := a.connect("ada/site")
	if status != http.StatusOK || body["uploaded"] != false {
		t.Fatal(status, body)
	}
	if got := gitCLI(t, bare, "rev-parse", "main"); got != before {
		t.Fatal("pushed", got)
	}
}

// F2.4: an origin that already named the unrelated repo is left as it was.
func TestConnectRefusingAnUnrelatedRepoKeepsAnOriginThatWasThere(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/other")
	seed := t.TempDir()
	gitCLI(t, seed, "init", "-q", "-b", "main")
	gitCLI(t, seed, "-c", "user.name=G", "-c", "user.email=g@example.com", "commit", "-q", "--allow-empty", "-m", "README")
	gitCLI(t, seed, "push", "-q", bare, "main")
	url := "file://" + a.remote + "/ada/other.git"
	gitCLI(t, dir, "remote", "add", "origin", url)

	if status, body := a.connect("ada/other"); status != http.StatusConflict || reason(body) != "unrelated_history" {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != url {
		t.Fatal("origin", got)
	}
	// Its unrelated branches aren't left behind as if the site had been uploaded there.
	if refs := gitCLI(t, dir, "for-each-ref", "refs/remotes/origin"); refs != "" {
		t.Fatal("fetched refs kept", refs)
	}
}

// F2.4: a tag named main on GitHub doesn't stand in for the site's main in the history check.
func TestConnectRefusesAnUnrelatedRepoWithATagNamedMain(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/other")
	seed := t.TempDir()
	gitCLI(t, seed, "init", "-q", "-b", "trunk")
	gitCLI(t, seed, "-c", "user.name=G", "-c", "user.email=g@example.com", "commit", "-q", "--allow-empty", "-m", "README")
	gitCLI(t, seed, "update-ref", "refs/tags/main", "HEAD")
	gitCLI(t, seed, "push", "-q", bare, "trunk", "refs/tags/main")
	gitCLI(t, bare, "symbolic-ref", "HEAD", "refs/heads/trunk")

	if status, body := a.connect("ada/other"); status != http.StatusConflict || reason(body) != "unrelated_history" {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != "" {
		t.Fatal("origin kept", got)
	}
	if tags := gitCLI(t, dir, "tag", "--list"); tags != "" {
		t.Fatal("GitHub's tags kept", tags)
	}
}

// A site with no local main can't be checked against GitHub's history: it says so, rather than
// calling the repo unrelated.
func TestConnectSaysWhenTheSiteHasNoMain(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")
	gitCLI(t, dir, "push", "-q", bare, "main")
	gitCLI(t, dir, "branch", "-m", "main", "trunk")

	status, body := a.connect("ada/site")
	if status != http.StatusBadRequest || reason(body) == "unrelated_history" {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != "" {
		t.Fatal("origin kept", got)
	}
}

// A repo emptied since an earlier fetch counts as empty: stale tracking refs are pruned.
func TestConnectTreatsARepoEmptiedSinceTheLastFetchAsEmpty(t *testing.T) {
	a, dir := connectSetup(t)
	bare := a.bare(t, "ada/site")
	gitCLI(t, dir, "push", "-q", bare, "main:stale")
	gitCLI(t, dir, "remote", "add", "origin", "file://"+a.remote+"/ada/site.git")
	gitCLI(t, dir, "fetch", "-q", "origin")
	gitCLI(t, bare, "update-ref", "-d", "refs/heads/stale")

	if status, body := a.connect("ada/site"); status != http.StatusOK || body["uploaded"] != true {
		t.Fatal(status, body)
	}
}

// A fetch that fails (here: no such repo) takes back the origin it added, so another repo can
// still be picked.
func TestConnectRemovesTheOriginItAddedWhenTheFetchFails(t *testing.T) {
	a, dir := connectSetup(t)

	if status, body := a.connect("ada/missing"); status < 400 {
		t.Fatal(status, body)
	}
	if got := originURL(t, dir); got != "" {
		t.Fatal("origin kept", got)
	}
}
