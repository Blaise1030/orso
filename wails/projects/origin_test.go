package projects

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// F1.1, F1.2: the repo is read from origin, parsed against the GitHub git URL.
func TestOriginRepoParsesGitHubOriginsAndRejectsTheRest(t *testing.T) {
	cases := []struct {
		name, gitURL, origin, want string
	}{
		{"https with .git", "https://github.com", "https://github.com/owner/name.git", "owner/name"},
		{"https without .git", "https://github.com", "https://github.com/owner/name", "owner/name"},
		{"base with trailing slash", "https://github.com/", "https://github.com/owner/name.git", "owner/name"},
		{"ssh with .git", "https://github.com", "git@github.com:owner/name.git", "owner/name"},
		{"ssh without .git", "https://github.com", "git@github.com:owner/name", "owner/name"},
		{"ssh url", "https://github.com", "ssh://git@github.com/owner/name.git", "owner/name"},
		{"ssh url without .git", "https://github.com", "ssh://git@github.com/owner/name", "owner/name"},
		{"ssh url with a port", "https://github.com", "ssh://git@github.com:22/owner/name.git", "owner/name"},
		{"ssh over the https port", "https://github.com", "ssh://git@ssh.github.com:443/owner/name.git", "owner/name"},
		{"ssh without a user", "https://github.com", "github.com:owner/name.git", "owner/name"},
		{"ssh with a slash first", "https://github.com", "git@github.com:/owner/name.git", "owner/name"},
		{"https with a user", "https://github.com", "https://ada@github.com/owner/name.git", "owner/name"},
		{"https with a token", "https://github.com", "https://ada:secret@github.com/owner/name", "owner/name"},
		{"host in capitals", "https://github.com", "https://GitHub.com/owner/name.git", "owner/name"},
		{"trailing slash", "https://github.com", "https://github.com/owner/name/", "owner/name"},
		{"ssh url elsewhere", "https://github.com", "ssh://git@gitlab.com/owner/name.git", ""},
		{"github as the user", "https://github.com", "https://github.com@evil.example/owner/name.git", ""},
		{"ssh url against a file base", "file:///tmp/git", "ssh://git@github.com/owner/name.git", ""},
		{"plain http, which orso's sign-in doesn't cover", "https://github.com", "http://github.com/owner/name.git", ""},
		{"another port on the host", "http://127.0.0.1:4000", "http://127.0.0.1:5000/owner/name.git", ""},
		{"file base", "file:///tmp/git", "file:///tmp/git/owner/name.git", "owner/name"},
		{"file base without .git", "file:///tmp/git", "file:///tmp/git/owner/name", "owner/name"},
		{"ssh against a file base", "file:///tmp/git", "git@github.com:owner/name.git", ""},
		{"gitlab", "https://github.com", "https://gitlab.com/owner/name.git", ""},
		{"gitlab ssh", "https://github.com", "git@gitlab.com:owner/name.git", ""},
		{"local path", "https://github.com", "/srv/git/owner/name.git", ""},
		{"host prefix only", "https://github.com", "https://github.com.evil/owner/name.git", ""},
		{"owner only", "https://github.com", "https://github.com/owner", ""},
		{"too deep", "https://github.com", "https://github.com/owner/name/extra.git", ""},
		{"empty name", "https://github.com", "https://github.com/owner/.git", ""},
		// The repo goes into GitHub API paths: only GitHub's owner/name characters pass.
		{"dot-dot owner", "https://github.com", "https://github.com/../name.git", ""},
		{"query in name", "https://github.com", "https://github.com/owner/name?state=all", ""},
		{"escaped slash in name", "https://github.com", "https://github.com/owner/na%2Fme.git", ""},
		{"dots and dashes", "https://github.com", "https://github.com/my-org/my.site_1.git", "my-org/my.site_1"},
	}
	fakeSSH(t, "exit 1") // the machine's own ssh config must not answer
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			gitCLI(t, dir, "init", "-q")
			gitCLI(t, dir, "remote", "add", "origin", c.origin)
			if got, _ := originRepo(dir, c.gitURL); got != c.want {
				t.Fatalf("originRepo(%q against %q) = %q, want %q", c.origin, c.gitURL, got, c.want)
			}
		})
	}
}

