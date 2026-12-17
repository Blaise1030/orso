package content

// Port of the #[cfg(test)] tests in src/content/settings.rs, against validateSettings and
// settingsForCatalog (the parts of crate::settings content reads).

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func astroDir(t *testing.T) string {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "astro.config.mjs"), "export default {};\n")
	return dir
}

func validate(t *testing.T, raw string) (*projectSettings, map[string]string) {
	return validateSettings(astroDir(t), fobj(raw))
}

func valid(t *testing.T, raw string) *projectSettings {
	t.Helper()
	s, errs := validate(t, raw)
	if len(errs) != 0 {
		t.Fatal(errs)
	}
	return s
}

func invalid(t *testing.T, raw string) map[string]string {
	t.Helper()
	_, errs := validate(t, raw)
	if len(errs) == 0 {
		t.Fatal("accepted:", raw)
	}
	return errs
}

func contentErr(t *testing.T, content string) string {
	t.Helper()
	errs := invalid(t, `{"content":`+content+`}`)
	if _, ok := errs["content"]; !ok {
		t.Fatal(errs)
	}
	return errs["content"]
}

func load(t *testing.T, file, text string) *projectSettings {
	t.Helper()
	dir := astroDir(t)
	write(t, filepath.Join(dir, file), text)
	return must(settingsForCatalog(dir))
}

func nodeNames(nodes []*Obj) []string {
	out := []string{}
	for _, n := range nodes {
		out = append(out, getStr(n, "name"))
	}
	return out
}

func TestContentOmittedDefaultsEmpty(t *testing.T) {
	if s := load(t, "orso.json", "{}"); len(s.content) != 0 {
		t.Fatal(s.content)
	}
}

func TestContentParsesBlogShape(t *testing.T) {
	s := load(t, "orso.json", `{"content":[{"name":"posts","label":"Posts","path":"src/content/posts","pattern":"*.md","kind":"markdown","singleton":false,
		"fields":[{"name":"title","type":"string","required":true},{"name":"date","type":"date"},{"name":"body","type":"rich-text"}],
		"view":{"fields":["title","date"],"primary":"title","sort":["date","title"],"default":{"sort":"date","order":"desc"}}}]}`)
	if len(s.content) != 1 {
		t.Fatal(s.content)
	}
	c := s.content[0]
	for k, want := range map[string]string{"name": "posts", "label": "Posts", "path": "src/content/posts", "pattern": "*.md", "kind": "markdown"} {
		if getStr(c, k) != want {
			t.Fatal(k, toJSON(c, ""))
		}
	}
	if c.V("singleton") != false || len(arr(c.V("fields"))) != 3 {
		t.Fatal(toJSON(c, ""))
	}
	eqJSON(t, c.V("view"), `{"fields":["title","date"],"primary":"title","sort":["date","title"],"default":{"sort":"date","order":"desc"}}`)
}

func TestContentRejectsDuplicateNames(t *testing.T) {
	contentErr(t, `[{"name":"posts","path":"a"},{"name":"posts","path":"b"}]`)
}

func TestContentReadsATreeViewWithoutColumns(t *testing.T) {
	s := load(t, "orso.json", `{"content":[{"name":"docs","path":"docs","view":{"layout":"tree","node":"index.md","foldersFirst":true}},
		{"name":"wiki","path":"wiki","view":{"layout":"tree","node":{"filename":"_index.md","hideDirs":"nodes"}}}]}`)
	docs := s.content[0].V("view")
	if len(arr(dig(docs, "fields"))) != 0 || dig(docs, "layout") != "tree" || dig(docs, "node") != "index.md" || dig(docs, "foldersFirst") != true {
		t.Fatal(toJSON(docs, ""))
	}
	if dig(s.content[1].V("view"), "node", "hideDirs") != "nodes" {
		t.Fatal(toJSON(s.content[1], ""))
	}
}

