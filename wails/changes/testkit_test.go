package changes

// Test seams: a snapshot builder that runs package.json's build script, and a Service with a
// mux, standing in for the daemon's wiring.

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Blaise1030/orso/wails/platform"
	"gopkg.in/yaml.v3"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// shBuilder checks revision out into a throwaway worktree and runs its scripts.build with sh
// (no npm), copying dist/ to out. A failing script is an invalid revision.
func shBuilder(repo, revision, out string, _ time.Duration) error {
	tmp, err := os.MkdirTemp("", "orso-test-build-")
	if err != nil {
		return err
	}
	site := filepath.Join(tmp, "site")
	defer func() {
		exec.Command("git", "-C", repo, "worktree", "remove", "--force", site).Run()
		os.RemoveAll(tmp)
	}()
	if b, err := exec.Command("git", "-C", repo, "worktree", "add", "--detach", "--quiet", site, revision).CombinedOutput(); err != nil {
		return &BuildFailure{Message: string(b)}
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	raw, _ := os.ReadFile(filepath.Join(site, "package.json"))
	_ = json.Unmarshal(raw, &pkg)
	if script := pkg.Scripts["build"]; script != "" {
		cmd := exec.Command("sh", "-c", script)
		cmd.Dir = site
		if b, err := cmd.CombinedOutput(); err != nil {
			return &BuildFailure{Invalid: true, Message: string(b)}
		}
	}
	// Like src/preview/snapshot_build.rs: a build without a page is no preview.
	if _, err := os.Stat(filepath.Join(site, "dist", "index.html")); err != nil {
		return &BuildFailure{Message: "The build produced no pages"}
	}
	return os.CopyFS(out, os.DirFS(filepath.Join(site, "dist")))
}

// httptestOpener serves a snapshot on a loopback httptest server, without a token.
func httptestOpener(h http.Handler) (int, *string, func(), error) {
	srv := httptest.NewServer(h)
	return srv.Listener.Addr().(*net.TCPAddr).Port, nil, srv.Close, nil
}

// newServiceApp is newApp over a Service built from d (projects included).
func newServiceApp(t *testing.T, d Deps) (*app, *Service) {
	s := New(d)
	mux := http.NewServeMux()
	s.Register(mux)
	t.Cleanup(func() { s.Previews.Shutdown() })
	return &app{t, mux}, s
}

func asErr(err error, target **platform.Error) bool { return errors.As(err, target) }

// fakePR is one pull request on the fake GitHub.
type fakePR struct {
	Number uint64
	Title  string
	Branch string
	SHA    string
	State  string // "open" (default) or "closed"
	Merged bool
	Draft  bool
	Labels []string // default ["orso"]
	Repo   string   // the head's repo; default acme/site
}

func (p fakePR) state() string {
	switch {
	case p.Merged:
		return PRMerged
	case p.State == "closed":
		return PRClosed
	case p.Draft:
		return PRDraft
	}
	return PROpen
}

// fakeGitHub stands in for wails/github: its PRs, and how GitHub answers (ok, fail or hang).
type fakeGitHub struct {
	mu       sync.Mutex
	signedIn bool
	mode     string
	pulls    []fakePR
	hits     atomic.Int64
	merges   atomic.Int64 // MergePR calls
	closed   []uint64
	closeErr error
	env      []string
}

func (g *fakeGitHub) set(mode string, pulls ...fakePR) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.mode, g.pulls = mode, pulls
}

func (g *fakeGitHub) signOut() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.signedIn = false
}

// call is one request to the fake API: its PRs, or the configured failure.
func (g *fakeGitHub) call() ([]fakePR, error) {
	g.hits.Add(1)
	g.mu.Lock()
	mode, pulls := g.mode, append([]fakePR(nil), g.pulls...)
	g.mu.Unlock()
	switch mode {
	case "fail":
		return nil, githubErr("GitHub API error 500: boom")
	case "hang":
		time.Sleep(30 * time.Second)
		return nil, nil
	}
	return pulls, nil
}

func (g *fakeGitHub) find(branch string) (*fakePR, error) {
	pulls, err := g.call()
	for i := range pulls {
		if pulls[i].Branch == branch {
			return &pulls[i], err
		}
	}
	return nil, err
}

