package settings

// Port of the #[cfg(test)] tests in src/settings/mod.rs.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeSettings(t *testing.T, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, SettingsJSON), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeAstro(t *testing.T, dir, name string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("export default {};\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustObj(t *testing.T, raw string) Object {
	t.Helper()
	v, err := parseJSON(raw)
	o, ok := v.(Object)
	if err != nil || !ok {
		t.Fatalf("not an object: %s (%v)", raw, err)
	}
	return o
}

func load(dir string) (*ProjectSettings, FieldErrors) { return Load(dir, nil) }

func TestPRLabelsDefaultToOrso(t *testing.T) {
	dir := t.TempDir()
	if got := PRLabels(dir); !reflect.DeepEqual(got, []string{"orso"}) {
		t.Fatal(got)
	}
	for _, raw := range []string{`{"root": "."}`, `{"prLabels": "orso-review"}`, "not json"} {
		writeSettings(t, dir, raw)
		if got := PRLabels(dir); !reflect.DeepEqual(got, []string{"orso"}) {
			t.Fatal(raw, got)
		}
	}
}

func TestPRLabelsComeFromOrsoJSON(t *testing.T) {
	dir := t.TempDir()
	long := strings.Repeat("x", 51)
	writeSettings(t, dir, `{"prLabels": [" content ", "needs-review", "", 3, "`+long+`", "content"]}`)
	if got := PRLabels(dir); !reflect.DeepEqual(got, []string{"content", "needs-review"}) {
		t.Fatal(got)
	}
}

func TestEmptyPRLabelsTurnLabellingOff(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{"prLabels": []}`)
	if got := PRLabels(dir); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestMergeMethodDefaultsToSquash(t *testing.T) {
	dir := t.TempDir()
	if GetMergeMethod(dir) != Squash || Defaults().MergeMethod != Squash {
		t.Fatal("default")
	}
	for _, raw := range []string{`{"root": "."}`, `{"mergeMethod": ""}`, `{"mergeMethod": "rebase"}`, `{"mergeMethod": 1}`, "not json"} {
		writeSettings(t, dir, raw)
		if GetMergeMethod(dir) != Squash {
			t.Fatal(raw)
		}
	}
}

func TestMergeMethodComesFromOrsoJSON(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{"mergeMethod": "merge"}`)
	if GetMergeMethod(dir) != Merge {
		t.Fatal("merge")
	}
	writeSettings(t, dir, `{"mergeMethod": "squash"}`)
	if GetMergeMethod(dir) != Squash {
		t.Fatal("squash")
	}
}

func TestPublishErrorsPointAtBadPublishingFields(t *testing.T) {
	errs := func(raw string) FieldErrors { return PublishErrors(mustObj(t, raw)) }
	for _, ok := range []string{`{}`, `{"mergeMethod": "merge", "prLabels": ["orso", "blog"]}`, `{"mergeMethod": "", "prLabels": []}`} {
		if e := errs(ok); len(e) != 0 {
			t.Fatal(ok, e)
		}
	}
	if e := errs(`{"mergeMethod": "rebase"}`)["mergeMethod"]; e != `must be "squash" or "merge"` {
		t.Fatal(e)
	}
	long := strings.Repeat("x", 51)
	for raw, key := range map[string]string{
		`{"mergeMethod": true}`:          "mergeMethod",
		`{"prLabels": "orso"}`:           "prLabels",
		`{"prLabels": ["orso", 3]}`:      "prLabels",
		`{"prLabels": ["` + long + `"]}`: "prLabels",
	} {
		if _, ok := errs(raw)[key]; !ok {
			t.Fatal(raw)
		}
	}
}

func TestABadMergeMethodDoesNotStopTheDevServer(t *testing.T) {
	dir := t.TempDir()
	writeAstro(t, dir, "astro.config.mjs")
	writeSettings(t, dir, `{"mergeMethod": "rebase"}`)
	if s, errs := load(dir); errs != nil || s.MergeMethod != Squash {
		t.Fatal(errs)
	}
}