func TestContentRejectsAFilenameTemplateWithUnusableSegments(t *testing.T) {
	valid(t, `{"content":[{"name":"docs","path":"docs","filename":"/{year}/{primary}.md"}]}`)
	for _, f := range []string{`"//{primary}.md"`, `"../{primary}.md"`, `{"template":"a//{primary}.md","field":"create"}`} {
		contentErr(t, `[{"name":"docs","path":"docs","filename":`+f+`}]`)
	}
}

func TestContentRejectsAnUnknownLayoutOrHideDirs(t *testing.T) {
	valid(t, `{"content":[{"name":"docs","path":"docs","view":{"layout":"tree","node":{"filename":"index.md","hideDirs":"all"}}}]}`)
	for _, v := range []string{`{"layout":"grid"}`, `{"layout":"tree","node":""}`, `{"layout":"tree","node":"a/index.md"}`,
		`{"layout":"tree","node":{"filename":"index.md","hideDirs":"some"}}`, `{"layout":"tree","node":{"hideDirs":"all"}}`, `{"layout":"tree","foldersFirst":"yes"}`} {
		contentErr(t, `[{"name":"docs","path":"docs","view":`+v+`}]`)
	}
}

func TestContentRejectsRichTextUnlessBody(t *testing.T) {
	contentErr(t, `[{"name":"posts","path":"src/content/posts","fields":[{"name":"summary","type":"rich-text"}]}]`)
}

func TestContentPreservesUnknownTopLevelKeysOnSave(t *testing.T) {
	dir := astroDir(t)
	write(t, filepath.Join(dir, "orso.json"), `{"content":[{"name":"posts","path":"src/content/posts"}],"customFlag":true}`)
	if s := must(settingsForCatalog(dir)); len(s.content) != 1 {
		t.Fatal(s.content)
	}
	if text := must(readSettingsText(dir, "orso.json")); !strings.Contains(*text, "customFlag") {
		t.Fatal(*text)
	}
}

func TestContentAllowsGlobstarWhenSubfolders(t *testing.T) {
	s := valid(t, `{"content":[{"name":"posts","path":"src/content/posts","pattern":"**/*.md","kind":"markdown","subfolders":true,
		"filename":"{year}-{primary}.md","preview":"/blog/{slug}/","exclude":["README.md"]}]}`)
	if s.content[0].V("subfolders") != true || !s.contentMerge {
		t.Fatal(toJSON(s.content[0], ""))
	}
}

func TestContentMergeFalseIsRead(t *testing.T) {
	if valid(t, `{"contentMerge":false}`).contentMerge {
		t.Fatal("contentMerge")
	}
}

func defaultLib(input, output string) *MediaConfig {
	return &MediaConfig{Name: "default", Input: input, Output: output, Categories: []string{}, Rename: renameKeep}
}

func mediaEq(t *testing.T, got []*MediaConfig, want ...*MediaConfig) {
	t.Helper()
	if !reflect.DeepEqual(wire(mediaWire(got)), wire(mediaWire(want))) {
		t.Fatalf("%s != %s", toJSON(mediaWire(got), ""), toJSON(mediaWire(want), ""))
	}
}

func mediaWire(m []*MediaConfig) []any {
	out := []any{}
	for _, l := range m {
		out = append(out, l.wire(true))
	}
	return out
}

func TestMediaIsAbsentByDefault(t *testing.T) {
	if valid(t, `{}`).media != nil || defaultSettings().media != nil {
		t.Fatal("media")
	}
}

func TestMediaObjectIsRead(t *testing.T) {
	mediaEq(t, valid(t, `{"media":{"input":"public/uploads","output":"/uploads"}}`).media, defaultLib("public/uploads", "/uploads"))
}

func TestMediaStringIsShorthandForInputAndOutput(t *testing.T) {
	mediaEq(t, valid(t, `{"media":"uploads"}`).media, defaultLib("uploads", "/uploads"))
	if m := valid(t, `{"media":"/public/media/"}`).media[0]; m.Input != "public/media" || m.Output != "/public/media" {
		t.Fatal(m)
	}
}

