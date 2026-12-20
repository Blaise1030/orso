package changes

// Port of tests/changes/conflict_preview.rs and the src/changes/conflict_preview.rs unit tests.
// The snapshot builder and origin server are the test seams of testkit_test.go.

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func previewCommit(t *testing.T, dir, text string) string {
	write(t, filepath.Join(dir, "index.html"), text)
	gitq(t, dir, "add", ".")
	gitq(t, dir, "-c", "user.name=Test", "-c", "user.email=t@example.com", "commit", "-q", "-m", "page")
	return gitq(t, dir, "rev-parse", "HEAD")
}

func previewRepo(t *testing.T, build string) string {
	repo := filepath.Join(t.TempDir(), "site")
	os.MkdirAll(repo, 0o755)
	gitq(t, repo, "init", "-q", "-b", "main")
	write(t, filepath.Join(repo, "package.json"), `{"scripts":{"build":"`+build+`"}}`)
	return repo
}

func serve(m *ConflictPreviews, session string, source Source, rest, section string) (*httptest.ResponseRecorder, error) {
	w := httptest.NewRecorder()
	err := m.Serve(w, session, source, rest, section)
	return w, err
}

func TestDistinctSnapshotsAssetsInvalidBuildAndCleanup(t *testing.T) {
	repo := previewRepo(t, "mkdir -p dist/assets && cp index.html dist/index.html && cp site.css dist/assets/site.css")
	write(t, filepath.Join(repo, "site.css"), "body { color: red }\n")
	yours := previewCommit(t, repo, "<h1>Yours</h1>\n")
	latest := previewCommit(t, repo, "<h1>Latest</h1>\n")
	result := previewCommit(t, repo, "<h1>Result</h1>\n")
	os.MkdirAll(filepath.Join(repo, "node_modules"), 0o755)
	m := NewConflictPreviews(t.TempDir(), shBuilder, httptestOpener)
	defer m.Shutdown()
	for _, c := range []struct {
		source        Source
		rev, expected string
	}{{SourceYours, yours, "Yours"}, {SourceLatest, latest, "Latest"}, {SourceResult, result, "Result"}} {
		if st := m.Prepare(repo, "session", c.source, c.rev); st.Status != "ready" {
			t.Fatal(st)
		}
		w := must(serve(m, "session", c.source, "index.html", ""))
		if w.Body.String() != "<h1>"+c.expected+"</h1>\n" {
			t.Fatal(w.Body.String())
		}
	}
	css := must(serve(m, "session", SourceLatest, "assets/site.css", ""))
	if css.Header().Get("content-type") != "text/css; charset=utf-8" || css.Body.String() != "body { color: red }\n" {
		t.Fatal(css.Header(), css.Body.String())
	}
	if w := must(serve(m, "session", SourceYours, "index.html", "hero")); strings.Contains(w.Body.String(), "data-conflict-highlight") {
		t.Fatal(w.Body.String())
	}
	if w := must(serve(m, "session", SourceYours, "index.html", "hero');alert(1)//")); strings.Contains(w.Body.String(), "alert(1)") {
		t.Fatal(w.Body.String())
	}
	if _, err := serve(m, "session", SourceResult, "../secret", ""); err == nil {
		t.Fatal("served ../secret")
	}
	if read(t, filepath.Join(repo, "index.html")) != "<h1>Result</h1>\n" {
		t.Fatal("checkout touched")
	}

	write(t, filepath.Join(repo, "package.json"), `{"scripts":{"build":"echo 'SyntaxError: broken page' >&2; exit 1"}}`)
	broken := previewCommit(t, repo, "<h1>Broken</h1>\n")
	if st := m.Prepare(repo, "session", SourceResult, broken); st.Status != "invalid" || !m.IsInvalid("session", SourceResult) {
		t.Fatal(st)
	}
	write(t, filepath.Join(repo, "package.json"), `{"scripts":{"build":"mkdir -p dist"}}`)
	noPage := previewCommit(t, repo, "<h1>No build output</h1>\n")
	if st := m.Prepare(repo, "session", SourceResult, noPage); st.Status != "unavailable" {
		t.Fatal(st)
	}
	m.RemoveSession("session")
	if m.IsInvalid("session", SourceResult) {
		t.Fatal("still invalid")
	}
	if _, err := serve(m, "session", SourceYours, "", ""); err == nil {
		t.Fatal("served after removal")
	}
}

