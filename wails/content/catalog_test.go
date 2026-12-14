package content

// Port of tests/content/content_catalog.rs.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

func blogFields() any {
	return js(`{"type":"object","properties":{"title":{"type":"string","required":true},"pubDate":{"type":"date","required":true},"coverImage":{"type":"image","required":false}}}`)
}

func emptyFields() any { return js(`{"type":"object","properties":{}}`) }

func TestManifestCatalogAndRawEntries(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root,
		manifestEntry("blog", "src/content/blog/en", "*.md", "markdown", blogFields()),
		manifestEntry("helpDocs", "src/content/helpDocs/en", "*.md", "markdown", emptyFields()))
	source := "---\r\ntitle: 'Quoted' # comment\r\ntags: [one, two]\r\n---\r\n\r\nBody\r\n"
	write(t, filepath.Join(root, "src/content/blog/en/post.md"), source)
	write(t, filepath.Join(root, "src/content/helpDocs/en/getting-started.md"), "---\ntitle: Start\n---\nBody\n")
	gitInit(t, root)

	collections := must(ListCollections(root))
	if got := names(collections); !reflect.DeepEqual(got, []string{"blog", "helpDocs"}) {
		t.Fatal(got)
	}
	for _, c := range collections {
		if !c.Editable || c.Reason != nil {
			t.Fatalf("%+v", c)
		}
	}
	if collections[0].base() != "src/content/blog/en" {
		t.Fatal(collections[0].Loader)
	}
	w := wire(collections)
	if dig(asArrIdx(w, 0), "supportedForEditing") != true {
		t.Fatal("supportedForEditing")
	}
	eqJSON(t, dig(asArrIdx(w, 0), "fields", "properties", "pubDate"), `{"type":"date","required":true}`)
	eqJSON(t, dig(asArrIdx(w, 0), "fields", "properties", "coverImage"), `{"type":"image","required":false}`)

	entries := must(ListEntries(root, "blog"))
	if len(entries) != 1 || entries[0].Path != "src/content/blog/en/post.md" {
		t.Fatalf("%+v", entries)
	}
	entry := must(ReadEntry(root, "blog", "post"))
	if entry.Branch != "main" {
		t.Fatal(entry.Branch)
	}
	eqJSON(t, dig(entry.Fields, "title"), `"Quoted"`)
	eqJSON(t, dig(entry.Fields, "tags"), `["one","two"]`)
	if entry.Body != "\r\nBody\r\n" || entry.Source != source {
		t.Fatalf("%q", entry.Body)
	}
	sum := sha256.Sum256([]byte(source))
	if entry.Hash != hex.EncodeToString(sum[:]) {
		t.Fatal(entry.Hash)
	}
	help := must(ReadEntry(root, "helpDocs", "getting-started"))
	if help.Path != "src/content/helpDocs/en/getting-started.md" {
		t.Fatal(help.Path)
	}
	if _, err := ReadEntry(root, "blog", "../site"); err == nil {
		t.Fatal("../site read")
	}
}

func asArrIdx(v any, i int) any { a, _ := asArr(v); return a[i] }

func TestCatalogUnderSubfolderRoot(t *testing.T) {
	root := t.TempDir()
	site := filepath.Join(root, "site")
	write(t, filepath.Join(site, "astro.config.mjs"), "export default {}")
	write(t, filepath.Join(root, "orso.json"), `{"root":"site"}`)
	writeContentManifest(t, root, "site/")
	source := "---\ntitle: Welcome\n---\nBody\n"
	write(t, filepath.Join(site, "src/content/blog/en/welcome.md"), source)
	gitInit(t, root)

	collections := must(ListCollections(root))
	for _, c := range collections {
		if !c.Editable {
			t.Fatalf("%+v", c)
		}
	}
	if collections[0].base() != "site/src/content/blog/en" || collections[1].base() != "site/src/content/helpDocs/en" {
		t.Fatal(collections[0].Loader, collections[1].Loader)
	}
	entries := must(ListEntries(root, "blog"))
	if len(entries) != 1 || entries[0].Path != "site/src/content/blog/en/welcome.md" {
		t.Fatalf("%+v", entries)
	}
	entry := must(ReadEntry(root, "blog", "welcome"))
	if entry.Path != "site/src/content/blog/en/welcome.md" || entry.Source != source {
		t.Fatalf("%+v", entry)
	}
}