func TestMediaPathsAreNormalised(t *testing.T) {
	if m := valid(t, `{"media":{"input":"/public/uploads/","output":"/uploads/"}}`).media[0]; m.Input != "public/uploads" || m.Output != "/uploads" {
		t.Fatal(m)
	}
	if m := valid(t, `{"media":{"input":"public","output":"https://cdn.example.com/img/"}}`).media[0]; m.Output != "https://cdn.example.com/img" {
		t.Fatal(m)
	}
	if m := valid(t, `{"media":{"input":"public","output":"/"}}`).media[0]; m.Output != "" {
		t.Fatal(m)
	}
}

func TestMediaErrorsAreReportedUnderMedia(t *testing.T) {
	for _, raw := range []string{`3`, `""`, `"/"`, `"../outside"`, `{"output":"/uploads"}`, `{"input":"public/uploads"}`,
		`{"input":"public/../../x","output":"/x"}`, `{"input":1,"output":"/uploads"}`, `{"input":"public/uploads","output":false}`,
		`[{"input":"a","output":"/a"}]`, `".git/hooks"`, `{"input":"public/.GIT","output":"/x"}`} {
		errs := invalid(t, `{"media":`+raw+`}`)
		found := false
		for k := range errs {
			found = found || strings.HasPrefix(k, "media")
		}
		if !found {
			t.Fatal(raw, errs)
		}
	}
}

func TestMediaIsReadFromOrsoYml(t *testing.T) {
	dir := astroDir(t)
	write(t, filepath.Join(dir, "orso.yml"), "media:\n  input: public/uploads\n  output: /uploads\n")
	mediaEq(t, mediaLibraries(dir), defaultLib("public/uploads", "/uploads"))
}

func TestMediaListReadsNamedLibrariesWithCategoriesAndRename(t *testing.T) {
	m := valid(t, `{"media":[{"name":"images","label":"Images","input":"public/images","output":"/images","categories":["image"],"rename":"safe"},
		{"name":"docs","input":"public/docs","output":"/docs","categories":["document"],"rename":false}]}`).media
	if len(m) != 2 || m[0].Name != "images" || m[0].Label == nil || *m[0].Label != "Images" || m[0].Rename != renameSafe ||
		m[1].Name != "docs" || !reflect.DeepEqual(m[1].Categories, []string{"document"}) || m[1].Rename != renameKeep {
		t.Fatal(toJSON(mediaWire(m), ""))
	}
	if r := valid(t, `{"media":[{"name":"rand","input":"public/r","output":"/r","rename":"random"}]}`).media[0]; r.Rename != renameRandom {
		t.Fatal(r)
	}
}

// shortcut: media_for_field (a field's own `media` choice) lives in the settings module and no
// content code calls it, so only the default and by-name selection are checked here.
func TestMediaLibrarySelectionIsFirstByDefaultByNameOrFalse(t *testing.T) {
	dir := astroDir(t)
	write(t, filepath.Join(dir, "orso.yml"), "media:\n  - name: images\n    input: public/images\n    output: /images\n  - name: docs\n    input: public/docs\n    output: /docs\n")
	if mediaLibraries(dir)[0].Name != "images" {
		t.Fatal(mediaLibraries(dir))
	}
	if m, err := library(dir, "docs"); err != nil || m.Input != "public/docs" {
		t.Fatal(m, err)
	}
	if _, err := library(dir, "missing"); err == nil {
		t.Fatal("missing library found")
	}
}

func TestMediaExtensionsOverrideCategoriesOnTheLibrary(t *testing.T) {
	m := valid(t, `{"media":{"input":"public/files","output":"/files","categories":["image"],"extensions":["pdf","PDF"]}}`).media[0]
	if got := must(m.allowedExtensions()); !reflect.DeepEqual(got, []string{"pdf"}) {
		t.Fatal(got)
	}
}

