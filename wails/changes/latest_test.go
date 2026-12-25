package changes

// Port of tests/changes/get_latest.rs.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// latestClone: tmp/work cloned from tmp/remote.git (seeded with README.md by Grace), authored
// as the writer.
func latestClone(t *testing.T, tmp string) string {
	src := filepath.Join(tmp, "src")
	os.MkdirAll(src, 0o755)
	gitCLI(t, src, "init", "-q", "-b", "main")
	gitCLI(t, src, "config", "user.name", "Grace")
	gitCLI(t, src, "config", "user.email", "grace@example.com")
	commitFile(t, src, "README.md", "hello\n", "init")
	gitCLI(t, tmp, "clone", "-q", "--bare", src, "remote.git")
	gitCLI(t, tmp, "clone", "-q", "remote.git", "work")
	work := filepath.Join(tmp, "work")
	gitCLI(t, work, "config", "user.name", "Ada Writer")
	gitCLI(t, work, "config", "user.email", "ada@example.com")
	return work
}

// pushToRemoteMain: another person lands name on the remote main; the new remote tip.
func pushToRemoteMain(t *testing.T, tmp, name, content string) string {
	push := pusher(t, tmp)
	gitCLI(t, push, "pull", "-q", "--ff-only", "origin", "main")
	commitFile(t, push, name, content, "add "+name)
	gitCLI(t, push, "push", "-q", "origin", "main")
	return rev(t, filepath.Join(tmp, "remote.git"), "refs/heads/main")
}

func pusher(t *testing.T, tmp string) string {
	push := filepath.Join(tmp, "push")
	if !exists(push) {
		gitCLI(t, tmp, "clone", "-q", "remote.git", "push")
		gitCLI(t, push, "config", "user.name", "Grace")
		gitCLI(t, push, "config", "user.email", "grace@example.com")
	}
	return push
}

// changeWithEdit starts a change and commits name on it.
func changeWithEdit(t *testing.T, work, title, name, content string) string {
	c := must(Create(work, title))
	commitFile(t, work, name, content, "edit "+name)
	return c.Branch
}

func branchesOf(list []Change) []string {
	out := []string{}
	for _, c := range list {
		out = append(out, c.Branch)
	}
	return out
}

func porcelain(t *testing.T, dir string) string {
	return gitCLI(t, dir, "status", "--porcelain", "--untracked-files=no")
}

func TestGetLatestFastForwardsMain(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	u := must(GetLatest(work, nil))
	if !u.MainUpdated || len(u.Updated) != 0 || len(u.Conflicts) != 0 || rev(t, work, "main") != remote ||
		current(t, work) != "main" || !exists(filepath.Join(work, "news.md")) {
		t.Fatal(u)
	}
}

func TestGetLatestLeavingCheckoutSkipsTheActiveChangeAndToleratesDirtyTree(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	first := changeWithEdit(t, work, "First", "first.md", "one\n")
	active := changeWithEdit(t, work, "Second", "second.md", "two\n")
	before := rev(t, work, active)
	write(t, filepath.Join(work, "second.md"), "agent mid-edit\n")
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	u := must(GetLatestLeavingCheckout(work, nil))
	if !u.MainUpdated || !slices.Equal(branchesOf(u.Updated), []string{first}) || u.Skipped == nil || u.Skipped.Branch != active {
		t.Fatal(u)
	}
	if rev(t, work, "main") != remote || !isAncestorCLI(work, remote, first) || rev(t, work, active) != before ||
		exists(filepath.Join(work, "news.md")) || read(t, filepath.Join(work, "second.md")) != "agent mid-edit\n" {
		t.Fatal("checkout touched")
	}
}

