package server

// Ports of the whole-daemon tests in tests/preview/devserver.rs, tests/content/content_e2e.rs
// and tests/projects/projects.rs, run against the real composition with dev servers on.

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/net/websocket"
)

// devserverDaemon opens a daemon on projectsDir with dev servers and npm install on.
func devserverDaemon(t *testing.T, projectsDir string) *Daemon {
	return newDaemon(t, func(c *Config) { c.NoDevServers, c.NoAuth, c.ProjectsDir = false, true, projectsDir })
}

func devserverCall(t *testing.T, d *Daemon, method, target string, body any) (int, map[string]any) {
	t.Helper()
	var r io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		r = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, target, r)
	req.Host = "127.0.0.1"
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	d.Handler.ServeHTTP(w, req)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func devserverEventually(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(timeout); !cond(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
	}
}

// devserverState is the project's devserver field in GET /api/projects.
func devserverState(t *testing.T, d *Daemon, id string) string {
	_, v := devserverCall(t, d, "GET", "/api/projects", nil)
	ps, _ := v["projects"].([]any)
	for _, p := range ps {
		if p := p.(map[string]any); p["id"] == id {
			s, _ := p["devserver"].(string)
			return s
		}
	}
	return ""
}

func devserverWaitReady(t *testing.T, d *Daemon, id string, timeout time.Duration) {
	t.Helper()
	devserverEventually(t, timeout, id+" ready", func() bool {
		s := devserverState(t, d, id)
		if s == "crashed" {
			t.Fatalf("dev server for %s crashed", id)
		}
		return s == "ready"
	})
}

func devserverAlive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func devserverPid(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(strings.SplitN(string(b), "\n", 2)[0]))
	if err != nil {
		t.Fatal(err)
	}
	return pid
}

func devserverLines(path string) []string {
	b, _ := os.ReadFile(path)
	return strings.Fields(string(b))
}