func TestContentRejectsGlobstarPattern(t *testing.T) {
	contentErr(t, `[{"name":"posts","path":"src/content/posts","pattern":"**/*.md","kind":"markdown"}]`)
}

func TestContentCollectionAndFileParse(t *testing.T) {
	s := load(t, "orso.json", `{"components":{"seo":{"type":"object","label":"SEO","fields":[{"name":"title","type":"string"},{"name":"description","type":"text"}]}},
		"content":[{"name":"posts","label":"Posts","type":"collection","path":"src/content/posts","pattern":"*.md","kind":"markdown",
		"fields":[{"name":"title","type":"string","required":true},{"name":"seo","component":"seo"},{"name":"body","type":"rich-text"}],
		"view":{"fields":["title","date"],"primary":"title","sort":["date"],"search":["title"],"default":{"sort":"date","order":"desc"}}},
		{"name":"about","type":"file","path":"src/data/about.json","kind":"json","fields":[{"name":"title","type":"string"}]}]}`)
	c := s.content
	if len(c) != 2 || getStr(c[0], "name") != "posts" || nodeType(c[0]) != "collection" || getStr(c[0], "path") != "src/content/posts" ||
		getStr(c[1], "name") != "about" || nodeType(c[1]) != "file" || getStr(c[1], "path") != "src/data/about.json" || !s.components.Has("seo") {
		t.Fatal(toJSON(c, ""))
	}
}

func TestContentOmittedTypeIsCollection(t *testing.T) {
	s := load(t, "orso.json", `{"content":[{"name":"posts","path":"src/content/posts"}]}`)
	if nodeType(s.content[0]) != "collection" || getStr(s.content[0], "path") != "src/content/posts" {
		t.Fatal(toJSON(s.content, ""))
	}
}

func TestFieldPatternTheDaemonCannotCompileIsRefused(t *testing.T) {
	for _, p := range []string{`"^(?!admin)[a-z]+$"`, `{"regex":"(a)\\1","message":"m"}`} {
		msg := contentErr(t, `[{"name":"posts","path":"src/content/posts","fields":[{"name":"seo","type":"object","fields":[{"name":"slug","type":"string","pattern":`+p+`}]}]}]`)
		if !strings.Contains(msg, `"slug" pattern`) || !strings.Contains(msg, "lookaround") {
			t.Fatal(msg)
		}
	}
	valid(t, `{"content":[{"name":"posts","path":"src/content/posts","fields":[{"name":"sku","type":"string","pattern":{"regex":"^[A-Z]{2}-\\d{3}$","message":"m"}}]}]}`)
}

func TestArrayItemsAreCheckedLikeOtherFields(t *testing.T) {
	msg := contentErr(t, `[{"name":"posts","path":"src/content/posts","fields":[{"name":"faq","type":"array","items":{"type":"object","fields":[{"name":"slug","type":"string","pattern":"^(?!admin)[a-z]+$"}]}}]}]`)
	if !strings.Contains(msg, `"slug" pattern`) {
		t.Fatal(msg)
	}
	msg = contentErr(t, `[{"name":"posts","path":"src/content/posts","fields":[{"name":"tags","type":"array","items":{"type":"string","pattern":"(?!x)"}}]}]`)
	if !strings.Contains(msg, `"tags" pattern`) {
		t.Fatal(msg)
	}
	valid(t, `{"content":[{"name":"posts","path":"src/content/posts","fields":[{"name":"tags","type":"array","items":{"type":"string"}}]}]}`)
}

