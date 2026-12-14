package content

// Port of the #[cfg(test)] tests in src/content/i18n.rs.

import (
	"reflect"
	"testing"
)

func testRoot() *rootI18n {
	return must(rootConfig(js(`{"default":"en","locales":["en","fr","de"]}`)))
}

func cfg(path string) *CollectionI18n {
	return must(collectionConfig(testRoot(), js(`{"scheme":"files","path":`+path+`}`)))
}

// pathsAre checks pathFor(base, entry, locale) for each {entry, locale, want}.
func pathsAre(t *testing.T, c *CollectionI18n, base string, cases ...[3]string) {
	t.Helper()
	for _, k := range cases {
		if got := c.pathFor(base, k[0], k[1]); got != k[2] {
			t.Fatalf("pathFor(%s, %s, %s) = %s, want %s", base, k[0], k[1], got, k[2])
		}
	}
}

// classifies checks classify(base, path) for each {path, rel, locale}; rel "" means none.
func classifies(t *testing.T, c *CollectionI18n, base string, cases ...[3]string) {
	t.Helper()
	for _, k := range cases {
		rel, locale, ok := c.classify(base, k[0])
		if k[1] == "" {
			if ok {
				t.Fatalf("classify(%s) = %s %s, want none", k[0], rel, locale)
			}
			continue
		}
		if !ok || rel != k[1] || locale != k[2] {
			t.Fatalf("classify(%s) = %s %s %v, want %s %s", k[0], rel, locale, ok, k[1], k[2])
		}
	}
}

func TestRootNeedsLocalesAndADefaultAmongThem(t *testing.T) {
	r := testRoot()
	if r.Default != "en" || !reflect.DeepEqual(r.Locales, []string{"en", "fr", "de"}) {
		t.Fatal(r)
	}
	if first := must(rootConfig(js(`{"locales":["fr","en"]}`))); first.Default != "fr" {
		t.Fatal(first)
	}
	for _, bad := range []string{`{"default":"en"}`, `{"default":"es","locales":["en"]}`, `{"locales":["en","en"]}`, `{"locales":["english/us"]}`} {
		if _, err := rootConfig(js(bad)); err == nil {
			t.Fatal(bad)
		}
	}
	if _, err := rootConfig(js(`{"locales":["pt-BR","zh_Hant"]}`)); err != nil {
		t.Fatal(err)
	}
}

func TestFilenameSuffixOmitPutsTheLocaleBeforeTheExtension(t *testing.T) {
	c := cfg(`{"type":"filename","position":"suffix"}`)
	pathsAre(t, c, "content/pages", [3]string{"about.md", "en", "content/pages/about.md"}, [3]string{"about.md", "fr", "content/pages/about.fr.md"})
	classifies(t, c, "content/pages", [3]string{"content/pages/about.fr.md", "about.md", "fr"}, [3]string{"content/pages/about.md", "about.md", "en"},
		[3]string{"elsewhere/about.md"})
}

func TestFilenamePrefixWithASeparator(t *testing.T) {
	c := cfg(`{"type":"filename","position":"prefix","separator":"_"}`)
	pathsAre(t, c, "pages", [3]string{"guide/about.md", "de", "pages/guide/de_about.md"})
	classifies(t, c, "pages", [3]string{"pages/guide/de_about.md", "guide/about.md", "de"}, [3]string{"pages/guide/about.md", "guide/about.md", "en"})
}

func TestALocaleThatStartsAnotherDoesNotSwallowIt(t *testing.T) {
	c := must(collectionConfig(nil, js(`{"locales":["en","pt","pt-BR"],"path":{"position":"prefix","separator":"-"}}`)))
	classifies(t, c, "pages", [3]string{"pages/pt-BR-about.md", "about.md", "pt-BR"}, [3]string{"pages/pt-about.md", "about.md", "pt"})
}

func TestADottedNameThatIsNotALocaleIsItsOwnEntry(t *testing.T) {
	c := cfg(`{"type":"filename"}`)
	classifies(t, c, "content/pages", [3]string{"content/pages/about.es.md", "about.es.md", "en"})
	classifies(t, c, "pages", [3]string{"pages/notes.v2.md", "notes.v2.md", "en"})
}

func TestSuffixWithASeparatorAndExplicitPrefix(t *testing.T) {
	s := cfg(`{"type":"filename","separator":"-"}`)
	pathsAre(t, s, "pages", [3]string{"about.md", "fr", "pages/about-fr.md"})
	classifies(t, s, "pages", [3]string{"pages/about-fr.md", "about.md", "fr"})
	p := cfg(`{"type":"filename","position":"prefix","default":"explicit"}`)
	pathsAre(t, p, "pages", [3]string{"about.md", "en", "pages/en.about.md"})
	classifies(t, p, "pages", [3]string{"pages/en.about.md", "about.md", "en"}, [3]string{"pages/about.md"})
}

func TestExplicitDefaultNamesTheDefaultLocaleToo(t *testing.T) {
	c := cfg(`{"type":"filename","default":"explicit"}`)
	pathsAre(t, c, "pages", [3]string{"about.md", "en", "pages/about.en.md"})
	classifies(t, c, "pages", [3]string{"pages/about.en.md", "about.md", "en"}, [3]string{"pages/about.md"})
	if c.scanBase("pages") != "pages" {
		t.Fatal(c.scanBase("pages"))
	}
}

