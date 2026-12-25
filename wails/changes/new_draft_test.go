package changes

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// F3.1, F3.2: New draft sends no name. The draft is called "New draft" and starts at GitHub's
// newest main; edits on the draft being left are saved to that one first, and stay there.
func TestCreateWithoutATitleStartsANewDraftFromGitHubsMain(t *testing.T) {
	p := newGHProject(t)
	p.gh.signedIn = false
	pushTeammateBranch(t, p.tmp, p.remote, "main", "from-github.txt")
	os.WriteFile(filepath.Join(p.dir, "launch.md"), []byte("typed, not committed\n"), 0o644)

	s, v := p.call("POST", "/api/changes", map[string]any{"project": "site"})
	if s != 201 || v["branch"] != "content/new-draft" || v["title"] != "New draft" {
		t.Fatal(s, v)
	}
	if got := current(t, p.dir); got != "content/new-draft" {
		t.Fatal(got)
	}
	if tip, github := rev(t, p.dir, "HEAD"), rev(t, p.remote, "main"); tip != github {
		t.Fatalf("the new draft is at %s, GitHub's main at %s", tip, github)
	}
	if got := gitCLI(t, p.dir, "show", "content/launch:launch.md"); got != "typed, not committed" {
		t.Fatalf("the draft that was left has %q", got)
	}
	if got := gitCLI(t, p.dir, "status", "--porcelain"); got != "" {
		t.Fatalf("the new draft has edits: %q", got)
	}

	// A blank name is no name, and the next one takes the next free branch.
	s, v = p.call("POST", "/api/changes", map[string]any{"project": "site", "title": "  "})
	if s != 201 || v["branch"] != "content/new-draft-2" || v["title"] != "New draft" {
		t.Fatal(s, v)
	}
	if s, v = p.call("POST", "/api/changes", map[string]any{}); s != 400 {
		t.Fatal(s, v)
	}
}

// F3.1: a local-only project's New draft starts at its own main.
func TestCreateWithoutATitleStartsFromLocalMainWithoutGitHub(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
	must(Create(dir, "Draft A"))
	commitFile(t, dir, "a.md", "a\n", "checkpoint: a")

	s, v := a.call("POST", "/api/changes", map[string]any{"project": "site"})
	if s != 201 || v["title"] != "New draft" || current(t, dir) != "content/new-draft" {
		t.Fatal(s, v)
	}
	if rev(t, dir, "HEAD") != rev(t, dir, "main") {
		t.Fatal("the new draft doesn't start at main")
	}
}
