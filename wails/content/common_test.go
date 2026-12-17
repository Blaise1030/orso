package content

// Shared test helpers (tests/common/mod.rs, the parts content uses).

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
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

// writeFixtureContent is the fixture blog/helpDocs content, as orso.yml (JSON is YAML) in the
// project root; with a prefix the site lives in that subfolder.
func writeFixtureContent(t *testing.T, project, prefix string) {
	root := ""
	if prefix != "" {
		root = `"root":"` + strings.TrimSuffix(prefix, "/") + `",`
	}
	write(t, filepath.Join(project, "orso.yml"), `{`+root+`"content":[
	{"name":"blog","path":"src/content/blog/en","pattern":"*.md","kind":"markdown","fields":[
	  {"name":"title","type":"string"},{"name":"description","type":"string"},{"name":"pubDate","type":"date"},
	  {"name":"coverImage","type":"image","required":false},{"name":"coverAlt","type":"string","required":false},
	  {"name":"tags","type":"array","required":false,"default":[],"items":{"type":"string"}},
	  {"name":"relatedPosts","type":"array","required":false,"default":[],"items":{"type":"reference","collection":"blog"}}]},
	{"name":"helpDocs","path":"src/content/helpDocs/en","pattern":"*.md","kind":"markdown","fields":[
	  {"name":"title","type":"string"},{"name":"description","type":"string"},{"name":"section","type":"string"},{"name":"order","type":"number"}]}]}`)
}

// seedFixtureContent writes the sample blog/helpDocs files and commits them in a git repo.
func seedFixtureContent(t *testing.T, project, prefix string) {
	write(t, filepath.Join(project, prefix, "src/content/blog/en/welcome.md"),
		"---\ntitle: \"Welcome\"\ndescription: \"Fixture\"\npubDate: \"2026-01-01\"\n---\nBody\n")
	write(t, filepath.Join(project, prefix, "src/content/helpDocs/en/getting-started.md"),
		"---\ntitle: \"Getting started\"\ndescription: \"Fixture\"\nsection: \"basics\"\norder: 1\n---\nBody\n")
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

func apiErr(t *testing.T, err error) *platform.Error {
	t.Helper()
	var e *platform.Error
	if !errors.As(err, &e) {
		t.Fatalf("not an API error: %v", err)
	}
	return e
}