func TestHasPreviewPathDefaultsFalseAndPassesThroughTrue(t *testing.T) {
	root := t.TempDir()
	help := manifestEntry("helpDocs", "src/content/helpDocs/en", "*.md", "markdown", emptyFields())
	help.Set("hasPreviewPath", true)
	writeManifest(t, root, manifestEntry("blog", "src/content/blog/en", "*.md", "markdown", blogFields()), help)
	collections := must(ListCollections(root))
	if collections[0].HasPreviewPath || !collections[1].HasPreviewPath {
		t.Fatal("hasPreviewPath")
	}
	w := wire(collections)
	if dig(asArrIdx(w, 0), "hasPreviewPath") != false || dig(asArrIdx(w, 1), "hasPreviewPath") != true {
		t.Fatal(w)
	}
}

func TestHiddenDefaultsFalseAndAHiddenCollectionIsNeverEditable(t *testing.T) {
	root := t.TempDir()
	tr := manifestEntry("blogI18n", "src/content/blog/zh", "*.md", "markdown", blogFields())
	tr.Set("hidden", true)
	tr.Set("reason", "Collection is hidden from orso")
	writeManifest(t, root, manifestEntry("blog", "src/content/blog/en", "*.md", "markdown", blogFields()), tr)
	c := must(ListCollections(root))
	if c[0].Hidden || !c[0].Editable || !c[1].Hidden || c[1].Editable {
		t.Fatalf("%+v %+v", c[0], c[1])
	}
	if *c[1].Reason != "Collection is hidden from orso" {
		t.Fatal(*c[1].Reason)
	}
	w := wire(c)
	if dig(asArrIdx(w, 0), "hidden") != false || dig(asArrIdx(w, 1), "hidden") != true {
		t.Fatal(w)
	}
}

func TestMissingManifestListsNothing(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "src/content/blog/en/other.md"), "---\ntitle: Other\n---\nBody\n")
	if len(must(ListCollections(root))) != 0 {
		t.Fatal("listed")
	}
	if _, err := ListEntries(root, "blog"); err == nil {
		t.Fatal("entries")
	}
	if _, err := ReadEntry(root, "blog", "other"); err == nil {
		t.Fatal("entry")
	}
}

func TestInvalidManifestsListNothing(t *testing.T) {
	blog := string(must(manifestEntry("blog", "src/content/blog/en", "*.md", "markdown", blogFields()).MarshalJSON()))
	for _, contents := range []string{
		"{not json",
		`{"version":2,"collections":[` + blog + `]}`,
		`{"collections":[` + blog + `]}`,
		`{"version":1}`,
	} {
		root := t.TempDir()
		write(t, filepath.Join(root, manifestFile), contents)
		if len(must(ListCollections(root))) != 0 {
			t.Fatal(contents)
		}
	}
}

func TestUnsupportedLoaderIsVisibleWithItsReason(t *testing.T) {
	root := t.TempDir()
	remote := manifestEntry("remote", "", "", "json", nil)
	remote.Set("loader", nil)
	remote.Set("supportedForEditing", false)
	remote.Set("reason", "Collection does not use orsoGlob")
	writeManifest(t, root, remote)
	c := must(ListCollections(root))
	if len(c) != 1 || c[0].Name != "remote" || c[0].Editable || c[0].SupportedForEditing {
		t.Fatalf("%+v", c)
	}
	if *c[0].Reason != "Collection does not use orsoGlob" {
		t.Fatal(*c[0].Reason)
	}
	if len(must(ListEntries(root, "remote"))) != 0 {
		t.Fatal("entries")
	}
}

func TestUnsupportedPatternWithoutReasonGetsTheDefaultReason(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "posts/custom.txt"), "---\ntitle: Custom\n---\nBody")
	writeManifest(t, root, manifestEntry("custom", "posts", "*.txt", "markdown", emptyFields()))
	c := must(ListCollections(root))
	if c[0].Editable || *c[0].Reason != unsupportedReason {
		t.Fatalf("%+v", c[0])
	}
}

