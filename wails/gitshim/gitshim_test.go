package gitshim

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHeadMovingMatrix(t *testing.T) {
	for _, blocked := range [][]string{
		{"checkout", "content/other"},
		{"checkout", "-"},
		{"checkout", "-b", "content/x"},
		{"checkout", "-B", "content/x"},
		{"checkout", "--orphan", "content/x"},
		{"checkout", "--detach"},
		{"checkout", "--detach", "main"},
		{"switch", "content/x"},
		{"switch", "-c", "content/x"},
		{"switch", "-C", "content/x"},
		{"switch", "--detach"},
		{"switch", "-"},
		{"-C", "/tmp", "checkout", "main"},
		{"-c", "user.name=x", "checkout", "main"},
		{"--git-dir=/tmp/x/.git", "checkout", "main"},
		{"--git-dir", "/tmp/x/.git", "checkout", "main"},
		{"checkout", "-bfoo", "main"},
		{"checkout", "--orphan=foo"},
		{"checkout", "other", "--"},
		{"-C", "/tmp", "switch", "main"},
	} {
		if !IsHeadMoving(blocked) {
			t.Errorf("%q must be blocked", blocked)
		}
	}
}

func TestPassThroughHeadMovingNegatives(t *testing.T) {
	for _, allowed := range [][]string{
		{},
		{"status"},
		{"add", "-A"},
		{"commit", "-m", "x"},
		{"fetch", "origin", "main"},
		{"merge", "origin/main"},
		{"checkout"},
		{"checkout", "--", "content/file.md"},
		{"checkout", "main", "--", "file.md"},
		{"checkout", "origin/main", "--", "file.md"},
		{"checkout", "HEAD", "--", "file.md"},
		{"checkout", "-p", "--", "content/file.md"},
		{"checkout", "--ours", "--", "content/file.md"},
		{"checkout", "-f", "--", "content/file.md"},
		{"switch"},
		{"-C", "/tmp", "status"},
		{"-C", "/tmp", "checkout", "--", "file.md"},
	} {
		if IsHeadMoving(allowed) {
			t.Errorf("%q must not be head-moving", allowed)
		}
	}
}

func TestAllowlistAllowsRepoWork(t *testing.T) {
	for _, allowed := range [][]string{
		{"status"},
		{"diff", "--staged"},
		{"log", "-1", "--oneline"},
		{"show", "HEAD"},
		{"ls-files"},
		{"rev-parse", "HEAD"},
		{"blame", "file.md"},
		{"describe", "--tags"},
		{"add", "-A"},
		{"commit", "-m", "x"},
		{"rm", "old.md"},
		{"mv", "a.md", "b.md"},
		{"restore", "--staged", "file.md"},
		{"fetch", "origin", "main"},
		{"merge", "origin/main"},
		{"merge", "--abort"},
		{"branch"},
		{"branch", "-a"},
		{"branch", "-vv"},
		{"remote"},
		{"remote", "-v"},
		{"checkout", "--", "file.md"},
		{"checkout", "HEAD", "--", "file.md"},
		{"-C", "/tmp", "status"},
		{"switch"},
	} {
		if !IsAllowed(allowed) {
			t.Errorf("%q must be allowed", allowed)
		}
	}
}

func TestAllowlistDeniesDangerousGit(t *testing.T) {
	for _, denied := range [][]string{
		{"push"},
		{"push", "origin", "HEAD"},
		{"pull"},
		{"pull", "origin", "main"},
		{"rebase", "main"},
		{"reset", "--hard", "HEAD~1"},
		{"clean", "-fd"},
		{"stash"},
		{"stash", "push"},
		{"worktree", "add", "../x"},
		{"branch", "-d", "old"},
		{"branch", "-D", "old"},
		{"branch", "new-branch"},
		{"remote", "add", "x", "url"},
		{"remote", "remove", "origin"},
		{"config", "user.email", "x"},
		{"tag", "v1"},
		{"checkout", "main"},
		{"switch", "main"},
		{"-c", "alias.x=!touch /tmp/x", "x"},
		{"log", "-1", "--output=x"},
		{"show", "--output=x"},
		{"diff", "--output", "x"},
		{"blame", "--output=x", "file.md"},
		{"-C", "/tmp", "log", "--output=x"},
		{"--exec-path=/tmp", "status"},
		{"--exec-path", "/tmp", "status"},
	} {
		if IsAllowed(denied) {
			t.Errorf("%q must be denied", denied)
		}
	}
}

