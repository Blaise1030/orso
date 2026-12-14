package content

// Port of the remaining #[cfg(test)] tests in src/content/shape.rs.

import (
	"strings"
	"testing"
	"time"
)

var marchFirst = time.Unix(1_772_355_907, 0) // 2026-03-01 09:05:07 UTC

func fobj(s string) *Obj { return asObj(js(s)) }

func TestFilenameTemplateUsesPrimaryAndDate(t *testing.T) {
	now := time.Unix(1_764_374_400, 0)
	m := fobj(`{"title":"Hello World"}`)
	id := filenameID("{year}-{month}-{day}-{primary}.md", ".md", strp("title"), "untitled", m, now)
	if !strings.HasSuffix(id, "-hello-world") || strings.HasSuffix(id, ".md") {
		t.Fatal(id)
	}
	if !validRelID(filenameID("{year}/{primary}", "", strp("title"), "untitled", m, now), true) {
		t.Fatal("invalid")
	}
}

func TestFilenameFillsTimePartsAndFieldsByEitherName(t *testing.T) {
	m := fobj(`{"title":"Hello World","category":"News / Updates"}`)
	id := func(tpl string) string { return filenameID(tpl, ".md", strp("title"), "untitled", m, marchFirst) }
	if got := id("{year}{month}{day}-{hour}{minute}{second}-{primary}.md"); got != "20260301-090507-hello-world" {
		t.Fatal(got)
	}
	if got := id("{fields.category}/{category}-{slug}.md"); got != "news-updates/news-updates-hello-world" {
		t.Fatal(got)
	}
}

func TestFilenamePrimaryIsViewPrimaryElseTitleNameOrLabel(t *testing.T) {
	id := func(primary *string, v string) string {
		return filenameID("{primary}.md", ".md", primary, "untitled", fobj(v), marchFirst)
	}
	for _, c := range []struct {
		p       *string
		v, want string
	}{
		{nil, `{"name":"Ada Lovelace"}`, "ada-lovelace"}, {nil, `{"label":"Big Sale","name":""}`, "big-sale"},
		{nil, `{"title":"T","name":"N"}`, "t"}, {nil, `{"name":"N","label":"L"}`, "n"},
		{strp("sku"), `{"title":"T","sku":"AB-1"}`, "ab-1"}, {nil, `{}`, "untitled"},
	} {
		if got := id(c.p, c.v); got != c.want {
			t.Fatal(c.v, got)
		}
	}
}

func TestFilenameWithALeadingSlashStartsFromTheCollectionRoot(t *testing.T) {
	if got := filenameID("/{year}/{primary}.md", ".md", strp("title"), "untitled", fobj(`{"title":"Hello"}`), marchFirst); got != "2026/hello" {
		t.Fatal(got)
	}
}

func TestFilenameKeepsAnEmptyGeneratedSegmentSoItIsRefused(t *testing.T) {
	id := filenameID("{fields.missing}/{primary}.md", ".md", strp("title"), "untitled", fobj(`{"title":"Hi"}`), marchFirst)
	if validRelID(id, true) {
		t.Fatal(id)
	}
}

