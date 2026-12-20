package projects

// Ports of tests/projects/projects.rs and the init route test of tests/projects/project_init.rs.

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func TestCreateCopiesTemplateInitsGitAndReturnsIDAndPort(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	body := a.create(t, "My Cool Site")
	if body["id"] != "my-cool-site" || body["name"] != "My Cool Site" {
		t.Fatal(body)
	}
	// The template ships its own orso.yml, so there is nothing to ask before the preview starts.
	if body["devserver"] != "ready" {
		t.Fatal(body)
	}
	if port := body["port"].(float64); port <= 1024 || port >= 65536 {
		t.Fatal(port)
	}
	dir := filepath.Join(tmp, "my-cool-site")
	for _, f := range []string{"package.json", "package-lock.json", "AGENTS.md", "DESIGN.md", ".gitignore",
		"astro.config.mjs", "orso.yml", "src/content.config.ts", "src/site.ts", "src/content/posts/hello-orso.md",
		"src/pages/index.astro", "src/pages/posts/index.astro"} {
		if !isFile(filepath.Join(dir, f)) {
			t.Errorf("missing %s", f)
		}
	}
	if exists(filepath.Join(dir, "node_modules")) {
		t.Fatal("install skipped by hook")
	}
	if got := gitCLI(t, dir, "rev-list", "--count", "HEAD"); got != "1" {
		t.Fatal(got)
	}
	if got := gitCLI(t, dir, "status", "--porcelain"); got != "" {
		t.Fatal(got)
	}
	if got := gitCLI(t, dir, "rev-parse", "--abbrev-ref", "HEAD"); got != "main" {
		t.Fatal(got)
	}
	if !strings.Contains(gitCLI(t, dir, "ls-files"), "src/content/posts/hello-orso.md") {
		t.Fatal("post not committed")
	}
	if list := a.list(t); !reflect.DeepEqual(list, []any{body}) {
		t.Fatalf("%v != %v", list, body)
	}
}

func TestDuplicateNamesGetDistinctIDsDirsAndPorts(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	x, y := a.create(t, "Site"), a.create(t, "site")
	if x["id"] != "site" || y["id"] != "site-2" || x["port"] == y["port"] {
		t.Fatal(x, y)
	}
	if !isFile(filepath.Join(tmp, "site-2/AGENTS.md")) {
		t.Fatal("site-2 not scaffolded")
	}
}

func TestCreateDoesNotReuseAnExistingUnregisteredDirectory(t *testing.T) {
	tmp := t.TempDir()
	os.Mkdir(filepath.Join(tmp, "taken"), 0o755)
	os.WriteFile(filepath.Join(tmp, "taken/keep.txt"), []byte("x"), 0o644)
	body := app(t, tmp).create(t, "taken")
	if body["id"] != "taken-2" || !isFile(filepath.Join(tmp, "taken/keep.txt")) {
		t.Fatal(body)
	}
}

func TestConcurrentCreatesDoNotCollide(t *testing.T) {
	a := app(t, t.TempDir())
	var wg sync.WaitGroup
	bodies := make([]map[string]any, 3)
	for i := range bodies {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, body := a.call("POST", "/api/projects", map[string]any{"name": "Same"})
			if status != http.StatusCreated {
				t.Errorf("%d %v", status, body)
			}
			bodies[i] = body
		}()
	}
	wg.Wait()
	ids, ports := map[any]bool{}, map[any]bool{}
	for _, b := range bodies {
		ids[b["id"]], ports[b["port"]] = true, true
	}
	if len(ids) != 3 || len(ports) != 3 {
		t.Fatal(bodies)
	}
}

func TestInvalidCreateRequestsUseErrorEnvelope(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	for _, body := range []any{
		map[string]any{"name": ""}, map[string]any{"name": "   "}, map[string]any{"name": "!!!"},
		map[string]any{"name": strings.Repeat("a", 65)}, map[string]any{"name": "line\nbreak"},
		map[string]any{"nope": 1}, map[string]any{"name": 5}, nil,
	} {
		status, v := a.call("POST", "/api/projects", body)
		if status != http.StatusBadRequest || errCode(v) != "BADREQ" {
			t.Errorf("%v: %d %v", body, status, v)
		}
	}
	if list := a.list(t); len(list) != 0 {
		t.Fatal(list)
	}
	entries, _ := os.ReadDir(tmp)
	for _, e := range entries {
		if e.Name() != ".orso" {
			t.Fatalf("scaffolded %s", e.Name())
		}
	}
}

