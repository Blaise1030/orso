package preview

// tests/preview/screenshots.rs's ctl cases: the hook token gates /api/ctl/screenshot, and the
// window's answer route needs the daemon token (platform.RequireAuth in front, as the daemon has).

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

type fakeHooks struct{ live map[string]string }

func (h *fakeHooks) TokenMatches(project, token string) bool {
	t, ok := h.live[project]
	return ok && t == token
}

type ctlEnv struct {
	*shotEnv
	hooks   *fakeHooks
	app     http.Handler
	actions *Actions
}

func newCtlEnv(t *testing.T) *ctlEnv {
	e := &ctlEnv{shotEnv: newShotEnv(t)}
	e.hooks = &fakeHooks{map[string]string{e.project: "hook-secret"}}
	RegisterCtl(e.mux, &Service{Projects: e.reg, Screenshots: e.shots}, e.hooks, e.events)
	e.app = platform.RequireAuth(platform.AuthConfig{Token: "daemon-secret"}, nil, e.mux)
	return e
}

func (e *ctlEnv) send(method, path string, body []byte, header map[string]string) (int, map[string]any) {
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	e.app.ServeHTTP(w, r)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func (e *ctlEnv) ctl(token string) (int, map[string]any) {
	return e.send("POST", "/api/ctl/screenshot", must(json.Marshal(map[string]string{"project": e.project, "token": token})), nil)
}

func noCapture(t *testing.T, ch chan map[string]any) {
	for len(ch) > 0 {
		if ev := <-ch; ev["type"] == "preview.capture" {
			t.Fatal("asked the app anyway", ev)
		}
	}
}

func TestAWrongHookTokenIsRefusedAndNothingIsRequested(t *testing.T) {
	e := newCtlEnv(t)
	ch := e.events.subscribe()
	if s, v := e.ctl("stale"); s != 403 {
		t.Fatal(s, v)
	}
	noCapture(t, ch)
}

func TestTheTokenOfAChatThatHasEndedIsRefusedAndNothingIsRequested(t *testing.T) {
	e := newCtlEnv(t)
	ch := e.events.subscribe()
	delete(e.hooks.live, e.project) // chats.shutdown()
	if s, v := e.ctl("hook-secret"); s != 403 {
		t.Fatal(s, v)
	}
	noCapture(t, ch)
}

// answerAuthed is the window's answer with the daemon token, through the auth middleware.
func (e *ctlEnv) answerAuthed(id string, authed bool) int {
	h := map[string]string{"Content-Type": "image/png"}
	if authed {
		h["Authorization"] = "Bearer daemon-secret"
	}
	s, _ := e.send("POST", "/api/projects/"+e.project+"/screenshots/"+id, png(10, 10), h)
	return s
}

func TestTheRightHookTokenNeedsNoDaemonToken(t *testing.T) {
	e := newCtlEnv(t)
	e.reg.SetDevserver(e.project, Ready)
	ch := e.events.subscribe()
	done := make(chan int, 1)
	go func() { s, _ := e.ctl("hook-secret"); done <- s }()
	id := nextCapture(t, ch)["requestId"].(string)
	if s := e.answerAuthed(id, true); s != 200 {
		t.Fatal(s)
	}
	if s := <-done; s != 200 {
		t.Fatal(s)
	}
}

func TestAnAnswerNeedsTheDaemonToken(t *testing.T) {
	e := newCtlEnv(t)
	e.reg.SetDevserver(e.project, Ready)
	ch := e.events.subscribe()
	done := make(chan int, 1)
	go func() { s, _ := e.ctl("hook-secret"); done <- s }()
	id := nextCapture(t, ch)["requestId"].(string)
	if s := e.answerAuthed(id, false); s != 401 || len(e.saved(e.project)) != 0 {
		t.Fatal(s)
	}
	if s := e.answerAuthed(id, true); s != 200 {
		t.Fatal(s)
	}
	if s := <-done; s != 200 {
		t.Fatal(s)
	}
}

func TestCtlPreviewStatusAndRefresh(t *testing.T) {
	e := newCtlEnv(t)
	body := must(json.Marshal(map[string]string{"project": e.project, "token": "hook-secret"}))
	s, v := e.send("POST", "/api/ctl/preview-status", body, nil)
	if s != 200 || v["devserver"] != Starting || v["previewPath"] != "/" {
		t.Fatal(s, v)
	}
	ch := e.events.subscribe()
	if s, _ := e.send("POST", "/api/ctl/refresh-preview", body, nil); s != 200 || (<-ch)["type"] != "preview.reload" {
		t.Fatal(s)
	}
	if s, v := e.send("POST", "/api/ctl/preview-status", []byte(`{"project":"x"}`), nil); s != 400 || !strings.Contains(v["error"].(map[string]any)["message"].(string), "{project, token}") {
		t.Fatal(s, v)
	}
}

// F2.1, F2.2: the page and size the agent chose reach the window; a body without them (an
// older CLI) is the home page at desktop size.
func TestTheAgentsPathAndDeviceReachTheWindow(t *testing.T) {
	e := newCtlEnv(t)
	e.reg.SetDevserver(e.project, Ready)
	for _, c := range []struct {
		body         map[string]string
		path, device string
	}{
		{map[string]string{"path": "/about?tab=2", "device": "mobile"}, "/about?tab=2", "mobile"},
		{map[string]string{"device": "tablet"}, "/", "tablet"},
		{map[string]string{}, "/", "desktop"},
	} {
		c.body["project"], c.body["token"] = e.project, "hook-secret"
		window := e.window(t, png(390, 844))
		if s, v := e.send("POST", "/api/ctl/screenshot", must(json.Marshal(c.body)), nil); s != 200 || v["width"] != 390.0 {
			t.Fatal(s, v)
		}
		if ev := <-window; ev["path"] != c.path || ev["device"] != c.device {
			t.Fatal(ev)
		}
	}
}

// F2.1, F2.2: the daemon checks too (anyone with the hook token can post here): another size or
// a page off the project's preview is a 400 and no window is asked.
func TestABadDeviceOrAPathOffThePreviewIsRefusedAndNothingIsRequested(t *testing.T) {
	e := newCtlEnv(t)
	ch := e.events.subscribe()
	for _, bad := range []map[string]string{
		{"device": "tv"},
		{"path": "https://example.com/"},
		{"path": "//example.com"},
		{"path": `/\example.com`},
		{"path": "javascript:alert(1)"},
		{"path": "/a\nb"},
	} {
		bad["project"], bad["token"] = e.project, "hook-secret"
		if s, v := e.send("POST", "/api/ctl/screenshot", must(json.Marshal(bad)), nil); s != 400 {
			t.Fatal(bad, s, v)
		}
	}
	noCapture(t, ch)
}

func errMessage(v map[string]any) string {
	m, _ := v["error"].(map[string]any)["message"].(string)
	return m
}

// F3.2: a dev server that isn't up fails the command at once, saying its state, and no window
// is asked (one that was would leave the command waiting 9 seconds for an answer).
func TestADevServerThatIsNotReadyIsSaidAtOnceAndNoWindowIsAsked(t *testing.T) {
	e := newCtlEnv(t)
	ch := e.events.subscribe()
	for _, c := range []struct{ state, want string }{
		{Starting, "The dev server is starting, try again when it's ready."},
		{Crashed, "The dev server crashed."},
		{NeedsSetup, "The project isn't set up yet, so it has no dev server: set it up in orso, then try again."},
	} {
		e.reg.SetDevserver(e.project, c.state)
		if s, v := e.ctl("hook-secret"); s != 502 || errMessage(v) != c.want {
			t.Fatal(c.state, s, v)
		}
	}
	noCapture(t, ch)
}

// F3.2: the crash message comes with it, on one line.
func TestACrashedDevServerGivesTheAgentItsCrashMessage(t *testing.T) {
	e := newDevEnv(t, script(scriptFlaky))
	w := e.watch()
	e.create("site")
	w.status("site", "crashed")
	ch := e.events.subscribe()
	RegisterCtl(e.mux, &Service{Projects: e.reg, DevServers: e.d, Screenshots: NewScreenshots(e.root, e.events)},
		&fakeHooks{map[string]string{"site": "hook-secret"}}, e.events)
	s, v := call(e.mux, "POST", "/api/ctl/screenshot", map[string]string{"project": "site", "token": "hook-secret"})
	msg := errMessage(v)
	if s != 502 || !strings.HasPrefix(msg, "The dev server crashed: ") || !strings.Contains(msg, "not yet") || strings.Contains(msg, "\n") {
		t.Fatalf("%d %q", s, msg)
	}
	noCapture(t, ch)
}