func TestContentGroupNestsItemsOrContent(t *testing.T) {
	for _, key := range []string{"items", "content"} {
		s := valid(t, `{"content":[{"name":"docs","label":"Docs","type":"group","`+key+`":[{"name":"guides","path":"src/content/guides"}]},{"name":"posts","path":"src/content/posts"}]}`)
		g := s.content[0]
		if nodeType(g) != "group" || getStr(g, "label") != "Docs" || !reflect.DeepEqual(nodeNames(children(g)), []string{"guides"}) {
			t.Fatal(key, toJSON(g, ""))
		}
		if leaves := nodeNames(flattenContent(s.content)); !reflect.DeepEqual(leaves, []string{"guides", "posts"}) {
			t.Fatal(leaves)
		}
	}
}

func TestContentGroupKeepsTheKeyItWasWrittenWith(t *testing.T) {
	for key, other := range map[string]string{"items": "content", "content": "items"} {
		g := valid(t, `{"content":[{"name":"docs","type":"group","`+key+`":[{"name":"guides","path":"a"}]}]}`).content[0]
		if !g.Has(key) || g.Has(other) {
			t.Fatal(key, toJSON(g, ""))
		}
	}
}

func TestContentGroupsNestInsideGroups(t *testing.T) {
	s := valid(t, `{"content":[{"name":"docs","type":"group","items":[{"name":"api","type":"group","content":[{"name":"endpoints","path":"src/content/endpoints"}]},{"name":"guides","path":"src/content/guides"}]}]}`)
	if leaves := nodeNames(flattenContent(s.content)); !reflect.DeepEqual(leaves, []string{"endpoints", "guides"}) {
		t.Fatal(leaves)
	}
}

func TestContentNamesAreUniqueAcrossGroups(t *testing.T) {
	if m := contentErr(t, `[{"name":"posts","path":"a"},{"name":"docs","type":"group","items":[{"name":"posts","path":"b"}]}]`); !strings.Contains(m, `duplicate name "posts"`) {
		t.Fatal(m)
	}
	if m := contentErr(t, `[{"name":"docs","type":"group","items":[{"name":"docs","path":"b"}]}]`); !strings.Contains(m, `duplicate name "docs"`) {
		t.Fatal(m)
	}
}

func contentErrIs(t *testing.T, cases map[string]string) {
	t.Helper()
	for node, want := range cases {
		if got := contentErr(t, "["+node+"]"); got != want {
			t.Fatalf("%s: %q, want %q", node, got, want)
		}
	}
}

func TestContentGroupRejectsPathFieldsAndBothKeys(t *testing.T) {
	contentErrIs(t, map[string]string{
		`{"name":"docs","type":"group","path":"a","items":[]}`:          `"docs" group must not have a path`,
		`{"name":"docs","type":"group","fields":[],"items":[]}`:         `"docs" group must not have fields`,
		`{"name":"docs","type":"group","items":[],"content":[]}`:        `"docs" group lists its entries under items or content, not both`,
		`{"name":"docs","type":"group","items":"x"}`:                    `"docs" group items must be a list`,
		`{"name":"posts","path":"a","items":[{"name":"x","path":"b"}]}`: `"posts" only a group can nest entries; set type: group`,
	})
}

func TestContentGroupRejectsPathAndFieldsKeysEvenWhenEmpty(t *testing.T) {
	contentErrIs(t, map[string]string{
		`{"name":"docs","type":"group","path":"","items":[]}`:     `"docs" group must not have a path`,
		`{"name":"docs","type":"group","path":null,"items":[]}`:   `"docs" group must not have a path`,
		`{"name":"docs","type":"group","fields":null,"items":[]}`: `"docs" group must not have fields`,
	})
}

func TestContentGroupRejectsCollectionOnlyKeys(t *testing.T) {
	for _, key := range []string{"kind", "pattern", "format", "delimiters", "subfolders", "exclude", "filename", "list", "operations", "preview", "singleton", "view"} {
		contentErrIs(t, map[string]string{
			`{"name":"docs","type":"group","items":[],"` + key + `":"x"}`: `"docs" group must not have ` + key + `: a group is only a sidebar heading`,
		})
	}
}

