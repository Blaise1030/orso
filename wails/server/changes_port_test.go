package server

// Whole-daemon ports of tests/changes/*.rs rows that need the real wails/github client against a
// fake GitHub REST server (httptest), or the real chat routes: the fixture lives here, the
// tests in changes_*_port_test.go.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/projects"
)

// changesGit runs git in dir as Ada and returns its trimmed stdout.
func changesGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Ada", "-c", "user.email=ada@example.com",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, stderr.String())
	}
	return strings.TrimSpace(string(out))
}

func changesGitOK(dir string, args ...string) bool {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	return cmd.Run() == nil
}

func changesRefExists(dir, ref string) bool {
	return changesGitOK(dir, "rev-parse", "--verify", "--quiet", ref)
}

// changesMarked: the branch carries the picked-up task marker (Rust `marked`).
func changesMarked(dir, branch string) bool {
	return changesGitOK(dir, "config", "--get", "branch."+branch+".orsoTask")
}

func changesCommitFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	changesGit(t, dir, "add", name)
	changesGit(t, dir, "commit", "-q", "-m", "edit "+name)
}

// changesDaemon is the real composition over projectsDir, with auth off (like the Rust tests'
// no_auth) and GitHub configured by gh.
func changesDaemon(t *testing.T, projectsDir string, gh github.Config) *Daemon {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("ORSO_RUNTIME_DIR", tmp+"/runtime")
	d, err := New(Config{ProjectsDir: projectsDir, NoAuth: true, Token: token, AgentsConfig: tmp + "/agents.json",
		Github: gh, HookExe: "orso", RuntimeDir: tmp + "/runtime", Version: "test", NoDevServers: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

// changesCall sends one request to d (body as JSON when not nil) and decodes the JSON answer.
func changesCall(t *testing.T, d *Daemon, method, target string, body any) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, target, r)
	req.Host = "127.0.0.1"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	w := httptest.NewRecorder()
	d.Handler.ServeHTTP(w, req)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

// changesFakeGitHub is GitHub's REST API for acme/site: open pulls (answered as listed, or
// failing), PR reviews, PR creation and master's tip. It records every "METHOD path".
type changesFakeGitHub struct {
	srv      *httptest.Server
	mu       sync.Mutex
	pulls    []map[string]any
	fail     bool
	requests []string
	created  map[string]any
}

func changesNewFakeGitHub(t *testing.T) *changesFakeGitHub {
	g := &changesFakeGitHub{}
	g.srv = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.srv.Close)
	return g
}

func (g *changesFakeGitHub) set(fail bool, pulls ...map[string]any) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.fail, g.pulls = fail, pulls
}

func (g *changesFakeGitHub) seen() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]string(nil), g.requests...)
}

