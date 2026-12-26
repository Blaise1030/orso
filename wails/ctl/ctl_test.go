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
		url, body := RequestFor(route, "http://127.0.0.1:7800/", "site", "tok", nil)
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
	if code := RunWith("preview-status", nil, env(url), &out, io.Discard); code != 0 {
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
		out, err := call("screenshot", nil, env(url))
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
	_, err := call("screenshot", nil, env(url))
	if err == nil || !strings.Contains(err.Error(), "No orso window took the screenshot.") || strings.Contains(err.Error(), "approximate") {
		t.Fatal(err)
	}
	if err.Error() != "No orso window took the screenshot. (504 Gateway Timeout)" {
		t.Fatal(err)
	}
}

func TestOtherCommandsPrintTheDaemonsAnswerAsIs(t *testing.T) {
	url, _ := stub(t, 200, `{"devserver":"ready"}`)
	out, err := call("preview-status", nil, env(url))
	var v map[string]any
	if err != nil || json.Unmarshal([]byte(out), &v) != nil || !reflect.DeepEqual(v, map[string]any{"devserver": "ready"}) {
		t.Fatal(out, err)
	}
}

func TestRunFailsWhenTheDaemonRefuses(t *testing.T) {
	url, _ := stub(t, http.StatusForbidden, `{"error":{"code":"EUNAUTH","message":"invalid hook token"}}`)
	var errOut strings.Builder
	if code := RunWith("change-status", nil, env(url), io.Discard, &errOut); code != 1 {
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
			if code := RunWith(cmd, nil, partial, &out, &errOut); code != 1 || out.Len() != 0 {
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
	if out, err := call("refresh-preview", nil, env(url)); err != nil || out != "null" {
		t.Fatal(out, err)
	}
}

// F2.1, F2.2: the page and size the agent chose go to the daemon; without them, "/" at desktop.
func TestScreenshotSendsThePathAndDeviceAndDefaultsToTheHomePageAtDesktop(t *testing.T) {
	url, seen := stub(t, 200, `{"path":"/s/a.png","width":390,"height":844}`)
	for _, args := range [][]string{{"--path", "/about?tab=2", "--device", "mobile"}, {"--device=tablet"}, nil} {
		if code := RunWith("screenshot", args, env(url), io.Discard, io.Discard); code != 0 {
			t.Fatal(args, code)
		}
	}
	want := []string{
		`{"device":"mobile","path":"/about?tab=2","project":"site","token":"tok"}`,
		`{"device":"tablet","path":"/","project":"site","token":"tok"}`,
		`{"device":"desktop","path":"/","project":"site","token":"tok"}`,
	}
	if got := seen(); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
}

// F2.1, F2.2: another size, or a page off the project's preview, is refused before any request,
// in one line (exit 2, a usage error), even outside an agent session.
func TestABadDeviceOrAPathWithASchemeOrHostIsRefusedBeforeAnyRequest(t *testing.T) {
	url, seen := stub(t, 200, `{}`)
	devices := "--device must be desktop, tablet or mobile"
	path := "--path must be a path on the project's preview, like /about (no scheme or host)"
	for _, c := range []struct {
		args []string
		msg  string
	}{
		{[]string{"--device", "tv"}, devices},
		{[]string{"--device", "Mobile"}, devices},
		{[]string{"--path", "https://example.com/"}, path},
		{[]string{"--path", "//example.com/about"}, path},
		{[]string{"--path", "about"}, path},
		{[]string{"--path", "/\\example.com"}, path},
		{[]string{"--path", "/a b"}, path},
		{[]string{"x"}, "unexpected argument 'x' found"},
		{[]string{"--nope"}, "flag provided but not defined: -nope"},
	} {
		for _, lookup := range []func(string) (string, bool){env(url), func(string) (string, bool) { return "", false }} {
			var out, errOut strings.Builder
			if code := RunWith("screenshot", c.args, lookup, &out, &errOut); code != 2 || out.Len() != 0 {
				t.Fatal(c.args, code)
			}
			line := errOut.String()
			if !strings.HasPrefix(line, "orso ctl: "+c.msg) || strings.Count(line, "\n") != 1 {
				t.Fatalf("%v: %q", c.args, line)
			}
		}
	}
	if len(seen()) != 0 {
		t.Fatal(seen())
	}
}

func TestOtherCommandsTakeNoArguments(t *testing.T) {
	url, seen := stub(t, 200, `{}`)
	var errOut strings.Builder
	if code := RunWith("preview-status", []string{"--path", "/"}, env(url), io.Discard, &errOut); code != 2 || len(seen()) != 0 {
		t.Fatal(code, seen())
	}
	if errOut.String() != "orso ctl: unexpected argument '--path' found\n" {
		t.Fatalf("%q", errOut.String())
	}
}

// The agent's preview commands send their flags to the daemon; a missing selector or text is a
// usage error (exit 2) and sends nothing.
func TestPreviewCommandsSendTheirFlagsAndRefuseMissingOnes(t *testing.T) {
	url, seen := stub(t, 200, `{"action":"click","element":"<button> Buy"}`)
	for _, c := range []struct {
		cmd  string
		args []string
	}{
		{"navigate", []string{"--path", "/blog"}},
		{"click", []string{"--selector", "#buy"}},
		{"hover", []string{"--selector=nav a"}},
		{"type", []string{"--selector", "input[name=q]", "--text", "hello world"}},
	} {
		var out strings.Builder
		if code := RunWith(c.cmd, c.args, env(url), &out, io.Discard); code != 0 {
			t.Fatal(c, code)
		}
		// The agent reads what the window did from what the command prints.
		if !strings.Contains(out.String(), `"element": "<button> Buy"`) {
			t.Fatal(c.cmd, out.String())
		}
	}
	want := []string{
		`{"path":"/blog","project":"site","token":"tok"}`,
		`{"project":"site","selector":"#buy","token":"tok"}`,
		`{"project":"site","selector":"nav a","token":"tok"}`,
		`{"project":"site","selector":"input[name=q]","text":"hello world","token":"tok"}`,
	}
	if got := seen(); !reflect.DeepEqual(got, want) {
		t.Fatal(got)
	}
	for _, c := range []struct {
		cmd  string
		args []string
	}{{"click", nil}, {"hover", nil}, {"type", []string{"--selector", "#q"}}, {"navigate", nil}} {
		if code := RunWith(c.cmd, c.args, env(url), io.Discard, io.Discard); code != 2 {
			t.Fatal(c, code)
		}
	}
	if len(seen()) != len(want) {
		t.Fatal("sent a bad command", seen())
	}
}

// `ctl` alone, `ctl help` and a mistyped name list every command, the agent's new ones included.
func TestHelpListsThePreviewCommands(t *testing.T) {
	for _, c := range []struct {
		cmd  string
		code int
	}{{"help", 0}, {"--help", 0}, {"clik", 2}} {
		var out, errs strings.Builder
		if code := RunWith(c.cmd, nil, env("http://127.0.0.1:1"), &out, &errs); code != c.code {
			t.Fatal(c, code)
		}
		text := out.String() + errs.String()
		for _, name := range []string{"navigate", "click", "hover", "type", "screenshot"} {
			if !strings.Contains(text, "  "+name+" ") {
				t.Fatal(c.cmd, name, text)
			}
		}
	}
}

// `ctl docs` only says where the help docs are: no session, nothing sent.
func TestDocsPointsAtTheWebsitesHelpWithoutASession(t *testing.T) {
	none := func(string) (string, bool) { return "", false }
	var out, errOut strings.Builder
	if code := RunWith("docs", nil, none, &out, &errOut); code != 0 || errOut.String() != "" {
		t.Fatal(code, errOut.String())
	}
	for _, want := range []string{"https://projectorso.cc/llms.txt", "https://projectorso.cc/help/<article>.md"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("lacks %s: %s", want, out.String())
		}
	}
	if code := RunWith("docs", []string{"x"}, none, io.Discard, &errOut); code != 2 {
		t.Fatal(code)
	}
}

// `ctl guide <topic>` prints a file built into the app: no session, nothing sent.
func TestGuidePrintsATopicWithoutASession(t *testing.T) {
	none := func(string) (string, bool) { return "", false }
	run := func(args ...string) (int, string, string) {
		var out, errOut strings.Builder
		code := RunWith("guide", args, none, &out, &errOut)
		return code, out.String(), errOut.String()
	}
	if code, out, errOut := run("sync"); code != 0 || !strings.HasPrefix(out, "# Getting the latest version") || errOut != "" {
		t.Fatal(code, out, errOut)
	}
	for _, args := range [][]string{{}, {"nope"}, {"index"}, {"sync", "preview"}} {
		if code, out, errOut := run(args...); code != 2 || out != "" || errOut != "orso ctl: usage: orso ctl guide preview|sync\n" {
			t.Fatal(args, code, out, errOut)
		}
	}
	if code, out, _ := run("--help"); code != 0 || !strings.Contains(out, "orso ctl guide preview|sync") {
		t.Fatal(code, out)
	}
}
