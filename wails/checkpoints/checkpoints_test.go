package checkpoints

// Ports of tests/checkpoints/checkpoints.rs (the /api/tree and /api/file cases live in
// wails/files) and the src/checkpoints/http.rs unit tests.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/files"
	"github.com/Blaise1030/orso/wails/platform"
)

const welcome = "src/content/posts/hello-orso.md"

func gitCLI(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// fakeScope stands in for settings.SitePrefix: orso.json's root when it is an existing folder.
func fakeScope(dir string) string {
	var s struct{ Root string }
	b, err := os.ReadFile(filepath.Join(dir, "orso.json"))
	if err != nil || json.Unmarshal(b, &s) != nil || s.Root == "" || s.Root == "." {
		return ""
	}
	if fi, err := os.Stat(filepath.Join(dir, s.Root)); err != nil || !fi.IsDir() {
		return ""
	}
	return s.Root + "/"
}

// project stands in for a scaffolded starter: a repo committed as "orso" with an initial commit.
func project(t *testing.T) (http.Handler, string, platform.Projects) {
	dir := filepath.Join(t.TempDir(), "site")
	write(t, filepath.Join(dir, welcome), "# Hello orso\n")
	write(t, filepath.Join(dir, "AGENTS.md"), "agents\n")
	write(t, filepath.Join(dir, "package.json"), "{}\n")
	write(t, filepath.Join(dir, ".gitignore"), "node_modules\n")
	gitCLI(t, dir, "init", "-q", "-b", "main")
	gitCLI(t, dir, "config", "user.name", "orso")
	gitCLI(t, dir, "config", "user.email", "orso@localhost")
	gitCLI(t, dir, "add", "-A")
	gitCLI(t, dir, "commit", "-q", "-m", "Initial commit from orso")
	projects := platform.ProjectMap{"site": {Dir: dir}}
	mux := http.NewServeMux()
	Register(mux, projects, fakeScope)
	files.Register(mux, projects)
	return mux, dir, projects
}

func raw(app http.Handler, method, uri string, body any) *httptest.ResponseRecorder {
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, uri, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, uri, nil)
	}
	r.Host = "localhost"
	w := httptest.NewRecorder()
	app.ServeHTTP(w, r)
	return w
}

