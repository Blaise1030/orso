package content

// Shared test helpers (tests/common/mod.rs, the parts content uses).

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func write(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func gitInit(t *testing.T, root string) { run(t, root, "init", "-q", "-b", "main") }

// js parses a JSON literal into ordered values.
func js(s string) any { return must(parseJSON([]byte(s))) }

// manifestCollection is one collection entry of .astro/orso-content.json.
func manifestEntry(name, base, pattern, kind string, fields any) *Obj {
	return obj("name", name, "loader", obj("base", base, "pattern", pattern), "kind", kind,
		"singleton", nil, "supportedForEditing", true, "reason", nil, "fields", fields)
}

// writeManifest writes <site>/.astro/orso-content.json with the given collections.
func writeManifest(t *testing.T, site string, collections ...*Obj) {
	list := make([]any, len(collections))
	for i, c := range collections {
		list[i] = c
	}
	write(t, filepath.Join(site, manifestFile), string(must(json.Marshal(obj("version", json.Number("1"), "collections", list)))))
}

// writeContentManifest is the fixture blog/helpDocs manifest the content HTTP tests use.
func writeContentManifest(t *testing.T, project, prefix string) {
	str := `{"type":"string","required":true}`
	blog := js(`{"type":"object","required":true,"properties":{"title":` + str + `,"description":` + str +
		`,"pubDate":{"type":"date","required":true},"coverImage":{"type":"image","required":false},` +
		`"coverAlt":{"type":"string","required":false},"tags":{"type":"array","items":` + str + `,"required":false,"default":[]},` +
		`"relatedPosts":{"type":"array","items":{"type":"reference","collection":"blog","required":true},"required":false,"default":[]}}}`)
	help := js(`{"type":"object","required":true,"properties":{"title":` + str + `,"description":` + str +
		`,"section":` + str + `,"order":{"type":"number","required":true}}}`)
	writeManifest(t, filepath.Join(project, prefix),
		manifestEntry("blog", "src/content/blog/en", "*.md", "markdown", blog),
		manifestEntry("helpDocs", "src/content/helpDocs/en", "*.md", "markdown", help))
}

// seedFixtureContent writes the sample blog/helpDocs files and commits them in a git repo.
func seedFixtureContent(t *testing.T, project, prefix string) {
	write(t, filepath.Join(project, prefix, "src/content/blog/en/welcome.md"),
		"---\ntitle: Welcome\ndescription: Fixture\npubDate: \"2026-01-01\"\n---\nBody\n")
	write(t, filepath.Join(project, prefix, "src/content/helpDocs/en/getting-started.md"),
		"---\ntitle: Getting started\ndescription: Fixture\nsection: basics\norder: 1\n---\nBody\n")
	if _, err := os.Stat(filepath.Join(project, ".git")); err != nil {
		return
	}
	if run(t, project, "status", "--porcelain") != "" {
		run(t, project, "add", "-A")
		run(t, project, "commit", "-qm", "fixture content collections")
	}
}

// eqJSON compares got with the JSON literal want, ignoring object key order like serde's ==.
func eqJSON(t *testing.T, got any, want string) {
	t.Helper()
	var a, b any
	if err := json.Unmarshal(must(json.Marshal(got)), &a); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("bad want %s: %v", want, err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("got %s\nwant %s", must(json.Marshal(got)), want)
	}
}

// wire is a value as it goes over the wire, for dig-style assertions.
func wire(v any) any { return js(string(must(json.Marshal(v)))) }

func names(cs []*Collection) []string {
	out := []string{}
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }
