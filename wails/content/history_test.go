package content

// Port of tests/content/content_history.rs.

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

const (
	sample      = "src/content/posts/hello-orso.md"
	sample2     = "src/content/posts/hello-orso-2.md"
	blogWelcome = "src/content/blog/en/welcome.md"
)

// scaffold stands in for a project made from the astro starter: a sample post and a README
// committed on main.
func scaffold(t *testing.T) string {
	dir := t.TempDir()
	write(t, filepath.Join(dir, sample), "---\ntitle: Hello orso\n---\nHello.\n")
	write(t, filepath.Join(dir, "README.md"), "# Site\n")
	gitInit(t, dir)
	run(t, dir, "config", "user.name", "Test")
	run(t, dir, "config", "user.email", "test@example.com")
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "scaffold")
	return dir
}

func appendTo(t *testing.T, dir, path, text string) {
	b, _ := os.ReadFile(filepath.Join(dir, path))
	write(t, filepath.Join(dir, path), string(b)+text)
}

// checkpoint commits everything and returns the new HEAD.
func checkpoint(t *testing.T, dir, summary string) string {
	t.Helper()
	if ok, err := platform.Checkpoint(dir, summary); err != nil || !ok {
		t.Fatalf("checkpoint %q: %v %v", summary, ok, err)
	}
	return run(t, dir, "rev-parse", "HEAD")
}

func summaries(log []FileVersion) []string {
	var out []string
	for _, v := range log {
		out = append(out, v.Summary)
	}
	return out
}

func TestFileLogListsCommitsTouchingPathNewestFirst(t *testing.T) {
	dir := scaffold(t)
	run(t, dir, "checkout", "-q", "-b", "content/x")
	appendTo(t, dir, sample, "\nOne.\n")
	checkpoint(t, dir, "one")
	appendTo(t, dir, "README.md", "\nOther.\n")
	checkpoint(t, dir, "other")
	appendTo(t, dir, sample, "\nTwo.\n")
	checkpoint(t, dir, "two")
	log := must(FileLog(dir, sample))
	if log[0].Summary != "two" || log[1].Summary != "one" {
		t.Fatal(summaries(log))
	}
	for _, v := range log {
		if v.Summary == "other" || v.Path != sample {
			t.Fatalf("%+v", v)
		}
	}
}

func TestFileLogMarksMainCommitsPublished(t *testing.T) {
	dir := scaffold(t)
	base := run(t, dir, "rev-parse", "main")
	run(t, dir, "checkout", "-q", "-b", "content/x")
	appendTo(t, dir, sample, "\nDraft.\n")
	draft := checkpoint(t, dir, "draft")
	published := map[string]bool{}
	for _, v := range must(FileLog(dir, sample)) {
		published[v.Sha] = v.Published
	}
	if p, ok := published[draft]; !ok || p {
		t.Fatal("draft", published)
	}
	if !published[base] {
		t.Fatal("scaffold", published)
	}
}

func TestFileLogFollowsRenamesAndFileAtReadsOldPath(t *testing.T) {
	dir := scaffold(t)
	appendTo(t, dir, sample, "\nBefore the move.\n")
	checkpoint(t, dir, "before")
	run(t, dir, "mv", sample, sample2)
	checkpoint(t, dir, "moved")
	log := must(FileLog(dir, sample2))
	if log[0].Summary != "moved" || log[0].Path != sample2 {
		t.Fatalf("%+v", log[0])
	}
	for _, v := range log {
		if v.Summary == "before" {
			if v.Path != sample || !strings.Contains(must(FileAt(dir, v.Sha, v.Path)), "Before the move.") {
				t.Fatalf("%+v", v)
			}
			return
		}
	}
	t.Fatal("no before", summaries(log))
}

func TestFileLogIsEmptyForUntrackedFile(t *testing.T) {
	dir := scaffold(t)
	path := "src/content/posts/new.md"
	write(t, filepath.Join(dir, path), "new\n")
	if log := must(FileLog(dir, path)); len(log) != 0 {
		t.Fatal(log)
	}
}

func TestFileLogSkipsDeletionCommits(t *testing.T) {
	dir := scaffold(t)
	appendTo(t, dir, sample, "\nFirst life.\n")
	checkpoint(t, dir, "first")
	os.Remove(filepath.Join(dir, sample))
	checkpoint(t, dir, "deleted")
	appendTo(t, dir, sample, "Second life.\n")
	checkpoint(t, dir, "recreated")
	log := must(FileLog(dir, sample))
	if log[0].Summary != "recreated" {
		t.Fatal(summaries(log))
	}
	for _, v := range log {
		if v.Summary == "deleted" {
			t.Fatal(summaries(log))
		}
		if _, err := FileAt(dir, v.Sha, v.Path); err != nil {
			t.Fatal(v.Summary, err)
		}
	}
}

func status(err error) int {
	var e *platform.Error
	if asPlatform(err, &e) {
		return e.Status
	}
	return 0
}

