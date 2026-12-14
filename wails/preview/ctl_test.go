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
	hooks *fakeHooks
	app   http.Handler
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
