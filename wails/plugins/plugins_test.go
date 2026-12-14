package plugins

// Ports of tests/plugins/plugins.rs, against a fake catalog server on 127.0.0.1.

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/platform"
)

type fake struct {
	requests, skillRequests atomic.Int64
	mu                      sync.Mutex
	status, skillStatus     int
	body, sig               string
	skill                   []byte
}

func pubB64(k ed25519.PrivateKey) string {
	return base64.StdEncoding.EncodeToString(k.Public().(ed25519.PublicKey))
}

func signStr(k ed25519.PrivateKey, body string) string { return sign(k, []byte(body)) }

func catalogBody(id string) string {
	b, _ := json.Marshal(map[string]any{"schema": 1, "generated_at": "2026-01-01T00:00:00.000Z",
		"entries": []any{map[string]any{"id": id, "name": "Acme", "category": "email", "summary": "s",
			"when_to_suggest": "w", "logo": "https://x.example/l.svg",
			"skill": map[string]any{"url": "https://x.example/SKILL.md", "sha256": "ab"}, "min_app_version": "0.0.1"}}})
	return string(b)
}

func fakeServer(t *testing.T, body, sig string, status int) (string, *fake) {
	f := &fake{status: status, skillStatus: 200, body: body, sig: sig}
	mux := http.NewServeMux()
	serve := func(which bool) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			f.requests.Add(1)
			f.mu.Lock()
			defer f.mu.Unlock()
			w.WriteHeader(f.status)
			if which {
				w.Write([]byte(f.body))
			} else {
				w.Write([]byte(f.sig))
			}
		}
	}
	mux.HandleFunc("/v1/catalog", serve(true))
	mux.HandleFunc("/v1/catalog.sig", serve(false))
	mux.HandleFunc("/v1/skills/resend/skill.tgz", func(w http.ResponseWriter, r *http.Request) {
		f.skillRequests.Add(1)
		f.mu.Lock()
		defer f.mu.Unlock()
		w.WriteHeader(f.skillStatus)
		w.Write(f.skill)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL + "/v1/catalog", f
}

func newApp(runtime, url, key string, projects platform.Projects) http.Handler {
	mux := http.NewServeMux()
	Register(mux, &Installer{Projects: projects, Events: &platform.EventBus{}, RuntimeDir: runtime,
		Catalog: NewCatalog(Config{RuntimeDir: runtime, CatalogURL: url, PublicKey: key, AppVersion: "0.1.24"})})
	return mux
}

func writeCache(t *testing.T, runtime string, fetchedAt int64, body, sig string) {
	b, _ := json.Marshal(map[string]any{"fetched_at": fetchedAt, "body": body, "sig": sig})
	os.MkdirAll(filepath.Join(runtime, "plugins"), 0o755)
	if err := os.WriteFile(filepath.Join(runtime, "plugins/catalog-cache.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func call(app http.Handler, method, uri string) (int, map[string]any) {
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(method, uri, nil))
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func getCatalog(app http.Handler) (int, map[string]any) {
	return call(app, "GET", "/api/plugins/catalog")
}

func viewIDs(v map[string]any) string {
	var out []string
	for _, e := range v["entries"].([]any) {
		out = append(out, e.(map[string]any)["id"].(string))
	}
	return strings.Join(out, ",")
}

func now() int64 { return time.Now().Unix() }

func TestNoURLServesBundled(t *testing.T) {
	k := signingKey(1)
	body := catalogBody("acme")
	_, f := fakeServer(t, body, signStr(k, body), 200)
	s, v := getCatalog(newApp(t.TempDir(), "", pubB64(k), nil))
	if s != 200 || v["source"] != "bundled" || v["stale"] != false || viewIDs(v) != "contact-form" || f.requests.Load() != 0 {
		t.Fatal(s, v)
	}
}

func TestPlaceholderKeyServesBundledWithoutFetching(t *testing.T) {
	k := signingKey(1)
	body := catalogBody("acme")
	url, f := fakeServer(t, body, signStr(k, body), 200)
	s, v := getCatalog(newApp(t.TempDir(), url, "", nil))
	if s != 200 || v["source"] != "bundled" || v["stale"] != false || f.requests.Load() != 0 {
		t.Fatal(s, v)
	}
}

func TestVerifiedRemoteIsServedAndCached(t *testing.T) {
	k := signingKey(1)
	body := catalogBody("acme")
	url, f := fakeServer(t, body, signStr(k, body), 200)
	app := newApp(t.TempDir(), url, pubB64(k), nil)
	_, v := getCatalog(app)
	if v["source"] != "remote" || v["stale"] != false || viewIDs(v) != "acme" || f.requests.Load() != 2 {
		t.Fatal(v, f.requests.Load())
	}
	_, v = getCatalog(app)
	if v["source"] != "cache" || v["stale"] != false || f.requests.Load() != 2 {
		t.Fatal(v)
	}
}

func TestBadSignatureFallsBack(t *testing.T) {
	body := catalogBody("acme")
	url, _ := fakeServer(t, body, signStr(signingKey(2), body), 200)
	s, v := getCatalog(newApp(t.TempDir(), url, pubB64(signingKey(1)), nil))
	if s != 200 || v["source"] != "bundled" || v["stale"] != true || viewIDs(v) != "contact-form" {
		t.Fatal(s, v)
	}
}

func TestFetchFailureUsesStaleVerifiedCache(t *testing.T) {
	rt, k := t.TempDir(), signingKey(1)
	body := catalogBody("cached")
	writeCache(t, rt, now()-2*86_400, body, signStr(k, body))
	url, f := fakeServer(t, "", "", 500)
	_, v := getCatalog(newApp(rt, url, pubB64(k), nil))
	if v["source"] != "cache" || v["stale"] != true || viewIDs(v) != "cached" || f.requests.Load() < 1 {
		t.Fatal(v)
	}
}

func TestTamperedCacheIsIgnored(t *testing.T) {
	rt, k := t.TempDir(), signingKey(1)
	writeCache(t, rt, now(), catalogBody("evil"), signStr(k, catalogBody("cached")))
	url, _ := fakeServer(t, "", "", 500)
	_, v := getCatalog(newApp(rt, url, pubB64(k), nil))
	if v["source"] != "bundled" || v["stale"] != true || viewIDs(v) != "contact-form" {
		t.Fatal(v)
	}
}

func TestFreshCacheSkipsNetwork(t *testing.T) {
	rt, k := t.TempDir(), signingKey(1)
	body := catalogBody("cached")
	writeCache(t, rt, now(), body, signStr(k, body))
	url, f := fakeServer(t, "", "", 500)
	_, v := getCatalog(newApp(rt, url, pubB64(k), nil))
	if v["source"] != "cache" || v["stale"] != false || viewIDs(v) != "cached" || f.requests.Load() != 0 {
		t.Fatal(v)
	}
}

func TestFutureDatedCacheIsRefreshed(t *testing.T) {
	rt, k := t.TempDir(), signingKey(1)
	old := catalogBody("cached")
	writeCache(t, rt, now()+2*86_400, old, signStr(k, old))
	body := catalogBody("fresh")
	url, f := fakeServer(t, body, signStr(k, body), 200)
	_, v := getCatalog(newApp(rt, url, pubB64(k), nil))
	if v["source"] != "remote" || viewIDs(v) != "fresh" || f.requests.Load() < 1 {
		t.Fatal(v)
	}
}

func TestFailedRefreshBacksOff(t *testing.T) {
	url, f := fakeServer(t, "", "", 500)
	app := newApp(t.TempDir(), url, pubB64(signingKey(1)), nil)
	_, first := getCatalog(app)
	count := f.requests.Load()
	if first["source"] != "bundled" || first["stale"] != true || count < 1 {
		t.Fatal(first)
	}
	if _, second := getCatalog(app); !reflect.DeepEqual(first, second) || f.requests.Load() != count {
		t.Fatal(second)
	}
}

func TestConcurrentRequestsRefreshOnce(t *testing.T) {
	k := signingKey(1)
	body := catalogBody("acme")
	url, f := fakeServer(t, body, signStr(k, body), 200)
	app := newApp(t.TempDir(), url, pubB64(k), nil)
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s, _ := getCatalog(app); s != 200 {
				t.Error(s)
			}
		}()
	}
	wg.Wait()
	if f.requests.Load() != 2 {
		t.Fatal(f.requests.Load())
	}
}

// --- install, uninstall and the project's install list ---

type env struct {
	tmp, id, dir string
	app          http.Handler
	fake         *fake
}

func (e env) skills() string { return filepath.Join(e.dir, ".agents/skills/resend") }
func (e env) installs() string {
	return filepath.Join(e.tmp, "rt/plugins/projects", e.id, "installs.json")
}
func (e env) uri() string { return "/api/projects/" + e.id + "/plugins/resend" }

func shaHex(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// newEnv: a project (with an .agents folder, like the starter) and a signed catalog offering
// resend, whose skill tarball is tgz; sha overrides the declared hash.
func newEnv(t *testing.T, tgz []byte, sha string) env {
	tmp, k := t.TempDir(), signingKey(1)
	url, f := fakeServer(t, "", "", 200)
	if sha == "" {
		sha = shaHex(tgz)
	}
	b, _ := json.Marshal(map[string]any{"schema": 1, "generated_at": "2026-01-01T00:00:00.000Z",
		"entries": []any{map[string]any{"id": "resend", "name": "Resend", "category": "email", "summary": "s",
			"when_to_suggest": "w", "logo": "https://x.example/l.svg",
			"skill":           map[string]any{"url": strings.Replace(url, "/v1/catalog", "/v1/skills/resend/skill.tgz", 1), "sha256": sha},
			"min_app_version": "0.0.1"}}})
	f.body, f.sig, f.skill = string(b), signStr(k, string(b)), tgz
	dir := filepath.Join(tmp, "projects", "site")
	os.MkdirAll(filepath.Join(dir, ".agents/skills"), 0o755)
	return env{tmp: tmp, id: "site", dir: dir, fake: f,
		app: newApp(filepath.Join(tmp, "rt"), url, pubB64(k), platform.ProjectMap{"site": {Dir: dir}})}
}

func good() []byte { return tarball(file("SKILL.md", "# resend"), file("refs/a.md", "a")) }

func evil() []byte { return tarball(file("SKILL.md", "x"), sym("link", "/etc/passwd")) }

func errOf(v map[string]any) map[string]any { e, _ := v["error"].(map[string]any); return e }

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func TestInstallWritesSkillAndRecord(t *testing.T) {
	e := newEnv(t, good(), "")
	s, v := call(e.app, "POST", e.uri())
	if s != 200 || v["id"] != "resend" || v["installedAt"].(float64) <= 0 {
		t.Fatal(s, v)
	}
	if b, _ := os.ReadFile(filepath.Join(e.skills(), "SKILL.md")); string(b) != "# resend" {
		t.Fatal(string(b))
	}
	s, v = call(e.app, "GET", "/api/projects/site/plugins")
	if s != 200 || v["installed"].([]any)[0].(map[string]any)["id"] != "resend" || fmt.Sprint(v["skillFolders"]) != "[resend]" {
		t.Fatal(s, v)
	}
}

func TestInstallIsIdempotent(t *testing.T) {
	e := newEnv(t, good(), "")
	_, first := call(e.app, "POST", e.uri())
	s, second := call(e.app, "POST", e.uri())
	if s != 200 || first["installedAt"] != second["installedAt"] || e.fake.skillRequests.Load() != 1 {
		t.Fatal(first, second)
	}
}

func TestExistingFolderIsKept(t *testing.T) {
	e := newEnv(t, good(), "")
	os.MkdirAll(e.skills(), 0o755)
	os.WriteFile(filepath.Join(e.skills(), "SKILL.md"), []byte("mine"), 0o644)
	if s, v := call(e.app, "POST", e.uri()); s != 200 {
		t.Fatal(s, v)
	}
	if b, _ := os.ReadFile(filepath.Join(e.skills(), "SKILL.md")); string(b) != "mine" || e.fake.skillRequests.Load() != 0 {
		t.Fatal(string(b))
	}
	if _, v := call(e.app, "GET", "/api/projects/site/plugins"); v["installed"].([]any)[0].(map[string]any)["id"] != "resend" {
		t.Fatal(v)
	}
}

func TestHashMismatchWritesNothing(t *testing.T) {
	e := newEnv(t, good(), strings.Repeat("0", 64))
	s, v := call(e.app, "POST", e.uri())
	if s != 400 || errOf(v)["code"] != "BADREQ" || errOf(v)["reason"] != "skill_hash_mismatch" || exists(e.skills()) || exists(e.installs()) {
		t.Fatal(s, v)
	}
	if _, v := call(e.app, "GET", "/api/projects/site/plugins"); len(v["installed"].([]any)) != 0 {
		t.Fatal(v)
	}
}

func TestUnsafeTarballWritesNothing(t *testing.T) {
	e := newEnv(t, evil(), "")
	s, v := call(e.app, "POST", e.uri())
	if s != 400 || errOf(v)["reason"] != "unsafe_skill" || exists(e.skills()) || exists(e.installs()) {
		t.Fatal(s, v)
	}
	for _, n := range leftovers(t, filepath.Join(e.dir, ".agents/skills")) {
		if strings.Contains(n, "resend") {
			t.Fatal(n)
		}
	}
}

func TestFailedDownloadIsAGatewayErrorAndWritesNothing(t *testing.T) {
	e := newEnv(t, good(), "")
	e.fake.skillStatus = 500
	s, v := call(e.app, "POST", e.uri())
	if s != 502 || errOf(v)["code"] != "AGENT_ERR" || errOf(v)["reason"] != "skill_download_failed" || exists(e.skills()) || exists(e.installs()) {
		t.Fatal(s, v)
	}
}

func TestUnknownPlugin404(t *testing.T) {
	e := newEnv(t, good(), "")
	if s, v := call(e.app, "POST", "/api/projects/site/plugins/nope"); s != 404 || errOf(v)["code"] != "ENOENT" {
		t.Fatal(s, v)
	}
}

func TestBadPluginID400(t *testing.T) {
	e := newEnv(t, good(), "")
	for _, c := range [][2]string{{"POST", ""}, {"DELETE", "?removeSkill=true"}} {
		if s, v := call(e.app, c[0], "/api/projects/site/plugins/Bad%21"+c[1]); s != 400 || errOf(v)["code"] != "BADREQ" {
			t.Error(c, s, v)
		}
	}
}

func TestUninstallKeepsSkillByDefault(t *testing.T) {
	e := newEnv(t, good(), "")
	call(e.app, "POST", e.uri())
	if s, _ := call(e.app, "DELETE", e.uri()); s != 204 {
		t.Fatal(s)
	}
	if _, v := call(e.app, "GET", "/api/projects/site/plugins"); len(v["installed"].([]any)) != 0 || !exists(filepath.Join(e.skills(), "SKILL.md")) {
		t.Fatal(v)
	}
}

func TestUninstallRemoveSkill(t *testing.T) {
	e := newEnv(t, good(), "")
	call(e.app, "POST", e.uri())
	if s, _ := call(e.app, "DELETE", e.uri()+"?removeSkill=true"); s != 204 || exists(e.skills()) {
		t.Fatal(s)
	}
}

func TestUnknownProject404(t *testing.T) {
	e := newEnv(t, good(), "")
	if s, v := call(e.app, "GET", "/api/projects/nope/plugins"); s != 404 || errOf(v)["code"] != "ENOENT" {
		t.Fatal(s, v)
	}
}

func TestRejectedInstallLeavesAProjectWithoutAgentsUntouched(t *testing.T) {
	e := newEnv(t, evil(), "")
	os.RemoveAll(filepath.Join(e.dir, ".agents"))
	s, v := call(e.app, "POST", e.uri())
	if s != 400 || errOf(v)["reason"] != "unsafe_skill" || exists(filepath.Join(e.dir, ".agents")) || exists(e.installs()) {
		t.Fatal(s, v)
	}
}

func TestInstallIntoADeletedProjectFolderIs404AndWritesNothing(t *testing.T) {
	e := newEnv(t, good(), "")
	os.RemoveAll(e.dir)
	s, v := call(e.app, "POST", e.uri())
	if s != 404 || errOf(v)["code"] != "ENOENT" || exists(e.dir) || e.fake.skillRequests.Load() != 0 {
		t.Fatal(s, v)
	}
	if l := leftovers(t, filepath.Dir(e.dir)); len(l) != 0 {
		t.Fatal(l)
	}
}

// The bundled Contact form installs with no catalog URL: its tarball is compiled in and still
// hash-checked.
func TestBundledContactFormInstallsOffline(t *testing.T) {
	tmp := t.TempDir()
	dir := filepath.Join(tmp, "projects", "site")
	os.MkdirAll(dir, 0o755)
	app := newApp(filepath.Join(tmp, "rt"), "", "", platform.ProjectMap{"site": {Dir: dir}})
	s, v := call(app, "POST", "/api/projects/site/plugins/contact-form")
	if s != 200 || v["id"] != "contact-form" {
		t.Fatal(s, v)
	}
	text, _ := os.ReadFile(filepath.Join(dir, ".agents/skills/contact-form/SKILL.md"))
	if !strings.HasPrefix(string(text), "---\nname: contact-form\n") || !strings.Contains(string(text), "api.web3forms.com/submit") {
		t.Fatal(string(text))
	}
}
