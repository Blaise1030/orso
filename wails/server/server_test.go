package server

// Ports of tests/health.rs, the composed-router halves of tests/static.rs and the router test
// in src/http/mod.rs, run against the real composition with dev servers disabled.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/websocket"

	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/platform/gittest"
)

const token = "deadbeef"

func newDaemon(t *testing.T, mutate func(*Config)) *Daemon {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("ORSO_RUNTIME_DIR", tmp+"/runtime") // app prefs stay out of the real data dir
	gh := github.DefaultConfig()
	gh.APIURL, gh.WebURL, gh.GhPath = "http://127.0.0.1:1", "http://127.0.0.1:1", ""
	gh.GitURL = "file://" + tmp + "/git"
	cfg := Config{ProjectsDir: tmp + "/projects", Token: token, AgentsConfig: tmp + "/agents.json",
		Github: gh, HookExe: "orso", RuntimeDir: tmp + "/runtime", Version: "test", NoDevServers: true}
	if mutate != nil {
		mutate(&cfg)
	}
	// New projects download their template from the git URL: seed it unless a test did.
	if root, ok := strings.CutPrefix(cfg.Github.GitURL, "file://"); ok {
		if _, err := os.Stat(filepath.Join(root, "Blaise1030", "orso.git")); err != nil {
			gittest.SeedTemplates(t, root)
		}
	}
	d, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

func do(d *Daemon, method, target string, header map[string]string) *http.Response {
	req := httptest.NewRequest(method, target, nil)
	req.Host = "127.0.0.1"
	for k, v := range header {
		if k == "Host" {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	d.Handler.ServeHTTP(w, req)
	return w.Result()
}

func errorCode(t *testing.T, res *http.Response) string {
	t.Helper()
	var body struct {
		Error struct{ Code string } `json:"error"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatalf("not the error envelope: %v", err)
	}
	return body.Error.Code
}

func TestHealthOverRealSocketReturns200JSON(t *testing.T) {
	d := newDaemon(t, nil)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Serve(ctx, ln) }()
	res, err := http.Get("http://" + ln.Addr().String() + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]string
	_ = json.NewDecoder(res.Body).Decode(&body)
	res.Body.Close()
	if res.StatusCode != 200 || body["status"] != "ok" || body["version"] != "test" {
		t.Fatalf("%d %v", res.StatusCode, body)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not shut down")
	}
}

func TestHealthNeedsNoAuthEvenWhenAuthEnabled(t *testing.T) {
	if res := do(newDaemon(t, nil), "GET", "/api/health", nil); res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
}

func TestUnknownRouteUsesErrorEnvelope(t *testing.T) {
	res := do(newDaemon(t, nil), "GET", "/api/nope", map[string]string{"Authorization": "Bearer " + token})
	if res.StatusCode != 404 || errorCode(t, res) != "ENOENT" {
		t.Fatal(res.StatusCode)
	}
}

func TestPostHealthUsesErrorEnvelope(t *testing.T) {
	res := do(newDaemon(t, nil), "POST", "/api/health", nil)
	if res.StatusCode != 405 || errorCode(t, res) != "BADREQ" {
		t.Fatal(res.StatusCode)
	}
}

func TestProtectedRouteWithoutTokenIsUnauthEnvelope(t *testing.T) {
	res := do(newDaemon(t, nil), "GET", "/api/projects", nil)
	if res.StatusCode != 401 || errorCode(t, res) != "UNAUTH" {
		t.Fatal(res.StatusCode)
	}
}

func TestBearerTokenIsAcceptedAndAWrongOneRejected(t *testing.T) {
	d := newDaemon(t, nil)
	if res := do(d, "GET", "/api/projects", map[string]string{"Authorization": "Bearer " + token}); res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	if res := do(d, "GET", "/api/projects", map[string]string{"Authorization": "Bearer nope"}); res.StatusCode != 401 {
		t.Fatal(res.StatusCode)
	}
}

func TestTokenLinkOnRootSetsSessionCookieAndCookieAuthenticates(t *testing.T) {
	d := newDaemon(t, nil)
	res := do(d, "GET", "/?t="+token, nil)
	cookie := res.Header.Get("Set-Cookie")
	if !strings.HasPrefix(cookie, "wb_session="+token) {
		t.Fatalf("cookie %q", cookie)
	}
	if res := do(d, "GET", "/api/projects", map[string]string{"Cookie": "wb_session=" + token}); res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
}

func TestShellIsPublicButAPIAndPreviewStillRequireAToken(t *testing.T) {
	d := newDaemon(t, nil)
	if res := do(d, "GET", "/", nil); res.StatusCode == 401 {
		t.Fatal("shell needs a token")
	}
	for _, p := range []string{"/api/projects", "/preview/site/", "/api/content/collections?project=x"} {
		if res := do(d, "GET", p, nil); res.StatusCode != 401 {
			t.Errorf("%s: %d", p, res.StatusCode)
		}
	}
}

func TestAppResponsesForbidFramingByOtherOrigins(t *testing.T) {
	d := newDaemon(t, nil)
	// The shell, a public API route, a refused API route and an unknown route: every daemon-port response.
	for _, p := range []string{"/", "/api/health", "/api/projects", "/api/nope"} {
		if got := do(d, "GET", p, nil).Header.Get("Content-Security-Policy"); got != "frame-ancestors 'self'" {
			t.Errorf("%s: CSP %q", p, got)
		}
	}
	if got := do(d, "GET", "/", map[string]string{"Host": "evil.example"}).Header.Get("Content-Security-Policy"); got != "frame-ancestors 'self'" {
		t.Errorf("refused host: CSP %q", got)
	}
}

func TestHostAllowlistStillAppliesToTheShellAndHealth(t *testing.T) {
	d := newDaemon(t, func(c *Config) { c.Origin = "https://app.orso.test" })
	for _, host := range []string{"evil.example", ""} {
		for _, p := range []string{"/", "/api/health"} {
			if res := do(d, "GET", p, map[string]string{"Host": host}); res.StatusCode != 403 {
				t.Errorf("%q %s: %d", host, p, res.StatusCode)
			}
		}
	}
	if res := do(d, "GET", "/api/health", map[string]string{"Host": "app.orso.test"}); res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
}

func TestTheHostedOriginCanReadTheReviewHeadHeader(t *testing.T) {
	d := newDaemon(t, func(c *Config) { c.Origin = "https://app.orso.test"; c.NoAuth = true })
	res := do(d, "GET", "/api/projects", map[string]string{"Origin": "https://app.orso.test"})
	if got := res.Header.Get("Access-Control-Expose-Headers"); !strings.Contains(got, "x-head-sha") {
		t.Fatalf("exposed: %q", got)
	}
}

func TestEventsReachTheSocketFlatAndTagged(t *testing.T) {
	d := newDaemon(t, nil)
	srv := httptest.NewServer(d.Handler)
	defer srv.Close()
	ws, err := websocket.Dial("ws"+srv.URL[4:]+"/ws/events?t="+token, "", srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	d.events.Emit("fs.change", map[string]any{"path": "a.md", "type": "spoofed"})
	_ = ws.SetDeadline(time.Now().Add(5 * time.Second))
	var msg string
	if err := websocket.Message.Receive(ws, &msg); err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	_ = json.Unmarshal([]byte(msg), &v)
	if v["type"] != "fs.change" || v["path"] != "a.md" {
		t.Fatalf("%s", msg)
	}
}

func TestEventsSocketRefusesAForeignOrigin(t *testing.T) {
	d := newDaemon(t, nil)
	res := do(d, "GET", "/ws/events?t="+token, map[string]string{"Origin": "https://evil.example"})
	if res.StatusCode != 403 {
		b, _ := io.ReadAll(res.Body)
		t.Fatalf("%d %s", res.StatusCode, b)
	}
}

// watchHarness is a served daemon with local-folder projects registered before it starts, a
// listener socket that holds nothing and sees every event, and probe writes that tell whether a
// project is watched (an fs.change arrives) or not (none does).
type watchHarness struct {
	t      *testing.T
	url    string
	dirs   map[string]string
	ids    []string
	listen *websocket.Conn
	n      int
}

func newWatchHarness(t *testing.T, projects int) *watchHarness {
	d := newDaemon(t, nil)
	h := &watchHarness{t: t, dirs: map[string]string{}}
	for range projects {
		dir := t.TempDir() // a local folder, so no template download: git may not be ready
		if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
			t.Fatal(err)
		}
		info, _, err := d.registry.OpenLocal(dir)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := d.registry.Get(info.ID)
		h.dirs[info.ID], h.ids = p.Dir, append(h.ids, info.ID)
	}
	// The system git, as on Linux: on a Mac, Serve would download managed git into the test's
	// temp dir and could still be writing it when the test removes the dir.
	d.git.target = ""
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Serve(ctx, ln) }() // the startup path, with the projects already registered
	t.Cleanup(func() { cancel(); <-done })
	h.url = "http://" + ln.Addr().String()
	h.listen = h.dial()
	t.Cleanup(func() { h.listen.Close() })
	return h
}

func (h *watchHarness) dial() *websocket.Conn {
	ws, err := websocket.Dial("ws"+h.url[4:]+"/ws/events?t="+token, "", h.url)
	if err != nil {
		h.t.Fatal(err)
	}
	return ws
}

func (h *watchHarness) watch(ws *websocket.Conn, id string) {
	if err := websocket.Message.Send(ws, `{"type":"watch","projectId":"`+id+`"}`); err != nil {
		h.t.Fatal(err)
	}
}

// probe writes a new file into project id and reports whether its fs.change arrives within wait.
func (h *watchHarness) probe(id string, wait time.Duration) bool {
	h.n++
	name := fmt.Sprintf("probe-%d.md", h.n)
	if err := os.WriteFile(filepath.Join(h.dirs[id], name), []byte("x"), 0o644); err != nil {
		h.t.Fatal(err)
	}
	_ = h.listen.SetReadDeadline(time.Now().Add(wait))
	for {
		var msg string
		if websocket.Message.Receive(h.listen, &msg) != nil {
			return false
		}
		var v map[string]any
		_ = json.Unmarshal([]byte(msg), &v)
		if v["type"] == "fs.change" && v["projectId"] == id && v["path"] == name {
			return true
		}
	}
}

// eventually: the socket messages are asynchronous, so a state is awaited, never slept for. A
// probe is quiet when no event arrives in 500 ms, five poll intervals.
func (h *watchHarness) eventually(id string, watched bool, why string) {
	h.t.Helper()
	wait := 500 * time.Millisecond
	if watched {
		wait = time.Second
	}
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		if h.probe(id, wait) == watched {
			return
		}
	}
	h.t.Fatal(why)
}

func TestNoProjectIsWatchedWhenTheDaemonStarts(t *testing.T) {
	h := newWatchHarness(t, 1)
	if h.probe(h.ids[0], 500*time.Millisecond) {
		t.Fatal("a registered project was watched at startup, with no page open")
	}
}

// A socket holds one project at a time: naming another moves the watch, "" drops it.
func TestASocketWatchesOnlyTheProjectItNames(t *testing.T) {
	h := newWatchHarness(t, 2)
	a, b := h.ids[0], h.ids[1]
	page := h.dial()
	defer page.Close()

	h.watch(page, a)
	h.eventually(a, true, "the named project was not watched")
	if h.probe(b, 500*time.Millisecond) {
		t.Fatal("a project the socket did not name was watched")
	}
	h.watch(page, b)
	h.eventually(b, true, "switching did not watch the new project")
	h.eventually(a, false, "switching did not release the old project")
	h.watch(page, "")
	h.eventually(b, false, "an empty projectId did not release the project")
}

// Two pages on one project: closing one keeps it watched, closing the last releases it.
func TestAProjectStaysWatchedUntilItsLastSocketCloses(t *testing.T) {
	h := newWatchHarness(t, 1)
	id := h.ids[0]
	first, second := h.dial(), h.dial()
	h.watch(first, id)
	h.watch(second, id)
	h.eventually(id, true, "the held project was not watched")
	first.Close()
	time.Sleep(300 * time.Millisecond) // let the server see the close before checking it changed nothing
	if !h.probe(id, 5*time.Second) {
		t.Fatal("closing one of two pages stopped the watch")
	}
	second.Close()
	h.eventually(id, false, "closing the last page did not release the project")
}
