package server

// Ports of the daemon-level cases of tests/ctl.rs, tests/chat/chat.rs, tests/preview/preview.rs,
// tests/projects/projects.rs, tests/content/content_endpoint.rs and
// tests/preview/devserver_token.rs, run against the real composition.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Blaise1030/orso/wails/changes"
	"github.com/Blaise1030/orso/wails/content"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/preview"
	"github.com/Blaise1030/orso/wails/projects"
	"github.com/Blaise1030/orso/wails/static"
)

// ctlDaemon is a daemon with one scaffolded project, "Site" (scaffolded() in tests/ctl.rs).
func ctlDaemon(t *testing.T, mutate func(*Config)) (*Daemon, string) {
	t.Helper()
	d := newDaemon(t, mutate)
	info, err := d.registry.Create("Site")
	if err != nil {
		t.Fatal(err)
	}
	return d, info.ID
}

// ctlNoAuth is tests/ctl.rs config(): no daemon token.
func ctlNoAuth(c *Config) { c.NoAuth, c.Token = true, "" }

// ctlPost sends a JSON body through the full handler (Host check, auth, router).
func ctlPost(d *Daemon, path string, body any) (int, map[string]any) {
	req := httptest.NewRequest("POST", path, bytes.NewReader(ctlMust(json.Marshal(body))))
	req.Host = "localhost"
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	d.Handler.ServeHTTP(w, req)
	var v map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &v)
	return w.Code, v
}