func TestContentGroupRejectsI18nAndChecksTranslatedCollectionsInsideIt(t *testing.T) {
	contentErrIs(t, map[string]string{`{"name":"docs","type":"group","i18n":true,"items":[]}`: `"docs" group must not have i18n: a group is only a sidebar heading`})
	guides := `{"name":"guides","path":"src/content/guides","i18n":{"locales":["en","fr"],"path":{"type":"zip"}}}`
	nested := contentErr(t, `[{"name":"docs","type":"group","items":[`+guides+`]}]`)
	flat := contentErr(t, `[`+guides+`]`)
	if nested != flat || !strings.HasPrefix(nested, `"guides"`) || !strings.Contains(nested, "i18n.path.type") {
		t.Fatal(nested, flat)
	}
}

func TestContentReportsTheFirstBadTranslatedCollection(t *testing.T) {
	m := contentErr(t, `[{"name":"a","path":"src/content/a","i18n":{"locales":["en","fr"],"path":{"type":"zip"}}},
		{"name":"b","path":"src/content/b","i18n":{"locales":["en"],"scheme":"other"}}]`)
	if !strings.HasPrefix(m, `"a"`) {
		t.Fatal(m)
	}
}

func TestContentGroupKeepsUnknownKeys(t *testing.T) {
	if s := valid(t, `{"content":[{"name":"docs","type":"group","icon":"book","items":[]}]}`); getStr(s.content[0], "name") != "docs" {
		t.Fatal(s.content)
	}
}

func TestContentGroupChildErrorsNameTheChild(t *testing.T) {
	contentErrIs(t, map[string]string{`{"name":"docs","type":"group","items":[{"name":"guides"}]}`: `"guides" needs a path`})
}

func TestContentKeepsIconsAndCreateLabels(t *testing.T) {
	s := valid(t, `{"content":[{"name":"news","path":"src/content/news","icon":"News01","create":{"label":"Add a newsletter"}},
		{"name":"about","type":"file","path":"src/data/about.json","icon":"Unknown"},
		{"name":"media","type":"group","icon":"Image01","items":[{"name":"photos","path":"src/content/photos","icon":"Camera01"}]}]}`)
	news := s.content[0]
	if getStr(news, "icon") != "News01" || dig(news, "create", "label") != "Add a newsletter" || getStr(s.content[1], "icon") != "Unknown" ||
		getStr(s.content[2], "icon") != "Image01" {
		t.Fatal(toJSON(s.content, ""))
	}
	photos := children(s.content[2])[0]
	if getStr(photos, "icon") != "Camera01" || photos.Has("create") {
		t.Fatal(toJSON(photos, ""))
	}
	eqJSON(t, news.V("create"), `{"label":"Add a newsletter"}`)
}

func TestContentRejectsBadIconsAndCreateLabels(t *testing.T) {
	contentErrIs(t, map[string]string{
		`{"name":"news","path":"a","icon":3}`:                                `"news" icon must be a Hugeicons name`,
		`{"name":"news","path":"a","icon":""}`:                               `"news" icon must be a Hugeicons name`,
		`{"name":"news","path":"a","create":"Add"}`:                          `"news" create must be an object`,
		`{"name":"news","path":"a","create":{"label":1}}`:                    `"news" create.label must be text`,
		`{"name":"news","path":"a","create":{"label":""}}`:                   `"news" create.label must be text`,
		`{"name":"docs","type":"group","icon":false,"items":[]}`:             `"docs" icon must be a Hugeicons name`,
		`{"name":"docs","type":"group","create":{"label":"Add"},"items":[]}`: `"docs" group must not have create: a group is only a sidebar heading`,
	})
}

func TestComponentsParsesObject(t *testing.T) {
	if s := load(t, "orso.json", `{"components":{"seo":{"type":"object","fields":[{"name":"title","type":"string"}]}}}`); !s.components.Has("seo") {
		t.Fatal(toJSON(s.components, ""))
	}
}

