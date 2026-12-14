package content

// Port of the field_descriptor_tests in src/content/catalog.rs.

import (
	"reflect"
	"strings"
	"testing"
)

func desc(t *testing.T, fields string, components *Obj) *Obj {
	t.Helper()
	if components == nil {
		components = NewObj()
	}
	d, err := fieldsToDescriptor(js(fields), components)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// field: the descriptor of the first (only) field in fields.
func field(t *testing.T, fields string) any {
	t.Helper()
	d := desc(t, fields, nil)
	arr, _ := asArr(js(fields))
	return dig(d, "properties", getStr(asObj(arr[0]), "name"))
}

func same(t *testing.T, a, b any) {
	t.Helper()
	eqJSON(t, a, string(must(jsonMarshal(b))))
}

func TestHiddenFieldsLeaveTheFormButAreNamedAsHiddenKeys(t *testing.T) {
	d := desc(t, `[{"name":"title","type":"string"},{"name":"legacyId","type":"number","hidden":true},
	  {"name":"seo","type":"object","fields":[{"name":"title","type":"string"},{"name":"tracking","type":"string","hidden":true}]}]`, nil)
	if asObj(d.V("properties")).Has("legacyId") {
		t.Fatal("legacyId shown")
	}
	eqJSON(t, d.V("hiddenKeys"), `["legacyId"]`)
	eqJSON(t, dig(d, "properties", "seo", "hiddenKeys"), `["tracking"]`)
	if asObj(dig(d, "properties", "seo", "properties")).Has("tracking") {
		t.Fatal("tracking shown")
	}
}

func TestOnlyDeclaredRequiredRefusesEmptyValues(t *testing.T) {
	comps := obj("seo", js(`{"type":"string","required":true}`))
	d := desc(t, `[{"name":"title","type":"string","required":true},{"name":"summary","type":"string"},
	  {"name":"note","type":"string","required":false},{"name":"seoTitle","component":"seo"},
	  {"name":"seoOptional","component":"seo","required":false}]`, comps)
	p := d.V("properties")
	if dig(p, "title", "notEmpty") != true || asObj(dig(p, "summary")).Has("notEmpty") || asObj(dig(p, "note")).Has("notEmpty") ||
		dig(p, "seoTitle", "notEmpty") != true || asObj(dig(p, "seoOptional")).Has("notEmpty") || dig(p, "seoOptional", "required") != false {
		t.Fatal(wire(p))
	}
}

func TestPatternObjectGivesRegexAndMessage(t *testing.T) {
	f := field(t, `[{"name":"sku","type":"string","pattern":{"regex":"^[A-Z]+$","message":"Capitals only"}}]`)
	if dig(f, "pattern") != "^[A-Z]+$" || dig(f, "patternMessage") != "Capitals only" {
		t.Fatal(wire(f))
	}
}

func TestListTrueIsAnArrayOfTheField(t *testing.T) {
	listed := field(t, `[{"name":"tags","type":"string","list":true}]`)
	flat := field(t, `[{"name":"tags","type":"array","items":{"type":"string"}}]`)
	if dig(listed, "type") != "array" || dig(listed, "items", "type") != "string" {
		t.Fatal(wire(listed))
	}
	same(t, listed, flat)
}

func TestListObjectGivesLimitsAndCollapsibleSummary(t *testing.T) {
	l := field(t, `[{"name":"faq","label":"FAQ","type":"object",
	  "list":{"min":1,"max":3,"collapsible":{"collapsed":true,"summary":"{index}. {fields.question}"}},
	  "fields":[{"name":"question","type":"string"}]}]`)
	eqJSON(t, []any{dig(l, "type"), dig(l, "label"), dig(l, "minItems"), dig(l, "maxItems"), dig(l, "collapsed"), dig(l, "summary"), dig(l, "items", "type"), dig(l, "items", "properties", "question", "type")},
		`["array","FAQ",1,3,true,"{index}. {fields.question}","object","string"]`)
	if asObj(dig(l, "items")).Has("label") {
		t.Fatal("item label")
	}
}

func TestArraySpellingWithMinMaxMatchesTheListSpelling(t *testing.T) {
	listed := field(t, `[{"name":"faq","type":"object","list":{"min":1,"max":3,"collapsible":{"collapsed":false,"summary":"{fields.q}"}},"fields":[{"name":"q","type":"string"}]}]`)
	flat := field(t, `[{"name":"faq","type":"array","min":1,"max":3,"collapsible":{"collapsed":false,"summary":"{fields.q}"},"items":{"type":"object","fields":[{"name":"q","type":"string"}]}}]`)
	same(t, listed, flat)
}

func TestAListedComponentIsAnArrayOfTheComponent(t *testing.T) {
	comps := obj("link", js(`{"type":"object","fields":[{"name":"url","type":"string"}]}`))
	d := desc(t, `[{"name":"links","component":"link","list":true}]`, comps)
	if dig(d, "properties", "links", "type") != "array" || dig(d, "properties", "links", "items", "properties", "url", "type") != "string" {
		t.Fatal(wire(d))
	}
}

func TestOptionsObjectMatchesTheFlatKeys(t *testing.T) {
	nested := field(t, `[{"name":"kind","type":"select","options":{"values":["a","b"]}}]`)
	same(t, nested, field(t, `[{"name":"kind","type":"select","values":["a","b"]}]`))
	eqJSON(t, dig(nested, "values"), `["a","b"]`)
	nested = field(t, `[{"name":"author","type":"reference","options":{"collection":"authors"}}]`)
	same(t, nested, field(t, `[{"name":"author","type":"reference","collection":"authors"}]`))
	if dig(nested, "collection") != "authors" {
		t.Fatal(wire(nested))
	}
	if dig(field(t, `[{"name":"snippet","type":"code","options":{"format":"ts"}}]`), "language") != "ts" {
		t.Fatal("language")
	}
}

func TestFileFieldOptionsMediaIsPassedToTheDescriptor(t *testing.T) {
	if dig(field(t, `[{"name":"brochure","type":"file","options":{"media":"docs"}}]`), "media") != "docs" {
		t.Fatal("named")
	}
	if dig(field(t, `[{"name":"link","type":"file","options":{"media":false}}]`), "media") != false {
		t.Fatal("off")
	}
	if asObj(field(t, `[{"name":"path","type":"file"}]`)).Has("media") {
		t.Fatal("plain")
	}
}

func variantNames(union any) []string {
	key := getStr(asObj(union), "discriminator")
	var out []string
	vs, _ := asArr(dig(union, "variants"))
	for _, v := range vs {
		vals, _ := asArr(dig(v, "properties", key, "values"))
		s, _ := asStr(vals[0])
		out = append(out, s)
	}
	return out
}

func wantNames(t *testing.T, union any, want ...string) {
	t.Helper()
	if got := variantNames(union); !reflect.DeepEqual(got, want) {
		t.Fatal(got, want)
	}
}

func variant(u any, i int) any { vs, _ := asArr(dig(u, "variants")); return vs[i] }

func TestUnionWithBlocksGivesOneVariantPerBlockKeyedByType(t *testing.T) {
	u := field(t, `[{"name":"hero","type":"union","blocks":[
	  {"name":"image","fields":[{"name":"src","type":"string"}]},
	  {"name":"video","label":"Video","fields":[{"name":"url","type":"string"}]}]}]`)
	if dig(u, "type") != "union" || dig(u, "discriminator") != "type" {
		t.Fatal(wire(u))
	}
	wantNames(t, u, "image", "video")
	video := variant(u, 1)
	if dig(video, "properties", "url", "type") != "string" || dig(video, "label") != "Video" {
		t.Fatal(wire(video))
	}
	eqJSON(t, dig(video, "properties", "type"), `{"type":"literal","required":true,"values":["video"]}`)
	if asObj(dig(variant(u, 0), "properties")).Has("url") {
		t.Fatal("url leaked")
	}
}

func TestUnionWithFieldsGivesOneVariantPerObjectField(t *testing.T) {
	u := field(t, `[{"name":"hero","type":"union","fields":[
	  {"name":"image","type":"object","fields":[{"name":"src","type":"image"}]},
	  {"name":"video","type":"object","fields":[{"name":"url","type":"string"}]}]}]`)
	if dig(u, "type") != "union" || dig(u, "discriminator") != "type" {
		t.Fatal(wire(u))
	}
	wantNames(t, u, "image", "video")
	if dig(variant(u, 0), "properties", "src", "type") != "image" {
		t.Fatal(wire(u))
	}
	eqJSON(t, dig(variant(u, 1), "properties", "type"), `{"type":"literal","required":true,"values":["video"]}`)
	if asObj(dig(variant(u, 1), "properties")).Has("src") || asObj(u).Has("properties") {
		t.Fatal(wire(u))
	}
	labelled := field(t, `[{"name":"hero","type":"union","fields":[{"name":"video","label":"Video clip","type":"object","fields":[]}]}]`)
	if dig(variant(labelled, 0), "label") != "Video clip" {
		t.Fatal(wire(labelled))
	}
}

func TestUnionDiscriminatorCanBeRenamed(t *testing.T) {
	u := field(t, `[{"name":"hero","type":"union","discriminator":"kind","blocks":[{"name":"video","fields":[{"name":"url","type":"string"}]}]}]`)
	if dig(u, "discriminator") != "kind" || asObj(dig(variant(u, 0), "properties")).Has("type") {
		t.Fatal(wire(u))
	}
	wantNames(t, u, "video")
}

func TestUnionKeepsItsFieldMeta(t *testing.T) {
	u := field(t, `[{"name":"hero","type":"union","label":"Hero","required":false,"readonly":true,"blocks":[{"name":"video","fields":[]}]}]`)
	if dig(u, "label") != "Hero" || dig(u, "required") != false || dig(u, "readonly") != true {
		t.Fatal(wire(u))
	}
	wantNames(t, u, "video")
}

func TestListedUnionIsAListOfTheUnion(t *testing.T) {
	l := field(t, `[{"name":"media","type":"union","list":{"min":1,"max":4},"blocks":[{"name":"video","fields":[{"name":"url","type":"string"}]}]}]`)
	eqJSON(t, []any{dig(l, "type"), dig(l, "minItems"), dig(l, "maxItems"), dig(l, "items", "type")}, `["array",1,4,"union"]`)
	wantNames(t, dig(l, "items"), "video")
}

func TestUnionWithoutVariantsIsShownReadOnly(t *testing.T) {
	for _, hero := range []string{`{"name":"hero","type":"union"}`, `{"name":"hero","type":"union","blocks":[]}`, `{"name":"hero","type":"union","fields":[]}`} {
		u := field(t, "["+hero+"]")
		if dig(u, "type") != "unsupported" || dig(u, "required") != false || !strings.Contains(getStr(asObj(u), "reason"), "variants") {
			t.Fatal(hero, wire(u))
		}
	}
}

func readOnlyReason(t *testing.T, hero string) string {
	t.Helper()
	d, err := fieldsToDescriptor(js("["+hero+"]"), NewObj())
	if err != nil {
		t.Fatal("a bad union must not stop the collection loading: ", err)
	}
	u := dig(d, "properties", "hero")
	if dig(u, "type") != "unsupported" || dig(u, "required") != false {
		t.Fatal(wire(u))
	}
	return getStr(asObj(u), "reason")
}

func TestUnionWithAVariantThatIsNotAnObjectIsShownReadOnly(t *testing.T) {
	if r := readOnlyReason(t, `{"name":"hero","type":"union","fields":[{"name":"video","type":"object","fields":[{"name":"url","type":"string"}]},{"name":"caption","type":"string"}]}`); !strings.Contains(r, `"caption"`) {
		t.Fatal(r)
	}
	if r := readOnlyReason(t, `{"name":"hero","type":"union","fields":[{"type":"object"}]}`); !strings.Contains(r, "name") {
		t.Fatal(r)
	}
	if r := readOnlyReason(t, `{"name":"hero","type":"union","fields":["video"]}`); !strings.Contains(r, "hero") {
		t.Fatal(r)
	}
}

func TestUnionWithDuplicateVariantNamesIsShownReadOnly(t *testing.T) {
	if r := readOnlyReason(t, `{"name":"hero","type":"union","blocks":[{"name":"video","fields":[]},{"name":"video","fields":[{"name":"url","type":"string"}]}]}`); !strings.Contains(r, `"video"`) {
		t.Fatal(r)
	}
}

func TestUnionVariantFieldNamedLikeTheDiscriminatorIsShownReadOnly(t *testing.T) {
	if r := readOnlyReason(t, `{"name":"hero","type":"union","fields":[{"name":"link","type":"object","fields":[{"name":"type","type":"select","values":["internal","external"]}]}]}`); !strings.Contains(r, "discriminator") {
		t.Fatal(r)
	}
}

func TestUnionVariantHiddenFieldNamedLikeTheDiscriminatorIsShownReadOnly(t *testing.T) {
	if r := readOnlyReason(t, `{"name":"hero","type":"union","fields":[{"name":"link","type":"object","fields":[{"name":"type","type":"string","hidden":true}]}]}`); !strings.Contains(r, "discriminator") {
		t.Fatal(r)
	}
}

func TestListedUnionReasonNamesTheField(t *testing.T) {
	l := field(t, `[{"name":"media","type":"union","list":true}]`)
	if dig(l, "items", "type") != "unsupported" || !strings.Contains(getStr(asObj(dig(l, "items")), "reason"), `"media"`) {
		t.Fatal(wire(l))
	}
}

func TestUnionObjectVariantWithoutFieldsHasOnlyItsName(t *testing.T) {
	u := field(t, `[{"name":"hero","type":"union","fields":[{"name":"none","type":"object"},{"name":"video","type":"object","fields":[{"name":"url","type":"string"}]}]}]`)
	wantNames(t, u, "none", "video")
	if keys := asObj(dig(variant(u, 0), "properties")).Keys(); !reflect.DeepEqual(keys, []string{"type"}) {
		t.Fatal(keys)
	}
}

func TestUnionPrefersBlocksAndFallsBackToFields(t *testing.T) {
	wantNames(t, field(t, `[{"name":"hero","type":"union","blocks":[{"name":"image","fields":[]}],"fields":[{"name":"video","type":"object","fields":[]}]}]`), "image")
	wantNames(t, field(t, `[{"name":"hero","type":"union","blocks":[],"fields":[{"name":"video","type":"object","fields":[]}]}]`), "video")
}

func TestUnionSkipsHiddenVariants(t *testing.T) {
	wantNames(t, field(t, `[{"name":"hero","type":"union","fields":[{"name":"legacy","type":"object","hidden":true,"fields":[]},{"name":"video","type":"object","fields":[]}]}]`), "video")
	wantNames(t, field(t, `[{"name":"hero","type":"union","blocks":[{"name":"legacy","hidden":true,"fields":[]},{"name":"video","fields":[]}]}]`), "video")
}

func TestColorIsAKnownType(t *testing.T) {
	c := field(t, `[{"name":"accent","type":"color","label":"Accent"}]`)
	if dig(c, "type") != "color" || dig(c, "label") != "Accent" {
		t.Fatal(wire(c))
	}
	// An unknown type is not passed through: it is shown read-only.
	if dig(field(t, `[{"name":"accent","type":"colour-wheel"}]`), "type") != "unsupported" {
		t.Fatal("unknown type passed through")
	}
}

func TestMultipleStoresAListOfChoices(t *testing.T) {
	nested := field(t, `[{"name":"tags","type":"select","required":false,"options":{"values":["news","guide"],"multiple":true}}]`)
	same(t, nested, field(t, `[{"name":"tags","type":"select","required":false,"values":["news","guide"],"multiple":true}]`))
	eqJSON(t, []any{dig(nested, "type"), dig(nested, "required"), dig(nested, "items", "type"), dig(nested, "items", "values")}, `["array",false,"enum",["news","guide"]]`)
	refs := field(t, `[{"name":"authors","type":"reference","options":{"collection":"people","multiple":true}}]`)
	eqJSON(t, []any{dig(refs, "type"), dig(refs, "items", "type"), dig(refs, "items", "collection")}, `["array","reference","people"]`)
}
