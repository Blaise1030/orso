package content

// Port of tests/content/content_translations.rs.

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const (
	aboutEN = "---\ntitle: About us\n---\nWe make sites.\n"
	// aboutPost is valid for the fake dev server's fixture blog schema.
	aboutPost = "---\ntitle: About us\ndescription: Who we are\npubDate: \"2026-01-01\"\n---\nWe make sites.\n"
	aboutFR   = "---\ntitle: À propos\n---\nNous faisons des sites.\n"
	mugMD     = "---\ntitle:\n  en: Red mug\nprice: 12\n---\nA sturdy mug.\n"
)

func pagesYML(path string) string {
	return "i18n:\n  default: en\n  locales: [en, fr, de]\ncontent:\n  - name: pages\n    path: content/pages\n    pattern: \"*.md\"\n    kind: markdown\n    i18n:\n      scheme: files\n      path: " +
		path + "\n    fields:\n      - name: title\n        type: string\n"
}

const fieldsYML = "i18n:\n  default: en\n  locales: [en, fr]\ncontent:\n  - name: products\n    path: content/products\n    pattern: \"*.md\"\n    kind: markdown\n    i18n:\n      scheme: fields\n    fields:\n      - name: title\n        type: string\n        localized: true\n      - name: price\n        type: number\n"

type i18nEnv struct {
	*env
	collection string
}

// translationsEnv: a project with orso.yml yml and files, on a change; with preview, the
// collection is renamed `blog` and the fake dev server runs (rename checks rewritten entries).
func translationsEnv(t *testing.T, yml string, preview bool, files ...string) i18nEnv {
	dir := t.TempDir()
	gitInit(t, dir)
	collection := "pages"
	deps := Deps{}
	if preview {
		collection = "blog"
		deps.Previews = &previews{ep: fakeEndpoint(t)}
	}
	write(t, filepath.Join(dir, "astro.config.mjs"), "export default {}\n")
	write(t, filepath.Join(dir, "orso.yml"), strings.Replace(yml, "name: pages", "name: "+collection, 1))
	for i := 0; i+1 < len(files); i += 2 {
		write(t, filepath.Join(dir, files[i]), files[i+1])
	}
	run(t, dir, "add", "-A")
	run(t, dir, "commit", "-qm", "seed", "--allow-empty")
	run(t, dir, "checkout", "-q", "-b", "content/translate")
	return i18nEnv{envWith(t, dir, deps), collection}
}

func suffixEnv(t *testing.T) i18nEnv {
	return translationsEnv(t, pagesYML("{type: filename, position: suffix}"), false,
		"content/pages/about.md", aboutEN, "content/pages/about.fr.md", aboutFR)
}

func (e i18nEnv) readLocale(id, locale string) (int, any) {
	q := ""
	if locale != "" {
		q = "&locale=" + locale
	}
	return e.call("GET", "/api/content/entry?project=site&collection="+e.collection+"&id="+id+q, nil)
}

func (e i18nEnv) ids() []string {
	code, v := e.call("GET", "/api/content/entries?project=site&collection="+e.collection, nil)
	expect(e.t, code, v, 200)
	out := []string{}
	for _, x := range arr(dig(v, "entries")) {
		out = append(out, dig(x, "id").(string))
	}
	return out
}

func translationsOf(entry any) string {
	var out []string
	for _, t := range arr(dig(entry, "translations")) {
		out = append(out, dig(t, "locale").(string)+"="+toJSON(dig(t, "exists"), ""))
	}
	return strings.Join(out, " ")
}

func (e i18nEnv) translate(collection, locale string) (int, any) {
	return e.call("POST", "/api/content/entry/translation", obj("project", "site", "collection", collection,
		"id", "about", "locale", locale, "branch", e.branch()))
}

func errMsg(v any) string { s, _ := asStr(dig(v, "error", "message")); return s }

func TestCatalogListsOnlyDefaultFilesAndReportsLocales(t *testing.T) {
	e := suffixEnv(t)
	code, v := e.call("GET", "/api/content/collections?project=site", nil)
	expect(t, code, v, 200)
	eqJSON(t, dig(arr(dig(v, "collections"))[0], "i18n"), `{"default":"en","locales":["en","fr","de"],"scheme":"files"}`)
	if ids := e.ids(); !reflect.DeepEqual(ids, []string{"about"}) {
		t.Fatal(ids)
	}
}