func TestGetLatestMergesMainIntoEachChangeAsTheUser(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	first := changeWithEdit(t, work, "First", "first.md", "one\n")
	second := changeWithEdit(t, work, "Second", "second.md", "two\n")
	befores := map[string]string{first: rev(t, work, first), second: rev(t, work, second)}
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	u := must(GetLatest(work, nil))
	updated := branchesOf(u.Updated)
	slices.Sort(updated)
	if !u.MainUpdated || !slices.Equal(updated, []string{first, second}) || len(u.Conflicts) != 0 || rev(t, work, "main") != remote {
		t.Fatal(u)
	}
	for branch, before := range befores {
		parents := strings.Split(gitCLI(t, work, "rev-list", "--parents", "-n", "1", branch), " ")
		if len(parents) != 3 || parents[1] != before || parents[2] != remote {
			t.Fatal(branch, parents)
		}
		if got := gitCLI(t, work, "log", "-1", "--format=%an <%ae>|%cn <%ce>", branch); got != "Ada Writer <ada@example.com>|Ada Writer <ada@example.com>" {
			t.Fatal(got)
		}
		if gitCLI(t, work, "show", branch+":news.md") != "fresh" {
			t.Fatal(branch)
		}
	}
	if gitCLI(t, work, "show", first+":first.md") != "one" || current(t, work) != second ||
		!exists(filepath.Join(work, "news.md")) || !exists(filepath.Join(work, "second.md")) || porcelain(t, work) != "" {
		t.Fatal("checkout")
	}
}

func TestGetLatestAlreadyUpToDateIsANoOp(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	branch := changeWithEdit(t, work, "First", "first.md", "one\n")
	mainBefore, tipBefore := rev(t, work, "main"), rev(t, work, branch)
	u := must(GetLatest(work, nil))
	if u.MainUpdated || len(u.Updated) != 0 || len(u.Conflicts) != 0 || rev(t, work, "main") != mainBefore || rev(t, work, branch) != tipBefore {
		t.Fatal(u)
	}
	pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	must(GetLatest(work, nil))
	tip := rev(t, work, branch)
	again := must(GetLatest(work, nil))
	if again.MainUpdated || len(again.Updated) != 0 || rev(t, work, branch) != tip {
		t.Fatal(again)
	}
}

func TestGetLatestRefusesUncommittedChanges(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	branch := changeWithEdit(t, work, "First", "first.md", "one\n")
	mainBefore, tipBefore := rev(t, work, "main"), rev(t, work, branch)
	pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	write(t, filepath.Join(work, "first.md"), "unsaved\n")
	_, err := GetLatest(work, nil)
	if code(err) != "CONFLICT" || !strings.Contains(strings.ToLower(err.Error()), "save or discard") {
		t.Fatal(err)
	}
	if rev(t, work, "main") != mainBefore || rev(t, work, branch) != tipBefore || read(t, filepath.Join(work, "first.md")) != "unsaved\n" {
		t.Fatal("moved")
	}
}

func TestGetLatestConflictingChangesAreReportedAndLeftUntouched(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	clash := changeWithEdit(t, work, "Clash", "README.md", "mine\n")
	clean := changeWithEdit(t, work, "Clean", "clean.md", "ok\n")
	clashBefore := rev(t, work, clash)
	remote := pushToRemoteMain(t, tmp, "README.md", "theirs\n")
	u := must(GetLatest(work, nil))
	if !u.MainUpdated || !slices.Equal(branchesOf(u.Updated), []string{clean}) || !slices.Equal(branchesOf(u.Conflicts), []string{clash}) ||
		u.Conflicts[0].Title != "Clash" || u.Updated[0].Title != "Clean" {
		t.Fatal(u)
	}
	if rev(t, work, clash) != clashBefore || !isAncestorCLI(work, remote, clean) || current(t, work) != clean || porcelain(t, work) != "" {
		t.Fatal("state")
	}
}

func localWriterRepo(t *testing.T) string {
	work := filepath.Join(t.TempDir(), "local")
	os.MkdirAll(work, 0o755)
	gitCLI(t, work, "init", "-q", "-b", "main")
	gitCLI(t, work, "config", "user.name", "Ada Writer")
	gitCLI(t, work, "config", "user.email", "ada@example.com")
	commitFile(t, work, "README.md", "hello\n", "init")
	return work
}

func TestGetLatestLocalOnlyProjectMergesLocalMain(t *testing.T) {
	work := localWriterRepo(t)
	branch := changeWithEdit(t, work, "First", "first.md", "one\n")
	gitCLI(t, work, "checkout", "-q", "main")
	commitFile(t, work, "news.md", "fresh\n", "news")
	gitCLI(t, work, "checkout", "-q", branch)
	u := must(GetLatest(work, nil))
	if u.MainUpdated || !slices.Equal(branchesOf(u.Updated), []string{branch}) || !exists(filepath.Join(work, "news.md")) {
		t.Fatal(u)
	}
}