func TestDeleteRequiresConfirmThenRemovesDir(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	id := a.create(t, "Doomed")["id"].(string)
	dir := filepath.Join(tmp, id)
	// Daemon state outside the repo is removed too.
	state := filepath.Join(tmp, ".orso", id)
	os.MkdirAll(state, 0o755)
	os.WriteFile(filepath.Join(state, "daemon-state.txt"), nil, 0o644)

	for _, uri := range []string{"/api/projects/" + id, "/api/projects/" + id + "?confirm=false", "/api/projects/" + id + "?confirm=1"} {
		status, v := a.call("DELETE", uri, nil)
		if status != http.StatusBadRequest || errCode(v) != "BADREQ" || !isDir(dir) {
			t.Fatalf("%s: %d %v", uri, status, v)
		}
	}
	if len(a.list(t)) != 1 {
		t.Fatal("unconfirmed delete removed the project")
	}
	status, v := a.call("DELETE", "/api/projects/"+id+"?confirm=true", nil)
	if status != http.StatusOK || v["deleted"] != id {
		t.Fatal(status, v)
	}
	if exists(dir) || exists(state) || len(a.list(t)) != 0 {
		t.Fatal("not deleted")
	}
	status, v = a.call("DELETE", "/api/projects/"+id+"?confirm=true", nil)
	if status != http.StatusNotFound || errCode(v) != "ENOENT" {
		t.Fatal(status, v)
	}
}

func TestDeleteOnlyTouchesRegisteredProjects(t *testing.T) {
	tmp := t.TempDir()
	outside := filepath.Join(tmp, "outside")
	os.Mkdir(outside, 0o755)
	projects := filepath.Join(tmp, "projects")
	a := app(t, projects)
	a.create(t, "real")
	for _, id := range []string{"outside", "..", "%2e%2e", "real/../../outside", ".orso"} {
		status, _ := a.call("DELETE", "/api/projects/"+id+"?confirm=true", nil)
		// Go's ServeMux answers a path with dot segments by redirecting to the cleaned path
		// (axum 404s it); either way nothing is deleted.
		if status != http.StatusNotFound && (status < 300 || status >= 400) {
			t.Errorf("%s: %d", id, status)
		}
	}
	if !isDir(outside) || !isDir(filepath.Join(projects, "real")) || !isDir(filepath.Join(projects, ".orso")) {
		t.Fatal("deleted something unregistered")
	}
}

func TestRegistrySurvivesRestart(t *testing.T) {
	tmp := t.TempDir()
	created := app(t, tmp).create(t, "Persist Me")
	list := app(t, tmp).list(t)
	// Devserver status is runtime-only; a fresh process starts as starting.
	created["devserver"] = "starting"
	if !reflect.DeepEqual(list, []any{created}) {
		t.Fatalf("%v != %v", list, created)
	}
	os.RemoveAll(filepath.Join(tmp, "persist-me"))
	if list := app(t, tmp).list(t); len(list) != 0 {
		t.Fatal("a project whose dir vanished must be dropped on load", list)
	}
}

func quarantined(t *testing.T, state string) []string {
	entries, err := os.ReadDir(state)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "projects.json.corrupt-") {
			out = append(out, filepath.Join(state, e.Name()))
		}
	}
	return out
}

func TestCorruptRegistryIsQuarantinedUnderAUniqueName(t *testing.T) {
	tmp := t.TempDir()
	state := filepath.Join(tmp, ".orso")
	os.MkdirAll(state, 0o755)
	// A pre-existing backup must never be clobbered by a second quarantine.
	os.WriteFile(filepath.Join(state, "projects.json.corrupt"), []byte("old"), 0o644)
	os.WriteFile(filepath.Join(state, "projects.json"), []byte("{not json"), 0o644)
	a := app(t, tmp)
	if list := a.list(t); len(list) != 0 {
		t.Fatal(list)
	}
	q := quarantined(t, state)
	if len(q) != 1 || string(must(os.ReadFile(q[0]))) != "{not json" {
		t.Fatal(q)
	}
	if string(must(os.ReadFile(filepath.Join(state, "projects.json.corrupt")))) != "old" {
		t.Fatal("old backup clobbered")
	}
	a.create(t, "fresh")
}