func TestReadingAnEntryNamesItsLocaleAndWhichTranslationsExist(t *testing.T) {
	e := suffixEnv(t)
	code, en := e.readLocale("about", "")
	expect(t, code, en, 200)
	if dig(en, "locale") != "en" || dig(en, "path") != "content/pages/about.md" || translationsOf(en) != "en=true fr=true de=false" {
		t.Fatal(toJSON(en, ""))
	}
	code, fr := e.readLocale("about", "fr")
	expect(t, code, fr, 200)
	if dig(fr, "locale") != "fr" || dig(fr, "id") != "about" || dig(fr, "path") != "content/pages/about.fr.md" || dig(fr, "fields", "title") != "À propos" {
		t.Fatal(toJSON(fr, ""))
	}
	if code, _ := e.readLocale("about", "de"); code != 404 {
		t.Fatal(code)
	}
	if code, _ := e.readLocale("about", "xx"); code != 400 {
		t.Fatal(code)
	}
}

func TestSavingATranslationWritesOnlyItsFile(t *testing.T) {
	e := suffixEnv(t)
	_, fr := e.readLocale("about", "fr")
	code, v := e.call("PUT", "/api/content/entry", obj("project", "site", "collection", "pages", "id", "about", "locale", "fr",
		"branch", e.branch(), "hash", dig(fr, "hash"), "fields", obj("title", "À propos de nous")))
	expect(t, code, v, 200)
	if dig(v, "locale") != "fr" || !strings.Contains(e.file("content/pages/about.fr.md"), "À propos de nous") || e.file("content/pages/about.md") != aboutEN {
		t.Fatal(toJSON(v, ""))
	}
}

func TestCreatingATranslationCopiesTheDefaultAndCheckpointsIt(t *testing.T) {
	e := suffixEnv(t)
	before := e.head()
	code, v := e.translate("pages", "de")
	expect(t, code, v, 200)
	if dig(v, "locale") != "de" || dig(v, "path") != "content/pages/about.de.md" || dig(v, "fields", "title") != "About us" ||
		translationsOf(v) != "en=true fr=true de=true" {
		t.Fatal(toJSON(v, ""))
	}
	if e.file("content/pages/about.de.md") != aboutEN || e.head() == before || e.status() != "" {
		t.Fatal("not checkpointed")
	}
	for locale, status := range map[string]int{"fr": 409, "de": 409, "en": 400, "xx": 400} {
		if code, v := e.translate("pages", locale); code != status {
			t.Fatal(locale, code, toJSON(v, ""))
		}
	}
	if e.file("content/pages/about.fr.md") != aboutFR {
		t.Fatal("fr changed")
	}
}