func TestHTTPUpdateRoute(t *testing.T) {
	dir := localWriterRepo(t)
	branch := changeWithEdit(t, dir, "First", "first.md", "one\n")
	gitCLI(t, dir, "checkout", "-q", "main")
	commitFile(t, dir, "news.md", "fresh\n", "news")
	gitCLI(t, dir, "checkout", "-q", branch)
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
	s, v := a.call("POST", "/api/changes/update", map[string]any{"project": "site"})
	if s != 200 || v["mainUpdated"] != false || toJSON(v["updated"]) != `[{"branch":"`+branch+`","title":"First"}]` || toJSON(v["conflicts"]) != "[]" {
		t.Fatal(s, v)
	}
	// Leftover edits are checkpointed onto the change first.
	write(t, filepath.Join(dir, "first.md"), "unsaved\n")
	if s, v := a.call("POST", "/api/changes/update", map[string]any{"project": "site"}); s != 200 {
		t.Fatal(s, v)
	}
	if got := gitCLI(t, dir, "log", "-1", "--format=%s"); got != "checkpoint: Saved edits" {
		t.Fatal(got)
	}
	if s, _ := a.call("POST", "/api/changes/update", map[string]any{}); s != 400 {
		t.Fatal(s)
	}
}

func TestGetLatestFetchUsesTheAuthEnv(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	// origin only resolves through config supplied in the env (stands in for GitHub auth).
	fake := "file:///nonexistent/acme/site.git"
	gitCLI(t, work, "remote", "set-url", "origin", fake)
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	env := []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=url." + filepath.Join(tmp, "remote.git") + ".insteadOf", "GIT_CONFIG_VALUE_0=" + fake}
	if _, err := GetLatest(work, nil); err == nil {
		t.Fatal("fetched without auth")
	}
	u := must(GetLatest(work, env))
	if !u.MainUpdated || rev(t, work, "main") != remote {
		t.Fatal(u)
	}
}

func TestGetLatestFailureWhileApplyingLeavesEveryRefUntouched(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	first := changeWithEdit(t, work, "First", "first.md", "one\n")
	second := changeWithEdit(t, work, "Second", "second.md", "two\n")
	mainBefore, firstBefore, secondBefore := rev(t, work, "main"), rev(t, work, first), rev(t, work, second)
	pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	lock := filepath.Join(work, ".git/refs/heads/content/first.lock")
	write(t, lock, "")
	if _, err := GetLatest(work, nil); err == nil {
		t.Fatal("expected failure")
	}
	if rev(t, work, "main") != mainBefore || rev(t, work, first) != firstBefore || rev(t, work, second) != secondBefore || exists(filepath.Join(work, "news.md")) {
		t.Fatal("moved")
	}
	os.Remove(lock)
	u := must(GetLatest(work, nil))
	if !u.MainUpdated || len(u.Updated) != 2 {
		t.Fatal(u)
	}
}

func TestGetLatestRefusesWhenAnUntrackedFileIsInTheWay(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	other := changeWithEdit(t, work, "Other", "other.md", "o\n")
	active := changeWithEdit(t, work, "Active", "active.md", "a\n")
	mainBefore, otherBefore, activeBefore := rev(t, work, "main"), rev(t, work, other), rev(t, work, active)
	pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	write(t, filepath.Join(work, "news.md"), "my local draft\n")
	_, err := GetLatest(work, nil)
	if code(err) != "CONFLICT" || !strings.Contains(err.Error(), "news.md") {
		t.Fatal(err)
	}
	if rev(t, work, "main") != mainBefore || rev(t, work, other) != otherBefore || rev(t, work, active) != activeBefore ||
		read(t, filepath.Join(work, "news.md")) != "my local draft\n" {
		t.Fatal("moved")
	}
}

func TestGetLatestDivergedMainIsKeptAndChangesGetGithubMain(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	commitFile(t, work, "local-only.md", "x\n", "local commit on main")
	mainBefore := rev(t, work, "main")
	branch := changeWithEdit(t, work, "First", "first.md", "one\n")
	remote := pushToRemoteMain(t, tmp, "news.md", "fresh\n")
	u := must(GetLatest(work, nil))
	if !u.MainDiverged || u.MainUpdated || rev(t, work, "main") != mainBefore || !slices.Equal(branchesOf(u.Updated), []string{branch}) || !isAncestorCLI(work, remote, branch) {
		t.Fatal(u)
	}
}

