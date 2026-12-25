package design

// Port of tests/design/design.rs: read and save of DESIGN.md over HTTP, against a real git repo.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

var starter, _ = os.ReadFile("../../templates/astro-starter/DESIGN.md")

type env struct {
	t   *testing.T
	svc *Service
	dir string
}

func (e *env) file() string { return filepath.Join(e.dir, "DESIGN.md") }

func (e *env) git(args ...string) string {
	cmd := exec.Command("git", args...)
	cmd.Dir = e.dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		e.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newEnv: a project holding the template's DESIGN.md, optionally on a change branch.
func newEnv(t *testing.T, change bool) *env {
	if len(starter) == 0 {
		t.Fatal("templates/astro-starter/DESIGN.md not found")
	}
	e := &env{t: t, dir: t.TempDir()}
	e.svc = &Service{Projects: platform.ProjectMap{"site": {Dir: e.dir}}, Starter: starter}
	e.write(string(starter))
	e.git("init", "-q", "-b", "main")
	e.git("config", "user.name", "Test")
	e.git("config", "user.email", "test@example.com")
	e.git("add", "-A")
	e.git("commit", "-q", "-m", "init")
	if change {
		e.git("checkout", "-q", "-b", "content/edit-design")
	}
	return e
}

func (e *env) write(s string) {
	if err := os.WriteFile(e.file(), []byte(s), 0o644); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) read() string {
	b, _ := os.ReadFile(e.file())
	return string(b)
}

func (e *env) call(method, uri string, body map[string]any) (int, map[string]any, []byte) {
	var r *http.Request
	if body != nil {
		b, _ := json.Marshal(body)
		r = httptest.NewRequest(method, uri, bytes.NewReader(b))
	} else {
		r = httptest.NewRequest(method, uri, nil)
	}
	w := httptest.NewRecorder()
	e.svc.ServeHTTP(w, r)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v, w.Body.Bytes()
}

func (e *env) get() (int, map[string]any, []byte) {
	return e.call("GET", "/api/design?project=site", nil)
}

func (e *env) put(body map[string]any) (int, map[string]any) {
	body["project"] = "site"
	s, v, _ := e.call("PUT", "/api/design", body)
	return s, v
}

func (e *env) branch() string { return e.git("branch", "--show-current") }

// keys lists an object's keys in wire order, at the given path into the JSON document.
func keys(t *testing.T, raw []byte, path ...string) []string {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	cur := raw
	for _, p := range path {
		var m map[string]json.RawMessage
		_ = json.Unmarshal(cur, &m)
		cur = m[p]
	}
	dec := json.NewDecoder(bytes.NewReader(cur))
	_, _ = dec.Token()
	var out []string
	for dec.More() {
		k, _ := dec.Token()
		out = append(out, k.(string))
		var skip json.RawMessage
		_ = dec.Decode(&skip)
	}
	return out
}

func errField(v map[string]any, f string) any {
	e, _ := v["error"].(map[string]any)
	return e[f]
}

func eq(t *testing.T, got, want any, ctx ...any) {
	t.Helper()
	g, _ := json.Marshal(got)
	w, _ := json.Marshal(want)
	if !bytes.Equal(g, w) {
		t.Fatalf("got %s, want %s %v", g, w, ctx)
	}
}

func TestTemplateProjectHasDesign(t *testing.T) {
	e := newEnv(t, false)
	s, v, _ := e.get()
	eq(t, s, 200, v)
	eq(t, v["exists"], true)
	eq(t, v["tokens"].(map[string]any)["version"], "alpha")
	if h, _ := v["hash"].(string); len(h) != 64 {
		t.Fatalf("hash %v", v["hash"])
	}
	if _, ok := v["starter"]; ok {
		t.Fatal("unexpected starter")
	}
}

func TestMissingFileReturnsStarter(t *testing.T) {
	e := newEnv(t, false)
	os.Remove(e.file())
	s, v, _ := e.get()
	eq(t, s, 200, v)
	eq(t, v["exists"], false)
	eq(t, v["tokens"], map[string]any{})
	eq(t, v["body"], "")
	if _, ok := v["hash"]; ok {
		t.Fatal("unexpected hash")
	}
	st := v["starter"].(map[string]any)
	eq(t, st["tokens"].(map[string]any)["version"], "alpha")
	if !strings.Contains(st["body"].(string), "## Overview") {
		t.Fatal("starter body")
	}
}

func TestCreateWritesFileAndCheckpoints(t *testing.T) {
	e := newEnv(t, true)
	os.Remove(e.file())
	s, v := e.put(map[string]any{"branch": e.branch(), "tokens": map[string]any{"version": "alpha", "name": "Site"}, "body": "## Overview\n\nHi\n"})
	eq(t, s, 200, v)
	eq(t, v["exists"], true)
	eq(t, v["tokens"].(map[string]any)["name"], "Site")
	text := e.read()
	if !strings.HasPrefix(text, "---\n") || !strings.HasSuffix(text, "---\n## Overview\n\nHi\n") {
		t.Fatalf("%q", text)
	}
	eq(t, e.git("log", "-1", "--format=%s"), "checkpoint: Updated design")
	eq(t, e.git("status", "--porcelain", "DESIGN.md"), "")
}

func TestCreateWhenPresentIsStale(t *testing.T) {
	e := newEnv(t, true)
	s, v := e.put(map[string]any{"branch": e.branch(), "tokens": map[string]any{}, "body": "x"})
	eq(t, s, 409, v)
	eq(t, errField(v, "reason"), "stale_content")
}

func TestUpdateWithOldHashIsStale(t *testing.T) {
	e := newEnv(t, true)
	_, v, _ := e.get()
	old := v["hash"]
	s, v := e.put(map[string]any{"branch": e.branch(), "hash": old, "tokens": map[string]any{"name": "A"}, "body": "one\n"})
	eq(t, s, 200, v)
	s, v = e.put(map[string]any{"branch": e.branch(), "hash": old, "tokens": map[string]any{"name": "B"}, "body": "two\n"})
	eq(t, s, 409, v)
	eq(t, errField(v, "reason"), "stale_content")
	if !strings.Contains(e.read(), "name: A") {
		t.Fatal(e.read())
	}
}

func TestUnknownKeysAndOrderSurviveUpdate(t *testing.T) {
	e := newEnv(t, true)
	e.write("---\nzeta: 1\ncolors:\n  b: '#222222'\n  a: '#111111'\ncomponents:\n  button:\n    rounded: 4px\n---\n## Iconography\n\nLine icons.\n")
	s, v, raw := e.get()
	eq(t, s, 200, v)
	eq(t, keys(t, raw, "tokens"), []string{"zeta", "colors", "components"})
	eq(t, keys(t, raw, "tokens", "colors"), []string{"b", "a"})
	// Send the tokens back exactly as received (raw JSON keeps their order).
	var doc map[string]json.RawMessage
	_ = json.Unmarshal(raw, &doc)
	body, _ := json.Marshal(map[string]any{"project": "site", "branch": e.branch(), "hash": v["hash"], "tokens": doc["tokens"], "body": v["body"]})
	r := httptest.NewRequest("PUT", "/api/design", bytes.NewReader(body))
	w := httptest.NewRecorder()
	e.svc.ServeHTTP(w, r)
	eq(t, w.Code, 200, w.Body.String())
	eq(t, keys(t, w.Body.Bytes(), "tokens"), []string{"zeta", "colors", "components"})
	eq(t, keys(t, w.Body.Bytes(), "tokens", "colors"), []string{"b", "a"})
	text := e.read()
	at := func(s string) int {
		i := strings.Index(text, s)
		if i < 0 {
			t.Fatalf("%s in %q", s, text)
		}
		return i
	}
	if !(at("zeta") < at("colors:") && at("colors:") < at("components:") && at("  b:") < at("  a:")) {
		t.Fatalf("%q", text)
	}
	if !strings.HasSuffix(text, "---\n## Iconography\n\nLine icons.\n") {
		t.Fatalf("%q", text)
	}
}

func TestNoFrontmatterRoundTrips(t *testing.T) {
	e := newEnv(t, true)
	e.write("# Hi\n\nText\n")
	s, v, _ := e.get()
	eq(t, s, 200, v)
	eq(t, v["tokens"], map[string]any{})
	eq(t, v["body"], "# Hi\n\nText\n")
	s, v = e.put(map[string]any{"branch": e.branch(), "hash": v["hash"], "tokens": map[string]any{"name": "X"}, "body": v["body"]})
	eq(t, s, 200, v)
	eq(t, e.read(), "---\nname: X\n---\n# Hi\n\nText\n")
}

func TestEmptyTokensWithDashedBodyRoundTrip(t *testing.T) {
	e := newEnv(t, true)
	body := "---\nnot: tokens\n---\nrest\n"
	_, v, _ := e.get()
	s, v := e.put(map[string]any{"branch": e.branch(), "hash": v["hash"], "tokens": map[string]any{}, "body": body})
	eq(t, s, 200, v)
	eq(t, v["tokens"], map[string]any{})
	eq(t, v["body"], body)
	eq(t, e.read(), "---\n---\n"+body)
}

func TestEmptyTokensWithPlainBodyWriteNoFrontmatter(t *testing.T) {
	e := newEnv(t, true)
	_, v, _ := e.get()
	s, v := e.put(map[string]any{"branch": e.branch(), "hash": v["hash"], "tokens": map[string]any{}, "body": "# Hi\n"})
	eq(t, s, 200, v)
	eq(t, e.read(), "# Hi\n")
}

func TestBodyWithRuleIsKept(t *testing.T) {
	e := newEnv(t, false)
	e.write("---\nname: X\n---\nA\n\n---\n\nB\n")
	s, v, _ := e.get()
	eq(t, s, 200, v)
	eq(t, v["tokens"], map[string]any{"name": "X"})
	eq(t, v["body"], "A\n\n---\n\nB\n")
}

func TestSaveWithoutChangeRequiresChange(t *testing.T) {
	e := newEnv(t, false)
	// A GitHub project (it has a repo): its live site can't be edited directly.
	e.svc.Projects = platform.ProjectMap{"site": {Dir: e.dir, Repo: "acme/site"}}
	_, v, _ := e.get()
	s, v := e.put(map[string]any{"branch": e.branch(), "hash": v["hash"], "tokens": map[string]any{}, "body": "x"})
	eq(t, s, 409, v)
	eq(t, errField(v, "code"), "CHANGE_REQUIRED")
}

// A local-only project (no repo) saves on main itself, as content does.
func TestLocalProjectsSaveOnMain(t *testing.T) {
	e := newEnv(t, false)
	_, v, _ := e.get()
	s, saved := e.put(map[string]any{"branch": "main", "hash": v["hash"], "tokens": map[string]any{}, "body": "# Hi\n"})
	eq(t, s, 200, saved)
	eq(t, e.git("show", "main:DESIGN.md"), "# Hi")
	eq(t, e.branch(), "main")
	eq(t, e.git("branch", "--list", "content/*"), "")
	s, v = e.put(map[string]any{"branch": "content/gone", "hash": saved["hash"], "tokens": map[string]any{}, "body": "x"})
	eq(t, s, 409, v)
	eq(t, errField(v, "reason"), "branch_changed")
	eq(t, e.read(), "# Hi\n")
}

func TestInvalidFrontmatterIsReported(t *testing.T) {
	e := newEnv(t, true)
	source := "---\n: [\n---\n"
	e.write(source)
	s, v, _ := e.get()
	eq(t, s, 400, v)
	eq(t, errField(v, "reason"), "invalid_design")
	eq(t, errField(v, "details"), []any{map[string]any{"path": []any{"source"}, "message": source}})
	// A save with a stale hash must not touch the broken file.
	s, _ = e.put(map[string]any{"branch": e.branch(), "hash": "any", "tokens": map[string]any{}, "body": ""})
	eq(t, s, 409)
	eq(t, e.read(), source)
}

func TestTokensMustBeObject(t *testing.T) {
	e := newEnv(t, true)
	_, v, _ := e.get()
	s, v := e.put(map[string]any{"branch": e.branch(), "hash": v["hash"], "tokens": []any{}, "body": "x"})
	eq(t, s, 400, v)
}

func TestCorrectHashOfInvalidFileIsRefused(t *testing.T) {
	e := newEnv(t, true)
	source := "---\n: [\n---\nbody\n"
	e.write(source)
	sum := sha256.Sum256([]byte(source))
	s, v := e.put(map[string]any{"branch": e.branch(), "hash": hex.EncodeToString(sum[:]), "tokens": map[string]any{"name": "X"}, "body": "new\n"})
	eq(t, s, 400, v)
	eq(t, errField(v, "reason"), "invalid_design")
	eq(t, e.read(), source)
}

func TestCRLFFrontmatterRoundTrips(t *testing.T) {
	e := newEnv(t, true)
	e.write("---\r\nname: X\r\ncolors:\r\n  a: '#111111'\r\n---\r\n# Body\r\n")
	s, v, _ := e.get()
	eq(t, s, 200, v)
	want := map[string]any{"name": "X", "colors": map[string]any{"a": "#111111"}}
	eq(t, v["tokens"], want)
	eq(t, v["body"], "# Body\r\n")
	s, v = e.put(map[string]any{"branch": e.branch(), "hash": v["hash"], "tokens": v["tokens"], "body": v["body"]})
	eq(t, s, 200, v)
	eq(t, v["tokens"], want)
	eq(t, v["body"], "# Body\r\n")
}

func TestFailedCheckpointRestoresPreviousFile(t *testing.T) {
	e := newEnv(t, true)
	_, v, _ := e.get()
	before := e.read()
	// Git's index lock makes the checkpoint fail after the file was written.
	os.WriteFile(filepath.Join(e.dir, ".git/index.lock"), nil, 0o644)
	s, v := e.put(map[string]any{"branch": e.branch(), "hash": v["hash"], "tokens": map[string]any{"name": "Z"}, "body": "z\n"})
	if s < 400 {
		t.Fatalf("%d %v", s, v)
	}
	eq(t, e.read(), before)

	// A failed create removes the new file again.
	os.Remove(e.file())
	s, v = e.put(map[string]any{"branch": e.branch(), "tokens": map[string]any{"name": "Z"}, "body": "z\n"})
	if s < 400 {
		t.Fatalf("%d %v", s, v)
	}
	if _, err := os.Stat(e.file()); err == nil {
		t.Fatal("file should be gone")
	}
}