// fakeSSH puts an ssh that runs script first on PATH.
func fakeSSH(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "ssh"), []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

// An SSH host alias is whatever the user's ssh config says it is.
func TestOriginRepoFollowsAnSSHAlias(t *testing.T) {
	ran := filepath.Join(t.TempDir(), "ran")
	fakeSSH(t, `echo "$@" >> '`+ran+`'
[ "$2" = -l ] && user=$3 && shift 2
case "$2" in
  by-user) [ "$user" = git ] && echo "hostname github.com" || echo "hostname by-user" ;;
  github-work|github.com-work) echo "user git"; echo "hostname github.com" ;;
  gh443) echo "hostname ssh.github.com"; echo "port 443" ;;
  slow) exec sleep 30 ;;
  *) echo "hostname $2" ;;
esac`)
	for origin, want := range map[string]string{
		"git@github-work:owner/name.git":       "owner/name",
		"git@github.com-work:owner/name.git":   "owner/name",
		"ssh://git@github-work/owner/name.git": "owner/name",
		"gh443:owner/name.git":                 "owner/name",
		"git@gitlab.com:owner/name.git":        "",
		"git@by-user:owner/name.git":           "owner/name",
		"ssh://git@by-user/owner/name.git":     "owner/name",
		"ada@by-user:owner/name.git":           "",
	} {
		dir := t.TempDir()
		gitCLI(t, dir, "init", "-q")
		gitCLI(t, dir, "remote", "add", "origin", origin)
		if got, err := originRepo(dir, "https://github.com"); got != want || err != nil {
			t.Errorf("originRepo(%q) = %q, %v, want %q", origin, got, err, want)
		}
	}
	// Never an option, never for a plain GitHub address or a local path.
	os.Remove(ran)
	for _, origin := range []string{"-oProxyCommand=x:owner/name.git", "ssh://-oProxyCommand=x/owner/name", "git@github.com:owner/name.git", "/srv/a:b/name.git", "https://gitlab.com/owner/name.git"} {
		dir := t.TempDir()
		gitCLI(t, dir, "init", "-q")
		gitCLI(t, dir, "config", "remote.origin.url", origin)
		_, _ = originRepo(dir, "https://github.com")
	}
	if b, err := os.ReadFile(ran); err == nil {
		t.Fatalf("ssh was asked: %s", b)
	}
}

// When ssh doesn't answer, the project may be on GitHub: the modules that write must be told.
func TestAnUnansweredSSHAliasIsNotALocalSite(t *testing.T) {
	a := app(t, t.TempDir())
	id := a.create(t, "Site")["id"].(string)
	gitCLI(t, filepath.Join(a.reg.dir, id), "remote", "add", "origin", "git@github-work:owner/name.git")
	for name, script := range map[string]string{"slow": "exec sleep 30", "broken config": "exit 255"} {
		t.Run(name, func(t *testing.T) {
			fakeSSH(t, script)
			start := time.Now()
			p, err := a.reg.Platform().Get(id)
			if err != nil || p.Repo != "" || p.RepoErr == nil {
				t.Fatalf("project = %+v, %v; want RepoErr", p, err)
			}
			if took := time.Since(start); took > 5*time.Second {
				t.Fatalf("took %s", took)
			}
		})
	}
}