func TestFilenameTemplatesWithUnusableSegmentsAreRejected(t *testing.T) {
	for _, ok := range []string{"{primary}.md", "/{year}/{primary}.md", "{primary}/_index.md", "{year}-{month}-{day}-{primary}.md"} {
		if _, err := filenameSpecOf(ok); err != nil {
			t.Fatal(ok, err)
		}
	}
	for _, bad := range []string{"//{primary}.md", "a\\{primary}.md", "../{primary}.md", "a/./{primary}.md", "a//{primary}.md", "{primary}/", "/"} {
		if _, err := filenameSpecOf(bad); err == nil {
			t.Fatal(bad)
		}
		if _, err := filenameSpecOf(obj("template", bad, "field", "create")); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestPreviewLinkFillsSlugAndFields(t *testing.T) {
	m := fobj(`{"category":"news"}`)
	if got, err := previewLink("/blog/{category}/{slug}/", "welcome", strp("title"), m, time.Unix(0, 0)); err != nil || got != "/blog/news/welcome/" {
		t.Fatal(got, err)
	}
	if _, err := previewLink("/../etc", "a", nil, m, time.Unix(0, 0)); err == nil {
		t.Fatal("accepted")
	}
}

func retained(t *testing.T, schema, value, want string) {
	t.Helper()
	v := js(value)
	retainSchema(js(schema), v)
	eqJSON(t, v, want)
}

func TestRetainSchemaDropsUnknownKeys(t *testing.T) {
	retained(t, `{"type":"object","properties":{"title":{"type":"string"}}}`, `{"title":"Hi","extra":1}`, `{"title":"Hi"}`)
}

func TestRetainSchemaKeepsHiddenKeysAtEveryLevel(t *testing.T) {
	retained(t, `{"type":"object","hiddenKeys":["legacyId"],"properties":{"title":{"type":"string"},
		"seo":{"type":"object","hiddenKeys":["tracking"],"properties":{"title":{"type":"string"}}},
		"blocks":{"type":"array","items":{"type":"union","discriminator":"type","variants":[{"type":"object","hiddenKeys":["key"],"properties":{"type":{"type":"literal","values":["hero"]}}}]}}}}`,
		`{"title":"Hi","legacyId":42,"extra":1,"seo":{"title":"S","tracking":"t","junk":true},"blocks":[{"type":"hero","key":"k","junk":1}]}`,
		`{"title":"Hi","legacyId":42,"seo":{"title":"S","tracking":"t"},"blocks":[{"type":"hero","key":"k"}]}`)
}

const heroUnion = `{"type":"object","properties":{"hero":{"type":"union","discriminator":"type","variants":[
	{"type":"object","properties":{"type":{"type":"literal","values":["image"]},"media":{"type":"object","properties":{"src":{},"alt":{}}}}},
	{"type":"object","properties":{"type":{"type":"literal","values":["video"]},"media":{"type":"object","properties":{"url":{}}}}}]}}}`

func TestRetainSchemaChecksAUnionAgainstItsOwnVariant(t *testing.T) {
	retained(t, heroUnion, `{"hero":{"type":"image","media":{"src":"a.png","alt":"A","url":"x"}}}`, `{"hero":{"type":"image","media":{"src":"a.png","alt":"A"}}}`)
}

func TestRetainSchemaLeavesAUnionValueOfNoKnownVariantAlone(t *testing.T) {
	retained(t, heroUnion, `{"hero":{"type":"gallery","items":3}}`, `{"hero":{"type":"gallery","items":3}}`)
}

func TestTomlObjectRoundTrips(t *testing.T) {
	rendered := must(renderDocument("toml", nil, nil, js(`{"title":"Hi","n":2}`), ""))
	parsed, _ := parseDocument("toml", nil, nil, rendered)
	if dig(parsed, "title") != "Hi" || toJSON(dig(parsed, "n"), "") != "2" {
		t.Fatal(rendered, wire(parsed))
	}
}

func localeCase(t *testing.T, schema, stored, edited, projected, merged string) {
	t.Helper()
	eqJSON(t, projectLocale(js(schema), js(stored), "fr"), projected)
	eqJSON(t, mergeLocale(js(schema), js(stored), js(edited), "fr"), merged)
}

func TestLocalizedFieldIsAMapOfLocaleToValue(t *testing.T) {
	localeCase(t, `{"type":"object","properties":{"title":{"type":"string","localized":true},"price":{"type":"number"}}}`,
		`{"title":{"en":"Red mug","fr":"Mug rouge"},"price":12}`, `{"title":"Mug rouge","price":15}`,
		`{"title":"Mug rouge","price":12}`, `{"title":{"en":"Red mug","fr":"Mug rouge"},"price":15}`)
}

func TestLocalizedObjectIsAMapOfLocaleToObject(t *testing.T) {
	localeCase(t, `{"type":"object","properties":{"hero":{"type":"object","localized":true,"properties":{"title":{"type":"string"}}}}}`,
		`{"hero":{"en":{"title":"Hi"},"fr":{"title":"Bonjour"}}}`, `{"hero":{"title":"Salut"}}`,
		`{"hero":{"title":"Bonjour"}}`, `{"hero":{"en":{"title":"Hi"},"fr":{"title":"Salut"}}}`)
}

func TestLocalizedListIsAMapOfLocaleToArray(t *testing.T) {
	localeCase(t, `{"type":"object","properties":{"tags":{"type":"array","localized":true,"items":{"type":"string"}}}}`,
		`{"tags":{"en":["a","b"],"fr":["x"]}}`, `{"tags":["x","y"]}`,
		`{"tags":["x"]}`, `{"tags":{"en":["a","b"],"fr":["x","y"]}}`)
}

func TestLocalizedEntryIsAMapOfLocaleToFields(t *testing.T) {
	localeCase(t, `{"type":"object","localized":true,"properties":{"title":{"type":"string"},"price":{"type":"number"}}}`,
		`{"en":{"title":"Red mug","price":12},"fr":{"title":"Mug rouge","price":12}}`, `{"title":"Mug rouge","price":15}`,
		`{"title":"Mug rouge","price":12}`, `{"en":{"title":"Red mug","price":12},"fr":{"title":"Mug rouge","price":15}}`)
}

func TestNestedLocalizedIsRejected(t *testing.T) {
	if err := checkLocalizedFields(js(`[{"name":"title","type":"string","localized":true}]`)); err != nil {
		t.Fatal(err)
	}
	for name, fields := range map[string]string{
		`"title"`: `[{"name":"hero","type":"object","localized":true,"fields":[{"name":"title","type":"string","localized":true}]}]`,
		`"tag"`:   `[{"name":"tags","type":"array","localized":true,"items":{"name":"tag","type":"string","localized":true}}]`,
	} {
		err := checkLocalizedFields(js(fields))
		if err == nil || !strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "localized") {
			t.Fatal(name, err)
		}
	}
}

func TestRequiredLocalizedFieldNeedsEveryLanguage(t *testing.T) {
	schema := js(`{"type":"object","properties":{"title":{"type":"string","required":true,"notEmpty":true,"localized":true},
		"blurb":{"type":"string","required":false,"localized":true},"price":{"type":"number","required":true}}}`)
	locales := []string{"en", "fr"}
	for _, v := range []string{`{"title":{"en":"Red mug"},"price":12}`, `{"title":{"en":"Red mug","fr":""},"price":12}`} {
		eqJSON(t, localizedRequiredIssues(schema, js(v), locales), `[{"path":["title"],"message":"required"}]`)
	}
	if got := localizedRequiredIssues(schema, js(`{"title":{"en":"Red mug","fr":"Mug rouge"},"price":12}`), locales); len(got) != 0 {
		t.Fatal(wire(got))
	}
}
