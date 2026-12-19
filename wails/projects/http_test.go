package projects

// Route contracts for templates (docs/conventions/testing.md § Route contracts).

import (
	"maps"
	"net/http"
	"os"
	"testing"
)

// GET /api/templates lists Templates as JSON, in their order: Astro first, then Next.js (F1.1).
func TestTemplatesRouteListsTheTemplatesInOrder(t *testing.T) {
	status, body := app(t, t.TempDir()).call("GET", "/api/templates", nil)
	list, _ := body["templates"].([]any)
	if status != http.StatusOK || len(list) != len(Templates) {
		t.Fatalf("templates: %d %v", status, body)
	}
	for i, tpl := range Templates {
		got := list[i].(map[string]any)
		if got["id"] != tpl.ID || got["name"] != tpl.Name || got["description"] != tpl.Description || got["framework"] != tpl.Framework {
			t.Errorf("templates[%d] = %v, want %+v", i, got, tpl)
		}
	}
	astro := map[string]any{"id": "astro-starter", "name": "Astro",
		"description": "A blog-ready Astro site with Markdown posts.", "framework": "astro"}
	if first := list[0].(map[string]any); !maps.Equal(first, astro) {
		t.Errorf("first template is %v, want %v", first, astro)
	}
	next := map[string]any{"id": "nextjs-starter", "name": "Next.js",
		"description": "A minimal Next.js site with Markdown posts.", "framework": "next"}
	if len(list) < 2 || !maps.Equal(list[1].(map[string]any), next) {
		t.Errorf("templates = %v, want %v second", list, next)
	}
}

// F4.4: a template id not in the list is 400 and creates nothing.
func TestCreateWithAnUnknownTemplateIs400AndCreatesNothing(t *testing.T) {
	tmp := t.TempDir()
	a := app(t, tmp)
	status, body := a.call("POST", "/api/projects", map[string]any{"name": "Site", "template": "nope"})
	if status != http.StatusBadRequest || errCode(body) != "BADREQ" {
		t.Fatalf("create: %d %v", status, body)
	}
	if list := a.list(t); len(list) != 0 {
		t.Fatalf("registered %v", list)
	}
	entries, _ := os.ReadDir(tmp)
	for _, e := range entries {
		if e.Name() != StateDir {
			t.Errorf("left %s in the projects dir", e.Name())
		}
	}
}

// A listed template id creates the project from that template.
func TestCreateWithAListedTemplateIs201(t *testing.T) {
	a := app(t, t.TempDir())
	status, body := a.call("POST", "/api/projects", map[string]any{"name": "Site", "template": "astro-starter"})
	if status != http.StatusCreated || body["id"] != "site" {
		t.Fatalf("create: %d %v", status, body)
	}
}
