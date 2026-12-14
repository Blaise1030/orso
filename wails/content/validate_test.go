package content

// Port of the tests in src/content/validate.rs.

import (
	"errors"
	"testing"

	"github.com/Blaise1030/orso/wails/platform"
)

const productSchema = `{"type":"object","properties":{
  "sku":{"type":"string","required":true,"notEmpty":true,"pattern":"^[A-Z]{2}-[0-9]{3}$","patternMessage":"Use two capitals, a dash and three digits"},
  "note":{"type":"string","required":false,"pattern":"^x"},
  "seo":{"type":"object","required":true,"properties":{"title":{"type":"string","required":true,"notEmpty":true},"slug":{"type":"string","required":false,"pattern":"^[a-z-]+$"}}},
  "faq":{"type":"array","required":false,"items":{"type":"object","required":true,"properties":{"question":{"type":"string","required":true,"notEmpty":true}}}},
  "blocks":{"type":"array","required":false,"items":{"type":"union","required":true,"discriminator":"type","variants":[{"type":"object","properties":{
    "type":{"type":"literal","required":true,"values":["hero"]},"heading":{"type":"string","required":true,"notEmpty":true}}}]}}}}`

func issuesOf(t *testing.T, schema, fields, want string) {
	t.Helper()
	eqJSON(t, fieldIssues(js(schema), asObj(js(fields))), want)
}

func TestValidNestedContentPasses(t *testing.T) {
	issuesOf(t, productSchema, `{"sku":"AB-123","seo":{"title":"Hi","slug":"hi"},"faq":[{"question":"Why?"}],"blocks":[{"type":"hero","heading":"Hello"}]}`, `[]`)
}

func TestNestedRequiredEmptyOrMissingIsReportedAtItsPath(t *testing.T) {
	want := `[{"path":["seo","title"],"message":"required"}]`
	issuesOf(t, productSchema, `{"sku":"AB-123","seo":{"title":""}}`, want)
	issuesOf(t, productSchema, `{"sku":"AB-123","seo":{}}`, want)
}

func TestPatternFailureUsesTheCustomMessage(t *testing.T) {
	issuesOf(t, productSchema, `{"sku":"abc","seo":{"title":"Hi"}}`, `[{"path":["sku"],"message":"Use two capitals, a dash and three digits"}]`)
}

func TestNestedPatternIsCheckedAndOptionalEmptyValuesPass(t *testing.T) {
	issuesOf(t, productSchema, `{"sku":"AB-123","note":"","seo":{"title":"Hi","slug":"Not OK"}}`, `[{"path":["seo","slug"],"message":"does not match the pattern"}]`)
}

func TestListAndBlockItemsReportIndexedPaths(t *testing.T) {
	issuesOf(t, productSchema, `{"sku":"AB-123","seo":{"title":"Hi"},"faq":[{"question":"Why?"},{"question":""}],"blocks":[{"type":"hero","heading":""}]}`,
		`[{"path":["faq",1,"question"],"message":"required"},{"path":["blocks",0,"heading"],"message":"required"}]`)
}

func TestAFieldRequiredByDefaultMayBeEmptyButNotMissing(t *testing.T) {
	schema := `{"type":"object","properties":{"summary":{"type":"string","required":true}}}`
	issuesOf(t, schema, `{"summary":""}`, `[]`)
	issuesOf(t, schema, `{}`, `[{"path":["summary"],"message":"required"}]`)
}

func TestListLimitsAreCheckedOnSave(t *testing.T) {
	schema := `{"type":"object","properties":{"faq":{"type":"array","required":true,"minItems":1,"maxItems":2,"items":{"type":"string","required":true}}}}`
	issuesOf(t, schema, `{"faq":[]}`, `[{"path":["faq"],"message":"add at least 1 item"}]`)
	issuesOf(t, schema, `{"faq":["a","b","c"]}`, `[{"path":["faq"],"message":"use at most 2 items"}]`)
	issuesOf(t, schema, `{"faq":["a"]}`, `[]`)
	issuesOf(t, `{"type":"object","properties":{"faq":{"type":"array","required":true,"minItems":3,"items":{"type":"string"}}}}`, `{"faq":["a"]}`,
		`[{"path":["faq"],"message":"add at least 3 items"}]`)
}

