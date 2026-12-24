package content

// Port of the settings-backed save tests in tests/content/content_mutation.rs.

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

type env struct {
	t   *testing.T
	mux *http.ServeMux
	dir string
}

func newEnv(t *testing.T, dir string) *env {
	mux := http.NewServeMux()
	Register(mux, platform.ProjectMap{"site": {Dir: dir}}, Deps{})
	return &env{t, mux, dir}
}

func (e *env) call(method, uri string, body any) (int, any) {
	e.t.Helper()
	var r *http.Request
	if body != nil {
		r = httptest.NewRequest(method, uri, bytes.NewReader([]byte(toJSON(body, ""))))
		r.Header.Set("Content-Type", "application/json")
	} else {
		r = httptest.NewRequest(method, uri, nil)
	}
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	v, _ := parseJSON(w.Body.Bytes())
	return w.Code, v
}

func (e *env) read(collection, id string) any {
	e.t.Helper()
	code, v := e.call("GET", "/api/content/entry?project=site&collection="+collection+"&id="+id, nil)
	if code != 200 {
		e.t.Fatal(code, wire(v))
	}
	return v
}

func (e *env) branch() string { return run(e.t, e.dir, "branch", "--show-current") }

func (e *env) file(rel string) string {
	b, _ := os.ReadFile(filepath.Join(e.dir, rel))
	return string(b)
}

const postsSettings = `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown",
  "fields":[{"name":"title","type":"string","required":true},{"name":"date","type":"date"}],"view":{"fields":["title","date"]}}]}`

// settingsEnv: a project with these orso.json settings and src/content/posts/hello.md, on a change.
func settingsEnv(t *testing.T, settings, hello string) *env {
	dir := scaffold(t)
	write(t, filepath.Join(dir, "astro.config.mjs"), "export default {}\n")
	write(t, filepath.Join(dir, "orso.json"), settings)
	write(t, filepath.Join(dir, "src/content/posts/hello.md"), hello)
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "seed", "--allow-empty")
	run(t, dir, "checkout", "-q", "-b", "content/edit-content")
	return newEnv(t, dir)
}

func (e *env) putHello(fields any) (int, any) {
	entry := e.read("posts", "hello")
	return e.call("PUT", "/api/content/entry", obj("project", "site", "collection", "posts", "id", "hello",
		"branch", e.branch(), "hash", dig(entry, "hash"), "fields", fields))
}

// F2.6: a local-only project (no GitHub) saves content on main, as settings, design and chat do.
func TestLocalProjectsSaveOnMain(t *testing.T) {
	dir := scaffold(t)
	writeFixtureContent(t, dir, "")
	seedFixtureContent(t, dir, "")
	e := newEnv(t, dir)
	entry := e.read("blog", "welcome")
	code, v := e.call("PUT", "/api/content/entry", js(`{"project":"site","collection":"blog","id":"welcome","branch":"main","hash":`+toJSON(dig(entry, "hash"), "")+`,"fields":{"title":"Changed"}}`))
	if code != 200 || !strings.Contains(e.file(blogWelcome), "Changed") {
		t.Fatal(code, wire(v))
	}
	code, v = e.call("POST", "/api/content/entry", js(`{"project":"site","collection":"blog","slug":"new-post","branch":"main","fields":{"title":"Launch week","description":"Launch","pubDate":"2026-01-01"},"body":"Body\n"}`))
	if code != 200 {
		t.Fatal(code, toJSON(v, ""))
	}
	if _, err := os.Stat(filepath.Join(dir, "src/content/blog/en/new-post.md")); err != nil {
		t.Fatal("new-post not written")
	}
	if b := strings.TrimSpace(run(t, dir, "branch", "--show-current")); b != "main" {
		t.Fatal(b)
	}
}

// A local-only project's entry opened on another branch still can't be saved onto main.
func TestLocalProjectsRefuseAnEntryOpenedOnAnotherBranch(t *testing.T) {
	dir := scaffold(t)
	writeFixtureContent(t, dir, "")
	seedFixtureContent(t, dir, "")
	e := newEnv(t, dir)
	entry := e.read("blog", "welcome")
	code, v := e.call("PUT", "/api/content/entry", js(`{"project":"site","collection":"blog","id":"welcome","branch":"content/gone","hash":`+toJSON(dig(entry, "hash"), "")+`,"fields":{"title":"Changed"}}`))
	if code != 409 || dig(v, "error", "reason") != "branch_changed" {
		t.Fatal(code, wire(v))
	}
}

// asGitHub makes e's project a GitHub one (it has a repo), whose live site can't be edited directly.
func (e *env) asGitHub() *env {
	*e = *envProjects(e.t, platform.ProjectMap{"site": {Dir: e.dir, Repo: "acme/site"}}, e.dir, Deps{})
	return e
}