func TestFailedQuarantineBlocksWritesAndKeepsCorruptFile(t *testing.T) {
	tmp := t.TempDir()
	state := filepath.Join(tmp, ".orso")
	os.MkdirAll(state, 0o755)
	os.WriteFile(filepath.Join(state, "projects.json"), []byte("{not json"), 0o644)
	os.Chmod(state, 0o500) // readable, but no rename/create inside
	a := app(t, tmp)
	status, v := a.call("POST", "/api/projects", map[string]any{"name": "x"})
	// The daemon refuses to start on this (src/lib.rs serve); here that is InitError.
	initErr := a.reg.InitError()
	os.Chmod(state, 0o700)

	if status != http.StatusInternalServerError || errCode(v) != "IO" {
		t.Fatal(status, v)
	}
	if msg := v["error"].(map[string]any)["message"].(string); !strings.Contains(msg, "refusing") {
		t.Fatal(msg)
	}
	if string(must(os.ReadFile(filepath.Join(state, "projects.json")))) != "{not json" {
		t.Fatal("corrupt file changed")
	}
	if exists(filepath.Join(tmp, "x")) {
		t.Fatal("scaffolded")
	}
	if !strings.Contains(initErr, "could not be moved aside") {
		t.Fatal(initErr)
	}
}

func TestDeleteThatFailsToCommitLeavesProjectIntactAndIsRetryable(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	id := a.create(t, "Sticky")["id"].(string)
	dir := filepath.Join(tmp, id)
	state := filepath.Join(tmp, ".orso")
	// Make the registry write fail: its temp file path is occupied by a directory.
	os.Mkdir(filepath.Join(state, "projects.json.tmp"), 0o755)

	uri := "/api/projects/" + id + "?confirm=true"
	status, v := a.call("DELETE", uri, nil)
	if status != http.StatusInternalServerError || errCode(v) != "IO" {
		t.Fatal(status, v)
	}
	if !isFile(filepath.Join(dir, "AGENTS.md")) || gitCLI(t, dir, "status", "--porcelain") != "" || len(a.list(t)) != 1 {
		t.Fatal("failed delete changed something")
	}
	if entries, _ := os.ReadDir(filepath.Join(state, "trash")); len(entries) != 0 {
		t.Fatal("stranded in trash", entries)
	}
	os.Remove(filepath.Join(state, "projects.json.tmp"))
	if status, _ := a.call("DELETE", uri, nil); status != http.StatusOK || exists(dir) {
		t.Fatal(status)
	}
}

func TestCleanupFailureAfterCommitIsNonFatal(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	id := a.create(t, "Gone")["id"].(string)
	// A state dir that cannot be fully removed (a file inside a read-only subdir).
	locked := filepath.Join(tmp, ".orso", id, "locked")
	os.MkdirAll(locked, 0o755)
	os.WriteFile(filepath.Join(locked, "f"), []byte("x"), 0o644)
	os.Chmod(locked, 0o500)

	status, v := a.call("DELETE", "/api/projects/"+id+"?confirm=true", nil)
	leftover := exists(locked)
	os.Chmod(locked, 0o700)
	if !leftover {
		t.Fatal("test setup: cleanup should have failed")
	}
	if status != http.StatusOK || exists(filepath.Join(tmp, id)) || len(a.list(t)) != 0 {
		t.Fatal(status, v)
	}
	if len(app(t, tmp).list(t)) != 0 {
		t.Fatal("delete not durable")
	}
}

func TestDeleteOfProjectWhoseDirVanishedDropsTheEntry(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	id := a.create(t, "Ghost")["id"].(string)
	os.RemoveAll(filepath.Join(tmp, id))
	if status, _ := a.call("DELETE", "/api/projects/"+id+"?confirm=true", nil); status != http.StatusOK || len(a.list(t)) != 0 {
		t.Fatal(status)
	}
}