// squashOnRemote: what a squash Publish does on GitHub.
func squashOnRemote(t *testing.T, tmp, branch string) string {
	push := pusher(t, tmp)
	gitCLI(t, push, "fetch", "-q", "origin")
	gitCLI(t, push, "checkout", "-q", "main")
	gitCLI(t, push, "merge", "-q", "--ff-only", "origin/main")
	gitCLI(t, push, "merge", "-q", "--squash", "origin/"+branch)
	gitCLI(t, push, "commit", "-q", "-m", branch+" (#1)")
	gitCLI(t, push, "push", "-q", "origin", "main")
	return rev(t, filepath.Join(tmp, "remote.git"), "refs/heads/main")
}

func TestGetLatestBringsSquashMergedWorkIntoTheOtherChanges(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	published := changeWithEdit(t, work, "Published", "published.md", "one\n")
	commitFile(t, work, "published.md", "one, edited\n", "checkpoint: edit")
	must(0, Push(work, published, published, nil))
	open := changeWithEdit(t, work, "Open", "open.md", "two\n")
	openBefore := rev(t, work, open)
	remote := squashOnRemote(t, tmp, published)
	u := must(GetLatest(work, nil))
	if !u.MainUpdated || len(u.Conflicts) != 0 || rev(t, work, "main") != remote || isAncestorCLI(work, published, "main") {
		t.Fatal(u)
	}
	if !slices.Contains(branchesOf(u.Updated), open) || !isAncestorCLI(work, openBefore, open) || !isAncestorCLI(work, remote, open) ||
		gitCLI(t, work, "show", open+":published.md") != "one, edited" {
		t.Fatal("open change")
	}
	if !isAncestorCLI(work, remote, published) || gitCLI(t, work, "diff", "--stat", published, "main") != "" {
		t.Fatal("published change")
	}
	again := must(GetLatest(work, nil))
	if again.MainUpdated || len(again.Updated) != 0 || NeedsLatest(work, remote) {
		t.Fatal(again)
	}
}

func TestNeedsLatestIsFalseWhenNothingWouldMove(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	remote := rev(t, work, "main")
	changeWithEdit(t, work, "First", "first.md", "one\n")
	if NeedsLatest(work, remote) || NeedsLatest(work, "") {
		t.Fatal("needed")
	}
}

func TestNeedsLatestWhenRemoteMainMoved(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	if !NeedsLatest(work, pushToRemoteMain(t, tmp, "news.md", "fresh\n")) {
		t.Fatal("not needed")
	}
}

func TestNeedsLatestWhenAChangeMissedLocalMain(t *testing.T) {
	tmp := t.TempDir()
	work := latestClone(t, tmp)
	remote := rev(t, work, "main")
	branch := changeWithEdit(t, work, "First", "first.md", "one\n")
	gitCLI(t, work, "checkout", "-q", "main")
	commitFile(t, work, "news.md", "fresh\n", "move main")
	gitCLI(t, work, "checkout", "-q", branch)
	if !NeedsLatest(work, remote) || !NeedsLatest(work, "") {
		t.Fatal("not needed")
	}
}

func TestTipIsOnlyMatchesTheBranchHead(t *testing.T) {
	work := latestClone(t, t.TempDir())
	branch := changeWithEdit(t, work, "First", "first.md", "one\n")
	tip := rev(t, work, branch)
	if !TipIs(work, branch, tip) || TipIs(work, branch, "") || TipIs(work, branch, strings.Repeat("0", 40)) {
		t.Fatal("tip")
	}
}

func TestGitVersionCheck(t *testing.T) {
	for _, ok := range []string{"git version 2.54.0", "git version 2.38.0", "git version 2.39.5 (Apple Git-154)\n", "git version 3.0.1"} {
		if err := CheckGitVersion(ok); err != nil {
			t.Fatal(ok, err)
		}
	}
	err := CheckGitVersion("git version 2.37.1")
	if err == nil || !strings.Contains(err.Error(), "2.38") || !strings.Contains(err.Error(), "2.37.1") {
		t.Fatal(err)
	}
	if CheckGitVersion("nonsense") == nil {
		t.Fatal("nonsense passed")
	}
}