func TestSaveSettingsBackedWithoutPreview(t *testing.T) {
	e := settingsEnv(t, postsSettings, "---\ntitle: Hello\ndate: 2026-01-01\n---\nBody\n")
	code, v := e.call("POST", "/api/content/entry", obj("project", "site", "collection", "posts", "slug", "fresh",
		"branch", e.branch(), "fields", js(`{"title":"Fresh","date":"2026-02-01"}`), "body", "Hi\n"))
	if code != 200 {
		t.Fatal(code, wire(v))
	}
	if _, err := os.Stat(filepath.Join(e.dir, "src/content/posts/fresh.md")); err != nil {
		t.Fatal(err)
	}
	if code, v := e.putHello(js(`{"title":"Updated"}`)); code != 200 {
		t.Fatal(code, wire(v))
	}
	if text := e.file("src/content/posts/hello.md"); !strings.Contains(text, `title: "Updated"`) && !strings.Contains(text, "title: Updated") {
		t.Fatal(text)
	}
	if got := run(t, e.dir, "log", "-1", "--format=%s"); got != "checkpoint: Update posts/hello" {
		t.Fatal(got)
	}
}

func TestSaveSettingsBackedRequiresTitle(t *testing.T) {
	e := settingsEnv(t, postsSettings, "---\ntitle: Hello\ndate: 2026-01-01\n---\nBody\n")
	code, v := e.call("POST", "/api/content/entry", obj("project", "site", "collection", "posts", "slug", "missing-title",
		"branch", e.branch(), "fields", js(`{"date":"2026-02-01"}`), "body", "Hi\n"))
	if code != 422 || dig(v, "error", "reason") != "invalid_schema" {
		t.Fatal(code, wire(v))
	}
	if _, err := os.Stat(filepath.Join(e.dir, "src/content/posts/missing-title.md")); err == nil {
		t.Fatal("written")
	}
}

const productSettings = `{"contentMerge":false,"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown",
  "fields":[{"name":"title","type":"string","required":true},
    {"name":"sku","type":"string","required":true,"pattern":{"regex":"^[A-Z]{2}-[0-9]{3}$","message":"Use two capitals, a dash and three digits"}},
    {"name":"legacyId","type":"number","hidden":true},
    {"name":"seo","type":"object","required":true,"fields":[{"name":"title","type":"string","required":true}]}]}]}`

const product = "---\ntitle: Hello\nsku: AB-123\nlegacyId: 42\nstray: old\nseo:\n  title: Hello SEO\n---\nBody\n"

func TestNestedRequiredAndPatternMessagesRefuseTheSaveAtTheirPaths(t *testing.T) {
	e := settingsEnv(t, productSettings, product)
	code, v := e.putHello(js(`{"sku":"abc","seo":{"title":""}}`))
	if code != 422 || dig(v, "error", "reason") != "invalid_schema" {
		t.Fatal(code, wire(v))
	}
	eqJSON(t, dig(v, "error", "details"), `[{"path":["sku"],"message":"Use two capitals, a dash and three digits"},{"path":["seo","title"],"message":"required"}]`)
	if e.file("src/content/posts/hello.md") != product {
		t.Fatal("written")
	}
	if code, v := e.putHello(js(`{"sku":"WD-042","seo":{"title":"Fixed"}}`)); code != 200 {
		t.Fatal(code, wire(v))
	}
	if text := e.file("src/content/posts/hello.md"); !strings.Contains(text, "WD-042") || !strings.Contains(text, "Fixed") {
		t.Fatal(text)
	}
}

func TestHiddenFieldsSurviveASaveWithoutContentMerge(t *testing.T) {
	e := settingsEnv(t, productSettings, product)
	if code, v := e.putHello(js(`{"title":"Renamed"}`)); code != 200 {
		t.Fatal(code, wire(v))
	}
	text := e.file("src/content/posts/hello.md")
	// contentMerge: false still drops keys the schema doesn't declare.
	if !strings.Contains(text, "Renamed") || !strings.Contains(text, "legacyId: 42") || strings.Contains(text, "stray") {
		t.Fatal(text)
	}
}

func TestAListOutsideItsMinAndMaxIsRefusedOnSave(t *testing.T) {
	e := settingsEnv(t, `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown",
	  "fields":[{"name":"title","type":"string"},{"name":"faq","type":"string","required":false,"list":{"min":1,"max":2}}]}]}`,
		"---\ntitle: Hello\nfaq:\n  - One\n---\nBody\n")
	before := e.file("src/content/posts/hello.md")
	for _, c := range [][2]string{{`[]`, "add at least 1 item"}, {`["a","b","c"]`, "use at most 2 items"}} {
		code, v := e.putHello(obj("faq", js(c[0])))
		if code != 422 {
			t.Fatal(code, wire(v))
		}
		eqJSON(t, dig(v, "error", "details"), `[{"path":["faq"],"message":"`+c[1]+`"}]`)
		if e.file("src/content/posts/hello.md") != before {
			t.Fatal("written")
		}
	}
	if code, v := e.putHello(js(`{"faq":["a","b"]}`)); code != 200 {
		t.Fatal(code, wire(v))
	}
}

