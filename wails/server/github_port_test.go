package server

// Ports of tests/github/github.rs and tests/settings/setup_status.rs's saved-session test, run
// against the real composition with a fake GitHub (httptest), a fake `gh` script and real git
// cloning from a local bare repo over file://.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

const githubAdaJSON = `{"login":"ada","id":42,"name":"Ada Lovelace","avatar_url":"https://avatars.example/ada.png"}`
const githubReposJSON = `[{"full_name":"acme/site","private":true,"default_branch":"main","permissions":{"push":true},"pushed_at":"2026-10-20T12:00:00Z"}]`
const githubWantRepos = `[{"canPush":true,"defaultBranch":"main","fullName":"acme/site","private":true,"pushedAt":"2026-10-20T12:00:00Z"}]`

// githubFake is tests/github.rs fake_github plus the pulls routes of the publish test.
type githubFake struct {
	URL    string
	mu     sync.Mutex
	merges []string // bodies sent to PUT /repos/acme/site/pulls/4/merge
}

func (f *githubFake) sentMerges() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.merges...)
}

func githubFakeServer(t *testing.T, reposUnauthorized bool) *githubFake {
	t.Helper()
	f := &githubFake{}
	var polls atomic.Int32
	reply := func(w http.ResponseWriter, status int, body string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		w.Write([]byte(body))
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		p := r.URL.Path
		switch {
		case p == "/login/device/code":
			if r.PostForm.Get("client_id") != "cid" {
				t.Errorf("client_id %q", r.PostForm.Get("client_id"))
			}
			reply(w, 200, `{"device_code":"dev123","user_code":"ABCD-1234","verification_uri":"https://github.com/login/device","expires_in":900,"interval":5}`)
		case p == "/login/oauth/access_token":
			if r.PostForm.Get("device_code") != "dev123" {
				t.Errorf("device_code %q", r.PostForm.Get("device_code"))
			}
			if polls.Add(1) == 1 {
				reply(w, 200, `{"error":"authorization_pending"}`)
			} else {
				reply(w, 200, `{"access_token":"tok","token_type":"bearer"}`)
			}
		case p == "/user":
			if r.Header.Get("Authorization") != "Bearer tok" {
				reply(w, 401, `{"message":"Bad credentials"}`)
				return
			}
			reply(w, 200, githubAdaJSON)
		case p == "/user/repos":
			if reposUnauthorized {
				reply(w, 401, `{"message":"Bad credentials"}`)
				return
			}
			reply(w, 200, githubReposJSON)
		case strings.HasPrefix(p, "/repos/acme/site/commits/") && strings.HasSuffix(p, "/check-runs"):
			switch strings.TrimPrefix(p, "/repos/acme/site/commits/")[0] {
			case 'a':
				reply(w, 200, `{"check_runs":[{"name":"deploy","status":"completed","conclusion":"success"}]}`)
			case 'b':
				reply(w, 200, `{"check_runs":[{"name":"deploy","status":"in_progress","conclusion":null}]}`)
			case 'c':
				reply(w, 200, `{"check_runs":[{"name":"deploy","status":"completed","conclusion":"failure"}]}`)
			case 'e':
				reply(w, 200, `{"check_runs":[{"name":"cloudflare","status":"completed","conclusion":"success"},{"name":"deploy","status":"completed","conclusion":"skipped"}]}`)
			default:
				reply(w, 200, `{"check_runs":[]}`)
			}
		case p == "/repos/acme/site/pulls" && r.Method == "GET":
			reply(w, 200, `[{"number":4,"html_url":"https://github.com/acme/site/pull/4","title":"Launch week","draft":false,"state":"open","head":{"ref":"content/launch-week","sha":"abc"}}]`)
		case p == "/repos/acme/site/pulls/4/reviews":
			reply(w, 200, `[]`)
		case p == "/repos/acme/site/pulls/4/merge" && r.Method == "PUT":
			var body bytes.Buffer
			body.ReadFrom(r.Body)
			f.mu.Lock()
			f.merges = append(f.merges, body.String())
			first := len(f.merges) == 1
			f.mu.Unlock()
			if first {
				reply(w, 409, `{"message":"Pull Request is not mergeable"}`)
			} else {
				reply(w, 200, `{"merged":true,"message":"Pull Request successfully merged","sha":"def"}`)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	f.URL = srv.URL
	return f
}

func githubGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	// Ignore the developer's global signing and hooks, like the other port helpers.
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// githubBareRepo makes {root}/acme/site.git: a bare repo with one commit.
func githubBareRepo(t *testing.T, root string) {
	t.Helper()
	src := filepath.Join(root, "src-repo")
	os.MkdirAll(src, 0o755)
	os.MkdirAll(filepath.Join(root, "acme"), 0o755)
	os.WriteFile(filepath.Join(src, "package.json"), []byte("{\"name\":\"site\"}\n"), 0o644)
	githubGit(t, src, "init", "-b", "main")
	githubGit(t, src, "-c", "user.name=Grace", "-c", "user.email=g@example.com", "add", "-A")
	githubGit(t, src, "-c", "user.name=Grace", "-c", "user.email=g@example.com", "commit", "-m", "init")
	githubGit(t, root, "clone", "--bare", src, "acme/site.git")
}

// githubOAuth is tests/github.rs config: device flow against base, clones from gitRoot, no gh.
func githubOAuth(projects, base, gitRoot string) func(*Config) {
	return func(c *Config) {
		c.ProjectsDir = projects
		c.Github.ClientID, c.Github.APIURL, c.Github.WebURL = "cid", base, base
		c.Github.GitURL = "file://" + gitRoot
		c.Github.GhPath = "/nonexistent/orso-test/gh"
		c.Github.GetCacheTTL = 0
	}
}

// githubCLI is tests/github.rs cli_config: no client id, nothing reachable, gh at ghPath.
func githubCLI(projects, gitRoot, ghPath, globalConfig string) func(*Config) {
	return func(c *Config) {
		c.ProjectsDir = projects
		c.Github.ClientID = ""
		c.Github.APIURL, c.Github.WebURL = "http://127.0.0.1:1", "http://127.0.0.1:1"
		c.Github.GitURL = "file://" + gitRoot
		c.Github.GhPath = ghPath
		c.Github.GitGlobalConfig = globalConfig
		c.Github.GetCacheTTL = 0
	}
}

// githubFakeGh writes a gh into dir; loggedIn == false behaves like a logged-out gh (exit 4).
func githubFakeGh(t *testing.T, dir string, loggedIn bool) string {
	t.Helper()
	os.MkdirAll(dir, 0o755)
	script := "echo 'To get started with GitHub CLI, please run:  gh auth login' >&2\nexit 4"
	if loggedIn {
		script = `echo "$@" >> "$0.calls"
case "$1 $2" in
  "api user") printf '%s' '` + githubAdaJSON + `' ;;
  "api /user/repos?per_page=100&sort=pushed") printf '%s' '` + githubReposJSON + `' ;;
  "auth git-credential") cat >/dev/null; printf 'username=x-access-token\npassword=tok\n' ;;
  *) echo "unexpected: $*" >&2; exit 2 ;;
esac`
	}
	path := filepath.Join(dir, "gh")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// githubCall sends an authorized request with an optional JSON body and decodes the reply.
func githubCall(t *testing.T, d *Daemon, method, target string, body any) (int, map[string]any) {
	t.Helper()
	var r *http.Request
	if body == nil {
		r = httptest.NewRequest(method, target, nil)
	} else {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, target, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	}
	r.Host = "127.0.0.1"
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	d.Handler.ServeHTTP(w, r)
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func githubJSON(v any) string { b, _ := json.Marshal(v); return string(b) }

func githubErrCode(body map[string]any) any {
	e, _ := body["error"].(map[string]any)
	return e["code"]
}

func githubSignIn(t *testing.T, d *Daemon) {
	t.Helper()
	githubCall(t, d, "POST", "/api/github/device", nil)
	githubCall(t, d, "POST", "/api/github/device/poll", nil)
	if _, body := githubCall(t, d, "POST", "/api/github/device/poll", nil); body["status"] != "signedIn" {
		t.Fatalf("sign-in: %v", body)
	}
}

func githubCloneSite(t *testing.T, d *Daemon) map[string]any {
	t.Helper()
	s, info := githubCall(t, d, "POST", "/api/github/clone", map[string]any{"repo": "acme/site"})
	if s != http.StatusCreated {
		t.Fatalf("clone: %d %v", s, info)
	}
	return info
}

// Port of tests/github/github.rs::sign_in_open_repo_and_author_commits.
func TestSignInOpenRepoAndAuthorCommits(t *testing.T) {
	tmp := t.TempDir()
	projects, gitRoot := filepath.Join(tmp, "projects"), filepath.Join(tmp, "git")
	githubBareRepo(t, gitRoot)
	gh := githubFakeServer(t, false)
	d := newDaemon(t, githubOAuth(projects, gh.URL, gitRoot))

	s, body := githubCall(t, d, "GET", "/api/github/status", nil)
	if s != 200 || githubJSON(body) != `{"configured":true,"deviceFlow":true,"source":null,"user":null}` {
		t.Fatalf("status before sign-in: %d %v", s, body)
	}
	// Opening a repo needs a session.
	if s, body := githubCall(t, d, "POST", "/api/github/clone", map[string]any{"repo": "acme/site"}); s != 400 || githubErrCode(body) != "GITHUB_ERR" {
		t.Fatalf("clone signed out: %d %v", s, body)
	}
	s, body = githubCall(t, d, "POST", "/api/github/device", nil)
	if s != 200 || body["userCode"] != "ABCD-1234" || body["interval"] != float64(5) {
		t.Fatalf("device: %d %v", s, body)
	}
	if _, body := githubCall(t, d, "POST", "/api/github/device/poll", nil); githubJSON(body) != `{"status":"pending"}` {
		t.Fatalf("first poll: %v", body)
	}
	_, body = githubCall(t, d, "POST", "/api/github/device/poll", nil)
	user, _ := body["user"].(map[string]any)
	if body["status"] != "signedIn" || user["login"] != "ada" || user["avatarUrl"] != "https://avatars.example/ada.png" {
		t.Fatalf("second poll: %v", body)
	}
	session := filepath.Join(projects, ".orso", "github.json")
	fi, err := os.Stat(session)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("session file mode %o, want 600", fi.Mode().Perm())
	}
	if _, body := githubCall(t, d, "GET", "/api/github/repos", nil); githubJSON(body["repos"]) != githubWantRepos {
		t.Fatalf("repos: %v", body)
	}
	if s, body := githubCall(t, d, "POST", "/api/github/clone", map[string]any{"repo": "../etc"}); s != 400 || githubErrCode(body) != "BADREQ" {
		t.Fatalf("clone ../etc: %d %v", s, body)
	}

	info := githubCloneSite(t, d)
	if info["id"] != "site" || info["repo"] != "acme/site" {
		t.Fatalf("clone info: %v", info)
	}
	dir := filepath.Join(projects, "site")
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		t.Fatal("clone has no package.json:", err)
	}
	if n := githubGit(t, dir, "config", "--local", "user.name"); n != "Ada Lovelace" {
		t.Fatalf("user.name %q", n)
	}
	if e := githubGit(t, dir, "config", "--local", "user.email"); e != "42+ada@users.noreply.github.com" {
		t.Fatalf("user.email %q", e)
	}
	origin := githubGit(t, dir, "remote", "get-url", "origin")
	if !strings.HasSuffix(origin, "acme/site.git") {
		t.Fatalf("origin %q", origin)
	}
	// The token was only in the environment of the clone.
	cfg, _ := os.ReadFile(filepath.Join(dir, ".git", "config"))
	if strings.Contains(string(cfg), "extraheader") {
		t.Fatalf("extraheader in .git/config:\n%s", cfg)
	}
	for _, leak := range []string{"eC1hY2Nlc3MtdG9rZW46dG9r", "tok@"} {
		if strings.Contains(string(cfg), leak) || strings.Contains(origin, leak) {
			t.Fatalf("token leaked: %s", leak)
		}
	}

	// New template projects are authored by the signed-in user too.
	_, made := githubCall(t, d, "POST", "/api/projects", map[string]any{"name": "Fresh"})
	id, _ := made["id"].(string)
	if id == "" {
		t.Fatalf("create: %v", made)
	}
	if a := githubGit(t, filepath.Join(projects, id), "log", "-1", "--format=%an"); a != "Ada Lovelace" {
		t.Fatalf("author %q", a)
	}

	// The session survives a daemon restart.
	d.Close()
	again := newDaemon(t, githubOAuth(projects, gh.URL, gitRoot))
	_, body = githubCall(t, again, "GET", "/api/github/status", nil)
	user, _ = body["user"].(map[string]any)
	if user["login"] != "ada" || body["source"] != "oauth" {
		t.Fatalf("status after restart: %v", body)
	}
	if s, _ := githubCall(t, again, "POST", "/api/github/signout", nil); s != 200 {
		t.Fatalf("signout: %d", s)
	}
	if _, body := githubCall(t, again, "GET", "/api/github/status", nil); body["user"] != nil {
		t.Fatalf("still signed in: %v", body)
	}
	if _, err := os.Stat(session); !os.IsNotExist(err) {
		t.Fatal("session file kept after sign-out")
	}
	if n := githubGit(t, dir, "config", "--local", "user.name"); n != "orso" {
		t.Fatalf("user.name after sign-out %q", n)
	}
}

// Port of tests/github/github.rs::publish_pushes_and_merges_the_change_without_cleaning_up.
func TestPublishPushesAndMergesTheChangeWithoutCleaningUp(t *testing.T) {
	tmp := t.TempDir()
	projects, gitRoot := filepath.Join(tmp, "projects"), filepath.Join(tmp, "git")
	githubBareRepo(t, gitRoot)
	gh := githubFakeServer(t, false)
	d := newDaemon(t, githubOAuth(projects, gh.URL, gitRoot))
	githubSignIn(t, d)
	githubCloneSite(t, d)
	dir := filepath.Join(projects, "site")
	githubGit(t, dir, "branch", "content/launch-week")
	publish := func() (int, map[string]any) {
		return githubCall(t, d, "POST", "/api/changes/content%2Flaunch-week/publish", map[string]any{"project": "site"})
	}

	// GitHub refusing the merge says GitHub's reason, with a link to the pull request
	// (drafts instead of tasks, F6.5).
	s, body := publish()
	e, _ := body["error"].(map[string]any)
	if s != 409 || e["message"] != "Couldn't publish. GitHub says: Pull Request is not mergeable" || e["reason"] != "merge_refused" ||
		githubJSON(e["details"]) != `[{"message":"https://github.com/acme/site/pull/4","path":["prUrl"]}]` {
		t.Fatalf("refused publish: %d %v", s, body)
	}

	s, body = publish()
	// mergeSha is the commit whose deploy ships the change, so the app can tell when it's live.
	want := `{"pr":{"mergeSha":"def","number":4,"squashUnavailable":false,"state":"merged","url":"https://github.com/acme/site/pull/4"}}`
	if s != 200 || githubJSON(body) != want {
		t.Fatalf("publish: %d %s", s, githubJSON(body))
	}
	sent := gh.sentMerges()
	if len(sent) != 2 {
		t.Fatalf("merge calls: %v", sent)
	}
	// No orso.json: a squash, titled like GitHub's own.
	for _, b := range sent {
		var got map[string]any
		json.Unmarshal([]byte(b), &got)
		if githubJSON(got) != `{"commit_title":"Launch week (#4)","merge_method":"squash"}` {
			t.Fatalf("merge body %s", b)
		}
	}
	// Cleaning up is still the Clean up button's job: the local change is untouched.
	if b := githubGit(t, dir, "branch", "--list", "content/launch-week"); strings.TrimSpace(strings.TrimPrefix(b, "*")) != "content/launch-week" {
		t.Fatalf("branch list %q", b)
	}
	if b := githubGit(t, dir, "branch", "--show-current"); b != "main" {
		t.Fatalf("current branch %q", b)
	}
}

// Port of tests/github/github.rs::expired_token_signs_out_on_repos.
func TestExpiredTokenSignsOutOnReposAndResetsTheProjectsAuthor(t *testing.T) {
	tmp := t.TempDir()
	projects := filepath.Join(tmp, "projects")
	gh := githubFakeServer(t, true)
	d := newDaemon(t, githubOAuth(projects, gh.URL, filepath.Join(tmp, "git")))
	githubSignIn(t, d)
	_, made := githubCall(t, d, "POST", "/api/projects", map[string]any{"name": "Fresh"})
	id, _ := made["id"].(string)
	if id == "" {
		t.Fatalf("create: %v", made)
	}
	fresh := filepath.Join(projects, id)
	if n := githubGit(t, fresh, "config", "--local", "user.name"); n != "Ada Lovelace" {
		t.Fatalf("user.name %q", n)
	}

	if s, body := githubCall(t, d, "GET", "/api/github/repos", nil); s != 400 || githubErrCode(body) != "GITHUB_ERR" {
		t.Fatalf("repos: %d %v", s, body)
	}
	if _, body := githubCall(t, d, "GET", "/api/github/status", nil); body["user"] != nil {
		t.Fatalf("still signed in: %v", body)
	}
	if _, err := os.Stat(filepath.Join(projects, ".orso", "github.json")); !os.IsNotExist(err) {
		t.Fatal("session file kept")
	}
	if n := githubGit(t, fresh, "config", "--local", "user.name"); n != "orso" {
		t.Fatalf("user.name after expiry %q", n)
	}
}

// Port of tests/github/github.rs::github_endpoints_require_auth.
func TestEveryGithubRouteRequiresTheToken(t *testing.T) {
	d := newDaemon(t, nil)
	for _, r := range []struct{ method, path string }{
		{"GET", "/api/github/status"},
		{"POST", "/api/github/device"},
		{"POST", "/api/github/device/poll"},
		{"POST", "/api/github/signout"},
		{"GET", "/api/github/repos"},
		{"POST", "/api/github/clone"},
	} {
		res := do(d, r.method, r.path, nil)
		if res.StatusCode != 401 {
			t.Errorf("%s %s without the token: %d", r.method, r.path, res.StatusCode)
		} else if c := errorCode(t, res); c != "UNAUTH" {
			t.Errorf("%s %s: code %q", r.method, r.path, c)
		}
	}
	if s, _ := githubCall(t, d, "GET", "/api/github/status", nil); s != 200 {
		t.Fatalf("status with the token: %d", s)
	}
}

// Port of tests/github/github.rs::project_named_clone_can_still_be_deleted.
func TestAProjectNamedCloneCanStillBeDeleted(t *testing.T) {
	d := newDaemon(t, nil)
	s, made := githubCall(t, d, "POST", "/api/projects", map[string]any{"name": "Clone"})
	if s != 201 || made["id"] != "clone" {
		t.Fatalf("create: %d %v", s, made)
	}
	if s, body := githubCall(t, d, "DELETE", "/api/projects/clone?confirm=true", nil); s != 200 {
		t.Fatalf("delete: %d %v", s, body)
	}
}

// Port of tests/github/github.rs::cli_login_signs_in_lists_repos_and_clones_without_storing_a_token.
func TestCLILoginSignsInListsReposAndClonesWithoutStoringAToken(t *testing.T) {
	tmp := t.TempDir()
	projects, gitRoot := filepath.Join(tmp, "projects"), filepath.Join(tmp, "git")
	githubBareRepo(t, gitRoot)
	gh := githubFakeGh(t, filepath.Join(tmp, "bin"), true)
	global := filepath.Join(tmp, "gitconfig")
	os.WriteFile(global, []byte("[user]\n\tname = Ada Global\n\temail = ada@example.com\n"), 0o644)
	d := newDaemon(t, githubCLI(projects, gitRoot, gh, global))

	want := `{"configured":true,"deviceFlow":false,"source":"cli","user":{"avatarUrl":"https://avatars.example/ada.png","id":42,"login":"ada","name":"Ada Lovelace"}}`
	if _, body := githubCall(t, d, "GET", "/api/github/status", nil); githubJSON(body) != want {
		t.Fatalf("status: %s", githubJSON(body))
	}
	if _, body := githubCall(t, d, "GET", "/api/github/repos", nil); githubJSON(body["repos"]) != githubWantRepos {
		t.Fatalf("repos: %v", body)
	}
	githubCloneSite(t, d)
	dir := filepath.Join(projects, "site")
	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		t.Fatal("clone has no package.json:", err)
	}
	// Authored as the machine's own git identity.
	if n := githubGit(t, dir, "config", "--local", "user.name"); n != "Ada Global" {
		t.Fatalf("user.name %q", n)
	}
	if e := githubGit(t, dir, "config", "--local", "user.email"); e != "ada@example.com" {
		t.Fatalf("user.email %q", e)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, ".git", "config"))
	for _, leak := range []string{"credential", "extraheader", "tok"} {
		if strings.Contains(string(cfg), leak) {
			t.Fatalf("%q in .git/config:\n%s", leak, cfg)
		}
	}
	// Nothing was persisted: no session file.
	if _, err := os.Stat(filepath.Join(projects, ".orso", "github.json")); !os.IsNotExist(err) {
		t.Fatal("a session file was stored")
	}
}

// Port of tests/github/github.rs::logged_out_cli_is_not_signed_in.
func TestALoggedOutCLIIsNotSignedInAndCannotClone(t *testing.T) {
	tmp := t.TempDir()
	gitRoot := filepath.Join(tmp, "git")
	githubBareRepo(t, gitRoot) // so only the missing sign-in can stop the clone
	gh := githubFakeGh(t, filepath.Join(tmp, "bin"), false)
	d := newDaemon(t, githubCLI(filepath.Join(tmp, "projects"), gitRoot, gh, filepath.Join(tmp, "no-such-gitconfig")))
	if _, body := githubCall(t, d, "GET", "/api/github/status", nil); githubJSON(body) != `{"configured":false,"deviceFlow":false,"source":null,"user":null}` {
		t.Fatalf("status: %v", body)
	}
	if s, body := githubCall(t, d, "GET", "/api/github/repos", nil); s != 400 || githubErrCode(body) != "GITHUB_ERR" {
		t.Fatalf("repos: %d %v", s, body)
	}
	if s, body := githubCall(t, d, "POST", "/api/github/clone", map[string]any{"repo": "acme/site"}); s != 400 {
		t.Fatalf("clone: %d %v", s, body)
	}
}

// Port of tests/github/github.rs::status_applies_the_cli_identity_to_existing_projects.
func TestStatusAppliesTheCLIIdentityToExistingProjects(t *testing.T) {
	tmp := t.TempDir()
	projects, gitRoot := filepath.Join(tmp, "projects"), filepath.Join(tmp, "git")
	gh := githubFakeGh(t, filepath.Join(tmp, "bin"), true)
	global := filepath.Join(tmp, "gitconfig")
	os.WriteFile(global, nil, 0o644)
	// The project is made while gh is missing (orso identity), then gh appears.
	noGh := newDaemon(t, githubCLI(projects, gitRoot, "/nonexistent/orso-test/gh", filepath.Join(tmp, "no-such-gitconfig")))
	_, made := githubCall(t, noGh, "POST", "/api/projects", map[string]any{"name": "Fresh"})
	id, _ := made["id"].(string)
	if id == "" {
		t.Fatalf("create: %v", made)
	}
	fresh := filepath.Join(projects, id)
	if n := githubGit(t, fresh, "config", "--local", "user.name"); n != "orso" {
		t.Fatalf("user.name without gh %q", n)
	}
	noGh.Close()
	d := newDaemon(t, githubCLI(projects, gitRoot, gh, global))
	githubCall(t, d, "GET", "/api/github/status", nil)
	if n := githubGit(t, fresh, "config", "--local", "user.name"); n != "Ada Lovelace" {
		t.Fatalf("user.name after status %q", n)
	}
}

// Port of tests/github/github.rs::deploy_status_reports_the_merged_commits_checks.
func TestDeployStatusReportsTheMergedCommitsChecks(t *testing.T) {
	tmp := t.TempDir()
	projects, gitRoot := filepath.Join(tmp, "projects"), filepath.Join(tmp, "git")
	githubBareRepo(t, gitRoot)
	gh := githubFakeServer(t, false)
	d := newDaemon(t, githubOAuth(projects, gh.URL, gitRoot))
	githubSignIn(t, d)
	githubCloneSite(t, d)

	// The fake checks answer by the sha's first character.
	for _, c := range []struct{ initial, want string }{{"a", "live"}, {"b", "building"}, {"c", "failed"}, {"d", "unknown"}, {"e", "not_set_up"}} {
		s, body := githubCall(t, d, "GET", "/api/projects/site/deploy?sha="+strings.Repeat(c.initial, 40), nil)
		if s != 200 || body["state"] != c.want {
			t.Errorf("%s: %d %v, want state %s", c.initial, s, body, c.want)
		}
	}
	// A sha that can't name a deploy is a bad request, not a silent "unknown".
	if s, body := githubCall(t, d, "GET", "/api/projects/site/deploy?sha=nope", nil); s != 400 || githubErrCode(body) != "BADREQ" {
		t.Fatalf("bad sha: %d %v", s, body)
	}
}

// Port of tests/github/github.rs::deploy_url_reports_a_building_or_failed_deploy_and_refuses_a_bad_sha.
func TestDeployURLReportsABuildingOrFailedDeployAndRefusesABadSha(t *testing.T) {
	tmp := t.TempDir()
	projects, gitRoot := filepath.Join(tmp, "projects"), filepath.Join(tmp, "git")
	githubBareRepo(t, gitRoot)
	gh := githubFakeServer(t, false)
	d := newDaemon(t, githubOAuth(projects, gh.URL, gitRoot))
	githubSignIn(t, d)
	githubCloneSite(t, d)

	// The fake GitHub knows no deployments, so no link; its checks (by the sha's first
	// character) say whether a deploy is still building or failed. Never an error.
	for _, c := range []struct{ initial, want string }{{"b", "building"}, {"c", "failed"}, {"d", "unknown"}, {"e", "not_set_up"}} {
		s, body := githubCall(t, d, "GET", "/api/projects/site/deploy-url?sha="+strings.Repeat(c.initial, 40), nil)
		if want := `{"state":"` + c.want + `","url":null}`; s != 200 || githubJSON(body) != want {
			t.Errorf("%s: %d %s, want %s", c.initial, s, githubJSON(body), want)
		}
	}
	if s, body := githubCall(t, d, "GET", "/api/projects/site/deploy-url?sha=nope", nil); s != 400 {
		t.Fatalf("bad sha: %d %v", s, body)
	}
}

// Port of tests/settings/setup_status.rs::a_saved_github_session_counts_as_signed_in.
func TestASavedGithubSessionCountsAsSignedInForSetup(t *testing.T) {
	tmp := t.TempDir()
	projects := filepath.Join(tmp, "projects")
	os.MkdirAll(filepath.Join(projects, ".orso"), 0o755)
	session := `{"token":"tok","user":{"login":"ada","id":42,"name":null,"avatarUrl":""}}`
	if err := os.WriteFile(filepath.Join(projects, ".orso", "github.json"), []byte(session), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := t.TempDir()
	d := newDaemon(t, func(c *Config) { c.ProjectsDir = projects; c.SearchPath = &empty })
	s, body := githubCall(t, d, "GET", "/api/setup/status", nil)
	if s != 200 || body["githubSignedIn"] != true {
		t.Fatalf("setup status: %d githubSignedIn=%v", s, body["githubSignedIn"])
	}
}
