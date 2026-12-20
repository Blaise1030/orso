package preview

// Ports of src/preview/snapshot_build.rs unit tests. The Rust fixtures build with
// `npm run build` + node; here a fake `npm` on PATH runs the revision's build.sh, so no npm
// or node is needed. The timeout test is scaled down (seconds, not npm's start-up time).

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null",
		"-c", "user.name=Test", "-c", "user.email=t@example.com"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// fakeNpm puts an `npm` on PATH whose `run build` runs ./build.sh.
func fakeNpm(t *testing.T) {
	bin := t.TempDir()
	writeFile(t, filepath.Join(bin, "npm"), "#!/bin/sh\n[ \"$1 $2\" = \"run build\" ] || exit 2\nexec sh build.sh\n")
	os.Chmod(filepath.Join(bin, "npm"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
}

// fixture: a repo whose site lives in siteDir and builds with script; returns the revision.
func fixture(t *testing.T, repo, siteDir, script string) string {
	fakeNpm(t)
	site := filepath.Join(repo, siteDir)
	os.MkdirAll(site, 0o755)
	gitT(t, repo, "init", "-q", "-b", "main")
	writeFile(t, filepath.Join(site, "package.json"), `{"scripts":{"build":"sh build.sh"}}`)
	writeFile(t, filepath.Join(site, "build.sh"), script)
	gitT(t, repo, "add", ".")
	gitT(t, repo, "commit", "-q", "-m", "site")
	return gitT(t, repo, "rev-parse", "HEAD")
}

const writesDist = "mkdir -p dist\nprintf '<h1>%s</h1>' \"${PUBLIC_BASE:-/}\" > dist/index.html\n"

func worktrees(t *testing.T, repo string) int {
	return strings.Count(gitT(t, repo, "worktree", "list", "--porcelain"), "worktree ")
}

func leftovers(base, out string) []string {
	var l []string
	entries, _ := os.ReadDir(base)
	for _, e := range entries {
		if p := filepath.Join(base, e.Name()); p != out {
			l = append(l, p)
		}
	}
	return l
}

func TestBuildRemovesWorktreeAfterSuccess(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	rev := fixture(t, repo, ".", writesDist)
	base := filepath.Join(tmp, "previews")
	out := filepath.Join(base, "out")
	if err := Build(settings, repo, rev, out, time.Minute); err != nil {
		t.Fatal(err)
	}
	// No base is passed: the snapshot builds for the root of its own origin.
	if got := string(must(os.ReadFile(filepath.Join(out, "index.html")))); got != "<h1>/</h1>" {
		t.Fatal(got)
	}
	if worktrees(t, repo) != 1 || len(leftovers(base, out)) != 0 {
		t.Fatal(leftovers(base, out))
	}
}

func TestBuildRemovesWorktreeAfterFailure(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	rev := fixture(t, repo, ".", "exit 1\n")
	base := filepath.Join(tmp, "previews")
	out := filepath.Join(base, "out")
	var be *BuildError
	if err := Build(settings, repo, rev, out, time.Minute); !errors.As(err, &be) || be.Invalid || !strings.HasPrefix(be.Message, "Preview build could not complete") {
		t.Fatal(err)
	}
	if _, err := os.Stat(out); err == nil {
		t.Fatal("out exists")
	}
	if worktrees(t, repo) != 1 || len(leftovers(base, out)) != 0 {
		t.Fatal(leftovers(base, out))
	}
}

func TestBuildRemovesWorktreeAfterTimeout(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	started, marker := filepath.Join(tmp, "started"), filepath.Join(tmp, "still-running")
	// A grandchild that outlives the build unless the whole process group is killed, and a
	// build that never finishes on its own.
	script := "touch '" + started + "'\n(sleep 2; touch '" + marker + "') &\nwhile :; do sleep 1; done\n"
	rev := fixture(t, repo, ".", script)
	base := filepath.Join(tmp, "previews")
	out := filepath.Join(base, "out")
	var be *BuildError
	if err := Build(settings, repo, rev, out, 700*time.Millisecond); !errors.As(err, &be) || be.Message != "Preview build timed out" {
		t.Fatal(err)
	}
	if _, err := os.Stat(started); err != nil {
		t.Fatal("the build never reached its script")
	}
	if _, err := os.Stat(out); err == nil || worktrees(t, repo) != 1 || len(leftovers(base, out)) != 0 {
		t.Fatal("left behind", leftovers(base, out))
	}
	time.Sleep(time.Until(must(os.Stat(started)).ModTime().Add(3 * time.Second)))
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the build kept running after the timeout")
	}
}

func TestBuildRunsInOrsoRoot(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	os.MkdirAll(filepath.Join(repo, "site"), 0o755)
	writeFile(t, filepath.Join(repo, "orso.json"), `{"root":"site","installDir":"site"}`)
	writeFile(t, filepath.Join(repo, "site/astro.config.mjs"), "export default {};\n")
	// The build needs the project's installed dependencies to be linked in.
	rev := fixture(t, repo, "site", "[ -d node_modules/marker ] || exit 1\n"+writesDist)
	os.MkdirAll(filepath.Join(repo, "site/node_modules/marker"), 0o755)
	base := filepath.Join(tmp, "previews")
	out := filepath.Join(base, "out")
	if err := Build(settings, repo, rev, out, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "index.html")); err != nil || worktrees(t, repo) != 1 || len(leftovers(base, out)) != 0 {
		t.Fatal(err, leftovers(base, out))
	}
}