// An open combine is a git worktree at .orso/combine/{project}/{id} (see changes/sessions.go).
func TestDeleteRemovesTheProjectsCombineWorktrees(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	id := a.create(t, "Combined")["id"].(string)
	other := a.create(t, "Neighbour")["id"].(string)
	combine := filepath.Join(tmp, ".orso", "combine", id)
	otherCombine := filepath.Join(tmp, ".orso", "combine", other, "abc")
	gitCLI(t, filepath.Join(tmp, id), "worktree", "add", "--detach", "--quiet", filepath.Join(combine, "abc"), "HEAD")
	gitCLI(t, filepath.Join(tmp, other), "worktree", "add", "--detach", "--quiet", otherCombine, "HEAD")

	if status, v := a.call("DELETE", "/api/projects/"+id+"?confirm=true", nil); status != http.StatusOK {
		t.Fatal(status, v)
	}
	if exists(combine) {
		t.Fatal("the combine worktree outlived its project")
	}
	if !isDir(otherCombine) {
		t.Fatal("deleting one project removed another project's combine")
	}
}

func TestRemovingALocalProjectRemovesItsCombinesAndOnlyTheirWorktreeEntries(t *testing.T) {
	tmp := t.TempDir()
	projects := filepath.Join(tmp, "projects")
	a := app(t, projects)
	repo := filepath.Join(tmp, "repo")
	os.Mkdir(repo, 0o755)
	gitCLI(t, repo, "init", "--quiet")
	gitCLI(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "--quiet", "--allow-empty", "-m", "init")
	status, body := a.call("POST", "/api/projects/open", map[string]any{"path": repo})
	if status != http.StatusCreated {
		t.Fatalf("open: %d %v", status, body)
	}
	id := body["id"].(string)
	combine := filepath.Join(projects, ".orso", "combine", id)
	gitCLI(t, repo, "worktree", "add", "--detach", "--quiet", filepath.Join(combine, "abc"), "HEAD")
	// The user's own worktree, on a drive that is unplugged right now: not orso's to forget.
	unplugged := filepath.Join(tmp, "unplugged")
	gitCLI(t, repo, "worktree", "add", "--detach", "--quiet", unplugged, "HEAD")
	os.RemoveAll(unplugged)

	if status, v := a.call("DELETE", "/api/projects/"+id+"?confirm=true", nil); status != http.StatusOK {
		t.Fatal(status, v)
	}
	if exists(combine) {
		t.Fatal("the combine worktree outlived its project")
	}
	if exists(filepath.Join(repo, ".git", "worktrees", "abc")) {
		t.Fatal("the combine's worktree entry was left in the kept folder")
	}
	if !isDir(filepath.Join(repo, ".git", "worktrees", "unplugged")) {
		t.Fatal("removing a local project forgot the user's own worktree")
	}
	if gitCLI(t, repo, "log", "-1", "--format=%s") != "init" {
		t.Fatal("removing a local project touched its folder")
	}
}

func TestTrashLeftoversArePurgedOnStart(t *testing.T) {
	tmp := t.TempDir()
	leftover := filepath.Join(tmp, ".orso/trash/old-1")
	os.MkdirAll(leftover, 0o755)
	os.WriteFile(filepath.Join(leftover, "f"), []byte("x"), 0o644)
	app(t, tmp)
	if exists(filepath.Join(tmp, ".orso/trash")) {
		t.Fatal("trash not purged")
	}
}

func TestNewProjectsCarryALocalIdentityAndItCanBeReplaced(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, tmp, false)
	info := must(reg.Create("Site"))
	dir := filepath.Join(tmp, info.ID)
	if gitCLI(t, dir, "config", "--local", "user.name") != "orso" || gitCLI(t, dir, "log", "-1", "--format=%an") != "orso" {
		t.Fatal("not authored as orso")
	}
	reg.ApplyIdentity(Identity{Name: "Ada Lovelace", Email: "42+ada@users.noreply.github.com"})
	if gitCLI(t, dir, "config", "--local", "user.name") != "Ada Lovelace" ||
		gitCLI(t, dir, "config", "--local", "user.email") != "42+ada@users.noreply.github.com" {
		t.Fatal("identity not applied")
	}
}