func TestFetchIsOnlyAPlainFetchFromOrigin(t *testing.T) {
	for _, allowed := range [][]string{
		{"fetch"},
		{"fetch", "origin"},
		{"fetch", "origin", "main", "content/new-page"},
		{"fetch", "-q", "--prune", "origin"},
		{"fetch", "origin", "--no-tags", "main"},
		{"-C", "/tmp", "fetch", "origin", "main"},
	} {
		if !IsAllowed(allowed) {
			t.Errorf("%q must be allowed", allowed)
		}
	}
	for _, denied := range [][]string{
		{"fetch", "--upload-pack=x", "origin"},
		{"fetch", "--upload-pack", "x", "origin"},
		{"fetch", "--upload-p=x", "origin"}, // git accepts shortened names
		{"fetch", "origin", "main", "--upload-pack=x"},
		{"fetch", "--recurse-submodules", "origin"},
		{"fetch", "--multiple", "origin", "other"},
		{"fetch", "--stdin", "origin"},
		{"fetch", "-qf", "origin"},
		{"fetch", "."},
		{"fetch", "other"},
		{"fetch", ""},
		{"fetch", "https://example.com/x.git"},
		{"fetch", "--", "."},
		{"fetch", "origin", "HEAD:refs/remotes/origin/main"},
		{"fetch", "origin", "+main:main"},
		{"fetch", "origin", "tag", "v1"}, // git reads it as refs/tags/v1:refs/tags/v1
		{"fetch", "-p", "origin", "tag", "*"},
		{"fetch", "--tags", "origin"},
		{"fetch", "--all"},
		{"-C", "/tmp", "fetch", "--upload-pack=x", "origin"},
	} {
		if IsAllowed(denied) {
			t.Errorf("%q must be denied", denied)
		}
	}
}

func TestResolveSystemGitIsAPathOrBareName(t *testing.T) {
	if s := ResolveSystemGit(); s != "git" && !strings.Contains(s, "/") {
		t.Fatal(s)
	}
}

func TestEnsureShimWritesAnExecutableIdempotentLauncher(t *testing.T) {
	tmp := t.TempDir()
	dir, ok := EnsureShimDir(tmp, "/app/orso")
	if !ok || dir != ShimDir(tmp) {
		t.Fatal(dir, ok)
	}
	script := filepath.Join(dir, "git")
	content, err := os.ReadFile(script)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), `git-shim -- "$@"`) || !strings.Contains(string(content), "/app/orso") {
		t.Fatal(string(content))
	}
	fi, _ := os.Stat(script)
	if fi.Mode().Perm()&0o111 == 0 {
		t.Fatal("launcher is not executable")
	}
	// Idempotent: a second call leaves the file untouched.
	old := time.Unix(1_000_000, 0)
	os.Chtimes(script, old, old)
	if _, ok := EnsureShimDir(tmp, "/app/orso"); !ok {
		t.Fatal("second call failed")
	}
	if fi, _ := os.Stat(script); !fi.ModTime().Equal(old) {
		t.Fatal("launcher rewritten", fi.ModTime())
	}
}

func TestEnsureShimSkipsAnEmptyProjectsDir(t *testing.T) {
	if dir, ok := EnsureShimDir("", "/app/orso"); ok || dir != "" {
		t.Fatal(dir, ok)
	}
}

// Go-only: the launcher quotes a path with spaces and quotes as one shell word.
func TestShimScriptQuotesTheBinaryPath(t *testing.T) {
	got := shimScript("/a b/it's/orso")
	want := "#!/bin/sh\n# orso git-shim: allowlisted git for agents; do not edit.\nexec '/a b/it'\\''s/orso' git-shim -- \"$@\"\n"
	if got != want {
		t.Fatalf("%q", got)
	}
}