// offlineWorktree gives repo a worktree of the user's on an unplugged drive: git keeps its
// entry, its folder is gone. Returns the path git lists for it.
func offlineWorktree(t *testing.T, repo string) string {
	drive := t.TempDir()
	gitT(t, repo, "worktree", "add", "--detach", "-q", filepath.Join(drive, "mine"), "HEAD")
	real := filepath.Join(must(filepath.EvalSymlinks(drive)), "mine")
	os.RemoveAll(drive)
	return real
}

// listsWorktree is whether git lists a worktree of repo at path (a real path, as git gives it).
func listsWorktree(t *testing.T, repo, path string) bool {
	return strings.Contains(gitT(t, repo, "worktree", "list", "--porcelain")+"\n", "worktree "+path+"\n")
}

func TestBuildKeepsTheUsersOfflineWorktree(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	rev := fixture(t, repo, ".", writesDist)
	mine := offlineWorktree(t, repo)

	if err := Build(settings, repo, rev, filepath.Join(tmp, "previews/out"), time.Minute); err != nil {
		t.Fatal(err)
	}

	if !listsWorktree(t, repo, mine) {
		t.Fatal("a preview build forgot the user's offline worktree")
	}
	if worktrees(t, repo) != 2 {
		t.Fatal("the build's worktree is left")
	}
}

func TestSweepRemovesOrphansAndTheirWorktreesOnly(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	fixture(t, repo, ".", writesDist)
	mine := offlineWorktree(t, repo)
	base := filepath.Join(tmp, "previews")
	os.MkdirAll(filepath.Join(base, "keep"), 0o755)
	os.MkdirAll(filepath.Join(base, "orphan"), 0o755)
	stale := filepath.Join(base, "stale")
	gitT(t, repo, "worktree", "add", "--detach", "-q", stale, "HEAD")
	if worktrees(t, repo) != 3 {
		t.Fatal("no stale worktree")
	}
	Sweep(repo, base, []string{filepath.Join(base, "keep")})
	if _, err := os.Stat(filepath.Join(base, "keep")); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{filepath.Join(base, "orphan"), stale} {
		if _, err := os.Stat(gone); err == nil {
			t.Fatal(gone)
		}
	}
	if !listsWorktree(t, repo, mine) {
		t.Fatal("the sweep forgot the user's offline worktree")
	}
	if worktrees(t, repo) != 2 {
		t.Fatal("not pruned")
	}
}

func TestSecretNamesAreRecognised(t *testing.T) {
	for _, n := range []string{"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "NPM_TOKEN", "FOO_TOKEN",
		"stripe_secret", "API_KEY", "AWS_REGION", "DB_PASSWORD"} {
		if !isSecret(n) {
			t.Error(n)
		}
	}
	for _, n := range []string{"PATH", "HOME", "NODE_ENV", "PUBLIC_BASE", "KEYBOARD"} {
		if isSecret(n) {
			t.Error(n)
		}
	}
}

func TestBuildDoesNotSeeSecrets(t *testing.T) {
	t.Setenv("ORSO_SCRUB_TEST_TOKEN", "t0ken")
	t.Setenv("ORSO_SCRUB_TEST_VISIBLE", "shown")
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	rev := fixture(t, repo, ".", "mkdir -p dist\nprintf '%s %s' \"${ORSO_SCRUB_TEST_TOKEN:-undefined}\" \"$ORSO_SCRUB_TEST_VISIBLE\" > dist/index.html\n")
	out := filepath.Join(tmp, "previews/out")
	if err := Build(settings, repo, rev, out, time.Minute); err != nil {
		t.Fatal(err)
	}
	if got := string(must(os.ReadFile(filepath.Join(out, "index.html")))); got != "undefined shown" {
		t.Fatal(got)
	}
}

func TestBuildDoesNotRunGitHooks(t *testing.T) {
	tmp := t.TempDir()
	repo := filepath.Join(tmp, "repo")
	rev := fixture(t, repo, ".", writesDist)
	marker := filepath.Join(tmp, "hook-ran")
	hook := filepath.Join(repo, ".git/hooks/post-checkout")
	writeFile(t, hook, "#!/bin/sh\ntouch '"+marker+"'\n")
	os.Chmod(hook, 0o755)
	out := filepath.Join(tmp, "previews/out")
	if err := Build(settings, repo, rev, out, time.Minute); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("post-checkout hook ran")
	}
}