func TestStartupGivesOlderProjectsALocalIdentity(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, tmp, false)
	dir := filepath.Join(tmp, must(reg.Create("Site")).ID)
	gitCLI(t, dir, "config", "--local", "--unset", "user.name")
	gitCLI(t, dir, "config", "--local", "--unset", "user.email")
	reg.EnsureIdentities(OrsoIdentity())
	if gitCLI(t, dir, "config", "--local", "user.name") != "orso" {
		t.Fatal("identity not ensured")
	}
}

func TestStartupRepairsAHalfWrittenIdentity(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, tmp, false)
	dir := filepath.Join(tmp, must(reg.Create("Site")).ID)
	gitCLI(t, dir, "config", "--local", "--unset", "user.email")
	reg.EnsureIdentities(OrsoIdentity())
	if gitCLI(t, dir, "config", "--local", "user.email") != "orso@localhost" {
		t.Fatal("identity not repaired")
	}
}

// A project folder that isn't a git repo (yet) is skipped, not run `git config --local` in.
func TestIdentityScansSkipAProjectFolderThatIsNotAGitRepo(t *testing.T) {
	tmp := t.TempDir()
	reg := openReg(t, tmp, false)
	dir := filepath.Join(tmp, must(reg.Create("Site")).ID)
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	reg.EnsureIdentities(OrsoIdentity())
	reg.ApplyIdentity(Identity{Name: "Ada", Email: "ada@example.com"})
	if logged.Len() > 0 {
		t.Fatalf("identity scan tried a folder with no repo: %s", logged.String())
	}
	if exists(filepath.Join(dir, ".git")) {
		t.Fatal("identity scan made the folder a repo")
	}
}

// A folder opened from disk with no git identity anywhere: its checkpoints are by whoever the
// projects' identity was last applied for, and its config is left alone.
func TestOpenedFolderWithNoGitIdentityCommitsAsTheAppliedIdentity(t *testing.T) {
	home := t.TempDir()
	global := filepath.Join(home, "gitconfig")
	os.WriteFile(global, nil, 0o644)
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", global)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("EMAIL", "")
	t.Cleanup(func() { platform.SetCommitIdentity("orso", "orso@localhost") })

	tmp := t.TempDir()
	reg := openReg(t, filepath.Join(tmp, "projects"), false)
	folder := filepath.Join(tmp, "mine")
	os.MkdirAll(folder, 0o755)
	gitCLI(t, folder, "init", "-b", "main")
	os.WriteFile(filepath.Join(folder, "a.md"), []byte("a"), 0o644)
	gitCLI(t, folder, "add", "-A")
	gitCLI(t, folder, "-c", "user.name=T", "-c", "user.email=t@e", "commit", "-m", "init")
	if _, _, err := reg.OpenLocal(folder); err != nil {
		t.Fatal(err)
	}
	checkpointBy := func(want string) {
		t.Helper()
		os.WriteFile(filepath.Join(folder, "a.md"), []byte(want), 0o644)
		if _, err := platform.CheckpointSHA(folder, "edit"); err != nil {
			t.Fatal(err)
		}
		if got := gitCLI(t, folder, "log", "-1", "--format=%an <%ae>"); got != want {
			t.Fatalf("checkpoint by %q, want %q", got, want)
		}
	}
	reg.EnsureIdentities(OrsoIdentity()) // daemon start, nobody signed in
	checkpointBy("orso <orso@localhost>")
	reg.ApplyIdentity(Identity{Name: "Ada Lovelace", Email: "42+ada@users.noreply.github.com"}) // sign-in
	checkpointBy("Ada Lovelace <42+ada@users.noreply.github.com>")
	if out, err := exec.Command("git", "-C", folder, "config", "--local", "--get-regexp", `^user\.`).Output(); err == nil {
		t.Fatalf("identity written into the opened folder: %s", out)
	}
}

// sourceRepo is a one-commit repo authored by Grace with the given files.
func sourceRepo(t *testing.T, dir string, files map[string]string) {
	os.MkdirAll(dir, 0o755)
	gitCLI(t, dir, "init", "-b", "main")
	for name, content := range files {
		os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644)
	}
	gitCLI(t, dir, "add", "-A")
	gitCLI(t, dir, "-c", "user.name=Grace", "-c", "user.email=g@example.com", "commit", "-m", "init")
}