func TestListFileProblemsAreReportedAtTheItemIndex(t *testing.T) {
	e := settingsEnv(t, `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","fields":[{"name":"title","type":"string"}]},
	  {"name":"products","type":"file","path":"src/data/products.json","kind":"json","list":true,
	   "fields":[{"name":"sku","type":"string","required":true,"pattern":{"regex":"^[A-Z]{2}-[0-9]{3}$","message":"Use two capitals, a dash and three digits"}}]}]}`,
		"---\ntitle: Hello\n---\nBody\n")
	seed := "[{\"sku\":\"AB-123\"},{\"sku\":\"CD-456\"}]\n"
	write(t, filepath.Join(e.dir, "src/data/products.json"), seed)
	run(t, e.dir, "add", "-A")
	run(t, e.dir, "commit", "-qm", "products")
	entry := e.read("products", "products")
	code, v := e.call("PUT", "/api/content/entry", obj("project", "site", "collection", "products", "id", "products",
		"branch", e.branch(), "hash", dig(entry, "hash"), "fields", NewObj(),
		"items", js(`[{"sku":"AB-123"},{"sku":"abc"},{"sku":""}]`)))
	if code != 422 {
		t.Fatal(code, wire(v))
	}
	eqJSON(t, dig(v, "error", "details"), `[{"path":[1,"sku"],"message":"Use two capitals, a dash and three digits"},{"path":[2,"sku"],"message":"required"}]`)
	if e.file("src/data/products.json") != seed {
		t.Fatal("written")
	}
}

func readonlyEnv(t *testing.T) *env {
	e := settingsEnv(t, postsSettings, "---\ntitle: Hello\ndate: 2026-01-01\n---\nBody\n")
	write(t, filepath.Join(e.dir, "orso.json"), `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown",
	  "fields":[{"name":"title","type":"string","required":true},{"name":"date","type":"date","readonly":true},
	    {"name":"seo","type":"object","required":false,"fields":[{"name":"canonical","type":"string","readonly":true}]}]}]}`)
	write(t, filepath.Join(e.dir, "src/content/posts/hello.md"), "---\ntitle: Hello\ndate: 2026-01-01\nseo:\n  canonical: https://example.com/a\n---\nBody\n")
	run(t, e.dir, "add", "-A")
	run(t, e.dir, "commit", "-qm", "readonly")
	return e
}

func TestReadonlyChangeIsRefusedAgainstTheFileOnDisk(t *testing.T) {
	e := readonlyEnv(t)
	before, head := e.file("src/content/posts/hello.md"), run(t, e.dir, "rev-parse", "HEAD")
	code, v := e.putHello(js(`{"date":"2027-02-02"}`))
	if code != 400 || dig(v, "error", "message") != "date is read-only" || dig(v, "error", "reason") != "read_only" {
		t.Fatal(code, wire(v))
	}
	code, v = e.putHello(js(`{"seo":{"canonical":"https://example.com/b"}}`))
	if code != 400 || dig(v, "error", "message") != "seo.canonical is read-only" {
		t.Fatal(code, wire(v))
	}
	if e.file("src/content/posts/hello.md") != before || run(t, e.dir, "rev-parse", "HEAD") != head {
		t.Fatal("changed")
	}
}

func TestReadonlyValuesSentUnchangedDoNotBlockASave(t *testing.T) {
	e := readonlyEnv(t)
	fields := asObj(dig(e.read("posts", "hello"), "fields"))
	fields.Set("title", "Updated")
	if code, v := e.putHello(fields); code != 200 {
		t.Fatal(code, wire(v))
	}
	if text := e.file("src/content/posts/hello.md"); !strings.Contains(text, "Updated") || !strings.Contains(text, "https://example.com/a") {
		t.Fatal(text)
	}
}

func TestReadonlyIsComparedWithTheWorkingFileNotHead(t *testing.T) {
	e := readonlyEnv(t)
	path := filepath.Join(e.dir, "src/content/posts/hello.md")
	// Changed on disk by another tool, not committed.
	write(t, path, strings.ReplaceAll(e.file("src/content/posts/hello.md"), "2026-01-01", "2026-03-03"))
	code, v := e.putHello(js(`{"date":"2026-01-01"}`))
	if code != 400 || dig(v, "error", "message") != "date is read-only" {
		t.Fatal(code, wire(v))
	}
	if code, v := e.putHello(js(`{"title":"Updated","date":"2026-03-03"}`)); code != 200 {
		t.Fatal(code, wire(v))
	}
}

func TestPreviewPathWithoutAPreviewKeyIsEmptyNotAnError(t *testing.T) {
	e := settingsEnv(t, postsSettings, "---\ntitle: Hello\n---\nBody\n")
	code, v := e.call("POST", "/api/content/preview-path", obj("project", "site", "collection", "posts", "id", "hello"))
	if code != 200 || dig(v, "path") != "" {
		t.Fatal(code, wire(v))
	}
}

func TestPreviewPathUsesThePreviewKey(t *testing.T) {
	e := settingsEnv(t, `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","preview":"/blog/{slug}/"}]}`,
		"---\ntitle: Hello\n---\nBody\n")
	code, v := e.call("POST", "/api/content/preview-path", obj("project", "site", "collection", "posts", "id", "hello"))
	if code != 200 || dig(v, "path") != "/blog/hello/" {
		t.Fatal(code, wire(v))
	}
}