func TestFolderPositions(t *testing.T) {
	col := cfg(`{"type":"folder","position":"collection"}`)
	pathsAre(t, col, "docs", [3]string{"intro.md", "fr", "docs/fr/intro.md"})
	classifies(t, col, "docs", [3]string{"docs/fr/intro.md", "intro.md", "fr"}, [3]string{"docs/intro.md", "intro.md", "en"})
	root := cfg(`{"type":"folder","position":"root"}`)
	pathsAre(t, root, "src/docs", [3]string{"intro.md", "fr", "fr/src/docs/intro.md"}, [3]string{"intro.md", "en", "src/docs/intro.md"})
	classifies(t, root, "src/docs", [3]string{"fr/src/docs/intro.md", "intro.md", "fr"})
	parent := cfg(`{"type":"folder","position":"parent"}`)
	pathsAre(t, parent, "docs", [3]string{"guide/intro.md", "fr", "docs/guide/fr/intro.md"})
	classifies(t, parent, "docs", [3]string{"docs/guide/fr/intro.md", "guide/intro.md", "fr"}, [3]string{"docs/guide/intro.md", "guide/intro.md", "en"})
	custom := cfg(`{"type":"folder","position":"custom","template":"i18n/{locale}/docs"}`)
	pathsAre(t, custom, "docs", [3]string{"intro.md", "de", "i18n/de/docs/intro.md"}, [3]string{"intro.md", "en", "docs/intro.md"})
	classifies(t, custom, "docs", [3]string{"i18n/de/docs/intro.md", "intro.md", "de"})
}

func TestExplicitFoldersScanTheDefaultLocaleFolder(t *testing.T) {
	c := cfg(`{"type":"folder","position":"collection","default":"explicit"}`)
	pathsAre(t, c, "docs", [3]string{"intro.md", "en", "docs/en/intro.md"})
	classifies(t, c, "docs", [3]string{"docs/en/intro.md", "intro.md", "en"}, [3]string{"docs/intro.md"})
	if c.scanBase("docs") != "docs/en" {
		t.Fatal(c.scanBase("docs"))
	}
	if r := cfg(`{"type":"folder","position":"root","default":"explicit"}`); r.scanBase("docs") != "en/docs" {
		t.Fatal(r.scanBase("docs"))
	}
}

func TestNamesThatReadAsTranslationsAreReservedWithOmit(t *testing.T) {
	s := cfg(`{"type":"filename","separator":"-"}`)
	if !s.reserved("pages", "news-fr.md") || s.reserved("pages", "news.md") || s.reserved("pages", "news-france.md") {
		t.Fatal("suffix")
	}
	f := cfg(`{"type":"folder"}`)
	if !f.reserved("docs", "fr/intro.md") || f.reserved("docs", "guide/intro.md") {
		t.Fatal("folder")
	}
	if !cfg(`{"type":"folder","position":"parent"}`).reserved("docs", "guide/de/intro.md") {
		t.Fatal("parent")
	}
	if cfg(`{"type":"filename","separator":"-","default":"explicit"}`).reserved("pages", "news-fr.md") {
		t.Fatal("explicit")
	}
}

func TestCollectionOverridesRootLocalesAndDefault(t *testing.T) {
	c := must(collectionConfig(testRoot(), js(`{"locales":["en","fr"]}`)))
	if !reflect.DeepEqual(c.Locales, []string{"en", "fr"}) || c.Default != "en" {
		t.Fatal(c)
	}
	if c := must(collectionConfig(testRoot(), js(`{"locales":["fr","es"],"default":"es"}`))); c.Default != "es" {
		t.Fatal(c)
	}
	if _, err := collectionConfig(testRoot(), js(`{"locales":["fr","es"]}`)); err == nil {
		t.Fatal("root default outside locales accepted")
	}
	sh := must(collectionConfig(testRoot(), true))
	if !reflect.DeepEqual(sh.Locales, []string{"en", "fr", "de"}) || sh.rule != (pathRule{kind: "filename", position: "suffix", separator: "."}) {
		t.Fatal(sh)
	}
	if _, err := collectionConfig(nil, js(`{"scheme":"files"}`)); err == nil {
		t.Fatal("no locales accepted")
	}
	if _, err := collectionConfig(nil, js(`{"locales":["en","fr"]}`)); err != nil {
		t.Fatal(err)
	}
}

func TestFieldsSchemeKeepsOneFileForEveryLanguage(t *testing.T) {
	c := must(collectionConfig(testRoot(), js(`{"scheme":"fields"}`)))
	if c.Scheme != schemeFields {
		t.Fatal(c.Scheme)
	}
	pathsAre(t, c, "content/products", [3]string{"mug.md", "en", "content/products/mug.md"}, [3]string{"mug.md", "fr", "content/products/mug.md"})
	classifies(t, c, "content/products", [3]string{"content/products/mug.md", "mug.md", "en"})
}

func TestBadCollectionSettingsAreRefused(t *testing.T) {
	for _, bad := range []string{
		`{"scheme":"other"}`, `{"path":{"type":"zip"}}`, `{"path":{"type":"filename","position":"middle"}}`,
		`{"path":{"type":"filename","separator":"/"}}`, `{"path":{"type":"folder","position":"custom"}}`,
		`{"path":{"type":"folder","position":"custom","template":"../{locale}"}}`,
		`{"path":{"type":"folder","position":"custom","template":".git/{locale}"}}`,
		`{"path":{"type":"folder","position":"custom","template":"vendor/.GIT/{locale}"}}`,
		`{"path":{"type":"folder","position":"custom","template":"{locale}/.hg"}}`,
		`{"path":{"default":"sometimes"}}`, `"files"`,
	} {
		if _, err := collectionConfig(testRoot(), js(bad)); err == nil {
			t.Fatal(bad)
		}
	}
}
