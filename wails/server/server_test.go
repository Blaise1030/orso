package server

// Ports of tests/health.rs, the composed-router halves of tests/static.rs and the router test
// in src/http/mod.rs, run against the real composition with dev servers disabled.

import (
	"context"
	"encoding/json"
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

// A project's files are watched only while a socket holds it (its page is open in the UI).
func TestOnlyAProjectASocketHoldsIsWatched(t *testing.T) {
	d := newDaemon(t, nil)
	dir := t.TempDir() // a local folder, so no template download: git may not be ready
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	info, _, err := d.registry.OpenLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := d.registry.Get(info.ID)
	srv := httptest.NewServer(d.Handler)
	defer srv.Close()
	dial := func() *websocket.Conn {
		ws, err := websocket.Dial("ws"+srv.URL[4:]+"/ws/events?t="+token, "", srv.URL)
		if err != nil {
			t.Fatal(err)
		}
		return ws
	}
	// sawChange: an fs.change for path reaches ws within wait.
	sawChange := func(ws *websocket.Conn, path string, wait time.Duration) bool {
		_ = ws.SetReadDeadline(time.Now().Add(wait))
		for {
			var msg string
			if websocket.Message.Receive(ws, &msg) != nil {
				return false
			}
			var v map[string]any
			_ = json.Unmarshal([]byte(msg), &v)
			if v["type"] == "fs.change" && v["path"] == path {
				return true
			}
		}
	}
	write := func(name string) {
		if err := os.WriteFile(filepath.Join(p.Dir, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	listener := dial() // holds nothing, sees every event
	defer listener.Close()

	write("before.md")
	if sawChange(listener, "before.md", 500*time.Millisecond) {
		t.Fatal("an unopened project was watched")
	}
	page := dial()
	if err := websocket.Message.Send(page, `{"type":"watch","projectId":"`+info.ID+`"}`); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond) // the hold's first scan
	write("open.md")
	if !sawChange(listener, "open.md", 5*time.Second) {
		t.Fatal("the held project was not watched")
	}
	page.Close() // the page's connection goes away: its hold is released
	time.Sleep(200 * time.Millisecond)
	write("after.md")
	if sawChange(listener, "after.md", 500*time.Millisecond) {
		t.Fatal("a released project was still watched")
	}
}
