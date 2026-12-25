package changes

// Ports of tests/changes/changes.rs (local half), tests/changes/changes_leave.rs, the local
// discard tests of tests/changes/changes_cleanup.rs, src/changes unit tests and src/git.rs
// branch_diff test.

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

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
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func seedRepo(t *testing.T, dir string) {
	os.MkdirAll(dir, 0o755)
	gitCLI(t, dir, "init", "-q", "-b", "main")
	gitCLI(t, dir, "config", "user.name", "Ada")
	gitCLI(t, dir, "config", "user.email", "ada@example.com")
	write(t, filepath.Join(dir, "README.md"), "hello\n")
	gitCLI(t, dir, "add", "-A")
	gitCLI(t, dir, "commit", "-q", "-m", "init")
}

// cloneWithOrigin: a local clone whose origin is a bare remote, so fetch works.
func cloneWithOrigin(t *testing.T, tmp string) string {
	seedRepo(t, filepath.Join(tmp, "src"))
	gitCLI(t, tmp, "clone", "-q", "--bare", filepath.Join(tmp, "src"), "remote.git")
	gitCLI(t, tmp, "clone", "-q", "remote.git", "work")
	work := filepath.Join(tmp, "work")
	gitCLI(t, work, "config", "user.name", "Ada")
	gitCLI(t, work, "config", "user.email", "ada@example.com")
	return work
}

func commitFile(t *testing.T, dir, name, content, msg string) {
	write(t, filepath.Join(dir, name), content)
	gitCLI(t, dir, "add", "-A")
	gitCLI(t, dir, "commit", "-q", "-m", msg)
}

func commitFileAt(t *testing.T, dir, name, content, msg, unix string) {
	write(t, filepath.Join(dir, name), content)
	gitCLI(t, dir, "add", "-A")
	cmd := exec.Command("git", "-c", "commit.gpgsign=false", "commit", "-q", "-m", msg)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_AUTHOR_DATE=@"+unix, "GIT_COMMITTER_DATE=@"+unix)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("commit: %v %s", err, out)
	}
}

// must panics on err, which fails the running test.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func code(err error) string {
	var e *platform.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

func current(t *testing.T, dir string) string { return gitCLI(t, dir, "branch", "--show-current") }

