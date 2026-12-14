package settings

// Go-only: the embedded schema stays a copy of the repo's, and the media helpers (mod.rs
// media_libraries, media, media_named, media_for_field) over a fake content section.
// Also the daemon-token tests from features.rs, keybindings.rs and setup_status.rs, run through
// platform.RequireAuth in front of the setup routes, as the daemon wires them.

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func TestEmbeddedSchemaMatchesTheRepo(t *testing.T) {
	b, err := os.ReadFile("../../" + SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != SchemaJSON {
		t.Fatal("wails/settings/schemas/orso.schema.json is stale; copy the repo's again")
	}
}

type mediaContent struct{}

func (mediaContent) ParseSection(raw json.RawMessage, _ FieldErrors) ContentSection {
	var doc struct {
		Media json.RawMessage `json:"media"`
	}
	_ = json.Unmarshal(raw, &doc)
	return ContentSection{ContentMerge: true, Media: doc.Media}
}

func TestMediaHelpersPickTheLibrary(t *testing.T) {
	dir := t.TempDir()
	if MediaLibraries(dir, mediaContent{}) != nil || Media(dir, mediaContent{}) != nil {
		t.Fatal("media without a settings file")
	}
	os.WriteFile(filepath.Join(dir, SettingsYAML), []byte("media:\n  - name: images\n  - name: docs\n"), 0o644)
	name := func(raw json.RawMessage) string {
		var v struct{ Name string }
		json.Unmarshal(raw, &v)
		return v.Name
	}
	if len(MediaLibraries(dir, mediaContent{})) != 2 || name(Media(dir, mediaContent{})) != "images" {
		t.Fatal(MediaLibraries(dir, mediaContent{}))
	}
	if name(MediaNamed(dir, mediaContent{}, "docs")) != "docs" || MediaNamed(dir, mediaContent{}, "nope") != nil {
		t.Fatal("media_named")
	}
	for choice, want := range map[string]string{"": "images", `"docs"`: "docs", `false`: "", `true`: "images", `"nope"`: ""} {
		var c json.RawMessage
		if choice != "" {
			c = json.RawMessage(choice)
		}
		if got := name(MediaForField(dir, mediaContent{}, c)); got != want {
			t.Fatal(choice, got, want)
		}
	}
}

func authed(e *setupEnv) http.Handler {
	return platform.RequireAuth(platform.AuthConfig{Token: "abc123"}, nil, e.mux)
}

func noToken(t *testing.T, h http.Handler, method, uri, body string) {
	r := httptest.NewRequest(method, uri, strings.NewReader(body))
	r.Host = "localhost"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatal(uri, w.Code)
	}
}

func TestFeaturesNeedTheDaemonToken(t *testing.T) {
	noToken(t, authed(newSetup(t)), "GET", "/api/setup/features", "")
}

func TestKeybindingsSavingRequiresTheTokenToo(t *testing.T) {
	e := newSetup(t)
	noToken(t, authed(e), "PUT", "/api/setup/keybindings", `{"overrides":{"newTask":"Mod+K"}}`)
	if _, err := os.Stat(e.pref("keybindings.json")); err == nil {
		t.Fatal("saved without a token")
	}
}

func TestKeybindingsRequireTheToken(t *testing.T) {
	noToken(t, authed(newSetup(t)), "GET", "/api/setup/keybindings", "")
}

func TestSetupStatusRequiresTheToken(t *testing.T) {
	noToken(t, authed(newSetup(t)), "GET", "/api/setup/status", "")
}