func ctlMust[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

// ctlLiveHookToken starts the fake ACP chat in the project and returns its agent's hook token.
func ctlLiveHookToken(t *testing.T, d *Daemon, project string) string {
	t.Helper()
	p, _ := d.registry.Get(project)
	argv := []string{"python3", ctlMust(filepath.Abs("../chat/testdata/fake_agent.py"))}
	if err := d.chats.Start(project, "ctl-chat", p.Dir, argv, nil); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if tok, ok := d.chats.HookToken(project, "ctl-chat"); ok {
			return tok
		}
		if time.Now().After(deadline) {
			t.Fatal("the fake chat never finished its handshake")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Port of tests/ctl.rs::every_ctl_route_refuses_without_a_live_chat.
func TestEveryCtlRouteRefusesWithoutALiveChat(t *testing.T) {
	d, id := ctlDaemon(t, ctlNoAuth)
	for _, route := range []string{"preview-status", "restart-preview", "change-status",
		"refresh-preview", "refresh-content", "screenshot"} {
		s, body := ctlPost(d, "/api/ctl/"+route, map[string]string{"project": id, "token": "forged"})
		if s != http.StatusForbidden {
			t.Errorf("%s: %d %v", route, s, body)
		}
		if _, ok := body["devserver"]; ok {
			t.Errorf("%s leaked: %v", route, body)
		}
		if _, ok := body["active"]; ok {
			t.Errorf("%s leaked: %v", route, body)
		}
	}
}

// Port of tests/ctl.rs::ctl_skips_daemon_token_auth_but_still_needs_the_hook_token.
func TestCtlSkipsDaemonTokenAuthButStillNeedsTheHookToken(t *testing.T) {
	d, id := ctlDaemon(t, func(c *Config) { c.NoAuth, c.Token = false, "daemon-secret" })
	if s, body := ctlPost(d, "/api/ctl/preview-status", map[string]string{"project": id, "token": "forged"}); s != http.StatusForbidden {
		t.Fatal(s, body)
	}
	if s, body := ctlPost(d, "/api/ctl/other", map[string]string{"project": id, "token": "forged"}); s != http.StatusUnauthorized {
		t.Fatal(s, body)
	}
}

// Port of tests/ctl.rs::change_status_on_main_has_no_active_change.
func TestChangeStatusOnMainHasNoActiveChange(t *testing.T) {
	d, id := ctlDaemon(t, ctlNoAuth)
	v := ctlChangeStatus(t, d, id)
	if v["active"] != nil || v["dirty"] != false || !reflect.DeepEqual(v["changedPaths"], []any{}) {
		t.Fatal(v)
	}
}

// Port of tests/ctl.rs::change_status_reports_active_change_and_unsaved_edits.
func TestChangeStatusReportsActiveChangeAndUnsavedEdits(t *testing.T) {
	d, id := ctlDaemon(t, ctlNoAuth)
	p, _ := d.registry.Get(id)
	if _, err := changes.Create(p.Dir, "Launch week"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(p.Dir, "launch.md"), []byte("hi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v := ctlChangeStatus(t, d, id)
	active, _ := v["active"].(map[string]any)
	if active["title"] != "Launch week" || v["dirty"] != true || !reflect.DeepEqual(v["changedPaths"], []any{"launch.md"}) {
		t.Fatal(v)
	}
}

// ctlChangeStatus is change_status_value as the wire shows it.
func ctlChangeStatus(t *testing.T, d *Daemon, id string) map[string]any {
	t.Helper()
	v, err := changeStatus(d.registry.Platform(), id)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(ctlMust(json.Marshal(v)), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// Port of tests/ctl.rs::refresh_routes_emit_ui_events_when_authorized.
func TestRefreshRoutesEmitUIEventsWhenAuthorized(t *testing.T) {
	d, id := ctlDaemon(t, ctlNoAuth)
	tok := ctlLiveHookToken(t, d, id)
	events, cancel := d.events.Subscribe()
	defer cancel()
	for _, c := range [][2]string{{"refresh-preview", "preview.reload"}, {"refresh-content", "content.refresh"}} {
		s, body := ctlPost(d, "/api/ctl/"+c[0], map[string]string{"project": id, "token": tok})
		if s != http.StatusOK || !reflect.DeepEqual(body, map[string]any{"ok": true}) {
			t.Fatal(c[0], s, body)
		}
		ev := ctlNextEvent(t, events, c[1])
		if ev["projectId"] != id {
			t.Fatal(c[0], ev)
		}
	}
}

func ctlNextEvent(t *testing.T, events <-chan string, kind string) map[string]any {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case text := <-events:
			var v map[string]any
			_ = json.Unmarshal([]byte(text), &v)
			if v["type"] == kind {
				return v
			}
		case <-deadline:
			t.Fatalf("no %s event", kind)
		}
	}
}

// Port of tests/preview/preview.rs::the_app_learns_the_origin_from_the_api.
func TestTheDaemonHandsThePreviewOriginOnlyToAnAuthenticatedApp(t *testing.T) {
	d, id := ctlDaemon(t, nil)
	if res := do(d, "GET", "/api/projects/"+id+"/preview", nil); res.StatusCode != http.StatusUnauthorized {
		t.Fatal("only an authenticated app gets the token:", res.StatusCode)
	}
	auth := map[string]string{"Authorization": "Bearer " + token}
	res := do(d, "GET", "/api/projects/"+id+"/preview", auth)
	var got map[string]any
	_ = json.NewDecoder(res.Body).Decode(&got)
	access, err := d.origins.Ensure(id)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"port": float64(access.Port), "token": *access.Token}
	if res.StatusCode != http.StatusOK || !reflect.DeepEqual(got, want) {
		t.Fatal(res.StatusCode, got, want)
	}
	if res := do(d, "GET", "/api/projects/nope/preview", auth); res.StatusCode != http.StatusNotFound {
		t.Fatal(res.StatusCode)
	}
}

// Port of tests/chat/chat.rs::terminal_routes_are_gone.
func TestTheDaemonServesNoTerminalRoutes(t *testing.T) {
	d, id := ctlDaemon(t, nil)
	auth := map[string]string{"Authorization": "Bearer " + token}
	for _, p := range []string{"/api/terminal/providers", "/api/terminal/providers/cursor/models", "/api/terminal",
		"/api/terminal/turn-end", "/api/terminal/" + id, "/api/terminal/" + id + "/sessions"} {
		if res := do(d, "GET", p, auth); res.StatusCode != http.StatusNotFound {
			t.Error(p, res.StatusCode)
		}
	}
}

// Port of tests/projects/projects.rs::failed_quarantine_blocks_writes_and_keeps_corrupt_file
// (the daemon half; the 500 on create is projects.TestFailedQuarantineBlocksWritesAndKeepsCorruptFile).
func TestTheDaemonRefusesToStartWhenTheCorruptRegistryCannotBeMovedAside(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores the read-only folder this test relies on")
	}
	tmp := t.TempDir()
	state := filepath.Join(tmp, "projects", ".orso")
	if err := os.MkdirAll(state, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(state, "projects.json"), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(state, 0o500); err != nil { // readable, but no rename/create inside
		t.Fatal(err)
	}
	d, err := New(Config{ProjectsDir: filepath.Join(tmp, "projects"), NoAuth: true, AgentsConfig: tmp + "/agents.json",
		RuntimeDir: tmp + "/runtime", HookExe: "orso", NoDevServers: true})
	_ = os.Chmod(state, 0o700)
	if d != nil {
		d.Close()
	}
	if err == nil || !strings.Contains(err.Error(), "could not be moved aside") {
		t.Fatal("the daemon started against an unreadable registry:", err)
	}
	if b, _ := os.ReadFile(filepath.Join(state, "projects.json")); string(b) != "{not json" {
		t.Fatalf("corrupt file changed: %q", b)
	}
}

// Port of tests/projects/projects.rs::branch_protection_doc_ships_with_the_daemon.
func TestBranchProtectionDocShipsWithTheDaemon(t *testing.T) {
	d := newDaemon(t, nil)
	res := do(d, "GET", "/api/docs/branch-protection", map[string]string{"Authorization": "Bearer " + token})
	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || res.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatal(res.StatusCode, res.Header.Get("Content-Type"))
	}
	if !strings.HasPrefix(string(body), "# Protect `main` so merges need review") {
		t.Fatal(string(body))
	}
}

// --- content endpoint (state.rs content_endpoint) ----------------------------------------------

// ctlEndpoints is the daemon's registry, dev servers and content-endpoint adapter, wired as New
// wires them but with a stand-in dev server (AppState::with_options(.., custom)).
func ctlEndpoints(t *testing.T, launch func(preview.LaunchSpec) *exec.Cmd) (*projects.Registry, *preview.DevServers, contentEndpoints) {
	t.Helper()
	tmp := t.TempDir()
	site := siteSettings{contentParser{}}
	reg := projects.Open(tmp, projects.Options{Settings: site, Assets: projects.Assets{Template: static.Template,
		Integration: static.Integration, Skills: static.Skills, Schema: static.Schema}})
	if e := reg.InitError(); e != "" {
		t.Fatal(e)
	}
	pcfg := preview.Config{NoAuth: true, StateDir: filepath.Join(tmp, projects.StateDir)}
	origins := preview.NewOrigins(pcfg, previewRegistry{reg})
	devs := preview.NewDevServers(previewRegistry{reg}, &platform.EventBus{}, previewSettings{site},
		preview.CustomOptions(launch), origins)
	t.Cleanup(origins.Shutdown)
	t.Cleanup(devs.Shutdown)
	return reg, devs, contentEndpoints{reg, devs}
}

func ctlWaitReady(t *testing.T, reg *projects.Registry, id string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		p, _ := reg.Get(id)
		if p.Devserver == projects.Ready {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("dev server for %s never ready (%s)", id, p.Devserver)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// Port of tests/preview/devserver_token.rs::each_start_injects_a_fresh_token_and_resolves_the_endpoint.
func TestEachStartInjectsAFreshTokenAndResolvesTheEndpoint(t *testing.T) {
	reg, devs, eps := ctlEndpoints(t, func(spec preview.LaunchSpec) *exec.Cmd {
		return exec.Command("sh", "-c", "printf %s \"$ORSO_CONTENT_TOKEN\" > token.txt\n"+
			"echo \"  Local http://127.0.0.1:"+strconv.Itoa(spec.Port)+"/\"\nexec sleep 300")
	})
	info := ctlMust(reg.Create("Site"))
	id := info.ID
	p, _ := reg.Get(id)
	if err := devs.Start(id); err != nil { // create starts supervision; with no settings file it waits for setup
		t.Fatal(err)
	}
	// The starter has no settings file; without one the preview waits for setup instead of starting.
	if err := os.WriteFile(filepath.Join(p.Dir, "orso.yml"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if ep, err := eps.ContentEndpoint(id); ep != nil || err != nil {
		t.Fatal("an endpoint before the dev server started:", ep, err)
	}
	if _, err := eps.ContentEndpoint("missing"); err == nil {
		t.Fatal("no error for an unknown project")
	}

	readToken := func() string { return string(ctlMust(os.ReadFile(filepath.Join(p.Dir, "token.txt")))) }
	isHex64 := func(s string) bool {
		if len(s) != 64 {
			return false
		}
		for _, c := range s {
			if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
				return false
			}
		}
		return true
	}
	if err := devs.Start(id); err != nil {
		t.Fatal(err)
	}
	ctlWaitReady(t, reg, id)
	tok := readToken()
	if !isHex64(tok) {
		t.Fatalf("%q", tok)
	}
	ep, err := eps.ContentEndpoint(id)
	p, _ = reg.Get(id)
	if err != nil || ep == nil || ep.URL != fmt.Sprintf("http://127.0.0.1:%d/__orso", p.Port) || ep.Token != tok {
		t.Fatal(ep, err, p.Port)
	}
	if got, ok := devs.ContentToken(id); !ok || got != tok {
		t.Fatal(got, ok)
	}

	devs.Stop(id)
	if ep, err := eps.ContentEndpoint(id); ep != nil || err != nil {
		t.Fatal("an endpoint after stop:", ep, err)
	}
	if got, ok := devs.ContentToken(id); ok {
		t.Fatal("a token after stop:", got)
	}

	ctlMust(0, os.Remove(filepath.Join(p.Dir, "token.txt")))
	if err := devs.Start(id); err != nil {
		t.Fatal(err)
	}
	ctlWaitReady(t, reg, id)
	again := readToken()
	if !isHex64(again) || again == tok {
		t.Fatal("each start generates a new token:", again, tok)
	}
	if ep, err := eps.ContentEndpoint(id); err != nil || ep == nil || ep.Token != again {
		t.Fatal(ep, err)
	}

	devs.Shutdown()
	if got, ok := devs.ContentToken(id); ok {
		t.Fatal("a token after shutdown:", got)
	}
}

const ctlSource = "---\ntitle: Old\ndescription: Desc\npubDate: 2024-01-02\n---\n\nOriginal body.\n"

// ctlPatch is the integration's patch request (content.integrationPatch) to ep.
func ctlPatch(t *testing.T, ep *content.Endpoint, fields map[string]any) (int, map[string]any) {
	t.Helper()
	body := ctlMust(json.Marshal(map[string]any{"op": "patch", "collection": "blog", "source": ctlSource,
		"fields": fields, "unset": []any{}}))
	req := ctlMust(http.NewRequest("POST", ep.URL, bytes.NewReader(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-orso-content-token", ep.Token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var v map[string]any
	_ = json.NewDecoder(res.Body).Decode(&v)
	return res.StatusCode, v
}

// Port of tests/content/content_endpoint.rs::fake_dev_server_patches_through_the_integration_endpoint.
func TestFakeDevServerPatchesThroughTheIntegrationEndpoint(t *testing.T) {
	script := ctlMust(filepath.Abs("../../packages/astro/test/fixtures/fake-devserver.mjs"))
	if _, err := os.Stat(filepath.Join(filepath.Dir(script), "../../node_modules/astro")); err != nil {
		t.Skip("packages/astro dependencies are not installed")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed")
	}
	reg, devs, eps := ctlEndpoints(t, func(spec preview.LaunchSpec) *exec.Cmd {
		return exec.Command(node, script, strconv.Itoa(spec.Port))
	})
	id := ctlMust(reg.Create("Site")).ID
	p, _ := reg.Get(id)
	if err := os.WriteFile(filepath.Join(p.Dir, "orso.yml"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := devs.Start(id); err != nil {
		t.Fatal(err)
	}
	ctlWaitReady(t, reg, id)
	ep, err := eps.ContentEndpoint(id)
	if err != nil || ep == nil {
		t.Fatal(ep, err)
	}

	s, v := ctlPatch(t, ep, map[string]any{"title": "New"})
	src, _ := v["source"].(string)
	if s != http.StatusOK || !strings.Contains(src, "title: New") || strings.Contains(src, "title: Old") ||
		!strings.Contains(src, "\nOriginal body.\n") {
		t.Fatal(s, v)
	}

	s, v = ctlPatch(t, ep, map[string]any{"pubDate": "2024-02-30"})
	issues, _ := v["issues"].([]any)
	if s != http.StatusUnprocessableEntity || v["error"] != "invalid_schema" || len(issues) == 0 ||
		!reflect.DeepEqual(issues[0].(map[string]any)["path"], []any{"pubDate"}) {
		t.Fatal(s, v)
	}

	devs.Stop(id)
	if ep, err := eps.ContentEndpoint(id); ep != nil || err != nil {
		t.Fatal("an endpoint after the preview stopped:", ep, err)
	}
}