func TestValidateFieldsRefusesWithInvalidSchemaDetails(t *testing.T) {
	var e *platform.Error
	err := validateFields(js(productSchema), asObj(js(`{"sku":"abc","seo":{"title":""}}`)))
	if !errors.As(err, &e) || e.Reason != "invalid_schema" || e.Status != 422 {
		t.Fatal(err)
	}
	if d, _ := e.Details.([]any); len(d) != 2 {
		t.Fatal(e.Details)
	}
}

const roSchema = `{"type":"object","properties":{
  "title":{"type":"string"},"date":{"type":"date","readonly":true},
  "seo":{"type":"object","properties":{"canonical":{"type":"string","readonly":true},"summary":{"type":"string"}}},
  "meta":{"type":"object","readonly":true,"properties":{"id":{"type":"string"}}},
  "links":{"type":"array","items":{"type":"object","properties":{"url":{"type":"string","readonly":true},"label":{"type":"string"}}}},
  "tags":{"type":"array","readonly":true,"items":{"type":"string"}}}}`

const roOld = `{"title":"A","date":"2026-01-01","seo":{"canonical":"c","summary":"s"},"meta":{"id":"1"},"links":[{"url":"u","label":"l"}],"tags":["a"]}`

// with returns roOld (or base) with the top-level keys of patch replaced; null removes a key.
func with(base, patch string) any {
	o := asObj(js(base))
	p := asObj(js(patch))
	for _, k := range p.Keys() {
		if p.V(k) == nil {
			o.Delete(k)
		} else {
			o.Set(k, p.V(k))
		}
	}
	return o
}

