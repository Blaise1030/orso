package server

// Ports of tests/changes/conflict_preview.rs rows through the daemon's real conflict previews:
// the real snapshot build (npm run build, wails/preview) and the real token-checked origin.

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

	"github.com/Blaise1030/orso/wails/changes"
)

// changesPreviewRepo is a repo whose package.json builds with build, with node_modules present.
func changesPreviewRepo(t *testing.T, build string) string {
	repo := filepath.Join(t.TempDir(), "site")
	_ = os.MkdirAll(repo, 0o755)
	changesGit(t, repo, "init", "-q", "-b", "main")
	changesWrite(t, filepath.Join(repo, "package.json"), `{"scripts":{"build":"`+build+`"}}`)
	return repo
}

func changesWrite(t *testing.T, path, text string) {
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func changesPreviewCommit(t *testing.T, repo, text string) string {
	changesWrite(t, filepath.Join(repo, "index.html"), text)
	changesGit(t, repo, "add", ".")
	changesGit(t, repo, "commit", "-q", "-m", "page")
	return changesGit(t, repo, "rev-parse", "HEAD")
}

func changesServe(t *testing.T, m *changes.ConflictPreviews, source changes.Source, rest, section string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	if err := m.Serve(w, "session", source, rest, section); err != nil {
		t.Fatalf("serve %s: %v", rest, err)
	}
	return w
}

// Port of tests/changes/conflict_preview.rs::distinct_snapshots_assets_invalid_build_and_cleanup.
func TestRealBuildDistinctSnapshotsAssetsInvalidBuildAndCleanup(t *testing.T) {
	repo := changesPreviewRepo(t, "mkdir -p dist/assets && cp index.html dist/index.html && cp site.css dist/assets/site.css")
	changesWrite(t, filepath.Join(repo, "site.css"), "body { color: red }\n")
	yours := changesPreviewCommit(t, repo, "<h1>Yours</h1>\n")
	latest := changesPreviewCommit(t, repo, "<h1>Latest</h1>\n")
	result := changesPreviewCommit(t, repo, "<h1>Result</h1>\n")
	_ = os.MkdirAll(filepath.Join(repo, "node_modules"), 0o755)
	m := newDaemon(t, nil).changes.Previews
	for _, c := range []struct {
		source        changes.Source
		rev, expected string
	}{{changes.SourceYours, yours, "Yours"}, {changes.SourceLatest, latest, "Latest"}, {changes.SourceResult, result, "Result"}} {
		if st := m.Prepare(repo, "session", c.source, c.rev); st.Status != "ready" {
			t.Fatalf("%s: %+v", c.expected, st)
		}
		if body := changesServe(t, m, c.source, "index.html", "").Body.String(); body != "<h1>"+c.expected+"</h1>\n" {
			t.Fatalf("%s: %q", c.expected, body)
		}
	}
	css := changesServe(t, m, changes.SourceLatest, "assets/site.css", "")
	if css.Header().Get("content-type") != "text/css; charset=utf-8" || css.Body.String() != "body { color: red }\n" {
		t.Fatal(css.Header(), css.Body.String())
	}
	if body := changesServe(t, m, changes.SourceYours, "index.html", "hero").Body.String(); strings.Contains(body, "data-conflict-highlight") {
		t.Fatal(body)
	}
	if body := changesServe(t, m, changes.SourceYours, "index.html", "hero');alert(1)//").Body.String(); strings.Contains(body, "alert(1)") {
		t.Fatal(body)
	}
	if err := m.Serve(httptest.NewRecorder(), "session", changes.SourceResult, "../secret", ""); err == nil {
		t.Fatal("served ../secret")
	}
	if b, _ := os.ReadFile(filepath.Join(repo, "index.html")); string(b) != "<h1>Result</h1>\n" {
		t.Fatalf("the checkout changed: %q", b)
	}

	changesWrite(t, filepath.Join(repo, "package.json"), `{"scripts":{"build":"node -e \"throw new SyntaxError('broken page')\""}}`)
	broken := changesPreviewCommit(t, repo, "<h1>Broken</h1>\n")
	if st := m.Prepare(repo, "session", changes.SourceResult, broken); st.Status != "invalid" || !m.IsInvalid("session", changes.SourceResult) {
		t.Fatalf("a broken build: %+v", st)
	}
	changesWrite(t, filepath.Join(repo, "package.json"), `{"scripts":{"build":"mkdir -p dist"}}`)
	noPage := changesPreviewCommit(t, repo, "<h1>No build output</h1>\n")
	if st := m.Prepare(repo, "session", changes.SourceResult, noPage); st.Status != "unavailable" {
		t.Fatalf("a build without a page: %+v", st)
	}
	m.RemoveSession("session")
	if m.IsInvalid("session", changes.SourceResult) {
		t.Fatal("still invalid after removal")
	}
	if err := m.Serve(httptest.NewRecorder(), "session", changes.SourceYours, "", ""); err == nil {
		t.Fatal("served after removal")
	}
}

// changesOriginGet is one request to a snapshot origin, redirects not followed.
func changesOriginGet(t *testing.T, port int, path, cookie string) (int, http.Header, string) {
	t.Helper()
	req, _ := http.NewRequest("GET", "http://127.0.0.1:"+strconv.Itoa(port)+path, nil)
	req.Host = "localhost"
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, string(b)
}

// Port of tests/changes/conflict_preview.rs::each_snapshot_is_served_at_the_root_of_its_own_origin.
func TestRealOriginEachSnapshotIsServedAtTheRootOfItsOwnOrigin(t *testing.T) {
	repo := changesPreviewRepo(t, "mkdir -p dist && cp index.html dist/index.html")
	rev := changesPreviewCommit(t, repo, `<html><head></head><body><section id="hero"><a href="/pricing">Hi</a></section></body></html>`)
	_ = os.MkdirAll(filepath.Join(repo, "node_modules"), 0o755)
	m := newDaemon(t, nil).changes.Previews // auth on: the daemon has a token
	st := m.Prepare(repo, "s", changes.SourceYours, rev)
	if st.Status != "ready" {
		t.Fatalf("%+v", st)
	}
	if st.Token == nil {
		t.Fatal("no origin token under auth")
	}
	token := *st.Token

	if s, _, _ := changesOriginGet(t, st.Port, "/", ""); s != 401 {
		t.Fatalf("the origin needs its token: %d", s)
	}
	s, h, _ := changesOriginGet(t, st.Port, "/?section=hero&t="+token, "")
	if s != 302 || h.Get("Location") != "/?section=hero" {
		t.Fatal(s, h)
	}
	cookie := "orso_preview_" + strconv.Itoa(st.Port) + "=" + token

	s, _, body := changesOriginGet(t, st.Port, "/?section=hero", cookie)
	if s != 200 || !strings.Contains(body, `<a href="/pricing">`) || !strings.Contains(body, "data-conflict-highlight") {
		t.Fatal(s, body)
	}
	if !m.HasPage("s", changes.SourceYours, "/") {
		t.Fatal("no page at /")
	}
	s, _, body = changesOriginGet(t, st.Port, "/missing/", cookie)
	if s != 404 || !strings.Contains(body, "missing from the preview") {
		t.Fatal(s, body)
	}
	if m.HasPage("s", changes.SourceYours, "/missing/") || m.HasPage("s", changes.SourceLatest, "/") {
		t.Fatal("has a page it should not")
	}
	if s, _, _ := changesOriginGet(t, st.Port, "/missing.css", cookie); s != 404 {
		t.Fatal(s)
	}
	m.RemoveSession("s")
	if c, err := net.Dial("tcp", "127.0.0.1:"+strconv.Itoa(st.Port)); err == nil {
		c.Close()
		t.Fatal("the snapshot's port is still open")
	}
}