func TestRequiredUnsupportedSchemaIsReadOnly(t *testing.T) {
	root := t.TempDir()
	writeManifest(t, root, manifestEntry("blog", "posts", "*.md", "markdown",
		js(`{"type":"object","properties":{"special":{"type":"unsupported","required":true,"reason":"Unknown transform"}}}`)))
	c := must(ListCollections(root))
	if c[0].Editable {
		t.Fatal("editable")
	}
	eqJSON(t, dig(c[0].Fields, "properties", "special"), `{"type":"unsupported","required":true,"reason":"Unknown transform"}`)
	if !strings.Contains(*c[0].Reason, "schema") {
		t.Fatal(*c[0].Reason)
	}
}

func TestCatalogCacheFollowsTheManifestAndRoot(t *testing.T) {
	root := t.TempDir()
	coll := func(name string) *Obj { return manifestEntry(name, "posts", "*.md", "markdown", emptyFields()) }
	writeManifest(t, root, coll("a"))
	if must(ListCollections(root))[0].Name != "a" || must(ListCollections(root))[0].Name != "a" {
		t.Fatal("a")
	}
	writeManifest(t, root, coll("bb"))
	c := must(ListCollections(root))
	if c[0].Name != "bb" || c[0].base() != "posts" {
		t.Fatalf("%+v", c[0])
	}
	site := filepath.Join(root, "site")
	write(t, filepath.Join(site, "astro.config.mjs"), "export default {}")
	writeManifest(t, site, coll("bb"))
	write(t, filepath.Join(root, "orso.json"), `{"root":"site"}`)
	if b := must(ListCollections(root))[0].base(); b != "site/posts" {
		t.Fatal(b)
	}
	os.Remove(filepath.Join(site, manifestFile))
	if len(must(ListCollections(root))) != 0 {
		t.Fatal("listed")
	}
}

func TestEscapingSymlinksAreNotReadable(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	write(t, filepath.Join(outside, "secret.md"), "secret")
	writeContentManifest(t, root, "")
	os.MkdirAll(filepath.Join(root, "src/content/blog/en"), 0o755)
	if err := os.Symlink(filepath.Join(outside, "secret.md"), filepath.Join(root, "src/content/blog/en/secret.md")); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, c := range must(ListCollections(root)) {
		found = found || c.Name == "blog"
	}
	if !found {
		t.Fatal("no blog")
	}
	if len(must(ListEntries(root, "blog"))) != 0 {
		t.Fatal("listed the symlink")
	}
	if _, err := ReadEntry(root, "blog", "secret"); err == nil {
		t.Fatal("read the symlink")
	}
}

func TestEscapingManifestSymlinkIsIgnored(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	writeContentManifest(t, outside, "")
	os.MkdirAll(filepath.Join(root, ".astro"), 0o755)
	os.Symlink(filepath.Join(outside, manifestFile), filepath.Join(root, manifestFile))
	if len(must(ListCollections(root))) != 0 {
		t.Fatal("followed the manifest symlink")
	}
}

// The 401 half of content_routes_require_project_and_share_auth_boundary is the daemon's auth
// middleware, not this package's.
func TestContentRoutesRequireProject(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, platform.ProjectMap{}, Deps{})
	for _, endpoint := range []string{"collections", "entries", "entry"} {
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, httptest.NewRequest("GET", "/api/content/"+endpoint+"?project=unknown", nil))
		if w.Code != 404 {
			t.Fatal(endpoint, w.Code)
		}
	}
}

func settingsProject(t *testing.T, file, settings string) string {
	root := t.TempDir()
	write(t, filepath.Join(root, "astro.config.mjs"), "export default {}")
	write(t, filepath.Join(root, file), settings)
	gitInit(t, root)
	return root
}

