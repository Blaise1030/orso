package static

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// generated fails the test when `go generate ./static` has not run: a daemon without the
// skills cannot scaffold.
func generated(t *testing.T) {
	t.Helper()
	if Schema == nil {
		t.Fatal("embedded/ is empty: run `go generate ./static` from wails/")
	}
}

func has(paths []string, p string) bool { return slices.Contains(paths, p) }

func TestBundledSkillsEmbedTheThreeFrontendDesignSkills(t *testing.T) {
	generated(t)
	paths := Paths(Skills)
	for _, name := range BundledSkillNames {
		if !has(paths, name+"/SKILL.md") {
			t.Errorf("missing %s/SKILL.md", name)
		}
	}
	for _, p := range paths {
		if strings.Contains(p, "app-file-structure") || strings.Contains(p, "app-ai-binding") || p == "README.md" {
			t.Errorf("CF-only VibeSDK file bundled: %s", p)
		}
	}
}

// F2.7 (framework templates): the app embeds no template, only the starter DESIGN.md the
// Design tab offers.
func TestNoTemplateIsEmbeddedOnlyTheStarterDesign(t *testing.T) {
	generated(t)
	entries, _ := embedded.ReadDir("embedded")
	for _, e := range entries {
		if !slices.Contains([]string{".gitignore", "web", "bridge", "skills", "orso.schema.json", "DESIGN.md"}, e.Name()) {
			t.Errorf("unexpected embedded/%s: the app embeds no template", e.Name())
		}
	}
	want, err := os.ReadFile("../../templates/astro-starter/DESIGN.md")
	if err != nil || len(want) == 0 || string(StarterDesign) != string(want) {
		t.Fatal("StarterDesign is not templates/astro-starter/DESIGN.md: run `go generate ./static`", err)
	}
}

// Go-only: the schema is embedded and is the repo's file.
func TestSchemaIsTheReposFile(t *testing.T) {
	generated(t)
	want, err := os.ReadFile("../../schemas/orso.schema.json")
	if err != nil || string(want) != string(Schema) || !json.Valid(Schema) {
		t.Fatal("embedded schema drifted: run `go generate ./static`", err)
	}
}

func TestBridgeEmbedsBridgeAndCaptureOnly(t *testing.T) {
	generated(t)
	if got := Paths(Bridge); !slices.Equal(got, []string{"bridge.js", "capture.js"}) {
		t.Fatalf("embedded bridge files = %v, want [bridge.js capture.js]", got)
	}
	for _, name := range []string{"bridge.js", "capture.js"} {
		want, err := os.ReadFile("../../packages/bridge/" + name)
		got, _ := fs.ReadFile(Bridge, name)
		if err != nil || string(got) != string(want) {
			t.Errorf("embedded %s drifted from packages/bridge: run `go generate ./static` (%v)", name, err)
		}
	}
}

// F6.1: the integration is gone everywhere, not only from the template.
func TestOrsoIntegrationFoldersAreGone(t *testing.T) {
	for _, dir := range []string{"packages/astro", "site/integrations/orso", "templates/astro-starter/integrations/orso"} {
		if _, err := os.Stat("../../" + dir); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s still exists (%v)", dir, err)
		}
	}
}

// A stand-in web/dist, so the SPA tests run without a web build.
var dist = fstest.MapFS{
	"index.html":              {Data: []byte(`<!doctype html><div id="app"></div>`)},
	"manifest.webmanifest":    {Data: []byte(`{"name":"orso"}`)},
	"sw.js":                   {Data: []byte(`self.addEventListener("fetch",()=>{})`)},
	"icons/icon-192.png":      {Data: []byte("\x89PNG")},
	"assets/index-abc123.css": {Data: []byte("body{}")},
	"assets/index-abc123.js":  {Data: []byte("1")},
}