func fieldError(t *testing.T, field string) string {
	_, errs := validate(t, `{"content":[{"name":"posts","path":"src/content/posts","fields":[`+field+`]}]}`)
	return errs["content"]
}

func TestContentAcceptsListAndOptionsSpellings(t *testing.T) {
	for _, f := range []string{
		`{"name":"tags","type":"string","list":true}`,
		`{"name":"faq","type":"object","fields":[],"list":{"min":1,"max":3,"collapsible":{"collapsed":true,"summary":"{index}"}}}`,
		`{"name":"faq","type":"array","min":0,"max":2,"collapsible":true,"items":{"type":"string"}}`,
		`{"name":"kind","type":"select","options":{"values":["a"],"multiple":true}}`,
		`{"name":"author","type":"reference","options":{"collection":"people"}}`,
	} {
		if e := fieldError(t, f); e != "" {
			t.Fatal(f, e)
		}
	}
}

func TestContentRejectsBadListAndOptions(t *testing.T) {
	for f, want := range map[string]string{
		`{"name":"t","type":"string","list":"yes"}`:                 "list must be",
		`{"name":"t","type":"string","list":{"min":-1}}`:            "min must be",
		`{"name":"t","type":"string","list":{"min":3,"max":2}}`:     "min must not be more than max",
		`{"name":"t","type":"array","max":"2"}`:                     "max must be",
		`{"name":"t","type":"string","list":{"collapsible":"no"}}`:  "collapsible must be",
		`{"name":"t","type":"select","options":["a"]}`:              "options must be",
		`{"name":"t","type":"select","options":{"values":"a"}}`:     "values must be",
		`{"name":"t","type":"select","options":{"multiple":"yes"}}`: "multiple must be",
	} {
		if e := fieldError(t, f); !strings.Contains(e, want) {
			t.Fatal(f, e)
		}
	}
}

func TestContentRejectsFieldWithTypeAndComponent(t *testing.T) {
	errs := invalid(t, `{"content":[{"name":"posts","path":"src/content/posts","fields":[{"name":"seo","type":"object","component":"seo"}]}],
		"components":{"seo":{"type":"object","fields":[]}}}`)
	if _, ok := errs["content"]; !ok {
		t.Fatal(errs)
	}
}

func TestContentRejectsMissingComponentRef(t *testing.T) {
	if m := contentErr(t, `[{"name":"posts","path":"src/content/posts","fields":[{"name":"seo","component":"missing"}]}]`); !strings.Contains(m, "missing") {
		t.Fatal(m)
	}
}

func TestContentRejectsComponentCycle(t *testing.T) {
	errs := invalid(t, `{"components":{"a":{"type":"object","fields":[{"name":"b","component":"b"}]},"b":{"type":"object","fields":[{"name":"a","component":"a"}]}},
		"content":[{"name":"posts","path":"src/content/posts","fields":[{"name":"x","component":"a"}]}]}`)
	_, c := errs["content"]
	_, k := errs["components"]
	if !c && !k {
		t.Fatal(errs)
	}
}

func TestRootNeedsNoAstroConfigButMustBeAFolderInsideTheProject(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "apps/web/package.json"), "{}\n")
	write(t, filepath.Join(dir, "file.txt"), "x")
	if s, errs := validateSettings(dir, fobj(`{"root":"apps/web"}`)); len(errs) != 0 || s.root != "apps/web" {
		t.Fatal(errs)
	}
	for root, want := range map[string]string{
		"../" + filepath.Base(t.TempDir()): "must stay inside the project",
		"missing":                          "does not exist",
		"file.txt":                         "must be a directory",
	} {
		if _, errs := validateSettings(dir, fobj(`{"root":"`+root+`"}`)); errs["root"] != want {
			t.Fatal(root, errs)
		}
	}
}