func TestCollectionsFromOrsoJsonContent(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","fields":[{"name":"title","type":"string","required":true}]}]}`)
	c := must(ListCollections(root))
	if !reflect.DeepEqual(names(c), []string{"posts"}) || c[0].base() != "src/content/posts" || c[0].pattern() != "*.md" || !c[0].Editable {
		t.Fatalf("%+v", c[0])
	}
	if dig(c[0].Fields, "properties", "title", "type") != "string" || dig(c[0].Fields, "properties", "title", "required") != true {
		t.Fatal(wire(c[0].Fields))
	}
}

func TestSettingsCollectionPreviewSetsHasPreviewPath(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"helpDocs","path":"src/content/help","pattern":"*.md","kind":"markdown","preview":"/help/{slug}/"}]}`)
	c := must(ListCollections(root))
	if len(c) != 1 || !c[0].HasPreviewPath || dig(asArrIdx(wire(c), 0), "hasPreviewPath") != true {
		t.Fatalf("%+v", c)
	}
}

func TestOmittedRequiredDefaultsTrueInDescriptor(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","fields":[{"name":"date","type":"date"}]}]}`)
	if dig(must(ListCollections(root))[0].Fields, "properties", "date", "required") != true {
		t.Fatal("required")
	}
}

func TestCollectionsPreferContentOverManifest(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"from-json","path":"src/content/posts","pattern":"*.md","kind":"markdown"}]}`)
	writeManifest(t, root, manifestEntry("from-manifest", "src/content/blog", "*.md", "markdown", emptyFields()))
	if got := names(must(ListCollections(root))); !reflect.DeepEqual(got, []string{"from-json"}) {
		t.Fatal(got)
	}
}

func TestEmptyContentArrayUsesManifest(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[]}`)
	writeManifest(t, root, manifestEntry("blog", "src/content/blog", "*.md", "markdown", emptyFields()))
	c, nav, err := ListCatalog(root)
	if err != nil || !reflect.DeepEqual(names(c), []string{"blog"}) {
		t.Fatal(err, names(c))
	}
	if len(nav) != 1 || nav[0].Name != "blog" || nav[0].Type != "collection" {
		t.Fatalf("%+v", nav)
	}
}

func invalidSettingsErr(t *testing.T, err error) *platform.Error {
	t.Helper()
	var e *platform.Error
	if !errors.As(err, &e) || e.Reason != "invalid_settings" {
		t.Fatalf("want invalid_settings, got %v", err)
	}
	return e
}

func TestInvalidContentDoesNotFallBackToManifest(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"**/*.md","kind":"markdown"}]}`)
	writeManifest(t, root, manifestEntry("from-manifest", "src/content/blog", "*.md", "markdown", emptyFields()))
	_, err := ListCollections(root)
	if e := invalidSettingsErr(t, err); !strings.Contains(strings.ToLower(e.Message), "content") {
		t.Fatal(e.Message)
	}
}

func TestYamlKindIsSupported(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"authors","path":"src/data","pattern":"*.yml","kind":"yaml"}]}`)
	c := must(ListCollections(root))
	if len(c) != 1 || !c[0].Editable || dig(wire(c[0]), "supportedForEditing") != true {
		t.Fatalf("%+v", c)
	}
}

func TestSummaryValuesFromMarkdownFrontmatter(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","view":{"fields":["title","date"]}}]}`)
	write(t, filepath.Join(root, "src/content/posts/hello.md"), "---\ntitle: Hello\ndate: 2026-01-02\n---\nBody\n")
	e := must(ListEntries(root, "posts"))
	if len(e) != 1 {
		t.Fatal(e)
	}
	eqJSON(t, e[0].Values, `{"title":"Hello","date":"2026-01-02"}`)
}

func TestSummaryValuesDottedPath(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","view":{"fields":["author.name"]}}]}`)
	write(t, filepath.Join(root, "src/content/posts/hello.md"), "---\nauthor:\n  name: Ada\n---\nBody\n")
	eqJSON(t, must(ListEntries(root, "posts"))[0].Values, `{"author.name":"Ada"}`)
}

func TestSummaryValuesEmptyOnBadFile(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"data","path":"src/data","pattern":"*.json","kind":"json","view":{"fields":["title"]}}]}`)
	write(t, filepath.Join(root, "src/data/good.json"), `{"title":"ok"}`)
	write(t, filepath.Join(root, "src/data/bad.json"), "{not json")
	e := must(ListEntries(root, "data"))
	if len(e) != 2 {
		t.Fatal(e)
	}
	for _, x := range e {
		switch x.ID {
		case "bad":
			if x.Values.Len() != 0 {
				t.Fatal("bad values")
			}
		case "good":
			eqJSON(t, x.Values, `{"title":"ok"}`)
		}
	}
}

func TestYamlBuildEntryFields(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"authors","path":"src/data","pattern":"*.yml","kind":"yaml"}]}`)
	write(t, filepath.Join(root, "src/data/ada.yml"), "key: value\n")
	e := must(ReadEntry(root, "authors", "ada"))
	if dig(e.Fields, "key") != "value" || e.Body != "" {
		t.Fatalf("%+v", e)
	}
}

func TestDescriptorResolvesComponentRef(t *testing.T) {
	root := settingsProject(t, "orso.json", `{
	  "components": {"seo": {"type": "object", "fields": [{"name": "title", "type": "string"}, {"name": "description", "type": "text"}]}},
	  "content": [{"name": "posts", "path": "src/content/posts", "pattern": "*.md", "kind": "markdown",
	    "fields": [{"name": "seo", "component": "seo", "label": "Meta"}, {"name": "lockedSeo", "component": "seo", "readonly": true}]}]}`)
	f := must(ListCollections(root))[0].Fields
	seo := dig(f, "properties", "seo")
	if dig(seo, "type") != "object" || dig(seo, "properties", "title", "type") != "string" ||
		dig(seo, "properties", "description", "type") != "string" || dig(seo, "label") != "Meta" || asObj(seo).Has("readonly") {
		t.Fatal(wire(seo))
	}
	// readonly where the component is used applies to it, as on any other field.
	if dig(f, "properties", "lockedSeo", "readonly") != true {
		t.Fatal(wire(f))
	}
}

func TestDescriptorNestsObjectFields(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown",
	  "fields":[{"name":"author","type":"object","fields":[{"name":"name","type":"string"},{"name":"email","type":"string"}]}]}]}`)
	a := dig(must(ListCollections(root))[0].Fields, "properties", "author")
	if dig(a, "type") != "object" || dig(a, "properties", "name", "type") != "string" || dig(a, "properties", "email", "type") != "string" {
		t.Fatal(wire(a))
	}
}

func TestDescriptorOmitsHiddenFields(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown",
	  "fields":[{"name":"title","type":"string"},{"name":"internal","type":"string","hidden":true}]}]}`)
	p := asObj(dig(must(ListCollections(root))[0].Fields, "properties"))
	if !p.Has("title") || p.Has("internal") {
		t.Fatal(p.Keys())
	}
}

func TestCatalogNavNestsGroupsAndListsTheirCollections(t *testing.T) {
	root := settingsProject(t, "orso.yml", "content:\n  - name: docs\n    label: Docs\n    type: group\n    items:\n      - name: guides\n        path: src/content/guides\n      - name: api\n        type: group\n        content:\n          - name: endpoints\n            path: src/content/endpoints\n  - name: posts\n    path: src/content/posts\n")
	c, nav, err := ListCatalog(root)
	if err != nil || !reflect.DeepEqual(names(c), []string{"guides", "endpoints", "posts"}) {
		t.Fatal(err, names(c))
	}
	eqJSON(t, nav, `[
	  {"name":"docs","label":"Docs","type":"group","children":[
	    {"name":"guides","type":"collection"},
	    {"name":"api","type":"group","children":[{"name":"endpoints","type":"collection"}]}]},
	  {"name":"posts","type":"collection"}]`)
}