func send(h http.Handler, method, target string, header ...string) *http.Response {
	r := httptest.NewRequest(method, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		r.Header.Set(header[i], header[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func body(res *http.Response) string { b, _ := io.ReadAll(res.Body); return string(b) }

func TestPublicShellAllowlistIsExplicit(t *testing.T) {
	public := func(m, p string) bool { return isPublicShell(dist, m, p) }
	for _, p := range []string{"/", "/settings", "/assets/anything.js", "/icons/icon-192.png", "/sw.js", "/manifest.webmanifest"} {
		if !public("GET", p) {
			t.Errorf("GET %s should be public", p)
		}
	}
	if !public("HEAD", "/p/some-project") {
		t.Error("HEAD /p/some-project")
	}
	for _, p := range []string{"/api/projects", "/ws/events", "/preview/x/", "/metrics", "/healthz",
		"/events", "/admin", "/debug/pprof", "/apiary", "/preview-notes", "/some-unknown-route", "/secret.txt"} {
		if public("GET", p) || public("HEAD", p) {
			t.Errorf("%s must not be public", p)
		}
	}
	if public("POST", "/") || public("DELETE", "/assets/x.js") {
		t.Error("non-GET must not be public")
	}
	// A directory is not an embedded file.
	if public("GET", "/icons") {
		t.Error("/icons dir must not be public")
	}
	// The real allowlist reads the embedded build.
	if !IsPublicShellRequest("GET", "/") || IsPublicShellRequest("GET", "/metrics") {
		t.Error("IsPublicShellRequest")
	}
}

func TestRootServesIndexHTMLAndNeverCachesIt(t *testing.T) {
	res := send(SPA(dist), "GET", "/")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") ||
		res.Header.Get("Cache-Control") != "no-cache" || !strings.Contains(body(res), `<div id="app"`) {
		t.Fatal(res.Status, res.Header)
	}
}

func TestPWAFilesAreServedWithRightTypesAndCachePolicy(t *testing.T) {
	h := SPA(dist)
	res := send(h, "GET", "/manifest.webmanifest")
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Type"), "manifest") ||
		res.Header.Get("Cache-Control") != "no-cache" || !json.Valid([]byte(body(res))) {
		t.Fatal(res.Status, res.Header)
	}
	res = send(h, "GET", "/sw.js")
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Content-Type"), "javascript") || res.Header.Get("Cache-Control") != "no-cache" {
		t.Fatal(res.Status, res.Header)
	}
	res = send(h, "GET", "/icons/icon-192.png")
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "image/png" {
		t.Fatal(res.Status, res.Header)
	}
}

func TestFingerprintedAssetsAreImmutableAndSupportETag(t *testing.T) {
	h := SPA(dist)
	res := send(h, "GET", "/assets/index-abc123.css")
	if res.StatusCode != 200 || !strings.Contains(res.Header.Get("Cache-Control"), "immutable") {
		t.Fatal(res.Status, res.Header)
	}
	etag := res.Header.Get("ETag")
	res = send(h, "GET", "/assets/index-abc123.css", "If-None-Match", `"other", `+etag)
	if res.StatusCode != http.StatusNotModified || body(res) != "" || res.Header.Get("ETag") != etag || res.Header.Get("Content-Type") != "" {
		t.Fatal(res.Status, res.Header)
	}
	res = send(h, "HEAD", "/assets/index-abc123.css")
	if res.StatusCode != 200 || body(res) != "" {
		t.Fatal(res.Status)
	}
}

func TestClientRoutesFallBackToIndexButMissingFilesAndDaemonPaths404(t *testing.T) {
	h := SPA(dist)
	for _, p := range []string{"/p/some-project", "/p/some-project/code/src/pages/index.astro", "/settings/general"} {
		res := send(h, "GET", p)
		if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") || !strings.Contains(body(res), `<div id="app"`) {
			t.Fatal(p, res.Status)
		}
	}
	for _, c := range [][2]string{{"GET", "/assets/missing-abc.js"}, {"GET", "/api/nope"}, {"POST", "/"}, {"GET", "/ws"}, {"GET", "/preview/x"}} {
		res := send(h, c[0], c[1])
		b := body(res)
		if res.StatusCode != 404 || !strings.Contains(res.Header.Get("Content-Type"), "json") || !strings.Contains(b, `"error"`) || !strings.Contains(b, "route not found") {
			t.Fatal(c, res.Status, b)
		}
	}
}

// Go-only: without a web build every page answers the build hint, as Rust's allow_missing does.
func TestMissingWebBuildAnswersTheBuildHint(t *testing.T) {
	res := send(SPA(fstest.MapFS{}), "GET", "/p/x")
	if b := body(res); res.StatusCode != 404 || !strings.Contains(b, "web app not built") {
		t.Fatal(res.Status, b)
	}
}

// The embedded build, when `pnpm -C web build` ran before `go generate` (Rust's built()).
func TestEmbeddedWebAppServesIndex(t *testing.T) {
	if _, ok := file(WebApp, "index.html"); !ok {
		t.Skip("web/dist not built (run `pnpm -C web build`, then `go generate ./static`)")
	}
	res := send(Handler(), "GET", "/")
	if res.StatusCode != 200 || !strings.Contains(body(res), `<div id="app"`) {
		t.Fatal(res.Status)
	}
}
