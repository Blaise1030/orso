package ctl

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestRequestTargetsTheCtlRouteWithProjectAndToken(t *testing.T) {
	for _, route := range []string{"preview-status", "restart-preview", "change-status", "refresh-preview", "refresh-content", "screenshot"} {
		if !IsCommand(route) {
			t.Fatal(route)
		}
		url, body := RequestFor(route, "http://127.0.0.1:7800/", "site", "tok")
		if url != "http://127.0.0.1:7800/api/ctl/"+route {
			t.Fatal(url)
		}
		if string(body) != `{"project":"site","token":"tok"}` {
			t.Fatal(string(body))
		}
	}
}

// stub answers every ctl route with status + reply and records the bodies.
func stub(t *testing.T, status int, reply string) (string, func() []string) {
	var mu sync.Mutex
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasPrefix(r.URL.Path, "/api/ctl/") {
			http.NotFound(w, r)
			return
		}
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		seen = append(seen, string(b))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, reply)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() []string { mu.Lock(); defer mu.Unlock(); return append([]string(nil), seen...) }
}

func env(url string) func(string) (string, bool) {
	vars := map[string]string{"ORSO_URL": url, "ORSO_PROJECT": "site", "ORSO_HOOK_TOKEN": "tok"}
	return func(k string) (string, bool) { v, ok := vars[k]; return v, ok }
}

func TestRunSucceedsOnAJSONAnswer(t *testing.T) {
	url, seen := stub(t, 200, `{"devserver":"ready"}`)
	var out strings.Builder
	if code := RunWith("preview-status", env(url), &out, io.Discard); code != 0 {
		t.Fatal(code)
	}
	if got := seen(); !reflect.DeepEqual(got, []string{`{"project":"site","token":"tok"}`}) {
		t.Fatal(got)
	}
	if out.String() != "{\n  \"devserver\": \"ready\"\n}\n" {
		t.Fatalf("%q", out.String())
	}
}

func TestScreenshotPrintsPathSizeAndTheSameNoteEveryTime(t *testing.T) {
	url, seen := stub(t, 200, `{"path":"/state/p/screenshots/a.png","width":1440,"height":900}`)
	for range 2 {
		out, err := call("screenshot", env(url))
		if err != nil {
			t.Fatal(err)
		}
		want := "{\n  \"path\": \"/state/p/screenshots/a.png\",\n  \"width\": 1440,\n  \"height\": 900,\n  \"note\": \"approximate: backgrounds, fonts and pseudo-elements may be missing\"\n}"
		if out != want {
			t.Fatalf("%s", out)
		}
	}
	if len(seen()) != 2 {
		t.Fatal(seen())
	}
}

func TestScreenshotFailureHasNoNote(t *testing.T) {
	url, _ := stub(t, http.StatusGatewayTimeout, `{"error":{"code":"AGENT_ERR","message":"No orso window took the screenshot."}}`)
	_, err := call("screenshot", env(url))
	if err == nil || !strings.Contains(err.Error(), "No orso window took the screenshot.") || strings.Contains(err.Error(), "approximate") {
		t.Fatal(err)
	}
	if err.Error() != "No orso window took the screenshot. (504 Gateway Timeout)" {
		t.Fatal(err)
	}
}

func TestOtherCommandsPrintTheDaemonsAnswerAsIs(t *testing.T) {
	url, _ := stub(t, 200, `{"devserver":"ready"}`)
	out, err := call("preview-status", env(url))
	var v map[string]any
	if err != nil || json.Unmarshal([]byte(out), &v) != nil || !reflect.DeepEqual(v, map[string]any{"devserver": "ready"}) {
		t.Fatal(out, err)
	}
}

func TestRunFailsWhenTheDaemonRefuses(t *testing.T) {
	url, _ := stub(t, http.StatusForbidden, `{"error":{"code":"EUNAUTH","message":"invalid hook token"}}`)
	var errOut strings.Builder
	if code := RunWith("change-status", env(url), io.Discard, &errOut); code != 1 {
		t.Fatal(code)
	}
	if errOut.String() != "orso ctl: invalid hook token (403 Forbidden)\n" {
		t.Fatalf("%q", errOut.String())
	}
}

func TestRunWithoutSessionEnvFailsAndSendsNothing(t *testing.T) {
	url, seen := stub(t, 200, `{}`)
	full := env(url)
	for _, cmd := range []string{"preview-status", "screenshot"} {
		for _, missing := range []string{"ORSO_URL", "ORSO_PROJECT", "ORSO_HOOK_TOKEN"} {
			partial := func(k string) (string, bool) {
				if k == missing {
					return "", false
				}
				return full(k)
			}
			var out, errOut strings.Builder
			if code := RunWith(cmd, partial, &out, &errOut); code != 1 || out.Len() != 0 {
				t.Fatal(missing, code)
			}
			if errOut.String() != "orso ctl: "+NotInSession+"\n" {
				t.Fatalf("%q", errOut.String())
			}
		}
	}
	if len(seen()) != 0 {
		t.Fatal(seen())
	}
}

// Go-only: an existing "note" keeps its place; a non-JSON success prints null.
func TestNoteReplacesInPlaceAndNonJSONIsNull(t *testing.T) {
	if got := string(withNote([]byte(`{"note":1,"a":2}`))); got != `{"note":"approximate: backgrounds, fonts and pseudo-elements may be missing","a":2}` {
		t.Fatal(got)
	}
	url, _ := stub(t, 200, `not json`)
	if out, err := call("refresh-preview", env(url)); err != nil || out != "null" {
		t.Fatal(out, err)
	}
}