func TestCreatingATranslationNeedsAChange(t *testing.T) {
	e := suffixEnv(t)
	run(t, e.dir, "checkout", "-q", "main")
	code, v := e.translate("pages", "de")
	if code != 409 || dig(v, "error", "code") != "CHANGE_REQUIRED" || e.exists("content/pages/about.de.md") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestFolderTranslationsRoundTrip(t *testing.T) {
	e := translationsEnv(t, pagesYML("{type: folder, position: collection}"), false,
		"content/pages/about.md", aboutEN, "content/pages/fr/about.md", aboutFR)
	if ids := e.ids(); !reflect.DeepEqual(ids, []string{"about"}) {
		t.Fatal(ids)
	}
	code, en := e.readLocale("about", "")
	if code != 200 || translationsOf(en) != "en=true fr=true de=false" {
		t.Fatal(code, toJSON(en, ""))
	}
	code, v := e.translate("pages", "de")
	if code != 200 || dig(v, "path") != "content/pages/de/about.md" || e.file("content/pages/de/about.md") != aboutEN {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestNewEntriesCannotTakeANameThatReadsAsATranslation(t *testing.T) {
	e := translationsEnv(t, pagesYML(`{type: filename, separator: "-"}`), false, "content/pages/about.md", aboutEN)
	code, v := e.call("POST", "/api/content/entry", obj("project", "site", "collection", "pages", "slug", "news-fr",
		"branch", e.branch(), "fields", obj("title", "News"), "body", ""))
	if code != 400 || !strings.Contains(errMsg(v), "translation") || e.exists("content/pages/news-fr.md") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestInvalidI18nSettingsAreReported(t *testing.T) {
	e := translationsEnv(t, pagesYML("{type: zip}"), false, "content/pages/about.md", aboutEN)
	code, v := e.call("GET", "/api/content/collections?project=site", nil)
	if code != 400 || !strings.Contains(errMsg(v), "i18n.path.type") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestExplicitDefaultEntriesCanBeRenamedAndDeleted(t *testing.T) {
	e := translationsEnv(t, pagesYML("{type: filename, default: explicit}"), true,
		"content/pages/about.en.md", aboutPost, "content/pages/about.fr.md", aboutPost)
	if ids := e.ids(); !reflect.DeepEqual(ids, []string{"about"}) {
		t.Fatal(ids)
	}
	code, v := e.call("POST", "/api/content/entry/impact", obj("project", "site", "collection", e.collection, "id", "about"))
	expect(t, code, v, 200)
	code, v = e.rename(e.collection, "about", "info")
	expect(t, code, v, 200)
	if e.file("content/pages/info.en.md") != aboutPost || e.exists("content/pages/about.en.md") {
		t.Fatal("not renamed")
	}
	code, v = e.delete(e.collection, "info")
	if code != 200 || e.exists("content/pages/info.en.md") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestRenamingCannotTakeANameThatReadsAsATranslation(t *testing.T) {
	e := translationsEnv(t, pagesYML(`{type: filename, separator: "-"}`), true, "content/pages/about.md", aboutPost)
	code, v := e.rename(e.collection, "about", "news-fr")
	if code != 400 || !strings.Contains(errMsg(v), "translation") || !e.exists("content/pages/about.md") || e.exists("content/pages/news-fr.md") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestACollectionUsesItsOwnLanguagesOverTheRoot(t *testing.T) {
	yml := strings.Replace(pagesYML("{type: filename}"), "      scheme: files\n", "      scheme: files\n      locales: [es, fr, it]\n      default: es\n", 1)
	e := translationsEnv(t, yml, false, "content/pages/about.md", aboutEN, "content/pages/about.fr.md", aboutFR)
	code, v := e.call("GET", "/api/content/collections?project=site", nil)
	expect(t, code, v, 200)
	eqJSON(t, dig(arr(dig(v, "collections"))[0], "i18n"), `{"default":"es","locales":["es","fr","it"],"scheme":"files"}`)
	if ids := e.ids(); !reflect.DeepEqual(ids, []string{"about"}) {
		t.Fatal(ids)
	}
	code, about := e.readLocale("about", "")
	if code != 200 || dig(about, "locale") != "es" || translationsOf(about) != "es=true fr=true it=false" {
		t.Fatal(code, toJSON(about, ""))
	}
	if code, _ := e.readLocale("about", "de"); code != 400 {
		t.Fatal(code)
	}
	code, v = e.translate("pages", "it")
	if code != 200 || e.file("content/pages/about.it.md") != aboutEN {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestATemplateIntoVersionControlMetadataIsRefused(t *testing.T) {
	e := translationsEnv(t, pagesYML(`{type: folder, position: custom, template: ".git/{locale}"}`), false, "content/pages/about.md", aboutEN)
	code, v := e.call("GET", "/api/content/collections?project=site", nil)
	if code != 400 || !strings.Contains(errMsg(v), "i18n.path.template") || e.exists(".git/fr") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestFieldsSchemeCatalogReportsSchemeAndRefusesCreateTranslation(t *testing.T) {
	e := translationsEnv(t, fieldsYML, false, "content/products/mug.md", mugMD)
	code, v := e.call("GET", "/api/content/collections?project=site", nil)
	expect(t, code, v, 200)
	eqJSON(t, dig(arr(dig(v, "collections"))[0], "i18n"), `{"default":"en","locales":["en","fr"],"scheme":"fields"}`)
	code, v = e.call("POST", "/api/content/entry/translation", obj("project", "site", "collection", "products", "id", "mug", "locale", "fr", "branch", e.branch()))
	if code != 400 || !strings.Contains(errMsg(v), "one file") {
		t.Fatal(code, toJSON(v, ""))
	}
}

func TestFieldsSchemeSaveRefusesARequiredLocaleGap(t *testing.T) {
	e := translationsEnv(t, fieldsYML, false, "content/products/mug.md", mugMD)
	entry := e.read("products", "mug")
	code, v := e.call("PUT", "/api/content/entry", obj("project", "site", "collection", "products", "id", "mug", "branch", e.branch(),
		"hash", dig(entry, "hash"), "fields", js(`{"title":{"en":"Red mug"},"price":12}`)))
	if code != 422 || !contains(detailPaths(v), `["title"]`) {
		t.Fatal(code, toJSON(v, ""))
	}
}