// Go-only: realGit honours ORSO_REAL_GIT only when it names a path and skips the shim on PATH.
func TestRealGitSkipsTheShimAndBareNames(t *testing.T) {
	tmp := t.TempDir()
	shim, _ := EnsureShimDir(tmp, "/app/orso")
	real := filepath.Join(tmp, "real")
	os.MkdirAll(real, 0o755)
	writeExecutable(filepath.Join(real, "git"), "#!/bin/sh\n")
	t.Setenv("PATH", shim+string(os.PathListSeparator)+real)
	t.Setenv(RealGitEnv, "git")
	if got := realGit(); got != filepath.Join(real, "git") {
		t.Fatal(got)
	}
	t.Setenv(RealGitEnv, "/opt/git")
	if got := realGit(); got != "/opt/git" {
		t.Fatal(got)
	}
	for p, want := range map[string]int{"git": 1, "/": 1, "a/": 1, "./git": 2, "/usr/bin/git": 4, "a/./b": 2, "": 0} {
		if got := componentCount(p); got != want {
			t.Errorf("componentCount(%q) = %d, want %d", p, got, want)
		}
	}
}

// Go-only: refusals print one line and never reach exec; the app env allows only HEAD moves.
func TestRunRefusesBeforeExec(t *testing.T) {
	var execd [][]string
	fake := func(_ string, a []string) error { execd = append(execd, a); return errors.New("x") }
	var stderr bytes.Buffer
	t.Setenv(AllowEnv, "")
	if run([]string{"checkout", "main"}, &stderr, fake) != 1 || stderr.String() != BlockedMsg+"\n" {
		t.Fatal(stderr.String())
	}
	stderr.Reset()
	if run([]string{"push"}, &stderr, fake) != 1 || stderr.String() != ConnectMsg+"\n" {
		t.Fatal(stderr.String())
	}
	t.Setenv(AllowEnv, "1")
	stderr.Reset()
	if run([]string{"push"}, &stderr, fake) != 1 || stderr.String() != ConnectMsg+"\n" {
		t.Fatal("the allow env must not open the allowlist:", stderr.String())
	}
	if len(execd) != 0 {
		t.Fatal(execd)
	}
	run([]string{"checkout", "main"}, &stderr, fake)
	if len(execd) != 1 {
		t.Fatal("app checkout did not exec")
	}
}

// #489: refusing to connect a site to GitHub or push tells the assistant what the user can do.
func TestConnectingRefusalPointsToTheUser(t *testing.T) {
	fake := func(string, []string) error { t.Fatal("a denied command reached git"); return nil }
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"push"}, ConnectMsg},
		{[]string{"push", "-u", "origin", "main"}, ConnectMsg},
		{[]string{"remote", "add", "origin", "https://github.com/o/r.git"}, ConnectMsg},
		{[]string{"-C", "site", "remote", "add", "origin", "u"}, ConnectMsg},
		{[]string{"remote", "-v", "add", "origin", "u"}, ConnectMsg},
		{[]string{"-C", "site", "push"}, ConnectMsg},
		{[]string{"--git-dir=.git", "push"}, ConnectMsg},
		{[]string{"--no-pager", "push"}, ConnectMsg},
		{[]string{"remote", "remove", "add"}, DeniedMsg},
		{[]string{"remote", "remove", "origin"}, DeniedMsg},
		{[]string{"remote", "set-url", "origin", "u"}, DeniedMsg},
		{[]string{"reset", "--hard"}, DeniedMsg},
		{[]string{"-c", "alias.push=!sh", "push"}, DeniedMsg},
	} {
		var stderr bytes.Buffer
		if run(c.args, &stderr, fake) != 1 || stderr.String() != c.want+"\n" {
			t.Errorf("%q: %q", c.args, stderr.String())
		}
	}
	// #529: the writer connects in the app, not in Terminal; sharing still goes through Share preview.
	for _, s := range []string{"ask them to choose Connect to GitHub on the site's card on the Projects screen", "to share a draft, ask them to choose Share preview"} {
		if !strings.Contains(ConnectMsg, s) {
			t.Errorf("ConnectMsg lacks %q", s)
		}
	}
	for _, s := range []string{"Terminal", "git remote add", "git push"} {
		if strings.Contains(ConnectMsg, s) {
			t.Errorf("ConnectMsg still says %q", s)
		}
	}
}
