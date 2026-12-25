package server

// Ports of tests/changes/default_branch.rs::routes_name_master_as_the_live_branch and
// tests/changes/changes_cleanup.rs::http_cleanup_asks_github_through_the_cli_after_a_squash_merge,
// through the real composition and the real wails/github client.

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/projects"
)

// Port of tests/changes/default_branch.rs::routes_name_master_as_the_live_branch.
func TestRealGithubRoutesNameMasterAsTheLiveBranch(t *testing.T) {
	p := changesGithubProject(t, "master", "")
	if p.current(t) != "master" {
		t.Fatal(p.current(t))
	}
	if s, v := p.call(t, "GET", "/api/changes?project="+p.id, nil); s != 200 || v["defaultBranch"] != "master" {
		t.Fatal(s, v)
	}
	if s, v := p.call(t, "POST", "/api/changes", map[string]any{"project": p.id, "title": "New post: Launch"}); s != 201 {
		t.Fatal(s, v)
	}
	changesCommitFile(t, p.dir, "launch.md", "launch\n")
	if s, v := p.call(t, "GET", "/api/branch-diff?project="+p.id, nil); s != 200 || v["base"] != "origin/master" {
		t.Fatal(s, v)
	}

	// Sharing opens the pull request into master and checks master's protection.
	if s, v := p.call(t, "POST", "/api/changes/content%2Flaunch/share", map[string]any{"project": p.id}); s != 200 {
		t.Fatal(s, v)
	}
	p.gh.mu.Lock()
	created := p.gh.created
	p.gh.mu.Unlock()
	if created == nil || created["base"] != "master" || created["head"] != "content/launch" {
		t.Fatalf("created PR: %v", created)
	}
	seen := p.gh.seen()
	// Only the protection check reads the branch while sharing; sync's tip read comes later.
	for _, want := range []string{"GET /repos/acme/site/branches/master", "GET /repos/acme/site/rules/branches/master"} {
		if !slices.Contains(seen, want) {
			t.Fatalf("no %q in %q", want, seen)
		}
	}
	asked := len(seen)

	// Get latest's "anything new?" asks GitHub for master's tip.
	if s, v := p.call(t, "GET", "/api/changes/sync?project="+p.id, nil); s != 200 {
		t.Fatal(s, v)
	}
	seen = p.gh.seen()
	if !slices.Contains(seen[asked:], "GET /repos/acme/site/branches/master") {
		t.Fatalf("master's tip never asked: %q", seen[asked:])
	}
	for _, r := range seen {
		if strings.Contains(r, "/protection") {
			t.Fatalf("asked for classic protection, which needs Administration: %q", seen)
		}
		if strings.Contains(r, "/branches/main") {
			t.Fatalf("asked for main: %q", seen)
		}
	}

	if s, v := p.call(t, "POST", "/api/changes/leave", map[string]any{"project": p.id}); s != 200 || len(v) != 1 || v["branch"] != "master" {
		t.Fatal(s, v)
	}
	if p.current(t) != "master" {
		t.Fatal(p.current(t))
	}
}

// changesFakeGh is Rust fake_gh_with_merged_pr: a `gh` signed in as ada with pull request #7,
// merged, with head content/launch at the sha in <gh>.head, and #8, a teammate's open task.
func changesFakeGh(t *testing.T, dir string) string {
	t.Helper()
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "gh")
	script := `#!/bin/sh
case "$*" in
  "api user") printf '%s' '{"login":"ada","id":42,"name":"Ada","avatar_url":""}' ;;
  "auth git-credential"*) cat >/dev/null ;;
  *"/repos/acme/site/pulls"*)
    printf '[{"number":7,"title":"t","html_url":"https://github.com/acme/site/pull/7","draft":false,"state":"closed","merged_at":"2026-10-04T00:00:00Z","head":{"ref":"content/launch","sha":"%s"}},{"number":8,"title":"Fix the typo","html_url":"https://github.com/acme/site/pull/8","draft":false,"state":"open","labels":[{"name":"orso"}],"head":{"ref":"fix/typo","sha":"f","repo":{"full_name":"acme/site"}}}]' "$(cat "$0.head")" ;;
  *) echo "unexpected: $*" >&2; exit 2 ;;
esac
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// Port of tests/changes/changes_cleanup.rs::http_cleanup_asks_github_through_the_cli_after_a_squash_merge.
// Signed in only through the GitHub CLI (no session file): cleanup asks GitHub through `gh`.
func TestRealGithubHTTPCleanupAsksGithubThroughTheCLIAfterASquashMerge(t *testing.T) {
	tmp := t.TempDir()
	projectsDir, gitRoot := filepath.Join(tmp, "projects"), filepath.Join(tmp, "git")
	src := filepath.Join(gitRoot, "src")
	_ = os.MkdirAll(src, 0o755)
	_ = os.MkdirAll(filepath.Join(gitRoot, "acme"), 0o755)
	changesGit(t, src, "init", "-q", "-b", "main")
	changesCommitFile(t, src, "README.md", "hello\n")
	changesGit(t, gitRoot, "clone", "-q", "--bare", src, "acme/site.git")
	remote := filepath.Join(gitRoot, "acme/site.git")
	gh := changesFakeGh(t, filepath.Join(tmp, "bin"))
	// Nothing here may reach a real GitHub: only the fake `gh` answers.
	d := changesDaemon(t, projectsDir, github.Config{APIURL: "http://127.0.0.1:1", WebURL: "http://127.0.0.1:1",
		GitURL: "file://" + gitRoot, GhPath: gh, GitGlobalConfig: filepath.Join(gitRoot, "no-such-gitconfig")})
	info, err := d.registry.CreateFrom("site", projects.Source{Repo: "acme/site", URL: "file://" + remote}, projects.OrsoIdentity())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(projectsDir, info.ID)
	c, err := changes.Create(dir, "New post: Launch")
	if err != nil {
		t.Fatal(err)
	}
	changesCommitFile(t, dir, "launch.md", "launch\n")
	if err := changes.Push(dir, c.Branch, c.Branch, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(gh+".head", []byte(changesGit(t, dir, "rev-parse", c.Branch)), 0o644); err != nil {
		t.Fatal(err)
	}
	// The Tasks list asks through `gh` too: the local task's PR state, then the teammate's task.
	if s, v := changesCall(t, d, "GET", "/api/changes?project="+info.ID, nil); s != 200 || !slices.Equal(changesBranches(v), []string{"content/launch", "fix/typo"}) ||
		v["changes"].([]any)[0].(map[string]any)["prState"] != "merged" {
		t.Fatal(s, v)
	}
	// Squash it on the remote, as Publish now does.
	reviewer := filepath.Join(tmp, "reviewer")
	changesGit(t, tmp, "clone", "-q", remote, reviewer)
	changesGit(t, reviewer, "merge", "-q", "--squash", "origin/content/launch")
	changesGit(t, reviewer, "commit", "-q", "-m", "New post: Launch (#7)")
	changesGit(t, reviewer, "push", "-q", "origin", "main")

	if s, v := changesCall(t, d, "POST", "/api/changes/content%2Flaunch/cleanup", map[string]any{"project": info.ID}); s != 200 {
		t.Fatal(s, v)
	}
	if changesGit(t, dir, "branch", "--list", "content/launch") != "" {
		t.Fatal("content/launch is still a local branch")
	}
	if _, err := os.Stat(filepath.Join(dir, "launch.md")); err != nil {
		t.Fatal("main lacks the squashed work:", err)
	}
}