func TestPRLabelsDoNotAffectValidation(t *testing.T) {
	dir := t.TempDir()
	writeAstro(t, dir, "astro.config.mjs")
	writeSettings(t, dir, `{"prLabels": "oops"}`)
	if _, errs := load(dir); errs != nil {
		t.Fatal(errs)
	}
}

func TestMissingFileGivesDefaults(t *testing.T) {
	s, errs := load(t.TempDir())
	if errs != nil || !reflect.DeepEqual(s, Defaults()) {
		t.Fatal(s, errs)
	}
	d := Defaults()
	if d.Dev != "npm run dev -- --port {port} --host {host} --ignore-lock" || d.Install != "npm install --no-audit --no-fund --no-progress" || d.Root != "." || d.InstallDir != "." {
		t.Fatal(d)
	}
}

func TestMissingFieldsFallBack(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{"install":"pnpm install"}`)
	s, errs := load(dir)
	if errs != nil || s.Install != "pnpm install" || s.Root != "." || s.Dev != DefaultDev || s.InstallDir != "." {
		t.Fatal(s, errs)
	}
}

func TestEmptyFieldsMeanUnset(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{"root":"","installDir":"","install":"","dev":""}`)
	s, errs := load(dir)
	if errs != nil || !reflect.DeepEqual(s, Defaults()) {
		t.Fatal(s, errs)
	}
	if Defaults().SiteDir(dir) != dir || Defaults().InstallPath(dir) != dir {
		t.Fatal("paths")
	}
}

func TestRootIsNormalized(t *testing.T) {
	dir := t.TempDir()
	writeAstro(t, filepath.Join(dir, "apps/web"), "astro.config.mjs")
	for _, raw := range []string{"./apps/web/", "apps/web"} {
		writeSettings(t, dir, `{"root":"`+raw+`"}`)
		s, errs := load(dir)
		if errs != nil || s.Root != "apps/web" || s.SitePrefix() != "apps/web/" || SitePrefix(dir, nil) != "apps/web/" || s.SiteDir(dir) != filepath.Join(dir, "apps/web") {
			t.Fatal(raw, s, errs)
		}
	}
	writeSettings(t, dir, `{"root":"."}`)
	// Root "." explicitly set requires an astro config at the root.
	writeAstro(t, dir, "astro.config.mjs")
	s, errs := load(dir)
	if errs != nil || s.Root != "." || s.SitePrefix() != "" {
		t.Fatal(s, errs)
	}
}

func TestRejectsBadPaths(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"/abs", "../x", "missing"} {
		for _, key := range []string{"root", "installDir"} {
			writeSettings(t, dir, `{"`+key+`":"`+bad+`"}`)
			if _, errs := load(dir); errs[key] == "" {
				t.Fatal(key, bad, errs)
			}
		}
	}
}

func TestRejectsSymlinkEscape(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	writeAstro(t, outside, "astro.config.mjs")
	if err := os.Symlink(outside, filepath.Join(dir, "apps")); err != nil {
		t.Fatal(err)
	}
	writeSettings(t, dir, `{"root":"apps"}`)
	if _, errs := load(dir); errs["root"] == "" {
		t.Fatal(errs)
	}
}

func TestRootNeedsNoAstroConfig(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "apps/web"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSettings(t, dir, `{"root":"apps/web"}`)
	if s, errs := load(dir); errs != nil || s.Root != "apps/web" {
		t.Fatal(errs)
	}
}

func TestRootMustBeAFolderInsideTheProject(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ root, want string }{
		{"../" + filepath.Base(outside), "must stay inside the project"},
		{"missing", "does not exist"},
		{"file.txt", "must be a directory"},
	} {
		writeSettings(t, dir, `{"root":"`+c.root+`"}`)
		if _, errs := load(dir); errs["root"] != c.want {
			t.Fatal(c.root, errs)
		}
	}
}