func localBranchExists(t *testing.T, dir, branch string) bool {
	return gitCLI(t, dir, "branch", "--list", branch) != ""
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func TestSlugifyStripsPunctuationAndPrefixes(t *testing.T) {
	for in, want := range map[string]string{
		"New post: Launch week":   "content/launch-week",
		"New page: Hello, World!": "content/hello-world",
		"NEW: Ship it.":           "content/ship-it",
		"Launch week 🚀":           "content/launch-week",
	} {
		if got, _ := BranchName(in); got != want {
			t.Errorf("BranchName(%q) = %q, want %q", in, got, want)
		}
	}
	if got, _ := DisplayTitle("New post: Launch week"); got != "Launch week" {
		t.Error(got)
	}
	for _, in := range []string{"", "   ", "New post:"} {
		if _, err := DisplayTitle(in); err == nil {
			t.Errorf("DisplayTitle(%q) should fail", in)
		}
	}
	// A name with no ASCII letter or digit still starts a draft: its branch is content/draft.
	for _, in := range []string{"!!!", "日本語"} {
		if got, err := BranchName(in); err != nil || got != "content/draft" {
			t.Errorf("BranchName(%q) = %q, %v; want content/draft", in, got, err)
		}
	}
	if got := slugify("  --a__b--  "); got != "a-b" {
		t.Error(got)
	}
	if got := slugify(strings.Repeat("a", 200)); len(got) > 48 {
		t.Error(len(got))
	}
}

func TestCreateSuffixesOnCollision(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	first := must(Create(work, "New post: Launch week"))
	if first.Branch != "content/launch-week" || first.Title != "Launch week" {
		t.Fatal(first)
	}
	if current(t, work) != "content/launch-week" {
		t.Fatal(current(t, work))
	}
	second := must(Create(work, "New post: Launch week"))
	if second.Branch != "content/launch-week-2" || current(t, work) != "content/launch-week-2" {
		t.Fatal(second)
	}
	// F4.5: the suffix is the branch's only; the draft keeps the name it was started with.
	if second.Title != "Launch week" || must(Get(work, "content/launch-week-2")).Title != "Launch week" {
		t.Fatal(second)
	}
}

// F4.1, F4.5: a name the slug rule can't spell keeps the name; the branch is content/draft.
func TestCreateKeepsANameWithNoLatinLetters(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	c, err := Create(work, "你好世界")
	if err != nil || c.Branch != "content/draft" || c.Title != "你好世界" {
		t.Fatal(c, err)
	}
	if got := must(Get(work, c.Branch)); got.Title != "你好世界" {
		t.Fatal(got)
	}
}

// The name is best effort: a draft whose name can't be stored still starts, named after its branch.
func TestCreateStartsTheDraftWhenTheNameCantBeStored(t *testing.T) {
	// Local-only: branching from local main writes no upstream config, so only the name's write fails.
	work := filepath.Join(t.TempDir(), "local")
	seedRepo(t, work)
	if err := os.WriteFile(filepath.Join(work, ".git", "config.lock"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Create(work, "Launch week!")
	if err != nil || c.Branch != "content/launch-week" || current(t, work) != "content/launch-week" {
		t.Fatal(c, err)
	}
	if c.Title != "Launch week" {
		t.Fatal(c)
	}
}

func TestCreateWorksWithoutOrigin(t *testing.T) {
	work := filepath.Join(t.TempDir(), "local")
	seedRepo(t, work)
	change := must(Create(work, "New post: Launch week"))
	if change.Branch != "content/launch-week" || current(t, work) != change.Branch {
		t.Fatal(change)
	}
	if gitCLI(t, work, "rev-parse", "HEAD") != gitCLI(t, work, "rev-parse", "main") {
		t.Fatal("should branch from main")
	}
}

func TestCreateCarriesEditsFromMainButRefusesFromAnotherChange(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	write(t, filepath.Join(work, "README.md"), "dirty tracked\n")
	change := must(Create(work, "New post: Launch week"))
	if change.Branch != "content/launch-week" {
		t.Fatal(change)
	}
	if b, _ := os.ReadFile(filepath.Join(work, "README.md")); string(b) != "dirty tracked\n" {
		t.Fatal("edits made on main move into the new change")
	}
	_, err := Create(work, "Another")
	if code(err) != "CONFLICT" || !strings.Contains(strings.ToLower(err.Error()), "save or discard") {
		t.Fatal(err)
	}
	if current(t, work) != "content/launch-week" || localBranchExists(t, work, "content/another") {
		t.Fatal("must stay on the current branch")
	}
}

// pushToMain advances origin/main from a second clone.
func pushToMain(t *testing.T, tmp, name, content string) string {
	push := filepath.Join(tmp, "push")
	gitCLI(t, tmp, "clone", "-q", filepath.Join(tmp, "remote.git"), "push")
	gitCLI(t, push, "config", "user.name", "Ada")
	gitCLI(t, push, "config", "user.email", "ada@example.com")
	commitFile(t, push, name, content, "advance main")
	gitCLI(t, push, "push", "-q", "origin", "main")
	return gitCLI(t, filepath.Join(tmp, "remote.git"), "rev-parse", "refs/heads/main")
}

func TestCreateFetchesMainFirst(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	remoteMain := pushToMain(t, tmp, "from-main.md", "new\n")
	change := must(Create(work, "Fresh"))
	if change.Branch != "content/fresh" || gitCLI(t, work, "rev-parse", "HEAD") != remoteMain {
		t.Fatal("branch should start at the fetched main tip")
	}
	if !exists(filepath.Join(work, "from-main.md")) {
		t.Fatal("missing fetched file")
	}
}

func TestCreateEnvFetchesWithTheGivenEnv(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	origin := gitCLI(t, work, "config", "remote.origin.url")
	// Redirect origin through env only: a fetch that sees env hits a missing repo.
	env := []string{
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=url." + filepath.Join(tmp, "missing.git") + ".insteadOf",
		"GIT_CONFIG_VALUE_0=" + origin,
	}
	if _, err := CreateEnv(work, "Fresh", env); err == nil {
		t.Fatal("fetch should have used env and failed")
	}
	must(CreateEnv(work, "Fresh", nil))
}

func TestCreateFromLocalMainWhenDirtyEditsClashWithOrigin(t *testing.T) {
	tmp := t.TempDir()
	work := cloneWithOrigin(t, tmp)
	localMain := gitCLI(t, work, "rev-parse", "main")
	pushToMain(t, tmp, "README.md", "from origin\n")
	write(t, filepath.Join(work, "README.md"), "my draft\n")

	change := must(Create(work, "Keep my draft"))
	if change.Branch != "content/keep-my-draft" || current(t, work) != change.Branch {
		t.Fatal(change)
	}
	if gitCLI(t, work, "rev-parse", "HEAD") != localMain {
		t.Fatal("a clash with origin/main must fall back to local main")
	}
	if b, _ := os.ReadFile(filepath.Join(work, "README.md")); string(b) != "my draft\n" {
		t.Fatal("dirty edits must survive into the new change")
	}
}

func TestActiveReturnsBranchAndTitle(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	if a := must(Active(work)); a != nil {
		t.Fatal(a)
	}
	must(Create(work, "New post: Launch week"))
	a := must(Active(work))
	if a.Branch != "content/launch-week" || a.Title != "Launch week" {
		t.Fatal(a)
	}
}

func TestListOpenContentBranchesNewestFirst(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	must(Create(work, "New post: Older"))
	commitFileAt(t, work, "older.md", "a\n", "older edit", "1700000000")
	must(Create(work, "New post: Newer"))
	commitFileAt(t, work, "newer.md", "b\n", "newer edit", "1700000100")
	// Merged into main: excluded.
	gitCLI(t, work, "checkout", "-q", "main")
	gitCLI(t, work, "merge", "-q", "--ff-only", "content/older")
	l := must(List(work))
	if len(l) != 1 || l[0].Branch != "content/newer" || l[0].Title != "Newer" || *l[0].LastEdited != 1700000100 {
		t.Fatalf("%+v", l)
	}
	must(Create(work, "New post: Mid"))
	commitFileAt(t, work, "mid.md", "c\n", "mid edit", "1700000050")
	gitCLI(t, work, "checkout", "-q", "content/newer")
	commitFileAt(t, work, "newer2.md", "d\n", "newer again", "1700000200")
	l = must(List(work))
	if len(l) != 2 || l[0].Branch != "content/newer" || l[1].Branch != "content/mid" ||
		*l[0].LastEdited != 1700000200 || *l[1].LastEdited != 1700000050 {
		t.Fatalf("%+v", l)
	}
}

// An empty draft is one the writer can still go back to or delete.
func TestListShowsADraftWithNothingSavedYet(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	empty := must(Create(work, "New draft"))
	gitCLI(t, work, "checkout", "-q", "main")
	commitFile(t, work, "live.md", "live\n", "main moves on")
	if l := must(List(work)); len(l) != 1 || l[0].Branch != empty.Branch || l[0].Title != "New draft" {
		t.Fatalf("%+v", l)
	}
	// Once it has work and that is in main, it is done.
	must(Switch(work, empty.Branch))
	commitFile(t, work, "post.md", "post\n", "first save")
	gitCLI(t, work, "checkout", "-q", "main")
	gitCLI(t, work, "merge", "-q", "--no-edit", empty.Branch)
	if l := must(List(work)); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
	// A branch orso didn't start says nothing about being empty.
	gitCLI(t, work, "branch", "content/by-hand")
	if l := must(List(work)); len(l) != 0 {
		t.Fatalf("%+v", l)
	}
}

func TestSwitchChecksOutAndRefusesDirty(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	must(Create(work, "New post: Alpha"))
	commitFile(t, work, "alpha.md", "a\n", "alpha")
	must(Create(work, "New post: Beta"))
	commitFile(t, work, "beta.md", "b\n", "beta")

	s := must(Switch(work, "content/alpha"))
	if s.Branch != "content/alpha" || s.Title != "Alpha" || current(t, work) != "content/alpha" {
		t.Fatal(s)
	}
	if !exists(filepath.Join(work, "alpha.md")) || exists(filepath.Join(work, "beta.md")) {
		t.Fatal("wrong tree")
	}
	write(t, filepath.Join(work, "alpha.md"), "dirty\n")
	_, err := Switch(work, "content/beta")
	if code(err) != "CONFLICT" || !strings.Contains(strings.ToLower(err.Error()), "save or discard") {
		t.Fatal(err)
	}
	if current(t, work) != "content/alpha" {
		t.Fatal("must stay on the current branch")
	}
}

func TestSwitchFromDirtyMainSaysDiscardNotCheckpoint(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	must(Create(work, "New post: Alpha"))
	commitFile(t, work, "alpha.md", "a\n", "alpha")
	if err := LeaveToMain(work); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(work, "README.md"), "dirty on main\n")
	_, err := Switch(work, "content/alpha")
	msg := strings.ToLower(err.Error())
	if code(err) != "CONFLICT" || !strings.Contains(msg, "discard") || strings.Contains(msg, "checkpoint") {
		t.Fatal(err)
	}
	if current(t, work) != "main" {
		t.Fatal(current(t, work))
	}
}

func TestHasEditsOnlyOnceTheChangeDiffersFromMain(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	c := must(Create(work, "New post: Launch week"))
	if HasEdits(work, c.Branch) {
		t.Fatal("just created")
	}
	write(t, filepath.Join(work, "notes.md"), "hi\n")
	if HasEdits(work, c.Branch) {
		t.Fatal("an unsaved edit has nothing to share")
	}
	gitCLI(t, work, "add", "-A")
	gitCLI(t, work, "commit", "-q", "-m", "checkpoint: notes")
	if !HasEdits(work, c.Branch) {
		t.Fatal("saved edit")
	}
	gitCLI(t, work, "rm", "-q", "notes.md")
	gitCLI(t, work, "commit", "-q", "-m", "checkpoint: undo")
	if HasEdits(work, c.Branch) {
		t.Fatal("undone: files match main again")
	}
}

func TestHasEditsIgnoresMergesOfMain(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	c := must(Create(work, "New post: Launch week"))
	gitCLI(t, work, "checkout", "-q", "main")
	commitFile(t, work, "other.md", "x\n", "teammate")
	gitCLI(t, work, "push", "-q", "origin", "main")
	gitCLI(t, work, "checkout", "-q", c.Branch)
	gitCLI(t, work, "merge", "-q", "--no-ff", "-m", "merge main", "main")
	gitCLI(t, work, "fetch", "-q", "origin")
	if HasEdits(work, c.Branch) {
		t.Fatal("a merge of main is not an edit")
	}
}

func TestHasEditsWithoutOriginComparesWithLocalMain(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	c := must(Create(dir, "New post: Launch week"))
	if HasEdits(dir, c.Branch) {
		t.Fatal("just created")
	}
	commitFile(t, dir, "notes.md", "hi\n", "checkpoint: notes")
	if !HasEdits(dir, c.Branch) {
		t.Fatal("saved edit")
	}
}

func TestLeaveChecksOutMainAndKeepsTheChangeBranch(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	c := must(Create(dir, "New post: Draft"))
	commitFile(t, dir, "draft.md", "draft\n", "checkpoint: draft.md")
	if err := LeaveToMain(dir); err != nil {
		t.Fatal(err)
	}
	if current(t, dir) != "main" || !localBranchExists(t, dir, c.Branch) {
		t.Fatal("left")
	}
	if err := LeaveToMain(dir); err != nil || current(t, dir) != "main" {
		t.Fatal("a no-op on main", err)
	}
}

func TestLeaveRefusesADirtyTree(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	c := must(Create(dir, "New post: Dirty"))
	write(t, filepath.Join(dir, "README.md"), "dirty\n")
	err := LeaveToMain(dir)
	if code(err) != "CONFLICT" || !strings.Contains(err.Error(), "Save or discard your edits") {
		t.Fatal(err)
	}
	if current(t, dir) != c.Branch {
		t.Fatal(current(t, dir))
	}
}

func TestDiscardDeletesTheCheckedOutChangeAndReturnsToMain(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	branch := must(Create(work, "New post: Abandoned")).Branch
	commitFile(t, work, "abandoned.md", "x\n", "checkpoint: abandoned")
	gitCLI(t, work, "checkout", "-q", "main")
	other := must(Create(work, "New post: Other")).Branch
	gitCLI(t, work, "checkout", "-q", branch)

	left := must(Discard(work, branch))
	if !left || current(t, work) != "main" || localBranchExists(t, work, branch) || exists(filepath.Join(work, "abandoned.md")) {
		t.Fatal("not discarded")
	}
	if !localBranchExists(t, work, other) {
		t.Fatal("other change must stay")
	}
}

func TestDiscardAnotherChangeStaysPut(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	doomed := must(Create(work, "New post: Doomed")).Branch
	commitFile(t, work, "doomed.md", "x\n", "doomed")
	gitCLI(t, work, "checkout", "-q", "main")
	kept := must(Create(work, "New post: Kept")).Branch
	// Unsaved edits on the checked-out change don't block deleting a different one.
	write(t, filepath.Join(work, "README.md"), "edited\n")
	if left := must(Discard(work, doomed)); left || current(t, work) != kept || localBranchExists(t, work, doomed) {
		t.Fatal("wrong discard")
	}
}

func TestDiscardRefusesNonChangesAndADirtyCheckedOutChange(t *testing.T) {
	work := cloneWithOrigin(t, t.TempDir())
	if _, err := Discard(work, "main"); code(err) != "BADREQ" {
		t.Fatal(err)
	}
	if _, err := Discard(work, "content/nope"); code(err) != "ENOENT" {
		t.Fatal(err)
	}
	branch := must(Create(work, "New post: Dirty")).Branch
	write(t, filepath.Join(work, "README.md"), "edited\n")
	if _, err := Discard(work, branch); code(err) != "CONFLICT" || !localBranchExists(t, work, branch) {
		t.Fatal(err)
	}
}

func TestBranchDiffCoversCommitsEditsAndNewFilesSinceMain(t *testing.T) {
	dir := t.TempDir()
	gitCLI(t, dir, "init", "-q", "-b", "main")
	gitCLI(t, dir, "config", "user.name", "Ada")
	gitCLI(t, dir, "config", "user.email", "ada@example.com")
	write(t, filepath.Join(dir, "a.md"), "one\n")
	write(t, filepath.Join(dir, ".gitignore"), "ignored.txt\n")
	gitCLI(t, dir, "add", "-A")
	gitCLI(t, dir, "commit", "-qm", "base")
	gitCLI(t, dir, "checkout", "-qb", "content/x")
	write(t, filepath.Join(dir, "a.md"), "one\ntwo\n")
	gitCLI(t, dir, "commit", "-qam", "edit")
	// main moving on later is not part of this branch's changes.
	gitCLI(t, dir, "checkout", "-q", "main")
	commitFile(t, dir, "main-only.md", "m\n", "main moves")
	gitCLI(t, dir, "checkout", "-q", "content/x")
	// Uncommitted and new files count too; ignored ones don't.
	write(t, filepath.Join(dir, "a.md"), "one\ntwo\nthree\n")
	write(t, filepath.Join(dir, "new.md"), "fresh\n")
	write(t, filepath.Join(dir, "ignored.txt"), "no\n")

	before := gitCLI(t, dir, "status", "--porcelain")
	d := must(platform.GetBranchDiff(dir))
	if *d.Base != "main" || *d.Branch != "content/x" {
		t.Fatal(*d.Base, *d.Branch)
	}
	for _, want := range []string{"+two", "+three", "b/new.md"} {
		if !strings.Contains(d.Diff, want) {
			t.Fatalf("missing %s in %s", want, d.Diff)
		}
	}
	if strings.Contains(d.Diff, "ignored.txt") || strings.Contains(d.Diff, "main-only.md") {
		t.Fatal(d.Diff)
	}
	if gitCLI(t, dir, "status", "--porcelain") != before {
		t.Fatal("the real index and working tree must be untouched")
	}
}

// --- HTTP ---

type app struct {
	t   *testing.T
	mux *http.ServeMux
}

func newApp(t *testing.T, projects platform.Projects) *app {
	mux := http.NewServeMux()
	Register(mux, projects)
	return &app{t, mux}
}

func (a *app) call(method, uri string, body any) (int, map[string]any) {
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, uri, bytes.NewReader(b))
	} else {
		r = httptest.NewRequest(method, uri, nil)
	}
	w := httptest.NewRecorder()
	a.mux.ServeHTTP(w, r)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func TestHTTPCreateAndActive(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "site")
	seedRepo(t, dir)
	// A bare origin so create can fetch main.
	gitCLI(t, tmp, "clone", "-q", "--bare", dir, "origin.git")
	gitCLI(t, dir, "remote", "add", "origin", filepath.Join(tmp, "origin.git"))
	gitCLI(t, dir, "fetch", "-q", "origin")
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})

	s, v := a.call("POST", "/api/changes", map[string]any{"project": "site", "title": "New post: Launch week"})
	if s != 201 || v["branch"] != "content/launch-week" || v["title"] != "Launch week" {
		t.Fatal(s, v)
	}
	s, v = a.call("GET", "/api/changes/active?project=site", nil)
	if s != 200 || v["branch"] != "content/launch-week" || v["title"] != "Launch week" {
		t.Fatal(s, v)
	}
	// A diverged tip, so the list includes it.
	commitFile(t, dir, "post.md", "hi\n", "post")
	s, v = a.call("GET", "/api/changes?project=site", nil)
	first := v["changes"].([]any)[0].(map[string]any)
	if s != 200 || first["branch"] != "content/launch-week" || first["title"] != "Launch week" || first["lastEdited"].(float64) <= 0 {
		t.Fatal(s, v)
	}
	// A second change, then switch back.
	if s, v = a.call("POST", "/api/changes", map[string]any{"project": "site", "title": "Other"}); s != 201 {
		t.Fatal(s, v)
	}
	commitFile(t, dir, "other.md", "x\n", "other")
	s, v = a.call("POST", "/api/changes/content%2Flaunch-week/switch", map[string]any{"project": "site"})
	if s != 200 || v["branch"] != "content/launch-week" || current(t, dir) != "content/launch-week" {
		t.Fatal(s, v)
	}
	// Back on main: no active change.
	gitCLI(t, dir, "checkout", "-q", "main")
	if s, v = a.call("GET", "/api/changes/active?project=site", nil); s != 404 {
		t.Fatal(s, v)
	}
}

