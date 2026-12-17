package static

import (
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// generated fails the test when `go generate ./static` has not run: a daemon without the
// template cannot scaffold (Rust fails to compile in that case).
func generated(t *testing.T) {
	t.Helper()
	if Schema == nil {
		t.Fatal("embedded/ is empty: run `go generate ./static` from wails/")
	}
}

func has(paths []string, p string) bool { return slices.Contains(paths, p) }

func TestTemplateContainsContentModelAndExcludesBuildArtifacts(t *testing.T) {
	generated(t)
	paths := Paths(Template)
	for _, want := range []string{
		"package.json", "package-lock.json", "AGENTS.md", "DESIGN.md", "README.md", ".gitignore",
		".github/workflows/deploy.yml", "skills-lock.json", ".claude/skills/copywriting/SKILL.md",
		".agents/skills/copywriting/SKILL.md", ".claude/skills/frontend-design/SKILL.md",
		"wrangler.toml", "astro.config.mjs", "src/content.config.ts", "src/site.ts",
		"src/content/posts/hello-orso.md", "src/pages/index.astro", "src/pages/posts/index.astro",
	} {
		if !has(paths, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, p := range paths {
		if strings.HasPrefix(p, "node_modules/") || strings.HasPrefix(p, "dist/") {
			t.Errorf("build artifact embedded: %s", p)
		}
	}
}

func TestTemplateDropsTheLegacyHelperAndSchemaRegistry(t *testing.T) {
	generated(t)
	paths := Paths(Template)
	for _, gone := range []string{"scripts/orso-content.mjs", "scripts/orso-content.test.mjs", "src/content-schemas.mjs"} {
		if has(paths, gone) {
			t.Errorf("still embeds %s", gone)
		}
	}
	astro := Paths(Integration)
	if !has(astro, "index.js") {
		t.Error("integration index.js missing")
	}
	// Content is described in the site's orso.yml, never by an integration.
	if !has(paths, "orso.yml") || has(paths, "src/content/collections.js") {
		t.Error("the template describes its content in orso.yml only")
	}
	for _, gone := range []string{"marketing.js", "marketing-preview-paths.js"} {
		if has(astro, gone) {
			t.Errorf("still embeds %s", gone)
		}
	}
}

func TestOrsoAstroContainsPackageSourcesOnly(t *testing.T) {
	generated(t)
	paths := Paths(Integration)
	for _, want := range []string{"index.js", "manifest.js", "patch.js", "endpoint.js", "bridge.js"} {
		if !has(paths, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, p := range paths {
		if p == "package.json" || p == "README.md" || strings.HasPrefix(p, "src/") || strings.HasPrefix(p, "test/") || strings.HasPrefix(p, "node_modules/") {
			t.Errorf("unexpected %s", p)
		}
	}
}

func TestTemplateDoesNotEmbedOrsoAstro(t *testing.T) {
	generated(t)
	paths := Paths(Template)
	for _, want := range []string{"package.json", "astro.config.mjs", "src/content.config.ts"} {
		if !has(paths, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, p := range paths {
		if strings.HasPrefix(p, "integrations/orso") || strings.HasPrefix(p, "packages/astro") {
			t.Errorf("unexpected %s", p)
		}
	}
}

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

func TestContentEditorTemplateFilesAreEmbedded(t *testing.T) {
	generated(t)
	for _, p := range []string{
		"astro.config.mjs", "src/content.config.ts", "src/pages/index.astro", "src/pages/posts/index.astro",
		"src/pages/posts/[slug].astro", "src/content/posts/hello-orso.md", "orso.yml",
	} {
		if _, ok := file(Template, p); !ok {
			t.Errorf("missing template file: %s", p)
		}
	}
	for _, p := range []string{
		"src/content-schemas.mjs", "scripts/orso-content.mjs", "scripts/orso-content.test.mjs",
		"src/pages/blog/index.astro", "src/pages/help/index.astro", "src/content/blog/en/welcome.md",
		"src/content/helpDocs/en/getting-started.md",
	} {
		if _, ok := file(Template, p); ok {
			t.Errorf("stale template file: %s", p)
		}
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

func jsFiles(t *testing.T, root string) []string {
	var out []string
	filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		if !d.IsDir() && filepath.Ext(p) == ".js" {
			rel, _ := filepath.Rel(root, p)
			out = append(out, filepath.ToSlash(rel))
		}
		return nil
	})
	slices.Sort(out)
	return out
}

func TestSyncedIntegrationsOrsoMatchPackagesAstroSrc(t *testing.T) {
	canonical := "../../packages/astro/src"
	var rel []string
	for _, p := range jsFiles(t, canonical) {
		// Panel UI is owned by the CMS app; do not vendor minified bundles into sites.
		if !strings.HasPrefix(p, "panel") {
			rel = append(rel, p)
		}
	}
	for _, must := range []string{"checks/page.js", "checks/meta.js", "bridge.js"} {
		if !has(rel, must) {
			t.Fatalf("canonical missing %s", must)
		}
	}
	for _, site := range []string{"site"} {
		synced := filepath.Join("../..", site, "integrations/orso")
		for _, p := range rel {
			a, _ := os.ReadFile(filepath.Join(canonical, p))
			b, err := os.ReadFile(filepath.Join(synced, p))
			if err != nil || string(a) != string(b) {
				t.Errorf("%s: %s missing or drifted; run: just sync-orso-integration", site, p)
			}
		}
		if got := jsFiles(t, synced); !slices.Equal(got, rel) {
			t.Errorf("%s: stale files in integrations/orso; run: just sync-orso-integration\n%v\n%v", site, got, rel)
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