func TestCreateFromCloneCopiesTheRepoRecordsItAndSetsTheIdentity(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	sourceRepo(t, src, map[string]string{"package.json": "{}"})
	bare := filepath.Join(tmp, "git/acme/site.git")
	os.MkdirAll(filepath.Dir(bare), 0o755)
	gitCLI(t, tmp, "clone", "--bare", src, bare)

	projectsDir := filepath.Join(tmp, "projects")
	// The repo comes from origin, parsed against the GitHub git URL the clone used.
	open := func() *Registry {
		reg := openReg(t, projectsDir, false)
		reg.opts.GitURL = "file://" + filepath.Join(tmp, "git")
		return reg
	}
	reg := open()
	info := must(reg.CreateFrom("site", Source{Repo: "acme/site", URL: "file://" + bare}, Identity{Name: "Ada", Email: "ada@example.com"}))
	if info.Repo == nil || *info.Repo != "acme/site" {
		t.Fatal(info)
	}
	dir := filepath.Join(projectsDir, info.ID)
	if !exists(filepath.Join(dir, "package.json")) ||
		gitCLI(t, dir, "config", "--local", "user.name") != "Ada" ||
		gitCLI(t, dir, "log", "-1", "--format=%an") != "Grace" ||
		!strings.HasSuffix(gitCLI(t, dir, "remote", "get-url", "origin"), "acme/site.git") {
		t.Fatal("clone not set up")
	}
	if data, _ := os.ReadFile(filepath.Join(projectsDir, StateDir, registryFile)); strings.Contains(string(data), "repo") {
		t.Fatalf("projects.json must not store the repo: %s", data)
	}
	if p, err := open().Platform().Get(info.ID); err != nil || p.Repo != "acme/site" {
		t.Fatal("cloned project lost its repo after a restart", p)
	}
	// Template projects serialize repo: null.
	must(reg.Create("Other"))
	for _, p := range app(t, projectsDir).list(t) {
		p := p.(map[string]any)
		if p["name"] == "Other" {
			if repo, ok := p["repo"]; !ok || repo != nil {
				t.Fatal(p)
			}
		}
	}
}

func TestCloneWithInvalidSettingsStillOpens(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	sourceRepo(t, src, map[string]string{"package.json": "{}", "orso.json": `{"dev":"pnpm dev"}`})
	projectsDir := filepath.Join(tmp, "projects")
	reg := openReg(t, projectsDir, true)
	info := must(reg.CreateFrom("site", Source{Repo: "acme/site", URL: "file://" + src}, OrsoIdentity()))
	dir := filepath.Join(projectsDir, info.ID)
	if !exists(filepath.Join(dir, "orso.json")) || exists(filepath.Join(dir, "node_modules")) {
		t.Fatal("install should have been skipped")
	}
}

func TestCloneWithoutSettingsFileSkipsInstall(t *testing.T) {
	// No orso.yml yet: the project opens to setup, and nothing installs until orso.yml says how
	// (the dev server installs once it exists). A package.json npm can't read proves it.
	tmp := t.TempDir()
	src := filepath.Join(tmp, "src")
	sourceRepo(t, src, map[string]string{"package.json": "not json"})
	projectsDir := filepath.Join(tmp, "projects")
	reg := openReg(t, projectsDir, true)
	info := must(reg.CreateFrom("site", Source{Repo: "acme/site", URL: "file://" + src}, OrsoIdentity()))
	dir := filepath.Join(projectsDir, info.ID)
	if exists(filepath.Join(dir, "node_modules")) || exists(filepath.Join(dir, "package-lock.json")) {
		t.Fatal("install should have been skipped")
	}
}

func TestFailedCloneLeavesNothingBehind(t *testing.T) {
	tmp := t.TempDir()
	projectsDir := filepath.Join(tmp, "projects")
	reg := openReg(t, projectsDir, false)
	_, err := reg.CreateFrom("site", Source{Repo: "acme/missing", URL: "file://" + tmp + "/nope.git"}, OrsoIdentity())
	var e *platform.Error
	if !errors.As(err, &e) || e.Code != "GIT_ERR" {
		t.Fatal(err)
	}
	if exists(filepath.Join(projectsDir, "site")) || len(reg.List()) != 0 {
		t.Fatal("failed clone left something")
	}
	if info := must(reg.Create("site")); info.ID != "site" {
		t.Fatal(info)
	}
}

