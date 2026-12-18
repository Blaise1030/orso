package preview

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

// newActEnv wires the ctl routes and the window's answer route to one Actions, as server.go does.
func newActEnv(t *testing.T) (*ctlEnv, http.Handler) {
	e := &ctlEnv{shotEnv: newShotEnv(t)}
	e.hooks = &fakeHooks{map[string]string{e.project: "hook-secret"}}
	s := &Service{Projects: e.reg, Screenshots: e.shots, Actions: NewActions(e.events)}
	RegisterCtl(e.mux, s, e.hooks, e.events)
	e.app = platform.RequireAuth(platform.AuthConfig{Token: "daemon-secret"}, nil, e.mux)
	answers := http.NewServeMux()
	Register(answers, s)
	return e, answers
}

func nextOf(t *testing.T, ch chan map[string]any, kind string) map[string]any {
	t.Helper()
	for ev := range ch {
		if ev["type"] == kind {
			return ev
		}
	}
	return nil
}

// The agent's click reaches the app window with its selector, and the window's answer is the
// command's reply.
func TestCtlClickAsksTheWindowAndRepliesWithItsAnswer(t *testing.T) {
	e, answers := newActEnv(t)
	e.reg.SetDevserver(e.project, Ready)
	ch := e.events.subscribe()
	go func() {
		ev := nextOf(t, ch, "preview.act")
		if ev["action"] != "click" || ev["selector"] != "#buy" || ev["projectId"] != e.project {
			t.Errorf("event %v", ev)
		}
		r := httptest.NewRequest("POST", "/api/projects/"+e.project+"/actions/"+ev["requestId"].(string), bytes.NewReader([]byte(`{"action":"click","element":"<button> Buy"}`)))
		w := httptest.NewRecorder()
		answers.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Errorf("answer: %d %s", w.Code, w.Body)
		}
	}()
	body := must(json.Marshal(map[string]string{"project": e.project, "token": "hook-secret", "selector": "#buy"}))
	if s, v := e.send("POST", "/api/ctl/click", body, nil); s != 200 || v["action"] != "click" || v["element"] != "<button> Buy" {
		t.Fatal(s, v)
	}
}

// A bad selector, a wrong token, or a dev server that isn't up never reaches the window.
func TestCtlActRefusesBeforeAskingTheWindow(t *testing.T) {
	e, _ := newActEnv(t)
	ch := e.events.subscribe()
	e.reg.SetDevserver(e.project, Ready)
	for _, c := range []struct {
		path   string
		body   map[string]string
		status int
	}{
		{"/api/ctl/click", map[string]string{"token": "stale", "selector": "#a"}, 403},
		{"/api/ctl/click", map[string]string{"token": "hook-secret", "selector": " "}, 400},
		{"/api/ctl/hover", map[string]string{"token": "hook-secret", "selector": "#a", "text": "x"}, 400},
		{"/api/ctl/type", map[string]string{"token": "hook-secret", "selector": "#a"}, 400},
	} {
		c.body["project"] = e.project
		if s, v := e.send("POST", c.path, must(json.Marshal(c.body)), nil); s != c.status {
			t.Fatal(c, s, v)
		}
	}
	e.reg.SetDevserver(e.project, Starting)
	body := must(json.Marshal(map[string]string{"project": e.project, "token": "hook-secret", "selector": "#a"}))
	if s, v := e.send("POST", "/api/ctl/click", body, nil); s == 200 {
		t.Fatal(s, v)
	}
	for len(ch) > 0 {
		if ev := <-ch; ev["type"] == "preview.act" {
			t.Fatal("asked the window anyway", ev)
		}
	}
}

// navigate tells the app which page to open; a page off the preview is refused and not sent.
func TestCtlNavigateSendsOnlyAPreviewPage(t *testing.T) {
	e, _ := newActEnv(t)
	e.reg.SetDevserver(e.project, Ready)
	ch := e.events.subscribe()
	send := func(path string) (int, map[string]any) {
		return e.send("POST", "/api/ctl/navigate", must(json.Marshal(map[string]string{"project": e.project, "token": "hook-secret", "path": path})), nil)
	}
	if s, v := send("/blog?page=2"); s != 200 || v["path"] != "/blog?page=2" {
		t.Fatal(s, v)
	}
	if ev := nextOf(t, ch, "preview.navigate"); ev["path"] != "/blog?page=2" || ev["projectId"] != e.project {
		t.Fatal(ev)
	}
	for _, bad := range []string{"", "https://example.com/", "//example.com", "javascript:alert(1)"} {
		if s, v := send(bad); s != 400 {
			t.Fatal(bad, s, v)
		}
	}
	for len(ch) > 0 {
		if ev := <-ch; ev["type"] == "preview.navigate" {
			t.Fatal("sent a bad page", ev)
		}
	}
}