func TestFileAtRejectsOptionAndParentPaths(t *testing.T) {
	dir := scaffold(t)
	head := run(t, dir, "rev-parse", "HEAD")
	for _, p := range []string{"-x", "../x", "src/../x"} {
		if _, err := FileAt(dir, head, p); status(err) != 400 {
			t.Fatal(p, err)
		}
	}
	if _, err := FileAt(dir, head, "src/a..b.md"); err != nil && status(err) == 400 {
		t.Fatal(err)
	}
}

func TestFileAtRejectsNonHexSha(t *testing.T) {
	dir := scaffold(t)
	if _, err := FileAt(dir, "HEAD~1", sample); status(err) != 400 {
		t.Fatal(err)
	}
}

// contentProject: fixture blog/helpDocs content committed on main, then a change branch.
// The Rust test also starts the fake dev server; history reads don't need it.
func contentProject(t *testing.T) (*http.ServeMux, string) {
	dir := scaffold(t)
	writeContentManifest(t, dir, "")
	seedFixtureContent(t, dir, "")
	run(t, dir, "checkout", "-q", "-b", "content/edit-content")
	mux := http.NewServeMux()
	Register(mux, platform.ProjectMap{"site": {Dir: dir}}, Deps{})
	return mux, dir
}

func get(t *testing.T, mux *http.ServeMux, uri string) (int, any) {
	t.Helper()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest("GET", uri, nil))
	v, err := parseJSON(w.Body.Bytes())
	if err != nil {
		t.Fatalf("%s: %v %s", uri, err, w.Body)
	}
	return w.Code, v
}

func setTitle(t *testing.T, dir, title string) {
	b, _ := os.ReadFile(filepath.Join(dir, blogWelcome))
	lines := strings.Split(strings.TrimRight(string(b), "\n"), "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "title:") {
			lines[i] = "title: " + title
		}
	}
	write(t, filepath.Join(dir, blogWelcome), strings.Join(lines, "\n")+"\n")
}

func historyURI(entry, sha string) string {
	base := "/api/content/history"
	if sha != "" {
		base += "/" + sha
	}
	return base + "?project=site&collection=blog&id=" + entry
}

func TestHistoryEndpointListsVersions(t *testing.T) {
	mux, dir := contentProject(t)
	setTitle(t, dir, "Edited")
	checkpoint(t, dir, "edit welcome")
	code, v := get(t, mux, historyURI("welcome", ""))
	first := asArrIdx(dig(v, "versions"), 0)
	if code != 200 || dig(first, "summary") != "edit welcome" || !asObj(first).Has("published") {
		t.Fatal(code, wire(v))
	}
}

func TestVersionEndpointReturnsParsedOldContent(t *testing.T) {
	mux, dir := contentProject(t)
	setTitle(t, dir, "Old")
	old := checkpoint(t, dir, "old")
	setTitle(t, dir, "New")
	checkpoint(t, dir, "new")
	code, v := get(t, mux, historyURI("welcome", old[:10]))
	if code != 200 || dig(v, "sha") != old || dig(v, "path") != blogWelcome || dig(v, "fields", "title") != "Old" || dig(v, "parseable") != true {
		t.Fatal(code, wire(v))
	}
	if !strings.Contains(getStr(asObj(v), "source"), "Old") || !strings.Contains(getStr(asObj(v), "body"), "Body") {
		t.Fatal(wire(v))
	}
}

func TestVersionEndpoint404sForCommitNotTouchingEntry(t *testing.T) {
	mux, dir := contentProject(t)
	appendTo(t, dir, "README.md", "\nOther.\n")
	other := checkpoint(t, dir, "other")
	if code, v := get(t, mux, historyURI("welcome", other)); code != 404 {
		t.Fatal(code, wire(v))
	}
}

// The Rust test renames through POST /api/content/entry/rename, which isn't ported; a git mv
// checkpoint is the same history.
func TestVersionEndpointReturnsOldContentAfterRename(t *testing.T) {
	mux, dir := contentProject(t)
	setTitle(t, dir, "Before rename")
	before := checkpoint(t, dir, "before")
	if code, v := get(t, mux, "/api/content/entry?project=site&collection=blog&id=welcome"); code != 200 {
		t.Fatal(code, wire(v))
	}
	run(t, dir, "mv", blogWelcome, "src/content/blog/en/welcome2.md")
	checkpoint(t, dir, "Renamed welcome")
	code, v := get(t, mux, historyURI("welcome2", before))
	if code != 200 || dig(v, "path") != blogWelcome || dig(v, "fields", "title") != "Before rename" {
		t.Fatal(code, wire(v))
	}
}

func TestHistoryRequiresCollectionAndID(t *testing.T) {
	mux, _ := contentProject(t)
	if code, v := get(t, mux, "/api/content/history?project=site&collection=blog"); code != 400 {
		t.Fatal(code, wire(v))
	}
}
