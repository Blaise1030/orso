package settings

// Port of tests/settings/settings.rs: read and save of orso.yml (or orso.json) over HTTP,
// against a real git repo.

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/platform"
)

type env struct {
	t      *testing.T
	mux    *http.ServeMux
	dir    string
	events *platform.EventBus
}

func (e *env) file() string { return filepath.Join(e.dir, "orso.json") }
func (e *env) yml() string  { return filepath.Join(e.dir, "orso.yml") }

func (e *env) git(args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = e.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newEnv: a committed project, optionally on a change.
func newEnv(t *testing.T, change bool) *env {
	e := &env{t: t, dir: t.TempDir(), mux: http.NewServeMux(), events: &platform.EventBus{}}
	(&Service{Projects: platform.ProjectMap{"site": {Dir: e.dir}}, Events: e.events}).Register(e.mux)
	os.WriteFile(filepath.Join(e.dir, "README.md"), []byte("# Site\n"), 0o644)
	e.git("init", "-q", "-b", "main")
	e.git("config", "user.name", "Test")
	e.git("config", "user.email", "test@example.com")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "init")
	if change {
		if _, err := changes.Create(e.dir, "Edit settings"); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func (e *env) write(path, s string) {
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func read(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

func exists(path string) bool { _, err := os.Stat(path); return err == nil }

func (e *env) call(method, uri string, body any) (int, map[string]any) {
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, uri, bytes.NewReader(b))
	} else {
		r = httptest.NewRequest(method, uri, nil)
	}
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func (e *env) get() (int, map[string]any) { return e.call("GET", "/api/settings?project=site", nil) }

func (e *env) put(body map[string]any) (int, map[string]any) {
	body["project"] = "site"
	return e.call("PUT", "/api/settings", body)
}

func (e *env) branch() string { return e.git("branch", "--show-current") }

type obj = map[string]any

func errOf(v obj) obj { m, _ := v["error"].(obj); return m }

func detail0(v obj) obj {
	d, _ := errOf(v)["details"].([]any)
	if len(d) == 0 {
		return obj{}
	}
	return d[0].(obj)
}

func same(a, b any) bool {
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	return string(ja) == string(jb)
}

// parsed reads a settings file as plain JSON values (key order ignored).
func parsed(t *testing.T, path string) any {
	v, err := ParseSource(path, read(path))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := encode(v)
	var out any
	json.Unmarshal(b, &out)
	return out
}

func TestGetWithoutFile(t *testing.T) {
	e := newEnv(t, false)
	s, v := e.get()
	if s != 200 || v["exists"] != false || !same(v["settings"], obj{}) || v["siteRoot"] != "." || !same(v["errors"], obj{}) || v["hash"] != nil {
		t.Fatal(s, v)
	}
	d := v["defaults"].(obj)
	if d["dev"] != "npm run dev -- --port {port} --host {host} --ignore-lock" || d["root"] != "." {
		t.Fatal(d)
	}
}

func TestGetReportsTheNormalizedSiteRoot(t *testing.T) {
	e := newEnv(t, false)
	writeAstro(t, filepath.Join(e.dir, "site"), "astro.config.mjs")
	e.write(e.file(), `{"root":"./site/"}`)
	s, v := e.get()
	if s != 200 || !same(v["errors"], obj{}) || v["siteRoot"] != "site" {
		t.Fatal(s, v)
	}
}

func TestGetReportsFieldErrors(t *testing.T) {
	e := newEnv(t, false)
	e.write(e.file(), `{"dev":"x"}`)
	s, v := e.get()
	if s != 200 || v["exists"] != true || !strings.Contains(v["errors"].(obj)["dev"].(string), "{port}") || v["siteRoot"] != "." {
		t.Fatal(s, v)
	}
	e.write(e.file(), "nope")
	s, v = e.get()
	if m, _ := v["errors"].(obj)["_file"].(string); s != 200 || m == "" {
		t.Fatal(s, v)
	}
}

func TestSaveOnChangeWritesAndCheckpoints(t *testing.T) {
	e := newEnv(t, true)
	events, cancel := e.events.Subscribe()
	defer cancel()
	s, v := e.put(obj{"branch": e.branch(), "settings": obj{"root": "", "install": "pnpm install", "custom": 1, "note": ""}})
	if s != 200 || v["exists"] != true || v["file"] != "orso.yml" || exists(e.file()) {
		t.Fatal(s, v)
	}
	text := read(e.yml())
	if !same(parsed(t, e.yml()), obj{"install": "pnpm install", "custom": 1, "note": ""}) || !strings.HasSuffix(text, "\n") {
		t.Fatal(text)
	}
	if got := e.git("log", "-1", "--format=%s"); got != "checkpoint: Updated project settings" {
		t.Fatal(got)
	}
	if got := e.git("show", "--pretty=format:", "--name-only", "HEAD"); got != "orso.yml" {
		t.Fatal(got)
	}
	if got := e.git("status", "--porcelain", "orso.yml"); got != "" {
		t.Fatal(got)
	}
	var ev obj
	select {
	case text := <-events:
		json.Unmarshal([]byte(text), &ev)
	default:
	}
	if ev["type"] != "checkpoint.created" || ev["projectId"] != "site" || ev["sha"] != e.git("rev-parse", "HEAD") ||
		ev["summary"] != "Updated project settings" || ev["author"] != "Test" || ev["avatarUrl"] != nil {
		t.Fatal(ev)
	}
}

func TestSaveKeepsUnknownKeys(t *testing.T) {
	e := newEnv(t, true)
	e.write(e.file(), `{"x":{"y":1},"install":"a"}`)
	_, v := e.get()
	s, v := e.put(obj{"branch": e.branch(), "hash": v["hash"], "settings": obj{"x": obj{"y": 1}, "install": "b"}})
	if s != 200 || !same(parsed(t, e.file()), obj{"x": obj{"y": 1}, "install": "b"}) {
		t.Fatal(s, v)
	}
}

// asGitHub makes e's project a GitHub one (it has a repo), whose live site can't be edited directly.
func (e *env) asGitHub() *env {
	e.mux = http.NewServeMux()
	(&Service{Projects: platform.ProjectMap{"site": {Dir: e.dir, Repo: "acme/site"}}, Events: e.events}).Register(e.mux)
	return e
}

func TestSaveOnMainRequiresChange(t *testing.T) {
	e := newEnv(t, false).asGitHub()
	s, v := e.put(obj{"branch": e.branch(), "settings": obj{"install": "pnpm install"}})
	if s < 400 || s >= 500 || errOf(v)["code"] != "CHANGE_REQUIRED" || exists(e.file()) || exists(e.yml()) {
		t.Fatal(s, v)
	}
}

// A local-only project (no repo) saves on main itself, as content does.
func TestLocalProjectsSaveOnMain(t *testing.T) {
	e := newEnv(t, false)
	s, v := e.put(obj{"branch": "main", "settings": obj{"install": "pnpm install"}})
	if s != 200 || e.branch() != "main" || e.git("branch", "--list", "content/*") != "" {
		t.Fatal(s, v)
	}
	saved := e.git("show", "main:orso.yml")
	if !strings.Contains(saved, "install: pnpm install") {
		t.Fatal(saved)
	}
	s, v = e.put(obj{"branch": "content/gone", "hash": v["hash"], "settings": obj{"install": "npm ci"}})
	if s != 409 || errOf(v)["reason"] != "branch_changed" || strings.TrimSpace(read(e.yml())) != saved {
		t.Fatal(s, v)
	}
}

func TestSaveWithStaleHash(t *testing.T) {
	e := newEnv(t, true)
	e.write(e.file(), `{"install":"a"}`)
	b := e.branch()
	if s, v := e.put(obj{"branch": b, "hash": "wrong", "settings": obj{"install": "b"}}); errOf(v)["reason"] != "stale_content" {
		t.Fatal(s, v)
	}
	// No hash while the file exists is also stale.
	if s, v := e.put(obj{"branch": b, "settings": obj{"install": "b"}}); errOf(v)["reason"] != "stale_content" {
		t.Fatal(s, v)
	}
	if read(e.file()) != `{"install":"a"}` {
		t.Fatal(read(e.file()))
	}
}

func TestSaveRejectsInvalid(t *testing.T) {
	e := newEnv(t, true)
	e.write(e.file(), `{"install":"a"}`)
	_, v := e.get()
	s, v := e.put(obj{"branch": e.branch(), "hash": v["hash"], "settings": obj{"dev": "x"}})
	d := detail0(v)
	if s != 400 || errOf(v)["reason"] != "invalid_settings" || !same(d["path"], []string{"dev"}) || !strings.Contains(d["message"].(string), "{port}") {
		t.Fatal(s, v)
	}
	if read(e.file()) != `{"install":"a"}` {
		t.Fatal(read(e.file()))
	}
}

func TestGetReportsPublishingDefaultsAndErrors(t *testing.T) {
	e := newEnv(t, false)
	_, v := e.get()
	d := v["defaults"].(obj)
	if d["mergeMethod"] != "squash" || !same(d["prLabels"], []string{"orso"}) {
		t.Fatal(d)
	}
	e.write(e.file(), `{"mergeMethod":"rebase","prLabels":"orso"}`)
	s, v := e.get()
	errs := v["errors"].(obj)
	if _, file := errs["_file"]; s != 200 || errs["mergeMethod"] != `must be "squash" or "merge"` || file {
		t.Fatal(s, v)
	}
	if _, ok := errs["prLabels"].(string); !ok {
		t.Fatal(v)
	}
}

func TestSaveWritesPublishingFieldsAndRejectsBadOnes(t *testing.T) {
	e := newEnv(t, true)
	b := e.branch()
	s, v := e.put(obj{"branch": b, "settings": obj{"mergeMethod": "rebase"}})
	if s != 400 || errOf(v)["reason"] != "invalid_settings" || !same(detail0(v)["path"], []string{"mergeMethod"}) || exists(e.yml()) {
		t.Fatal(s, v)
	}
	s, v = e.put(obj{"branch": b, "settings": obj{"mergeMethod": "merge", "prLabels": []string{"blog", "orso"}}})
	if s != 200 || !same(parsed(t, e.yml()), obj{"mergeMethod": "merge", "prLabels": []string{"blog", "orso"}}) {
		t.Fatal(s, v)
	}
	// An empty merge method means unset, like the other text fields.
	s, v = e.put(obj{"branch": b, "hash": v["hash"], "settings": obj{"mergeMethod": ""}})
	if s != 200 || !same(parsed(t, e.yml()), obj{}) {
		t.Fatal(s, v)
	}
}

func TestSaveRepairsInvalidJSON(t *testing.T) {
	e := newEnv(t, true)
	e.write(e.file(), "nope")
	_, v := e.get()
	if _, ok := v["hash"].(string); !ok {
		t.Fatal(v)
	}
	s, v := e.put(obj{"branch": e.branch(), "hash": v["hash"], "settings": obj{"install": "pnpm install"}})
	if s != 200 || v["exists"] != true || !same(parsed(t, e.file()), obj{"install": "pnpm install"}) {
		t.Fatal(s, v)
	}
}

func TestGetReturnsTheFileTextAndName(t *testing.T) {
	e := newEnv(t, false)
	text := "# Site settings\ninstall: pnpm install # fast\nprLabels:\n- orso\n"
	e.write(e.yml(), text)
	e.write(e.file(), `{"install":"ignored"}`)
	s, v := e.get()
	if s != 200 || v["file"] != "orso.yml" || v["source"] != text || !same(v["errors"], obj{}) {
		t.Fatal(s, v)
	}
	if !same(v["settings"], obj{"install": "pnpm install", "prLabels": []string{"orso"}}) {
		t.Fatal(v["settings"])
	}
}

func TestGetReportsBrokenYAMLAsAFileError(t *testing.T) {
	e := newEnv(t, false)
	e.write(e.yml(), "install: [\n")
	s, v := e.get()
	if m, _ := v["errors"].(obj)["_file"].(string); s != 200 || !strings.HasPrefix(m, "invalid YAML") {
		t.Fatal(s, v)
	}
}

func TestSaveSourceKeepsCommentsAndLayout(t *testing.T) {
	e := newEnv(t, true)
	e.write(e.yml(), "install: a\n")
	_, v := e.get()
	text := "# Why: pnpm is faster\ninstall: pnpm install   # keep\n\ndev: pnpm dev --port {port}"
	s, v := e.put(obj{"branch": e.branch(), "hash": v["hash"], "source": text})
	if s != 200 || read(e.yml()) != text+"\n" || v["source"] != text+"\n" || v["settings"].(obj)["install"] != "pnpm install" {
		t.Fatal(s, v)
	}
}

func TestSaveSourceRejectsBadYAMLAndBadValues(t *testing.T) {
	e := newEnv(t, true)
	e.write(e.yml(), "install: a\n")
	_, v := e.get()
	hash := v["hash"]
	s, v := e.put(obj{"branch": e.branch(), "hash": hash, "source": "install: [\n"})
	if s != 400 || errOf(v)["reason"] != "invalid_settings" || !same(detail0(v)["path"], []string{}) {
		t.Fatal(s, v)
	}
	if s, v := e.put(obj{"branch": e.branch(), "hash": hash, "source": "- a list\n"}); s != 400 {
		t.Fatal(s, v)
	}
	s, v = e.put(obj{"branch": e.branch(), "hash": hash, "source": "dev: x\n"})
	if m, _ := errOf(v)["message"].(string); s != 400 || !same(detail0(v)["path"], []string{"dev"}) || !strings.HasPrefix(m, "orso.yml: ") {
		t.Fatal(s, v)
	}
	if read(e.yml()) != "install: a\n" {
		t.Fatal(read(e.yml()))
	}
}

func TestSaveSourceToAJSONProjectStaysJSON(t *testing.T) {
	e := newEnv(t, true)
	e.write(e.file(), `{"install":"a"}`)
	_, v := e.get()
	if v["file"] != "orso.json" {
		t.Fatal(v)
	}
	text := "{\n  \"install\": \"b\"\n}\n"
	s, v := e.put(obj{"branch": e.branch(), "hash": v["hash"], "source": text})
	if s != 200 || read(e.file()) != text || exists(e.yml()) {
		t.Fatal(s, v)
	}
}

func TestSaveAsOrsoYmlConvertsAJSONProject(t *testing.T) {
	e := newEnv(t, true)
	e.write(e.file(), `{"install":"a"}`)
	e.git("add", "orso.json")
	e.git("commit", "-qm", "json settings")
	_, v := e.get()
	text := "# yaml-language-server: $schema=./schemas/orso.schema.json\ninstall: a\n"
	s, v := e.put(obj{"branch": e.branch(), "hash": v["hash"], "file": "orso.yml", "source": text})
	if s != 200 || v["file"] != "orso.yml" || read(e.yml()) != text || exists(e.file()) {
		t.Fatal(s, v)
	}
	if got := e.git("log", "-1", "--format=%s"); got != "checkpoint: Moved project settings to orso.yml" {
		t.Fatal(got)
	}
	changed := strings.Split(e.git("show", "--pretty=format:", "--name-status", "HEAD"), "\n")
	sort.Strings(changed)
	if !reflect.DeepEqual(changed, []string{"A\torso.yml", "D\torso.json"}) {
		t.Fatal(changed)
	}
}

func TestSaveAsAnotherFileIsRefused(t *testing.T) {
	e := newEnv(t, true)
	e.write(e.yml(), "install: a\n")
	_, v := e.get()
	s, v := e.put(obj{"branch": e.branch(), "hash": v["hash"], "file": "orso.json", "source": "{}"})
	if s != 400 || exists(e.file()) {
		t.Fatal(s, v)
	}
}

// Go-only: GET keeps the file's key order, as serde_json's preserve_order does.
func TestGetKeepsKeyOrder(t *testing.T) {
	e := newEnv(t, false)
	e.write(e.yml(), "prLabels: [a]\ninstall: x\n")
	r := httptest.NewRequest("GET", "/api/settings?project=site", nil)
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), `"settings":{"prLabels":["a"],"install":"x"}`) {
		t.Fatal(w.Body.String())
	}
}