// devserverSite creates project "site" without npm (a daemon with dev servers off), then
// reopens the projects dir with dev servers on, gives the site a dev command running script
// (with $1 the port and $ORSO_TEST_DIR a scratch dir outside the repo) and waits for ready.
func devserverSite(t *testing.T, script string) (d *Daemon, projectsDir, scratch string) {
	projectsDir, scratch = t.TempDir(), t.TempDir()
	first := newDaemon(t, func(c *Config) { c.NoAuth, c.ProjectsDir = true, projectsDir })
	if s, v := devserverCall(t, first, "POST", "/api/projects", map[string]any{"name": "Site"}); s != 201 || v["id"] != "site" {
		t.Fatal(s, v)
	}
	first.Close()
	sh := filepath.Join(scratch, "dev.sh")
	if err := os.WriteFile(sh, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ORSO_TEST_DIR", scratch)
	settings := `{"install":"true","dev":"sh ` + sh + ` {port}"}`
	// The starter's own orso.yml is replaced (JSON is YAML), so the test's dev command is the one that runs.
	if err := os.WriteFile(filepath.Join(projectsDir, "site", "orso.yml"), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
	// Commit it: the starter ships its own orso.yml, and a task's worktree checks out HEAD.
	devserverGit(t, filepath.Join(projectsDir, "site"), "commit", "-qam", "test dev command")
	d = devserverDaemon(t, projectsDir)
	if s, v := devserverCall(t, d, "POST", "/api/projects/site/devserver/restart", nil); s != 200 {
		t.Fatal(s, v)
	}
	devserverWaitReady(t, d, "site", 10*time.Second)
	return d, projectsDir, scratch
}

const devserverReady = `echo $$ >> "$ORSO_TEST_DIR/spawns.log"
echo "  Local:   http://127.0.0.1:$1/"
exec sleep 300
`

const devserverTree = `echo $$ > "$ORSO_TEST_DIR/pid"
sleep 300 &
echo $! > "$ORSO_TEST_DIR/childpid"
echo "  Local  http://127.0.0.1:$1/"
wait
`

// Port of tests/preview/devserver.rs::switching_a_change_restarts_the_dev_server.
func TestSwitchingAChangeRestartsTheDevServer(t *testing.T) {
	d, _, scratch := devserverSite(t, devserverReady)
	spawns := filepath.Join(scratch, "spawns.log")
	first := devserverPid(t, spawns)

	for _, title := range []string{"Alpha", "Beta"} {
		if s, v := devserverCall(t, d, "POST", "/api/changes", map[string]any{"project": "site", "title": title}); s != 201 {
			t.Fatal(title, s, v)
		}
	}
	devserverWaitReady(t, d, "site", 10*time.Second)
	before := len(devserverLines(spawns))

	s, v := devserverCall(t, d, "POST", "/api/changes/content%2Falpha/switch", map[string]any{"project": "site"})
	if s != 200 || v["branch"] != "content/alpha" {
		t.Fatal(s, v)
	}
	devserverEventually(t, 10*time.Second, "switch respawns the preview process", func() bool {
		return len(devserverLines(spawns)) > before
	})
	devserverWaitReady(t, d, "site", 10*time.Second)
	if devserverAlive(first) {
		t.Fatal("original preview process must be gone")
	}
}

// Port of tests/preview/devserver.rs::delete_stops_the_whole_process_tree.
func TestDeleteStopsTheWholeProcessTree(t *testing.T) {
	d, projectsDir, scratch := devserverSite(t, devserverTree)
	pid, child := devserverPid(t, filepath.Join(scratch, "pid")), devserverPid(t, filepath.Join(scratch, "childpid"))
	if !devserverAlive(pid) || !devserverAlive(child) {
		t.Fatal("dev server tree not running")
	}
	if s, v := devserverCall(t, d, "DELETE", "/api/projects/site?confirm=true", nil); s != 200 || v["deleted"] != "site" {
		t.Fatal(s, v)
	}
	devserverEventually(t, 10*time.Second, "dev server process gone", func() bool { return !devserverAlive(pid) })
	devserverEventually(t, 10*time.Second, "dev server child gone", func() bool { return !devserverAlive(child) })
	if _, err := os.Stat(filepath.Join(projectsDir, "site")); !os.IsNotExist(err) {
		t.Fatal("project dir still there:", err)
	}
	// Nothing restarts it afterwards.
	before := devserverLines(filepath.Join(scratch, "pid"))
	time.Sleep(200 * time.Millisecond)
	if after := devserverLines(filepath.Join(scratch, "pid")); strings.Join(after, " ") != strings.Join(before, " ") {
		t.Fatal("dev server restarted after delete:", before, after)
	}
}

func devserverNeedsNetwork(t *testing.T) {
	if os.Getenv("ORSO_NETWORK_TESTS") != "1" {
		t.Skip("needs network + npm; set ORSO_NETWORK_TESTS=1")
	}
}

func devserverGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// devserverCreateAndInit creates a project from the template with a real npm install, then
// runs init (the template ships without orso.yml) so its dev server starts.
func devserverCreateAndInit(t *testing.T, d *Daemon, name string) string {
	s, created := devserverCall(t, d, "POST", "/api/projects", map[string]any{"name": name})
	if s != 201 {
		t.Fatal(s, created)
	}
	id := created["id"].(string)
	if s, v := devserverCall(t, d, "POST", "/api/projects/"+id+"/init", nil); s/100 != 2 {
		t.Fatal("init:", s, v)
	}
	devserverWaitReady(t, d, id, 300*time.Second)
	return id
}

// Port of tests/preview/devserver.rs::real_astro_dev_server_is_served_through_its_preview_origin.
func TestRealAstroDevServerIsServedThroughItsPreviewOrigin(t *testing.T) {
	devserverNeedsNetwork(t)
	d := devserverDaemon(t, t.TempDir())
	id := devserverCreateAndInit(t, d, "Real Site")
	if id != "real-site" {
		t.Fatal(id)
	}
	s, v := devserverCall(t, d, "GET", "/api/projects/real-site/preview", nil)
	if s != 200 {
		t.Fatal(s, v)
	}
	origin := "http://127.0.0.1:" + strconv.Itoa(int(v["port"].(float64)))
	get := func(path string) string {
		res, err := http.Get(origin + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			t.Fatalf("GET %s: %d %s", path, res.StatusCode, b)
		}
		return string(b)
	}
	// The site is served at the root of its own origin, links and assets unprefixed.
	page := get("/")
	if !strings.Contains(page, `src="/@vite/client"`) || strings.Contains(page, "/preview/") {
		t.Fatal(page)
	}
	// Vite's HMR socket lives at the origin's root too, behind the client's token.
	_, rest, ok := strings.Cut(get("/@vite/client"), `const wsToken = "`)
	if !ok {
		t.Fatal("vite client names no HMR token")
	}
	hmrToken, _, _ := strings.Cut(rest, `"`)
	// The handshake answers with the vite-hmr protocol (x/net's Dial does not expose it).
	req, _ := http.NewRequest("GET", origin+"/?token="+hmrToken, nil)
	for k, v := range map[string]string{"Connection": "Upgrade", "Upgrade": "websocket", "Origin": origin,
		"Sec-WebSocket-Version": "13", "Sec-WebSocket-Key": "dGhlIHNhbXBsZSBub25jZQ==", "Sec-WebSocket-Protocol": "vite-hmr"} {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 101 || res.Header.Get("Sec-WebSocket-Protocol") != "vite-hmr" {
		t.Fatal(res.StatusCode, res.Header)
	}
	ws, err := websocket.Dial("ws"+origin[4:]+"/?token="+hmrToken, "vite-hmr", origin)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetDeadline(time.Now().Add(10 * time.Second))
	var first string
	if err := websocket.Message.Receive(ws, &first); err != nil || !strings.Contains(first, "connected") {
		t.Fatal(first, err)
	}
}

// The Content tab lists the starter's collections from orso.yml alone, with no integration.
func TestRealAstroListsContentFromOrsoYml(t *testing.T) {
	devserverNeedsNetwork(t)
	projectsDir := t.TempDir()
	d := devserverDaemon(t, projectsDir)
	id := devserverCreateAndInit(t, d, "Content E2E")
	dir := filepath.Join(projectsDir, id)
	if fi, err := os.Stat(filepath.Join(dir, "orso.yml")); err != nil || fi.IsDir() {
		t.Fatal("orso.yml", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "integrations")); err == nil {
		t.Fatal("the starter ships an integration")
	}

	s, v := devserverCall(t, d, "GET", "/api/content/collections?project="+id, nil)
	cols, _ := v["collections"].([]any)
	if s != 200 || len(cols) != 1 {
		t.Fatal(s, v)
	}
	if posts := cols[0].(map[string]any); posts["name"] != "posts" || posts["editable"] != true {
		t.Fatal(posts)
	}

	s, change := devserverCall(t, d, "POST", "/api/changes", map[string]any{"project": id, "title": "Retitle hello-orso"})
	if s != 201 {
		t.Fatal(s, change)
	}
	branch := devserverGit(t, dir, "branch", "--show-current")
	if branch != change["branch"] {
		t.Fatal(branch, change)
	}

	s, entry := devserverCall(t, d, "GET", "/api/content/entry?project="+id+"&collection=posts&id=hello-orso", nil)
	if s != 200 {
		t.Fatal(s, entry)
	}
	s, saved := devserverCall(t, d, "PUT", "/api/content/entry", map[string]any{
		"project": id, "collection": "posts", "id": "hello-orso", "branch": branch, "hash": entry["hash"],
		"fields": map[string]any{"title": "Hello, end to end"}, "body": entry["body"],
	})
	if s != 200 {
		t.Fatal(s, saved)
	}
	if src, err := os.ReadFile(filepath.Join(dir, "src/content/posts/hello-orso.md")); err != nil || !strings.Contains(string(src), "Hello, end to end") {
		t.Fatal(string(src), err)
	}
	if subject := devserverGit(t, dir, "log", "-1", "--format=%s"); !strings.Contains(subject, "Update posts/hello-orso") {
		t.Fatal(subject)
	}
}

// Port of tests/projects/projects.rs::real_npm_install_and_site_builds.
func TestRealNpmInstallAndSiteBuilds(t *testing.T) {
	devserverNeedsNetwork(t)
	projectsDir := t.TempDir()
	d := devserverDaemon(t, projectsDir)
	s, created := devserverCall(t, d, "POST", "/api/projects", map[string]any{"name": "Real Install"})
	if s != 201 {
		t.Fatal(s, created)
	}
	dir := filepath.Join(projectsDir, created["id"].(string))
	if fi, err := os.Stat(filepath.Join(dir, "node_modules/astro")); err != nil || !fi.IsDir() {
		t.Fatal("no node_modules/astro:", err)
	}
	if st := devserverGit(t, dir, "status", "--porcelain"); st != "" {
		t.Fatal("node_modules must be ignored:", st)
	}
	if _, err := os.Stat(filepath.Join(dir, "integrations")); err == nil {
		t.Fatal("the starter ships an integration")
	}
	pkgJSON, _ := os.ReadFile(filepath.Join(dir, "package.json"))
	var pkg struct{ Dependencies map[string]any }
	if err := json.Unmarshal(pkgJSON, &pkg); err != nil {
		t.Fatal(err)
	}
	if _, ok := pkg.Dependencies["orso-astro"]; ok {
		t.Fatal("orso-astro is a dependency")
	}
	for _, name := range []string{"js-yaml", "jsonc-parser", "yaml"} {
		if _, ok := pkg.Dependencies[name].(string); !ok {
			t.Fatal("missing dependency", name)
		}
	}
	lock, _ := os.ReadFile(filepath.Join(dir, "package-lock.json"))
	for _, text := range []string{string(pkgJSON), string(lock)} {
		if strings.Contains(text, "file:packages/astro") || strings.Contains(text, "file:../../packages/astro") {
			t.Fatal("points at the local orso-astro package")
		}
	}

	// The scaffolded lockfile must install as-is and the site must build.
	if err := os.RemoveAll(filepath.Join(dir, "node_modules")); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"ci", "--no-audit", "--no-fund", "--no-progress"}, {"run", "build"}} {
		cmd := exec.Command("npm", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("npm %v: %v %s", args, err, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "dist/index.html")); err != nil {
		t.Fatal(err)
	}
}