func (g *changesFakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.requests = append(g.requests, r.Method+" "+r.URL.Path)
	w.Header().Set("Content-Type", "application/json")
	reply := func(status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	switch {
	case r.Method == "GET" && r.URL.Path == "/repos/acme/site/pulls":
		if g.fail {
			reply(500, map[string]any{"message": "boom"})
			return
		}
		items := []map[string]any{}
		q := r.URL.Query()
		if page, _ := strconv.Atoi(q.Get("page")); page <= 1 {
			for _, pr := range g.pulls {
				if head := q.Get("head"); head == "" || head == "acme:"+pr["head"].(map[string]any)["ref"].(string) {
					items = append(items, pr)
				}
			}
		}
		reply(200, items)
	case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/repos/acme/site/pulls/") && strings.HasSuffix(r.URL.Path, "/reviews"):
		reply(200, []any{})
	case r.Method == "POST" && r.URL.Path == "/repos/acme/site/pulls":
		_ = json.NewDecoder(r.Body).Decode(&g.created)
		reply(201, map[string]any{"number": 1, "html_url": "https://github.com/acme/site/pull/1", "title": "Launch", "draft": true})
	case r.Method == "GET" && r.URL.Path == "/repos/acme/site/branches/master":
		reply(200, map[string]any{"name": "master", "commit": map[string]any{"sha": strings.Repeat("0", 40)}})
	default:
		reply(404, map[string]any{"message": "Not Found"})
	}
}

// changesTaskPR is an open PR labelled orso on branch in acme/site (Rust task_pr).
func changesTaskPR(number int, title, branch, sha string) map[string]any {
	return map[string]any{
		"number": number, "title": title, "html_url": "https://github.com/acme/site/pull/" + strconv.Itoa(number),
		"draft": false, "state": "open", "labels": []any{map[string]any{"name": "orso"}},
		"user": map[string]any{"login": "bob"},
		"head": map[string]any{"ref": branch, "sha": sha, "repo": map[string]any{"full_name": "acme/site"}},
	}
}

// changesLabelledPR is changesTaskPR with these labels (Rust labelled_pr).
func changesLabelledPR(number int, branch string, labels ...string) map[string]any {
	pr := changesTaskPR(number, "PR "+strconv.Itoa(number), branch, "s")
	list := []any{}
	for _, l := range labels {
		list = append(list, map[string]any{"name": l})
	}
	pr["labels"] = list
	return pr
}

// changesProject is a daemon signed in as ada (token "tok") with acme/site cloned from the bare
// repo remote, under tmp/git (the daemon's GitHub git URL unless changed).
type changesProject struct {
	d                    *Daemon
	gh                   *changesFakeGitHub
	tmp, id, dir, remote string
	projectsDir, gitRoot string
}

// changesGithubProject clones acme/site, whose only branch is live, into a signed-in daemon.
// gitURL "" is the file:// root the project is cloned from.
func changesGithubProject(t *testing.T, live, gitURL string) *changesProject {
	t.Helper()
	tmp := t.TempDir()
	p := &changesProject{tmp: tmp, projectsDir: filepath.Join(tmp, "projects"), gitRoot: filepath.Join(tmp, "git")}
	src := filepath.Join(p.gitRoot, "src")
	_ = os.MkdirAll(src, 0o755)
	_ = os.MkdirAll(filepath.Join(p.gitRoot, "acme"), 0o755)
	changesGit(t, src, "init", "-q", "-b", live)
	changesCommitFile(t, src, "README.md", "hello\n")
	changesGit(t, p.gitRoot, "clone", "-q", "--bare", src, "acme/site.git")
	p.remote = filepath.Join(p.gitRoot, "acme/site.git")
	state := filepath.Join(p.projectsDir, projects.StateDir)
	_ = os.MkdirAll(state, 0o755)
	session := `{"token":"tok","user":{"login":"ada","id":42,"name":"Ada","avatarUrl":""}}`
	if err := os.WriteFile(filepath.Join(state, "github.json"), []byte(session), 0o600); err != nil {
		t.Fatal(err)
	}
	p.gh = changesNewFakeGitHub(t)
	if gitURL == "" {
		gitURL = "file://" + p.gitRoot
	}
	cfg := github.Config{ClientID: "cid", APIURL: p.gh.srv.URL, WebURL: p.gh.srv.URL, GitURL: gitURL,
		GhPath: filepath.Join(tmp, "no-gh"), GitGlobalConfig: filepath.Join(tmp, "no-gitconfig")}
	p.d = changesDaemon(t, p.projectsDir, cfg)
	info, err := p.d.registry.CreateFrom("site", projects.Source{Repo: "acme/site", URL: "file://" + p.remote}, projects.OrsoIdentity())
	if err != nil {
		t.Fatal(err)
	}
	p.id, p.dir = info.ID, filepath.Join(p.projectsDir, info.ID)
	changesGit(t, p.dir, "config", "user.name", "Ada")
	changesGit(t, p.dir, "config", "user.email", "ada@example.com")
	return p
}

// changesPushTeammateBranch: a teammate pushes branch (one commit adding file) to the remote.
func changesPushTeammateBranch(t *testing.T, p *changesProject, branch, file string) {
	t.Helper()
	work := filepath.Join(p.tmp, "teammate-"+strings.ReplaceAll(branch, "/", "-"))
	changesGit(t, p.tmp, "clone", "-q", p.remote, work)
	changesCommitFile(t, work, file, branch+"\n")
	changesGit(t, work, "push", "-q", "origin", "HEAD:refs/heads/"+branch)
}

// changesRemoteTasksProject is Rust github_project: on a pushed local change content/launch,
// with a teammate's content/fix-typo on the remote only.
func changesRemoteTasksProject(t *testing.T, gitURL string) *changesProject {
	t.Helper()
	p := changesGithubProject(t, "main", gitURL)
	c, err := changes.Create(p.dir, "New post: Launch")
	if err != nil {
		t.Fatal(err)
	}
	changesCommitFile(t, p.dir, "launch.md", "launch\n")
	if err := changes.Push(p.dir, c.Branch, c.Branch, nil); err != nil {
		t.Fatal(err)
	}
	changesPushTeammateBranch(t, p, "content/fix-typo", "typo.md")
	return p
}

func (p *changesProject) call(t *testing.T, method, target string, body any) (int, map[string]any) {
	t.Helper()
	return changesCall(t, p.d, method, target, body)
}

func (p *changesProject) current(t *testing.T) string {
	return changesGit(t, p.dir, "branch", "--show-current")
}

// changesBranches is the branch of every row of a GET /api/changes answer.
func changesBranches(v map[string]any) []string {
	rows, _ := v["changes"].([]any)
	out := []string{}
	for _, r := range rows {
		out = append(out, r.(map[string]any)["branch"].(string))
	}
	return out
}