func TestHTTPEditsReportsWhetherTheChangeDiffersFromMain(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
	c := must(Create(dir, "New post: Launch week"))
	uri := "/api/changes/content%2Flaunch-week/edits?project=site"
	if s, v := a.call("GET", uri, nil); s != 200 || v["hasEdits"] != false {
		t.Fatal(s, v)
	}
	gitCLI(t, dir, "checkout", "-q", c.Branch)
	commitFile(t, dir, "notes.md", "hi\n", "checkpoint: notes")
	if _, v := a.call("GET", uri, nil); v["hasEdits"] != true {
		t.Fatal(v)
	}
	// Not a change of this project.
	if s, _ := a.call("GET", "/api/changes/main/edits?project=site", nil); s != 400 {
		t.Fatal(s)
	}
}

func TestHTTPLeaveRoute(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
	c := must(Create(dir, "New post: Leave"))
	commitFile(t, dir, "leave.md", "leave\n", "checkpoint: leave.md")
	s, v := a.call("POST", "/api/changes/leave", map[string]any{"project": "site"})
	if s != 200 || v["branch"] != "main" || current(t, dir) != "main" || !localBranchExists(t, dir, c.Branch) {
		t.Fatal(s, v)
	}
	if s, _ := a.call("POST", "/api/changes/leave", map[string]any{"project": "nope"}); s != 404 {
		t.Fatal(s)
	}
}