func TestCatalogCarriesIconsAndCreateLabels(t *testing.T) {
	root := settingsProject(t, "orso.yml", "content:\n  - name: news\n    path: src/content/news\n    icon: News01\n    create:\n      label: Add a newsletter\n  - name: media\n    type: group\n    icon: Image01\n    items:\n      - name: photos\n        path: src/content/photos\n")
	c, nav, err := ListCatalog(root)
	if err != nil {
		t.Fatal(err)
	}
	w := wire(c)
	eqJSON(t, dig(asArrIdx(w, 0), "create"), `{"label":"Add a newsletter"}`)
	if asObj(asArrIdx(w, 1)).Has("create") {
		t.Fatal(w)
	}
	eqJSON(t, nav, `[{"name":"news","type":"collection","icon":"News01"},
	  {"name":"media","type":"group","icon":"Image01","children":[{"name":"photos","type":"collection"}]}]`)
}

func TestCatalogRejectsAGroupWithAPath(t *testing.T) {
	root := settingsProject(t, "orso.yml", "content:\n  - name: blog\n    type: group\n    path: src/content\n    items:\n      - name: posts\n        path: src/content/posts\n")
	_, err := ListCollections(root)
	e := invalidSettingsErr(t, err)
	if !strings.Contains(e.Message, "group must not have a path") || !strings.HasPrefix(e.Message, "orso.yml: ") {
		t.Fatal(e.Message)
	}
}

func TestCatalogFileIsSingleton(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"about","type":"file","path":"src/data/about.json","kind":"json"}]}`)
	c := must(ListCollections(root))[0]
	if c.Singleton == nil || *c.Singleton != "about" || c.base() != "src/data" || c.pattern() != "about.json" {
		t.Fatalf("%+v", c)
	}
}

func TestCatalogNavIsOneFlatListInOrder(t *testing.T) {
	root := settingsProject(t, "orso.yml", "content:\n  - name: posts\n    label: Posts\n    path: src/content/posts\n    pattern: '*.md'\n  - name: about\n    type: file\n    path: src/data/about.json\n")
	_, nav, err := ListCatalog(root)
	if err != nil || len(nav) != 2 || nav[0].Name != "posts" || nav[0].Type != "collection" || nav[1].Name != "about" || nav[1].Type != "file" {
		t.Fatal(err, nav)
	}
	if *nav[0].Label != "Posts" || nav[0].Children != nil || nav[1].Children != nil {
		t.Fatalf("%+v", nav)
	}
}

func TestUnknownFieldTypeStaysEditable(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","fields":[{"name":"title","type":"string"},{"name":"weird","type":"widget"}]}]}`)
	c := must(ListCollections(root))[0]
	if dig(c.Fields, "properties", "weird", "type") != "unsupported" || !c.Editable {
		t.Fatal("unknown optional/unsupported fields must not lock the collection")
	}
}

func TestDescriptorMissingComponentErrors(t *testing.T) {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","fields":[{"name":"seo","component":"missing"}]}]}`)
	_, err := ListCollections(root)
	invalidSettingsErr(t, err)
}

func postFields(t *testing.T, fields string) any {
	root := settingsProject(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","fields":`+fields+`}]}`)
	return dig(must(ListCollections(root))[0].Fields, "properties")
}

func TestTextFieldIsAMultilineString(t *testing.T) {
	p := postFields(t, `[{"name":"summary","type":"text"},{"name":"title","type":"string"}]`)
	if dig(p, "summary", "type") != "string" || dig(p, "summary", "multiline") != true || asObj(dig(p, "title")).Has("multiline") {
		t.Fatal(wire(p))
	}
}

func TestCodeFieldLanguageFromLanguageOrOptionsFormat(t *testing.T) {
	p := postFields(t, `[{"name":"css","type":"code","language":"css"},{"name":"script","type":"code","options":{"format":"javascript"}},
	  {"name":"both","type":"code","language":"html","options":{"format":"css"}},{"name":"plain","type":"code"}]`)
	if dig(p, "css", "type") != "code" || dig(p, "css", "language") != "css" || dig(p, "script", "language") != "javascript" {
		t.Fatal(wire(p))
	}
	// The flat orso key wins over the Pages CMS spelling when both are set.
	if dig(p, "both", "language") != "html" || asObj(dig(p, "plain")).Has("language") {
		t.Fatal(wire(p))
	}
}