// F1.2: no origin, or a git error, is unconnected.
func TestOriginRepoIsEmptyWithoutOriginOrOnGitError(t *testing.T) {
	dir := t.TempDir()
	gitCLI(t, dir, "init", "-q")
	if got, _ := originRepo(dir, "https://github.com"); got != "" {
		t.Fatalf("no origin: %q", got)
	}
	if got, _ := originRepo(filepath.Join(dir, "missing"), "https://github.com"); got != "" {
		t.Fatalf("missing folder: %q", got)
	}
	// A project folder that isn't a repo must not borrow the origin of a repo around it.
	gitCLI(t, dir, "remote", "add", "origin", "https://github.com/parent/repo.git")
	plain := filepath.Join(dir, "plain")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, _ := originRepo(plain, "https://github.com"); got != "" {
		t.Fatalf("folder inside another repo: %q", got)
	}
	// Nor an origin set in the user's global git config.
	global := filepath.Join(t.TempDir(), "gitconfig")
	if err := os.WriteFile(global, []byte("[remote \"origin\"]\n\turl = https://github.com/global/repo.git\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	alone := t.TempDir()
	if got, _ := originRepo(alone, "https://github.com"); got != "" {
		t.Fatalf("folder with no repo, origin in global config: %q", got)
	}
}

// F1.3: an origin added outside orso shows on the next GET /api/projects, with no restart.
func TestProjectListShowsAnOriginAddedOutsideOrso(t *testing.T) {
	a := app(t, t.TempDir())
	created := a.create(t, "Site")
	if repo, ok := created["repo"]; !ok || repo != nil {
		t.Fatal("a template project starts unconnected", created)
	}
	gitCLI(t, filepath.Join(a.reg.dir, created["id"].(string)), "remote", "add", "origin", "https://github.com/owner/site.git")
	list := a.list(t)
	if got := list[0].(map[string]any)["repo"]; got != "owner/site" {
		t.Fatalf("repo = %v, want owner/site", got)
	}
	p, err := a.reg.Platform().Get(created["id"].(string))
	if err != nil || p.Repo != "owner/site" {
		t.Fatal("platform view", p, err)
	}
	if status, body := a.call("POST", "/api/projects/"+created["id"].(string)+"/init", nil); status != http.StatusOK || body["repo"] != "owner/site" {
		t.Fatal("init answer", status, body)
	}
	// The preview's restart answer is the project's Info.
	if info, ok := a.reg.Info(created["id"].(string)); !ok || info.Repo == nil || *info.Repo != "owner/site" {
		t.Fatal("Info", info, ok)
	}
}

// F1.4: a stored repo key is ignored on load and dropped on the next write.
func TestStoredRepoIsIgnoredAndDroppedOnWrite(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "site")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, dir, "init", "-q")
	state := filepath.Join(tmp, StateDir)
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(state, registryFile)
	if err := os.WriteFile(file, []byte(`[{"id":"site","name":"Site","port":4321,"repo":"acme/old"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	a := app(t, tmp)
	if got := a.list(t)[0].(map[string]any)["repo"]; got != nil {
		t.Fatalf("stored repo must be ignored, got %v", got)
	}
	if status, body := a.call("PATCH", "/api/projects/site", map[string]any{"name": "Renamed"}); status != http.StatusOK {
		t.Fatal(status, body)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var list []map[string]any
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	if _, ok := list[0]["repo"]; ok || list[0]["name"] != "Renamed" || strings.Contains(string(data), "acme/old") {
		t.Fatalf("repo key must be dropped on write: %s", data)
	}
}

// F1.1 for a local folder: opening one with a GitHub origin answers with its repo, also when it
// is already a project (that answer comes straight from OpenLocal).
func TestOpenLocalAnswersWithTheRepoFromOrigin(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, filepath.Join(tmp, "projects"))
	dir := filepath.Join(tmp, "site")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	gitCLI(t, dir, "init", "-q")
	gitCLI(t, dir, "remote", "add", "origin", "https://github.com/owner/site.git")
	status, body := a.call("POST", "/api/projects/open", map[string]any{"path": dir})
	if status != http.StatusCreated || body["repo"] != "owner/site" {
		t.Fatalf("open: %d %v", status, body)
	}
	status, again := a.call("POST", "/api/projects/open", map[string]any{"path": dir})
	if status != http.StatusOK || again["repo"] != "owner/site" {
		t.Fatalf("open again: %d %v", status, again)
	}
}