func TestDefaultDevForPicksTheFrameworksFlags(t *testing.T) {
	const next = "npm run dev -- --port {port} --hostname {host}"
	const nuxt = "npm run dev -- --port {port} --host {host}"
	const astro = "npm run dev -- --port {port} --host {host} --ignore-lock"
	for _, c := range []struct{ name, pkg, want string }{
		{"next in dependencies", `{"dependencies":{"next":"15.0.0"}}`, next},
		{"next in devDependencies", `{"devDependencies":{"next":"15.0.0"}}`, next},
		{"nuxt", `{"dependencies":{"nuxt":"3.0.0"}}`, nuxt},
		{"nuxt in devDependencies", `{"devDependencies":{"nuxt":"3.0.0"}}`, nuxt},
		{"neither", `{"dependencies":{"astro":"5.0.0"}}`, astro},
		{"invalid JSON", `{nope`, astro},
		{"empty", ``, astro},
	} {
		if got := DefaultDevFor([]byte(c.pkg)); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func writePkg(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDevDefaultFollowsThePackageJSONOfTheSite(t *testing.T) {
	const nextDev = "npm run dev -- --port {port} --hostname {host}"
	const nextPkg = `{"dependencies":{"next":"15.0.0"}}`
	dir := t.TempDir()
	writePkg(t, dir, nextPkg)
	writeSettings(t, dir, `{"install":"true"}`)
	if s, errs := load(dir); errs != nil || s.Dev != nextDev {
		t.Fatal(s, errs)
	}

	// With a root, the root's package.json decides, not the project's.
	rooted := t.TempDir()
	writePkg(t, rooted, `{"dependencies":{"nuxt":"3.0.0"}}`)
	writePkg(t, filepath.Join(rooted, "apps/web"), nextPkg)
	writeSettings(t, rooted, `{"root":"apps/web"}`)
	if s, errs := load(rooted); errs != nil || s.Dev != nextDev {
		t.Fatal(s, errs)
	}

	// A dev command in the file runs as written.
	writeSettings(t, dir, `{"dev":"pnpm dev --port {port}"}`)
	if s, errs := load(dir); errs != nil || s.Dev != "pnpm dev --port {port}" {
		t.Fatal(s, errs)
	}

	// No settings file at all.
	bare := t.TempDir()
	writePkg(t, bare, nextPkg)
	if s, errs := load(bare); errs != nil || s.Dev != nextDev || s.Install != DefaultInstall {
		t.Fatal(s, errs)
	}
}

func TestDevNeedsPort(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{"dev":"pnpm dev"}`)
	if _, errs := load(dir); !strings.Contains(errs["dev"], "{port}") {
		t.Fatal(errs)
	}
}

func TestWrongTypesAndBadJSON(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, `{"root":1}`)
	if _, errs := load(dir); errs["root"] == "" {
		t.Fatal(errs)
	}
	for _, raw := range []string{"not json", "[]"} {
		writeSettings(t, dir, raw)
		if _, errs := load(dir); errs["_file"] == "" {
			t.Fatal(raw, errs)
		}
	}
}

func TestDevCommandSubstitutes(t *testing.T) {
	if got := Defaults().DevCommand(4567); got != "npm run dev -- --port 4567 --host 127.0.0.1 --ignore-lock" {
		t.Fatal(got)
	}
	custom := Defaults()
	custom.Dev = "run --port {port} --host {host} {other}"
	if got := custom.DevCommand(4567); got != "run --port 4567 --host 127.0.0.1 {other}" {
		t.Fatal(got)
	}
}

func TestInstallDirLenientCases(t *testing.T) {
	dir := t.TempDir()
	if InstallDirLenient(dir) != dir {
		t.Fatal("no file")
	}
	os.MkdirAll(filepath.Join(dir, "vendor"), 0o755)
	// A valid installDir wins even when another field is invalid.
	writeSettings(t, dir, `{"installDir":"vendor","dev":"x"}`)
	if got := InstallDirLenient(dir); got != filepath.Join(dir, "vendor") {
		t.Fatal(got)
	}
	for _, raw := range []string{`{"installDir":"missing"}`, `{"installDir":1}`, "not json"} {
		writeSettings(t, dir, raw)
		if got := InstallDirLenient(dir); got != dir {
			t.Fatal(raw, got)
		}
	}
}

func TestDescribeJoinsAndNamesTheFile(t *testing.T) {
	dir := t.TempDir()
	errs := FieldErrors{"dev": "must contain {port}", "root": "must exist"}
	if got := Describe(dir, errs); got != "orso.yml: dev must contain {port}; root must exist" {
		t.Fatal(got)
	}
	writeSettings(t, dir, "{}")
	if got := Describe(dir, errs); got != "orso.json: dev must contain {port}; root must exist" {
		t.Fatal(got)
	}
}

func TestDescribeFileErrorWithoutKey(t *testing.T) {
	dir := t.TempDir()
	writeSettings(t, dir, "{")
	if got := Describe(dir, FieldErrors{"_file": "invalid JSON: eof"}); got != "orso.json: invalid JSON: eof" {
		t.Fatal(got)
	}
}

func TestCommitIdentityIsAcceptedAndDocumentedAsIgnored(t *testing.T) {
	dir := t.TempDir()
	writeAstro(t, dir, "astro.config.mjs")
	yml := `settings:
  commit:
    identity: user
    allowCustomMessage: true
    templates:
      create: "content: {action} {filename}"
content:
  - name: notes
    path: content/notes
    pattern: "*.md"
    kind: markdown
    fields: [{ name: title, type: string }]
`
	os.WriteFile(filepath.Join(dir, SettingsYAML), []byte(yml), 0o644)
	s, errs := load(dir)
	if errs != nil {
		t.Fatal(errs)
	}
	if s.Commit == nil || *s.Commit.Identity != "user" || !s.Commit.AllowsCustomMessage() || *s.Commit.Templates.Create != "content: {action} {filename}" {
		t.Fatalf("%+v", s.Commit)
	}
	help, err := os.ReadFile("../../site/src/content/helpDocs/en/sign-in-with-github.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(help), "settings.commit.identity` (`app` or `user`) is accepted in `orso.yml` for compatibility and ignored") {
		t.Fatal("help docs must say settings.commit.identity is accepted and ignored")
	}
}

func schema(t *testing.T) map[string]any {
	b, err := os.ReadFile("../../" + SchemaPath)
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSchemaDeclaresDraftAndStaysPermissive(t *testing.T) {
	s := schema(t)
	if s["$schema"] != "https://json-schema.org/draft/2020-12/schema" || s["type"] != "object" {
		t.Fatal(s["$schema"], s["type"])
	}
	// The daemon keeps unknown top-level keys on save, so the schema must too.
	if s["additionalProperties"] == false {
		t.Fatal("additionalProperties")
	}
	props := s["properties"].(map[string]any)
	for _, key := range []string{"$schema", "root", "installDir", "install", "dev", "mergeMethod", "prLabels", "content", "components", "contentMerge", "media"} {
		if _, ok := props[key]; !ok {
			t.Fatal("schema is missing top-level", key)
		}
	}
}

func TestRepoOrsoYmlReferencesTheShippedSchema(t *testing.T) {
	root := "../.."
	if SettingsFile(root) != SettingsYAML {
		t.Fatal(SettingsFile(root))
	}
	text, err := os.ReadFile(filepath.Join(root, SettingsYAML))
	if err != nil || !strings.HasPrefix(string(text), YAMLSchemaComment) || !strings.HasSuffix(YAMLSchemaComment, SchemaRef) {
		t.Fatal(err, string(text))
	}
	if _, err := ParseSource(SettingsYAML, string(text)); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, strings.TrimPrefix(SchemaRef, "./"))); err != nil {
		t.Fatal(SchemaRef, "must resolve to", SchemaPath)
	}
}

func TestOrsoYmlIsPreferredAndNewFilesAreYAML(t *testing.T) {
	dir := t.TempDir()
	if SettingsFile(dir) != SettingsYAML || HasSettingsFile(dir) {
		t.Fatal("empty")
	}
	os.WriteFile(filepath.Join(dir, SettingsJSON), []byte(`{"install":"json"}`), 0o644)
	if SettingsFile(dir) != SettingsJSON || !HasSettingsFile(dir) {
		t.Fatal("json")
	}
	if s, _ := load(dir); s.Install != "json" {
		t.Fatal(s)
	}
	os.WriteFile(filepath.Join(dir, SettingsYAML), []byte("install: yaml # a comment\n"), 0o644)
	if SettingsFile(dir) != SettingsYAML {
		t.Fatal("yaml")
	}
	if s, _ := load(dir); s.Install != "yaml" {
		t.Fatal(s)
	}
}

func jsonOf(t *testing.T, v any) string {
	b, err := encode(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestParseSourceReadsEachFormatAndNamesTheError(t *testing.T) {
	yml := "# settings\nprLabels:\n- orso\ncontent:\n- name: posts\n  path: src/content/posts\n"
	v, err := ParseSource("orso.yml", yml)
	if want := `{"prLabels":["orso"],"content":[{"name":"posts","path":"src/content/posts"}]}`; err != nil || jsonOf(t, v) != want {
		t.Fatal(jsonOf(t, v), err)
	}
	if v, err := ParseSource("orso.yml", "  \n"); err != nil || jsonOf(t, v) != "{}" {
		t.Fatal(v, err)
	}
	if _, err := ParseSource("orso.yml", "a: ["); err == nil || !strings.HasPrefix(err.Error(), "invalid YAML: ") {
		t.Fatal(err)
	}
	if _, err := ParseSource("orso.json", "{"); err == nil || !strings.HasPrefix(err.Error(), "invalid JSON: ") {
		t.Fatal(err)
	}
}

func TestABrokenOrsoYmlIsAFileError(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, SettingsYAML), []byte("- just\n- a list\n"), 0o644)
	if _, errs := load(dir); errs["_file"] != notAMap {
		t.Fatal(errs)
	}
	os.WriteFile(filepath.Join(dir, SettingsYAML), []byte("dev: [\n"), 0o644)
	if _, errs := load(dir); !strings.HasPrefix(errs["_file"], "invalid YAML") {
		t.Fatal(errs)
	}
}

func TestRenderSourceRoundTripsYAML(t *testing.T) {
	value := mustObj(t, `{"root": "site", "prLabels": ["orso"], "content": [{"name": "posts", "path": "x"}], "n": 1, "f": 1.5, "b": true, "z": null, "s": "true"}`)
	text, err := RenderSource("orso.yml", value)
	if err != nil || !strings.HasSuffix(text, "\n") {
		t.Fatal(text, err)
	}
	back, err := ParseSource("orso.yml", text)
	if err != nil || jsonOf(t, back) != jsonOf(t, value) {
		t.Fatal(text, jsonOf(t, back), err)
	}
	if text, _ := RenderSource("orso.yml", Object{}); text != "{}\n" {
		t.Fatal(text)
	}
}

// Go-only: JSON keeps key order and writes like serde_json's pretty printer.
func TestRenderSourceJSONKeepsOrder(t *testing.T) {
	text, err := RenderSource("orso.json", mustObj(t, `{"z":1,"a":{"b":[],"c":{}},"h":"<&>"}`))
	want := "{\n  \"z\": 1,\n  \"a\": {\n    \"b\": [],\n    \"c\": {}\n  },\n  \"h\": \"<&>\"\n}\n"
	if err != nil || text != want {
		t.Fatalf("%q %v", text, err)
	}
}