func (g *fakeGitHub) SignedIn() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.signedIn
}

func (g *fakeGitHub) SignInUnclear() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return !g.signedIn && g.mode == "fail"
}

func (g *fakeGitHub) GitEnv() ([]string, error) {
	if !g.SignedIn() {
		return nil, notSignedIn()
	}
	return g.env, nil
}

func (g *fakeGitHub) Identity() Identity { return Identity{Name: "Ada", Email: "ada@example.com"} }

// OpenTaskPulls filters like src/github open_task_pulls: open, unmerged, a content/* head or
// one of labels (any case), from this repo, never the default branch live.
func (g *fakeGitHub) OpenTaskPulls(repo string, labels []string, live string) ([]TaskPull, error) {
	pulls, err := g.call()
	if err != nil {
		return nil, err
	}
	out := []TaskPull{}
	for _, p := range pulls {
		lbls := p.Labels
		if lbls == nil {
			lbls = []string{"orso"}
		}
		task := strings.HasPrefix(p.Branch, "content/")
		for _, l := range lbls {
			for _, want := range labels {
				task = task || strings.EqualFold(l, want)
			}
		}
		head := p.Repo
		if head == "" {
			head = repo
		}
		if p.State == "closed" || p.Merged || !task || !strings.EqualFold(head, repo) || p.Branch == "" || strings.EqualFold(p.Branch, live) {
			continue
		}
		out = append(out, TaskPull{Number: p.Number, Title: p.Title, Branch: p.Branch, Draft: p.Draft,
			URL: fmt.Sprintf("https://github.com/%s/pull/%d", repo, p.Number)})
	}
	return out, nil
}

func (g *fakeGitHub) PRStates(repo string, branches []string, per time.Duration) ([]*PRRef, bool) {
	out, answered := make([]*PRRef, len(branches)), true
	for i, b := range branches {
		if ref, err, ok := within(per, func() (*PRRef, error) { return g.PRRef(repo, b) }); ok && err == nil {
			out[i] = ref
		} else {
			answered = false
		}
	}
	return out, answered
}

func (g *fakeGitHub) PRRef(_, branch string) (*PRRef, error) {
	p, err := g.find(branch)
	if p == nil {
		return nil, err
	}
	return &PRRef{State: p.state(), HeadSHA: p.SHA, Title: p.Title}, nil
}

func (g *fakeGitHub) PRStatus(repo, branch string) (*PRStatus, error) {
	p, err := g.find(branch)
	if p == nil {
		return nil, err
	}
	return &PRStatus{Number: p.Number, URL: fmt.Sprintf("https://github.com/%s/pull/%d", repo, p.Number),
		State: p.state(), Checks: "none", HeadSHA: p.SHA}, nil
}

func (g *fakeGitHub) FindPR(repo, branch string) (*PullRequest, error) {
	p, err := g.find(branch)
	if p == nil || p.State == "closed" || p.Merged {
		return nil, err
	}
	return &PullRequest{Number: p.Number, HTMLURL: fmt.Sprintf("https://github.com/%s/pull/%d", repo, p.Number), Title: p.Title, Draft: p.Draft}, nil
}

func (g *fakeGitHub) CreateDraftPR(string, string, string, string, string, []string) (*PullRequest, error) {
	if _, err := g.call(); err != nil {
		return nil, err
	}
	return nil, githubErr("the fake GitHub opens no pull requests")
}

