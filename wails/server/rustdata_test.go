package server

// Issue #366 (F2.3 in docs/specs/2026-12-15-remove-rust.md): data the Rust daemon wrote (e2e/fixtures/rust-written, captured from a real
// Rust run) loads in the Go daemon with every field intact.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"testing"

	"github.com/Blaise1030/orso/wails/chat"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/settings"
)

// The Rust daemon kept app prefs in ~/Library/Application Support/orso (src/config.rs
// default_runtime_dir's parent); Go must read the same folder.
func TestPrefsAreReadFromTheFolderTheRustDaemonUsed(t *testing.T) {
	if goruntime.GOOS != "darwin" {
		t.Skip("the Rust folder named in F2.3 is the macOS one")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ORSO_RUNTIME_DIR", "")
	want := filepath.Join(home, "Library/Application Support/orso")
	if got := settings.DefaultPrefsDir(); got != want {
		t.Errorf("settings.DefaultPrefsDir() = %q, want %q", got, want)
	}
	if got := platform.PrefsDir(); got != want {
		t.Errorf("platform.PrefsDir() = %q, want %q", got, want)
	}
}

func getJSON(t *testing.T, d *Daemon, target string) map[string]any {
	t.Helper()
	res := do(d, "GET", target, map[string]string{"Authorization": "Bearer " + token})
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil || res.StatusCode != 200 {
		t.Fatalf("GET %s: %d %v %v", target, res.StatusCode, err, body)
	}
	return body
}

func TestRustWrittenDataLoadsInGo(t *testing.T) {
	data := t.TempDir()
	if err := os.CopyFS(data, os.DirFS("../../e2e/fixtures/rust-written")); err != nil {
		t.Fatal(err)
	}
	// The fixture's folders lost their .git; the Rust daemon's clones had a GitHub origin, which
	// is where the repo is read from now (projects.json's repo key is ignored).
	for _, id := range []string{"site", "second-site"} {
		dir := filepath.Join(data, "projects", id)
		changesGit(t, dir, "init", "-q")
		changesGit(t, dir, "remote", "add", "origin", "https://github.com/acme/site.git")
	}
	d := newDaemon(t, func(c *Config) {
		c.Github.GitURL = "https://github.com"
		c.ProjectsDir = data + "/projects"
		// Prefs are the runtime dir's parent, as in ~/Library/Application Support/orso/runtimes.
		c.RuntimeDir = data + "/prefs/runtimes"
		// Here, not before newDaemon: it sets ORSO_RUNTIME_DIR itself before calling this.
		t.Setenv("ORSO_RUNTIME_DIR", c.RuntimeDir)
	})

	check := func(name string, got, want any) {
		t.Helper()
		g, _ := json.Marshal(got)
		w, _ := json.Marshal(want)
		var gv, wv any
		_ = json.Unmarshal(g, &gv)
		_ = json.Unmarshal(w, &wv)
		if !reflect.DeepEqual(gv, wv) {
			t.Errorf("%s = %s, want %s", name, g, w)
		}
	}

	// projects.json
	var projects []map[string]any
	for _, p := range getJSON(t, d, "/api/projects")["projects"].([]any) {
		p := p.(map[string]any)
		projects = append(projects, map[string]any{"id": p["id"], "name": p["name"], "port": p["port"],
			"autoApprove": p["autoApprove"], "repo": p["repo"]})
	}
	check("projects", projects, []map[string]any{
		{"id": "site", "name": "site", "port": 64174, "autoApprove": false, "repo": "acme/site"},
		{"id": "second-site", "name": "Second site", "port": 64177, "autoApprove": false, "repo": "acme/site"},
	})

	// github.json
	gh := getJSON(t, d, "/api/github/status")
	check("github source", gh["source"], "oauth")
	check("github user", gh["user"], map[string]any{"login": "ada", "id": 42, "name": "Ada Lovelace",
		"avatarUrl": "https://avatars.example/ada.png"})

	// sessions.json and the chat's transcript
	// The API leaves out createdAt (it only orders the list), so read the record itself too.
	check("session record", chat.ListRecords(data+"/projects/.orso", "site"), []map[string]any{
		{"id": "2289384d2ed78869", "provider": "fake", "title": "edit the notes",
			"createdAt": 1797350203022, "updatedAt": 1797350203094, "kind": "chat"}})
	sessions := getJSON(t, d, "/api/chat/site")["chats"].([]any)
	if len(sessions) != 1 {
		t.Fatalf("sessions = %v, want one", sessions)
	}
	s := sessions[0].(map[string]any)
	check("session", map[string]any{"id": s["id"], "provider": s["provider"], "title": s["title"],
		"updatedAt": s["updatedAt"], "kind": s["kind"]},
		map[string]any{"id": "2289384d2ed78869", "provider": "fake", "title": "edit the notes",
			"updatedAt": 1797350203094, "kind": "chat"})
	var texts []any
	for _, c := range getJSON(t, d, "/api/chat/site/2289384d2ed78869")["chunks"].([]any) {
		if text, ok := c.(map[string]any)["text"]; ok {
			texts = append(texts, text)
		}
	}
	check("chat history", texts, []string{"edit the notes", "Updated the notes."})

	// app-wide prefs
	status := getJSON(t, d, "/api/setup/status")
	check("setupDismissed", status["setupDismissed"], true)
	check("assistantOrder", status["assistantOrder"], []string{"fake-sync", "fake"})
	check("rail order", getJSON(t, d, "/api/setup/rail-order")["order"],
		[]string{"code", "content", "preview", "design", "settings"})
	check("keybindings", getJSON(t, d, "/api/setup/keybindings")["overrides"],
		map[string]any{"newTask": "Mod+Shift+K"})
	check("tours seen", getJSON(t, d, "/api/setup/tours")["seen"], []string{"modes"})
	check("features", getJSON(t, d, "/api/setup/features")["enabled"], []string{"plugins"})
}