func TestMissingDependenciesKeepTextFlowAvailable(t *testing.T) {
	m := NewConflictPreviews(t.TempDir(), shBuilder, httptestOpener)
	if st := m.Prepare(t.TempDir(), "s", SourceYours, "abc"); st.Status != "unavailable" {
		t.Fatal(st)
	}
	// No builder wired at all: unavailable too.
	if st := (&ConflictPreviews{Base: t.TempDir()}).Prepare(t.TempDir(), "s", SourceYours, "abc"); st.Status != "unavailable" {
		t.Fatal(st)
	}
}

func originGet(t *testing.T, port int, path string) (int, string) {
	res, err := http.Get("http://127.0.0.1:" + strconv.Itoa(port) + path)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

// The origin's token, 401 and 302 belong to wails/preview's OriginServer and are not here.
func TestEachSnapshotIsServedAtTheRootOfItsOwnOrigin(t *testing.T) {
	repo := previewRepo(t, "mkdir -p dist && cp index.html dist/index.html")
	rev := previewCommit(t, repo, `<html><head></head><body><section id="hero"><a href="/pricing">Hi</a></section></body></html>`)
	os.MkdirAll(filepath.Join(repo, "node_modules"), 0o755)
	m := NewConflictPreviews(t.TempDir(), shBuilder, httptestOpener)
	st := m.Prepare(repo, "s", SourceYours, rev)
	if st.Status != "ready" {
		t.Fatal(st)
	}
	status, body := originGet(t, st.Port, "/?section=hero")
	if status != 200 || !strings.Contains(body, `<a href="/pricing">`) || !strings.Contains(body, "data-conflict-highlight") || !m.HasPage("s", SourceYours, "/") {
		t.Fatal(status, body)
	}
	status, body = originGet(t, st.Port, "/missing/")
	if status != 404 || !strings.Contains(body, "missing from the preview") || m.HasPage("s", SourceYours, "/missing/") || m.HasPage("s", SourceLatest, "/") {
		t.Fatal(status, body)
	}
	if status, _ := originGet(t, st.Port, "/missing.css"); status != 404 {
		t.Fatal(status)
	}
	m.RemoveSession("s")
	if c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(st.Port)); err == nil {
		c.Close()
		t.Fatal("the snapshot's port is still open")
	}
}

func TestSafeRouteRejectsTraversal(t *testing.T) {
	if _, ok := safeRoute("../secret"); ok {
		t.Fatal("../secret")
	}
	if _, ok := safeRoute("a/%2e%2e/b"); ok {
		t.Fatal("%2e%2e")
	}
	if r, ok := safeRoute("page/"); !ok || r != "page" {
		t.Fatal(r, ok)
	}
}

func TestStartupSweepRemovesLeftoversAndTheirWorktreesOnly(t *testing.T) {
	root := t.TempDir()
	tmp, base, repo := filepath.Join(root, "tmp"), filepath.Join(root, "state/conflict-previews"), filepath.Join(root, "repo")
	os.MkdirAll(repo, 0o755)
	gitq(t, repo, "init", "-q", "-b", "main")
	gitq(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "--allow-empty", "-m", "base")
	mine := offlineWorktree(t, repo)
	for _, wt := range []string{filepath.Join(tmp, "orso-conflict-previews/.build-1"), filepath.Join(tmp, "wb-preview-old"), filepath.Join(base, ".build-2")} {
		gitq(t, repo, "worktree", "add", "--detach", "-q", wt, "HEAD")
	}
	os.MkdirAll(filepath.Join(base, "0123/assets"), 0o755)
	os.MkdirAll(filepath.Join(tmp, "wb-preview-abc/dist"), 0o755)
	os.MkdirAll(filepath.Join(tmp, "unrelated"), 0o755)
	write(t, filepath.Join(tmp, "wb-preview-file"), "not a dir")
	StartupSweep(base, tmp, []string{repo})
	if exists(base) || exists(filepath.Join(tmp, "orso-conflict-previews")) || exists(filepath.Join(tmp, "wb-preview-abc")) || exists(filepath.Join(tmp, "wb-preview-old")) {
		t.Fatal("left over")
	}
	if !exists(filepath.Join(tmp, "unrelated")) || !exists(filepath.Join(tmp, "wb-preview-file")) {
		t.Fatal("swept something unrelated")
	}
	if !listsWorktree(t, repo, mine) {
		t.Fatal("the sweep forgot the user's offline worktree")
	}
	if wt := gitq(t, repo, "worktree", "list", "--porcelain"); strings.Count(wt, "worktree ") != 2 {
		t.Fatal(wt)
	}
}
