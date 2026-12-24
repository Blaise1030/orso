package settings

// Port of tests/settings/features.rs, keybindings.rs, setup_status.rs and the clean_order
// tests in src/settings/http/setup.rs. The daemon-token tests are not here: auth is the
// daemon's middleware, not this package's (wails/platform/auth_test.go).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

type setupEnv struct {
	t     *testing.T
	setup *Setup
	mux   *http.ServeMux
}

func newSetup(t *testing.T) *setupEnv {
	e := &setupEnv{t: t, setup: &Setup{PrefsDir: t.TempDir(), ProjectsDir: t.TempDir()}, mux: http.NewServeMux()}
	e.setup.Register(e.mux)
	return e
}

func (e *setupEnv) pref(name string) string { return filepath.Join(e.setup.PrefsDir, name) }

func (e *setupEnv) raw(method, uri string, body []byte) (int, any) {
	r := httptest.NewRequest(method, uri, bytes.NewReader(body))
	w := httptest.NewRecorder()
	e.mux.ServeHTTP(w, r)
	var v any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func (e *setupEnv) put(uri string, body any) (int, any) {
	b, _ := json.Marshal(body)
	return e.raw("PUT", uri, b)
}

func code(v any) any { m, _ := v.(obj); return errOf(m)["code"] }

// features.rs

func TestNothingIsTurnedOnUntilSaved(t *testing.T) {
	e := newSetup(t)
	if s, v := e.raw("GET", "/api/setup/features", nil); s != 200 || !same(v, obj{"enabled": []string{}}) {
		t.Fatal(s, v)
	}
}

func TestTurnedOnFeaturesReadBackWithoutRepeats(t *testing.T) {
	e := newSetup(t)
	if s, v := e.put("/api/setup/features", obj{"enabled": []string{"plugins", "plugins"}}); s != 200 || !same(v, obj{"enabled": []string{"plugins"}}) {
		t.Fatal(s, v)
	}
	if s, v := e.raw("GET", "/api/setup/features", nil); s != 200 || !same(v, obj{"enabled": []string{"plugins"}}) {
		t.Fatal(s, v)
	}
}

func TestAnEmptyListTurnsEverythingOffAgain(t *testing.T) {
	e := newSetup(t)
	e.put("/api/setup/features", obj{"enabled": []string{"plugins"}})
	if s, v := e.put("/api/setup/features", obj{"enabled": []string{}}); s != 200 {
		t.Fatal(s, v)
	}
	if _, v := e.raw("GET", "/api/setup/features", nil); !same(v, obj{"enabled": []string{}}) {
		t.Fatal(v)
	}
}

func TestAListThatIsNotShortFeatureIdsIsRefusedAndTheFileKept(t *testing.T) {
	e := newSetup(t)
	e.put("/api/setup/features", obj{"enabled": []string{"plugins"}})
	before := read(e.pref("features.json"))
	ids := func(n int, format string) []string {
		out := make([]string, n)
		for i := range out {
			out[i] = fmt.Sprintf(format, i)
		}
		return out
	}
	bad := []any{
		obj{"enabled": "plugins"},
		obj{"enabled": nil},
		obj{"enabled": []int{7}},
		obj{"enabled": []string{""}},
		obj{"enabled": []string{strings.Repeat("x", 65)}},
		obj{"enabled": ids(65, "f%d")},
		// 64 valid ids of 64 characters: only the body, over 4 KB, is too big.
		obj{"enabled": ids(64, "%064d")},
		obj{"plugins": true},
		[]any{},
	}
	for _, body := range bad {
		if s, v := e.put("/api/setup/features", body); s != 400 || code(v) != "BADREQ" {
			t.Fatal(body, s, v)
		}
	}
	if read(e.pref("features.json")) != before {
		t.Fatal("file changed")
	}
}

func TestAnUnreadableFileReadsAsNothingTurnedOn(t *testing.T) {
	e := newSetup(t)
	os.WriteFile(e.pref("features.json"), []byte("{not json"), 0o644)
	if s, v := e.raw("GET", "/api/setup/features", nil); s != 200 || !same(v, obj{"enabled": []string{}}) {
		t.Fatal(s, v)
	}
}

// keybindings.rs

func TestReadsNullUntilOverridesAreSaved(t *testing.T) {
	e := newSetup(t)
	if s, v := e.raw("GET", "/api/setup/keybindings", nil); s != 200 || !same(v, obj{"overrides": nil}) {
		t.Fatal(s, v)
	}
}

func TestSavedOverridesReadBackWithNullAsNoKey(t *testing.T) {
	e := newSetup(t)
	overrides := obj{"newTask": "Mod+Shift+K", "chat": nil}
	if s, v := e.put("/api/setup/keybindings", obj{"overrides": overrides}); s != 200 || !same(v, obj{"overrides": overrides}) {
		t.Fatal(s, v)
	}
	if s, v := e.raw("GET", "/api/setup/keybindings", nil); s != 200 || !same(v, obj{"overrides": overrides}) {
		t.Fatal(s, v)
	}
}

func TestAnEmptyMapIsSavedSoResetAllSurvivesARelaunch(t *testing.T) {
	e := newSetup(t)
	e.put("/api/setup/keybindings", obj{"overrides": obj{"newTask": "Mod+Shift+K"}})
	if s, v := e.put("/api/setup/keybindings", obj{"overrides": obj{}}); s != 200 {
		t.Fatal(s, v)
	}
	if _, v := e.raw("GET", "/api/setup/keybindings", nil); !same(v, obj{"overrides": obj{}}) {
		t.Fatal(v)
	}
}

func TestOverridesThatAreNotAMapOfKeyStringsOrNullAreRefusedAndTheFileKept(t *testing.T) {
	e := newSetup(t)
	e.put("/api/setup/keybindings", obj{"overrides": obj{"newTask": "Mod+Shift+K"}})
	before := read(e.pref("keybindings.json"))
	bad := []any{
		obj{"overrides": []string{"Mod+K"}},
		obj{"overrides": "Mod+K"},
		obj{"overrides": nil},
		obj{"overrides": obj{"newTask": 7}},
		obj{"overrides": obj{"newTask": true}},
		obj{"overrides": obj{"newTask": []string{"Mod+K"}}},
		obj{"overrides": obj{"newTask": obj{"key": "Mod+K"}}},
		obj{"newTask": "Mod+K"},
		[]any{},
	}
	for _, body := range bad {
		if s, v := e.put("/api/setup/keybindings", body); s != 400 || code(v) != "BADREQ" {
			t.Fatal(body, s, v)
		}
	}
	if s, _ := e.raw("PUT", "/api/setup/keybindings", []byte("{not json")); s != 400 {
		t.Fatal(s)
	}
	if read(e.pref("keybindings.json")) != before {
		t.Fatal("file changed")
	}
}

func TestMoreThan100EntriesAreRefusedAnd100AreKept(t *testing.T) {
	e := newSetup(t)
	keys := func(n int) obj {
		m := obj{}
		for i := 0; i < n; i++ {
			m[fmt.Sprintf("a%d", i)] = "Mod+K"
		}
		return m
	}
	if s, v := e.put("/api/setup/keybindings", obj{"overrides": keys(101)}); s != 400 || code(v) != "BADREQ" || exists(e.pref("keybindings.json")) {
		t.Fatal(s, v)
	}
	if s, v := e.put("/api/setup/keybindings", obj{"overrides": keys(100)}); s != 200 {
		t.Fatal(s, v)
	}
	if _, v := e.raw("GET", "/api/setup/keybindings", nil); len(v.(obj)["overrides"].(obj)) != 100 {
		t.Fatal(v)
	}
}

func TestABodyOver8KBIsRefusedAndTheFileKept(t *testing.T) {
	e := newSetup(t)
	e.put("/api/setup/keybindings", obj{"overrides": obj{"newTask": "Mod+Shift+K"}})
	before := read(e.pref("keybindings.json"))
	// One entry, so only the size can be wrong.
	if s, v := e.put("/api/setup/keybindings", obj{"overrides": obj{"newTask": strings.Repeat("K", 8*1024)}}); s != 400 || code(v) != "BADREQ" {
		t.Fatal(s, v)
	}
	if read(e.pref("keybindings.json")) != before {
		t.Fatal("file changed")
	}
}

func TestABodyJustUnder8KBIsSaved(t *testing.T) {
	e := newSetup(t)
	long := strings.Repeat("K", 1950)
	overrides := obj{"a": long, "b": long, "c": long, "d": long}
	b, _ := json.Marshal(obj{"overrides": overrides})
	if len(b) < 7000 || len(b) >= 8*1024 {
		t.Fatal(len(b))
	}
	if s, v := e.put("/api/setup/keybindings", obj{"overrides": overrides}); s != 200 {
		t.Fatal(s, v)
	}
	if _, v := e.raw("GET", "/api/setup/keybindings", nil); !same(v, obj{"overrides": overrides}) {
		t.Fatal(v)
	}
}

func TestAFileThatIsNotAMapReadsAsNoOverrides(t *testing.T) {
	e := newSetup(t)
	os.WriteFile(e.pref("keybindings.json"), []byte(`["Mod+K"]`), 0o644)
	if s, v := e.raw("GET", "/api/setup/keybindings", nil); s != 200 || !same(v, obj{"overrides": nil}) {
		t.Fatal(s, v)
	}
}

// setup_status.rs, over a real wails/assistant with an empty runtime store.

type fakeGitHub bool

func (g fakeGitHub) SignedIn() bool { return bool(g) }

func fakeExe(t *testing.T, dir, name string) {
	if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// status is the daemon with no managed runtimes, so everything is looked up on bin (as on
// Linux): its own runtime folder, and a lock that pins nothing. With managed git (macOS), `git`
// means "managed git is installed" instead; wails/server's managed-git tests cover that.
func (e *setupEnv) status(bin string) obj {
	e.setup.SearchPath = &bin
	if e.setup.Agents == nil {
		lock := filepath.Join(e.t.TempDir(), "agent-runtime.lock.json")
		if err := os.WriteFile(lock, []byte(`{"schemaVersion":1,"runtimes":{}}`), 0o644); err != nil {
			e.t.Fatal(err)
		}
		e.withAgents(filepath.Join(e.t.TempDir(), "runtimes"), lock)
	}
	s, v := e.raw("GET", "/api/setup/status", nil)
	if s != 200 {
		e.t.Fatal(s, v)
	}
	return v.(obj)
}

func TestReportsGitAndGhFoundAndNoAgentsOnSearchPath(t *testing.T) {
	e := newSetup(t)
	bin := t.TempDir()
	fakeExe(t, bin, "git")
	fakeExe(t, bin, "gh")
	body := e.status(bin)
	if body["git"] != true || body["gh"] != true || body["githubSignedIn"] != false || body["projectsDir"] != e.setup.ProjectsDir {
		t.Fatal(body)
	}
	var ids []string
	for _, p := range body["providers"].([]any) {
		p := p.(obj)
		ids = append(ids, p["id"].(string))
		if p["available"] != false || p["name"] == "" {
			t.Fatal(p)
		}
	}
	if !reflect.DeepEqual(ids, []string{"cursor", "claude", "codex", "opencode"}) {
		t.Fatal(ids)
	}
}

func TestReportsEverythingMissingOnAnEmptySearchPath(t *testing.T) {
	e := newSetup(t)
	body := e.status(t.TempDir())
	if body["git"] != false || body["gh"] != false {
		t.Fatal(body)
	}
	for _, p := range body["providers"].([]any) {
		if p.(obj)["available"] != false {
			t.Fatal(p)
		}
	}
}

func TestAnAgentOnTheSearchPathIsAvailable(t *testing.T) {
	e := newSetup(t)
	bin := t.TempDir()
	fakeExe(t, bin, "claude")
	// Not executable: not a usable CLI.
	os.WriteFile(filepath.Join(bin, "codex"), nil, 0o644)
	var got []string
	for _, p := range e.status(bin)["providers"].([]any) {
		p := p.(obj)
		got = append(got, fmt.Sprint(p["id"], "=", p["available"]))
	}
	if !reflect.DeepEqual(got, []string{"cursor=false", "claude=true", "codex=false", "opencode=false"}) {
		t.Fatal(got)
	}
}

func TestASavedGitHubSessionCountsAsSignedIn(t *testing.T) {
	e := newSetup(t)
	e.setup.GitHub = fakeGitHub(true)
	if body := e.status(t.TempDir()); body["githubSignedIn"] != true {
		t.Fatal(body)
	}
}

// Go-only: dismissal and the assistant order show up in the status.
func TestStatusReportsDismissalAndAssistantOrder(t *testing.T) {
	e := newSetup(t)
	if body := e.status(t.TempDir()); body["setupDismissed"] != false || body["assistantOrder"] != nil {
		t.Fatal(body)
	}
	if s, v := e.raw("POST", "/api/setup/dismiss", nil); s != 200 || !same(v, obj{"dismissed": true}) {
		t.Fatal(s, v)
	}
	if s, v := e.put("/api/setup/assistant-order", obj{"order": []string{"claude", "opencode", "claude"}}); s != 200 || !same(v, obj{"order": []string{"claude", "opencode"}}) {
		t.Fatal(s, v)
	}
	if body := e.status(t.TempDir()); body["setupDismissed"] != true || !same(body["assistantOrder"], []string{"claude", "opencode"}) {
		t.Fatal(body)
	}
}

// Go-only: tours and the rail order round-trip.
func TestToursAndRailOrderRoundTrip(t *testing.T) {
	e := newSetup(t)
	if _, v := e.raw("GET", "/api/setup/tours", nil); !same(v, obj{"seen": []string{}}) {
		t.Fatal(v)
	}
	e.raw("POST", "/api/setup/tours", []byte(`{"tour":"modes"}`))
	if s, v := e.raw("POST", "/api/setup/tours", []byte(`{"tour":"modes"}`)); s != 200 || !same(v, obj{"seen": []string{"modes"}}) {
		t.Fatal(s, v)
	}
	// Asked for again: it leaves the list, and stays off it.
	if s, v := e.raw("POST", "/api/setup/tours", []byte(`{"tour":"modes","seen":false}`)); s != 200 || !same(v, obj{"seen": []string{}}) {
		t.Fatal(s, v)
	}
	if _, v := e.raw("GET", "/api/setup/tours", nil); !same(v, obj{"seen": []string{}}) {
		t.Fatal(v)
	}
	if s, _ := e.raw("POST", "/api/setup/tours", []byte(`{"tour":"modes","seen":"no"}`)); s != 400 {
		t.Fatal(s)
	}
	if _, v := e.raw("GET", "/api/setup/rail-order", nil); !same(v, obj{"order": nil}) {
		t.Fatal(v)
	}
	e.put("/api/setup/rail-order", obj{"order": []string{"history", "preview"}})
	if _, v := e.raw("GET", "/api/setup/rail-order", nil); !same(v, obj{"order": []string{"history", "preview"}}) {
		t.Fatal(v)
	}
}

// setup.rs unit tests

func TestCleanOrderDropsRepeatsAndKeepsOrder(t *testing.T) {
	got, err := cleanOrder([]string{"claude", "opencode", "claude", "codex"})
	if err != nil || !reflect.DeepEqual(got, []string{"claude", "opencode", "codex"}) {
		t.Fatal(got, err)
	}
}

func TestCleanOrderRefusesBadIds(t *testing.T) {
	many := make([]string, 65)
	for i := range many {
		many[i] = "a"
	}
	for _, bad := range [][]string{{""}, {strings.Repeat("x", 65)}, many} {
		if _, err := cleanOrder(bad); err == nil {
			t.Fatal(bad)
		}
	}
}