func TestProtectionHintDismissalIsPersistedPerProject(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	x, y := a.create(t, "Site A")["id"].(string), a.create(t, "Site B")["id"].(string)
	if a.reg.ProtectionHintDismissed(x) {
		t.Fatal("dismissed from the start")
	}
	status, body := a.call("POST", "/api/projects/"+x+"/protection-hint/dismiss", nil)
	if status != http.StatusOK || !reflect.DeepEqual(body, map[string]any{"dismissed": true}) {
		t.Fatal(status, body)
	}
	if !a.reg.ProtectionHintDismissed(x) || a.reg.ProtectionHintDismissed(y) {
		t.Fatal("wrong project dismissed")
	}
	restarted := app(t, tmp)
	if !restarted.reg.ProtectionHintDismissed(x) || restarted.reg.ProtectionHintDismissed(y) {
		t.Fatal("not persisted")
	}
	if status, _ := restarted.call("POST", "/api/projects/nope/protection-hint/dismiss", nil); status != http.StatusNotFound {
		t.Fatal(status)
	}
}

// Port of tests/projects/project_init.rs init_http_writes_orso_yml_and_starts_preview, with
// the dev server faked by fakeRuntime.
func TestInitHTTPWritesOrsoYmlAndStartsPreview(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	info := must(a.reg.Create("Bare"))
	// A project with no settings file yet: the starter's own orso.yml is removed.
	if err := os.Remove(filepath.Join(tmp, info.ID, "orso.yml")); err != nil {
		t.Fatal(err)
	}
	fakeRuntime{a.reg}.Start(info.ID)
	if p, _ := a.reg.Get(info.ID); p.Devserver != NeedsSetup {
		t.Fatal(p.Devserver)
	}
	status, body := a.call("POST", "/api/projects/"+info.ID+"/init", nil)
	if status != http.StatusOK || body["id"] != info.ID || body["devserver"] != "ready" {
		t.Fatal(status, body)
	}
	if !isFile(filepath.Join(tmp, info.ID, "orso.yml")) {
		t.Fatal("orso.yml not written")
	}
	// Idempotent.
	if status, body := a.call("POST", "/api/projects/"+info.ID+"/init", nil); status != http.StatusOK {
		t.Fatal(status, body)
	}
}

// Not in the Rust suite: PATCH (rename / autoApprove) is covered only by the web tests there.
func TestUpdateRenamesAndPersists(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	id := a.create(t, "Site")["id"].(string)
	for _, bad := range []any{map[string]any{}, map[string]any{"other": 1}, map[string]any{"name": " "}} {
		if status, v := a.call("PATCH", "/api/projects/"+id, bad); status != http.StatusBadRequest {
			t.Fatal(bad, status, v)
		}
	}
	status, body := a.call("PATCH", "/api/projects/"+id, map[string]any{"name": " New ", "autoApprove": true})
	if status != http.StatusOK || body["name"] != "New" || body["autoApprove"] != true || body["id"] != id {
		t.Fatal(status, body)
	}
	list := app(t, tmp).list(t)
	names := []string{}
	for _, p := range list {
		names = append(names, p.(map[string]any)["name"].(string))
	}
	sort.Strings(names)
	if !reflect.DeepEqual(names, []string{"New"}) || list[0].(map[string]any)["autoApprove"] != true {
		t.Fatal(list)
	}
}

// project_endpoints_require_auth: the routes behind the daemon's auth middleware.
func TestProjectEndpointsRequireAuth(t *testing.T) {
	a := app(t, t.TempDir())
	h := platform.RequireAuth(platform.AuthConfig{Token: "secret"}, nil, a.mux)
	for _, c := range [][2]string{{"GET", "/api/projects"}, {"POST", "/api/projects"}, {"DELETE", "/api/projects/x?confirm=true"}} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(c[0], c[1], nil))
		var v map[string]map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &v)
		if rec.Code != 401 || v["error"]["code"] != "UNAUTH" {
			t.Fatal(c, rec.Code, rec.Body.String())
		}
	}
}