func (g *fakeGitHub) ClosePR(_, branch string) (*uint64, error) {
	p, err := g.find(branch)
	if err != nil || p == nil || p.State == "closed" || p.Merged {
		return nil, err
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closeErr != nil {
		return nil, g.closeErr
	}
	g.closed = append(g.closed, p.Number)
	for i := range g.pulls {
		if g.pulls[i].Number == p.Number {
			g.pulls[i].State = "closed"
		}
	}
	n := p.Number
	return &n, nil
}

func (g *fakeGitHub) MarkReadyForReview(string, string) (*PRStatus, error) {
	return nil, githubErr("not in the fake")
}
func (g *fakeGitHub) ConvertToDraft(string, string) (*PRStatus, error) {
	return nil, githubErr("not in the fake")
}
func (g *fakeGitHub) MergePR(string, string, string) (*PublishResult, error) {
	g.merges.Add(1)
	return nil, githubErr("not in the fake")
}
func (g *fakeGitHub) MainProtection(string, string) BranchProtection { return ProtectionUnknown }
func (g *fakeGitHub) BranchSettingsURL(repo string) string {
	return "https://github.com/" + repo + "/settings/branches"
}
func (g *fakeGitHub) DeployState(string, string) string               { return DeployUnknown }
func (g *fakeGitHub) PreviewURL(string, string) (*string, error)      { return nil, nil }
func (g *fakeGitHub) LiveURL(string, string, string) (*string, error) { return nil, nil }
func (g *fakeGitHub) WorkerName(string) string                        { return "" }
func (g *fakeGitHub) MainHead(string, string) (string, error) {
	return "", githubErr("not in the fake")
}

// yamlSettings reads prLabels from the project's orso.yml (default ["orso"]).
type yamlSettings struct{}

func (yamlSettings) PRLabels(dir string) []string {
	var s struct {
		PRLabels *[]string `yaml:"prLabels"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "orso.yml"))
	if err != nil || yaml.Unmarshal(raw, &s) != nil || s.PRLabels == nil {
		return []string{"orso"}
	}
	return *s.PRLabels
}
func (yamlSettings) MergeMethod(string) string             { return "squash" }
func (yamlSettings) Folders(string) (root, install string) { return ".", "." }

// ghProject is a signed-in daemon with acme/site cloned from tmp/git/acme/site.git into dir, on
// a pushed change content/launch with launch.md.
type ghProject struct {
	*app
	svc    *Service
	gh     *fakeGitHub
	tmp    string
	dir    string
	remote string
}

func newGHProject(t *testing.T) *ghProject {
	tmp := t.TempDir()
	gitRoot := filepath.Join(tmp, "git")
	os.MkdirAll(filepath.Join(gitRoot, "acme"), 0o755)
	seedRepo(t, filepath.Join(gitRoot, "src"))
	gitCLI(t, gitRoot, "clone", "-q", "--bare", filepath.Join(gitRoot, "src"), "acme/site.git")
	remote := filepath.Join(gitRoot, "acme/site.git")
	dir := filepath.Join(tmp, "projects", "site")
	gitCLI(t, tmp, "clone", "-q", "file://"+remote, dir)
	gitCLI(t, dir, "config", "user.name", "Ada")
	gitCLI(t, dir, "config", "user.email", "ada@example.com")
	c := must(Create(dir, "New post: Launch"))
	commitFile(t, dir, "launch.md", "launch\n", "checkpoint: launch.md")
	must(0, Push(dir, c.Branch, c.Branch, nil))
	gh := &fakeGitHub{signedIn: true}
	a, svc := newServiceApp(t, Deps{Projects: platform.ProjectMap{"site": {Dir: dir, Repo: "acme/site"}},
		GitHub: gh, Settings: yamlSettings{}, StateDir: filepath.Join(tmp, "state")})
	return &ghProject{a, svc, gh, tmp, dir, remote}
}

// pushTeammateBranch: a teammate pushes file on a new branch off remote's main; its tip.
func pushTeammateBranch(t *testing.T, tmp, remote, branch, file string) string {
	work := filepath.Join(tmp, "teammate-"+strings.ReplaceAll(branch, "/", "-"))
	gitCLI(t, tmp, "clone", "-q", remote, work)
	gitCLI(t, work, "config", "user.name", "Bob")
	gitCLI(t, work, "config", "user.email", "bob@example.com")
	commitFile(t, work, file, branch+"\n", "add "+file)
	gitCLI(t, work, "push", "-q", "origin", "HEAD:refs/heads/"+branch)
	return gitCLI(t, work, "rev-parse", "HEAD")
}

func refExists(dir, name string) bool {
	return exec.Command("git", "-C", dir, "rev-parse", "--verify", "-q", name).Run() == nil
}

func projectsOf(dir, repo string) platform.Projects {
	return platform.ProjectMap{"site": {Dir: dir, Repo: repo}}
}