func TestHTTPSaveEditsCheckpointsOnAChangeBeforeLeaving(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
	c := must(Create(dir, "New post: Leftovers"))
	write(t, filepath.Join(dir, "README.md"), "unsaved\n")
	if s, v := a.call("POST", "/api/changes/leave", map[string]any{"project": "site"}); s != 200 {
		t.Fatal(s, v)
	}
	if got := gitCLI(t, dir, "log", "-1", "--format=%s", c.Branch); got != "checkpoint: Saved edits" {
		t.Fatal(got)
	}
}

func TestHTTPDiscardAndBranchDiff(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "site")
	seedRepo(t, dir)
	a := newApp(t, platform.ProjectMap{"site": {Dir: dir}})
	c := must(Create(dir, "New post: Gone"))
	commitFile(t, dir, "gone.md", "x\n", "checkpoint: gone")
	s, v := a.call("GET", "/api/branch-diff?project=site", nil)
	if s != 200 || v["base"] != "main" || v["branch"] != c.Branch || !strings.Contains(v["diff"].(string), "b/gone.md") {
		t.Fatal(s, v)
	}
	s, v = a.call("DELETE", "/api/changes/content%2Fgone?project=site", nil)
	if s != 200 || v["branch"] != "main" || v["closedPr"] != nil || localBranchExists(t, dir, c.Branch) {
		t.Fatal(s, v)
	}
}