func readonlyErr(t *testing.T, schema string, old, new any, want string) {
	t.Helper()
	var e *platform.Error
	err := checkReadonly(js(schema), old, new)
	if want == "" {
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	if !errors.As(err, &e) || e.Reason != "read_only" || e.Message != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}

func TestReadonlyUnchangedValuesPass(t *testing.T) {
	readonlyErr(t, roSchema, js(roOld), with(roOld, `{"title":"B","seo":{"canonical":"c","summary":"t"},"links":[{"url":"u","label":"m"}]}`), "")
}

func TestReadonlyTopLevelChangeIsRefusedWithItsName(t *testing.T) {
	readonlyErr(t, roSchema, js(roOld), with(roOld, `{"date":"2027-01-01"}`), "date is read-only")
}

func TestReadonlyRemovedOrAddedValueIsAChange(t *testing.T) {
	readonlyErr(t, roSchema, js(roOld), with(roOld, `{"date":null}`), "date is read-only")
	readonlyErr(t, roSchema, with(roOld, `{"date":null}`), js(roOld), "date is read-only")
}

func TestReadonlyNestedFieldIsCheckedAtItsPath(t *testing.T) {
	readonlyErr(t, roSchema, js(roOld), with(roOld, `{"seo":{"canonical":"d","summary":"s"}}`), "seo.canonical is read-only")
}

func TestReadonlyIsInheritedByFieldsOfAReadonlyObject(t *testing.T) {
	readonlyErr(t, roSchema, js(roOld), with(roOld, `{"meta":{"id":"2"}}`), "meta is read-only")
}

func TestReadonlyFieldInListItemsIsCheckedPerItem(t *testing.T) {
	readonlyErr(t, roSchema, js(roOld), with(roOld, `{"links":[{"url":"v","label":"l"}]}`), "links.0.url is read-only")
	// A new item may set its own value.
	readonlyErr(t, roSchema, js(roOld), with(roOld, `{"links":[{"url":"u","label":"l"},{"url":"w","label":"x"}]}`), "")
}

func TestReadonlyFieldOfAUnionVariantIsChecked(t *testing.T) {
	schema := `{"type":"object","properties":{"blocks":{"type":"array","items":{"type":"union","discriminator":"type","variants":[
	  {"type":"object","properties":{"type":{"type":"literal","values":["hero"]},"id":{"type":"string","readonly":true}}},
	  {"type":"object","properties":{"type":{"type":"literal","values":["copy"]},"text":{"type":"string"}}}]}}}}`
	old := js(`{"blocks":[{"type":"hero","id":"a"},{"type":"copy","text":"x"}]}`)
	readonlyErr(t, schema, old, js(`{"blocks":[{"type":"hero","id":"a"},{"type":"copy","text":"y"}]}`), "")
	readonlyErr(t, schema, old, js(`{"blocks":[{"type":"hero","id":"b"},{"type":"copy","text":"y"}]}`), "blocks.0.id is read-only")
}

func TestReadonlyChangesAreNamedTogether(t *testing.T) {
	err := checkReadonly(js(roSchema), js(roOld), with(roOld, `{"date":"2027-01-01","seo":{"canonical":"d","summary":"s"}}`))
	var e *platform.Error
	if !errors.As(err, &e) || e.Message != "date, seo.canonical are read-only" {
		t.Fatal(err)
	}
	eqJSON(t, dig(e.Details.([]any)[1], "path"), `["seo","canonical"]`)
}

func TestReadonlyListRefusesAddedAndRemovedItems(t *testing.T) {
	readonlyErr(t, roSchema, js(roOld), with(roOld, `{"tags":["a","b"]}`), "tags is read-only")
	readonlyErr(t, roSchema, js(roOld), with(roOld, `{"tags":[]}`), "tags is read-only")
}

const twoLinks = `{"title":"A","date":"2026-01-01","seo":{"canonical":"c","summary":"s"},"meta":{"id":"1"},"links":[{"url":"u0","label":"a"},{"url":"u1","label":"b"}],"tags":["a"]}`

func TestReadonlyListItemHoldingAValueCannotBeRemoved(t *testing.T) {
	readonlyErr(t, roSchema, js(twoLinks), with(twoLinks, `{"links":[{"url":"u0","label":"a"}]}`), "links.1.url is read-only")
	// Removing the first item shifts the second into its place.
	readonlyErr(t, roSchema, js(twoLinks), with(twoLinks, `{"links":[{"url":"u1","label":"b"}]}`), "links.0.url, links.1.url are read-only")
}

func TestReadonlyListItemsCannotBeReordered(t *testing.T) {
	readonlyErr(t, roSchema, js(twoLinks), with(twoLinks, `{"links":[{"url":"u1","label":"b"},{"url":"u0","label":"a"}]}`), "links.0.url, links.1.url are read-only")
}

func TestReadonlyListItemWithNoValueCanBeRemoved(t *testing.T) {
	removed := with(twoLinks, `{"links":[{"url":"u0","label":"a"}]}`)
	readonlyErr(t, roSchema, with(twoLinks, `{"links":[{"url":"u0","label":"a"},{"url":"","label":"b"}]}`), removed, "")
	readonlyErr(t, roSchema, with(twoLinks, `{"links":[{"url":"u0","label":"a"},{"label":"b"}]}`), removed, "")
}

func TestReadonlyValuesInADroppedOrReplacedListAreAChange(t *testing.T) {
	readonlyErr(t, roSchema, js(twoLinks), with(twoLinks, `{"links":null}`), "links.0.url, links.1.url are read-only")
	nulled := asObj(js(twoLinks))
	nulled.Set("links", nil)
	if checkReadonly(js(roSchema), js(twoLinks), nulled) == nil {
		t.Fatal("null list")
	}
	if checkReadonly(js(roSchema), js(twoLinks), with(twoLinks, `{"links":"x"}`)) == nil {
		t.Fatal("string list")
	}
	// A list with nothing read-only in it may still be dropped.
	empty := with(twoLinks, `{"links":[{"url":"","label":"a"}]}`)
	readonlyErr(t, roSchema, empty, with(twoLinks, `{"links":null}`), "")
}

const blocksSchema = `{"type":"object","properties":{"blocks":{"type":"array","items":{"type":"union","discriminator":"type","variants":[
  {"type":"object","properties":{"type":{"type":"literal","values":["hero"]},"title":{"type":"string","readonly":true}}},
  {"type":"object","properties":{"type":{"type":"literal","values":["copy"]},"title":{"type":"string"}}}]}}}}`

func TestReadonlyUnionUsesTheVariantOfEachItem(t *testing.T) {
	old := js(`{"blocks":[{"type":"hero","title":"a"},{"type":"copy","title":"x"}]}`)
	// title is only read-only on hero blocks.
	readonlyErr(t, blocksSchema, old, js(`{"blocks":[{"type":"hero","title":"a"},{"type":"copy","title":"y"}]}`), "")
	readonlyErr(t, blocksSchema, old, js(`{"blocks":[{"type":"hero","title":"b"},{"type":"copy","title":"y"}]}`), "blocks.0.title is read-only")
}

func TestReadonlyUnionItemHoldingAValueCannotSwitchVariant(t *testing.T) {
	next := js(`{"blocks":[{"type":"copy","title":"a"}]}`)
	readonlyErr(t, blocksSchema, js(`{"blocks":[{"type":"hero","title":"a"}]}`), next, "blocks.0.title is read-only")
	readonlyErr(t, blocksSchema, js(`{"blocks":[{"type":"hero","title":""}]}`), next, "")
}