func call(app http.Handler, method, uri string, body any) (int, map[string]any) {
	w := raw(app, method, uri, body)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func errCode(v map[string]any) any {
	e, _ := v["error"].(map[string]any)
	return e["code"]
}

func TestDirtyTreeCreatesCheckpointAndCleanTreeSkips(t *testing.T) {
	_, dir, _ := project(t)
	base := gitCLI(t, dir, "rev-parse", "HEAD")
	if cp := must(Create(dir, "noop")); cp != nil || gitCLI(t, dir, "rev-list", "--count", "HEAD") != "1" {
		t.Fatal(cp)
	}
	write(t, filepath.Join(dir, welcome), "changed\n")
	write(t, filepath.Join(dir, "src/new.txt"), "new\n")
	os.Remove(filepath.Join(dir, "AGENTS.md"))
	cp := must(Create(dir, "  Update hero\nmore detail"))
	if cp.Summary != "Update hero" || cp.Author != "orso" || cp.Sha != gitCLI(t, dir, "rev-parse", "HEAD") || cp.Sha == base {
		t.Fatal(cp)
	}
	if gitCLI(t, dir, "rev-list", "--count", "HEAD") != "2" || gitCLI(t, dir, "status", "--porcelain") != "" ||
		gitCLI(t, dir, "log", "-1", "--format=%s") != "checkpoint: Update hero" {
		t.Fatal("bad commit")
	}
	gitCLI(t, dir, "config", "user.name", "Ada")
	gitCLI(t, dir, "config", "user.email", "ada@example.com")
	write(t, filepath.Join(dir, "src/ada.txt"), "hi\n")
	if byAda := must(Create(dir, "Ada's edit")); byAda.Author != "Ada" {
		t.Fatal(byAda)
	}
	if cp := must(Create(dir, "again")); cp != nil || gitCLI(t, dir, "rev-list", "--count", "HEAD") != "3" {
		t.Fatal(cp)
	}
}

func TestNoCheckpointWhileAMergeIsUnresolved(t *testing.T) {
	_, dir, _ := project(t)
	gitCLI(t, dir, "checkout", "-q", "-b", "content/a")
	write(t, filepath.Join(dir, welcome), "ours\n")
	must(Create(dir, "ours"))
	gitCLI(t, dir, "checkout", "-q", "main")
	write(t, filepath.Join(dir, welcome), "theirs\n")
	must(Create(dir, "theirs"))
	gitCLI(t, dir, "checkout", "-q", "content/a")
	merge := exec.Command("git", "merge", "main")
	merge.Dir = dir
	if merge.Run() == nil {
		t.Fatal("expected a conflict")
	}
	head := gitCLI(t, dir, "rev-parse", "HEAD")
	if cp := must(Create(dir, "turn end")); cp != nil || gitCLI(t, dir, "rev-parse", "HEAD") != head {
		t.Fatal(cp)
	}
}

func TestLogAndDiffEndpointsMatchGit(t *testing.T) {
	app, dir, _ := project(t)
	write(t, filepath.Join(dir, welcome), "changed\n")
	cp := must(Create(dir, "Edit hero"))

	s, body := call(app, "GET", "/api/checkpoints?project=site", nil)
	list := body["checkpoints"].([]any)
	first, second := list[0].(map[string]any), list[1].(map[string]any)
	if s != 200 || len(list) != 2 || first["sha"] != cp.Sha || first["summary"] != "Edit hero" ||
		first["author"] != "orso" || first["ts"].(float64) <= 1_600_000_000 ||
		!strings.HasPrefix(second["summary"].(string), "Initial commit") || body["root"] != "." || body["head"] != cp.Sha {
		t.Fatal(s, body)
	}

	w := raw(app, "GET", "/api/checkpoints/"+cp.Sha+"/diff?project=site", nil)
	diff := w.Body.String()
	if w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") ||
		!strings.HasPrefix(diff, "diff --git a/src/content/posts/hello-orso.md") || !strings.Contains(diff, "+changed") ||
		strings.TrimRight(diff, "\n") != gitCLI(t, dir, "show", "--format=", "--patch", cp.Sha) {
		t.Fatal(w.Code, diff)
	}
	root := second["sha"].(string)[:8]
	w = raw(app, "GET", "/api/checkpoints/"+root+"/diff?project=site", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "new file mode") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func history(t *testing.T, app http.Handler) (map[string]any, []string) {
	s, body := call(app, "GET", "/api/checkpoints?project=site", nil)
	if s != 200 {
		t.Fatal(s, body)
	}
	var out []string
	for _, c := range body["checkpoints"].([]any) {
		out = append(out, c.(map[string]any)["summary"].(string))
	}
	return body, out
}

func diffText(t *testing.T, app http.Handler, sha string) string {
	w := raw(app, "GET", "/api/checkpoints/"+sha+"/diff?project=site", nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	return w.Body.String()
}

func TestHistoryIsScopedToTheConfiguredSiteRoot(t *testing.T) {
	app, dir, _ := project(t)
	write(t, filepath.Join(dir, "site/astro.config.mjs"), "export default {};\n")
	write(t, filepath.Join(dir, "orso.json"), `{ "root": "site" }`)
	must(Create(dir, "Add site"))
	write(t, filepath.Join(dir, "outside.txt"), "one\n")
	must(Create(dir, "Outside edit"))
	write(t, filepath.Join(dir, "site/page.md"), "hello\n")
	write(t, filepath.Join(dir, "outside.txt"), "two\n")
	mixed := must(Create(dir, "Site and outside edit"))
	write(t, filepath.Join(dir, "outside.txt"), "three\n")
	last := must(Create(dir, "Later outside edit"))

	body, summaries := history(t, app)
	if strings.Join(summaries, "|") != "Site and outside edit|Add site" || body["root"] != "site" || body["head"] != last.Sha {
		t.Fatal(body, summaries)
	}
	diff := diffText(t, app, mixed.Sha)
	if !strings.Contains(diff, "site/page.md") || strings.Contains(diff, "outside.txt") {
		t.Fatal(diff)
	}
	if d := diffText(t, app, last.Sha); strings.TrimSpace(d) != "" {
		t.Fatal(d)
	}

	write(t, filepath.Join(dir, "orso.json"), `{ "root": "missing" }`)
	body, summaries = history(t, app)
	if body["root"] != "." || len(summaries) != 5 || summaries[0] != "Later outside edit" ||
		!strings.Contains(diffText(t, app, mixed.Sha), "outside.txt") {
		t.Fatal(body, summaries)
	}
	write(t, filepath.Join(dir, "orso.json"), `{ "root": "." }`)
	if body, summaries = history(t, app); body["root"] != "." || len(summaries) != 5 {
		t.Fatal(body, summaries)
	}
}

func TestRestoreResetsFilesAndCleansUntracked(t *testing.T) {
	app, dir, _ := project(t)
	original := must(os.ReadFile(filepath.Join(dir, welcome)))
	base := gitCLI(t, dir, "rev-parse", "HEAD")
	write(t, filepath.Join(dir, welcome), "changed\n")
	must(Create(dir, "Edit hero"))

	write(t, filepath.Join(dir, welcome), "dirty\n")
	write(t, filepath.Join(dir, "scratch/deep/x.txt"), "x")
	os.Remove(filepath.Join(dir, "AGENTS.md"))
	write(t, filepath.Join(dir, "node_modules/pkg/i.js"), "keep")

	s, body := call(app, "POST", "/api/checkpoints/"+base+"/restore", map[string]any{"project": "site"})
	if s != 200 || body["restored"] != base || gitCLI(t, dir, "rev-parse", "HEAD") != base {
		t.Fatal(s, body)
	}
	if got := must(os.ReadFile(filepath.Join(dir, welcome))); string(got) != string(original) {
		t.Fatal(string(got))
	}
	if _, err := os.Stat(filepath.Join(dir, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scratch")); err == nil {
		t.Fatal("scratch survived")
	}
	if gitCLI(t, dir, "status", "--porcelain") != "" {
		t.Fatal("dirty")
	}
	if _, err := os.Stat(filepath.Join(dir, "node_modules/pkg/i.js")); err != nil {
		t.Fatal("ignored files survive")
	}
	if _, body := call(app, "GET", "/api/checkpoints?project=site", nil); len(body["checkpoints"].([]any)) != 1 {
		t.Fatal(body)
	}
}

func TestCheckpointErrorsUseEnvelope(t *testing.T) {
	app, _, _ := project(t)
	for _, c := range []struct {
		m, u   string
		body   any
		status int
		code   string
	}{
		{"GET", "/api/checkpoints?project=nope", nil, 404, "ENOENT"},
		{"GET", "/api/checkpoints", nil, 400, "BADREQ"},
		{"GET", "/api/checkpoints/zzzz/diff?project=site", nil, 400, "BADREQ"},
		{"GET", "/api/checkpoints/--all/diff?project=site", nil, 400, "BADREQ"},
		{"GET", "/api/checkpoints/deadbeef/diff?project=site", nil, 404, "ENOENT"},
		{"POST", "/api/checkpoints/deadbeef/restore", map[string]any{"project": "site"}, 404, "ENOENT"},
		{"POST", "/api/checkpoints/deadbeef/restore", map[string]any{"project": "nope"}, 404, "ENOENT"},
		{"POST", "/api/checkpoints/deadbeef/restore", map[string]any{}, 400, "BADREQ"},
	} {
		if s, v := call(app, c.m, c.u, c.body); s != c.status || errCode(v) != c.code {
			t.Errorf("%s %s: %d %v", c.m, c.u, s, v)
		}
	}
}

func TestRestoreRejectsCommitsOutsideCurrentHistory(t *testing.T) {
	app, dir, _ := project(t)
	gitCLI(t, dir, "checkout", "-q", "-b", "other")
	write(t, filepath.Join(dir, "o.txt"), "o")
	other := must(Create(dir, "other"))
	gitCLI(t, dir, "checkout", "-q", "main")
	if s, v := call(app, "POST", "/api/checkpoints/"+other.Sha+"/restore", map[string]any{"project": "site"}); s != 404 {
		t.Fatal(s, v)
	}
}

func TestEndpointsRequireAuthAndAreReadOnly(t *testing.T) {
	app, _, _ := project(t)
	authed := platform.RequireAuth(platform.AuthConfig{Token: "abc123"}, func(string, string) bool { return false }, app)
	for _, c := range [][2]string{
		{"GET", "/api/checkpoints?project=x"},
		{"GET", "/api/checkpoints/abcd/diff?project=x"},
		{"POST", "/api/checkpoints/abcd/restore"},
		{"GET", "/api/tree?project=x"},
		{"GET", "/api/file?project=x&path=a"},
	} {
		if s, v := call(authed, c[0], c[1], nil); s != 401 || errCode(v) != "UNAUTH" {
			t.Errorf("%v: %d %v", c, s, v)
		}
	}
	for _, m := range []string{"POST", "PUT", "DELETE"} {
		if s, _ := call(app, m, "/api/file?project=x&path=a", nil); s != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", m, s)
		}
	}
}

func TestFinishTurnCommitsAndListsFiles(t *testing.T) {
	_, dir, projects := project(t)
	must(changes.Create(dir, "New post: Launch week"))
	write(t, filepath.Join(dir, "b.md"), "b\n")
	write(t, filepath.Join(dir, "a.md"), "a\n")
	events := &platform.EventBus{}
	summary := "Add posts"
	out := must(FinishTurn(events, projects, "site", &summary))
	if out.Committed == nil || strings.Join(out.Files, ",") != "a.md,b.md" || out.Committed.Summary != "Add posts" ||
		out.Committed.Sha != gitCLI(t, dir, "rev-parse", "HEAD") {
		t.Fatal(out)
	}
	again := "Again"
	if out := must(FinishTurn(events, projects, "site", &again)); out.Committed != nil || out.Blocked != "" {
		t.Fatal(out)
	}
}

func TestFinishTurnBlockedOnMainWithRemote(t *testing.T) {
	_, dir, _ := project(t)
	projects := platform.ProjectMap{"gh": {Dir: dir, Repo: "acme/site"}}
	events := &platform.EventBus{}
	if out := must(FinishTurn(events, projects, "gh", nil)); out.Committed != nil || out.Blocked != "" {
		t.Fatal("talk-only turn", out)
	}
	write(t, filepath.Join(dir, "package.json"), "{\"edited\": true}\n")
	ev, cancel := events.Subscribe()
	defer cancel()
	base := gitCLI(t, dir, "rev-parse", "HEAD")
	edit := "Edit"
	if out := must(FinishTurn(events, projects, "gh", &edit)); out.Blocked == "" {
		t.Fatal(out)
	}
	// Nor when orso couldn't tell whether the project is on GitHub.
	unknown := platform.ProjectMap{"gh": {Dir: dir, RepoErr: platform.GitErr("can't tell")}}
	if out := must(FinishTurn(&platform.EventBus{}, unknown, "gh", &edit)); out.Blocked != "can't tell" {
		t.Fatal(out)
	}
	if gitCLI(t, dir, "rev-parse", "HEAD") != base {
		t.Fatal("committed")
	}
	var v map[string]any
	json.Unmarshal([]byte(<-ev), &v)
	if v["type"] != "checkpoint.blocked" || v["projectId"] != "gh" {
		t.Fatal(v)
	}
}

func TestLogMarksPublishedCheckpointsAndGithubAvatars(t *testing.T) {
	dir := t.TempDir()
	gitCLI(t, dir, "init", "-q", "-b", "main")
	gitCLI(t, dir, "config", "user.name", "Ada")
	gitCLI(t, dir, "config", "user.email", "42+ada@users.noreply.github.com")
	write(t, filepath.Join(dir, "a.md"), "a\n")
	gitCLI(t, dir, "add", "-A")
	gitCLI(t, dir, "commit", "-q", "-m", "live")
	gitCLI(t, dir, "checkout", "-q", "-b", "content/draft")
	gitCLI(t, dir, "config", "user.email", "bob@example.com")
	write(t, filepath.Join(dir, "b.md"), "b\n")
	gitCLI(t, dir, "add", "-A")
	gitCLI(t, dir, "commit", "-q", "-m", "checkpoint: draft")

	log := must(Log(dir, "."))
	if len(log) != 2 || log[0].Summary != "draft" || *log[0].Published || log[0].AvatarURL != nil ||
		!*log[1].Published || log[1].AvatarURL == nil || *log[1].AvatarURL != "https://avatars.githubusercontent.com/u/42?v=4" {
		t.Fatal(fmt.Sprintf("%+v", log))
	}
}

// src/git.rs github_avatar_comes_from_the_noreply_address_only (git.rs is platform's, but the
// function moved here with log).
func TestGithubAvatarComesFromTheNoreplyAddressOnly(t *testing.T) {
	if a := GithubAvatar("42+ada@users.noreply.github.com"); a == nil || *a != "https://avatars.githubusercontent.com/u/42?v=4" {
		t.Fatal(a)
	}
	for _, e := range []string{"ada@users.noreply.github.com", "ada@example.com", "x1+ada@users.noreply.github.com", "42+@users.noreply.github.com", ""} {
		if a := GithubAvatar(e); a != nil {
			t.Error(e, *a)
		}
	}
}

func ptr(s string) *string { return &s }

func TestCommitMessage(t *testing.T) {
	for _, c := range []struct {
		name    string
		summary *string
		changed []string
		want    string
	}{
		{"prefers commit line over chat reply", ptr("I'll add sitemap.xml and robots.txt for the site.\n\nCOMMIT: Add sitemap.xml and robots.txt"), []string{"public/sitemap.xml"}, "Add sitemap.xml and robots.txt"},
		{"uses last commit line when several", ptr("COMMIT: Draft one\nDone.\nCOMMIT: Add Astro sitemap plugin"), nil, "Add Astro sitemap plugin"},
		{"falls back to first reply line", ptr("I'll check the screenshot.\nMore detail."), nil, "I'll check the screenshot."},
		{"falls back to changed paths", nil, []string{"a.md", "b.md", "c.md", "d.md"}, "Update 4 files: a.md, b.md, c.md"},
		{"ignores empty commit marker", ptr("Hello\nCOMMIT:   \n"), []string{"x.md"}, "Hello"},
	} {
		if got := CommitMessage(c.summary, c.changed); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestCheckpointSubjectFromDraft(t *testing.T) {
	if s, ok := CheckpointSubjectFromDraft("Sure.\nCOMMIT: Fix nav link\n"); !ok || s != "Fix nav link" {
		t.Error("reads commit line", s)
	}
	if s, ok := CheckpointSubjectFromDraft("Fix nav link"); !ok || s != "Fix nav link" {
		t.Error("accepts single short line", s)
	}
	if _, ok := CheckpointSubjectFromDraft("I'll fix it.\nThen we ship."); ok {
		t.Error("rejects chatty replies")
	}
}

// F8 (#574): undoing a checkpoint on the live site is refused in the app's own words.
func TestLiveSiteRefusalSpeaksOfDrafts(t *testing.T) {
	dir := t.TempDir()
	gitCLI(t, dir, "init", "-q", "-b", "main")
	err := RequireChange(platform.Project{Dir: dir, Repo: "acme/site"})
	if err == nil || !strings.Contains(err.Error(), "Start a draft first") {
		t.Fatal(err)
	}
}
