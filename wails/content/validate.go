package content

// Field validation against a FieldDescriptor tree, run before every save (src/content/validate.rs).
// Each problem is reported with its field path so the editor can show it under that field.

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// refuse is invalid_schema (422) carrying issues, or nil when there are none.
func refuse(issues []any) error {
	if len(issues) == 0 {
		return nil
	}
	e := platform.BadReq("Content does not match the collection schema").WithReason("invalid_schema").WithDetails(issues)
	e.Status = 422
	return e
}

func validateFields(schema any, fields *Obj) error { return refuse(fieldIssues(schema, fields)) }

// fieldIssues lists every problem in fields as {path, message}.
func fieldIssues(schema any, fields *Obj) []any {
	issues := []any{}
	checkObject(schema, fields, nil, &issues)
	return issues
}

// prefixPath puts index in front of an issue's path (an item of a list file).
func prefixPath(issue any, index int) any {
	o := asObj(issue)
	if p, ok := asArr(o.V("path")); ok {
		o.Set("path", append([]any{json.Number(strconv.Itoa(index))}, p...))
	}
	return issue
}

func checkObject(schema any, m *Obj, path []any, issues *[]any) {
	props := asObj(asObj(schema).V("properties"))
	for _, name := range props.Keys() {
		v, ok := m.Get(name)
		var value *any
		if ok {
			value = &v
		}
		checkValue(props.V(name), value, append(path, name), issues)
	}
}

func isLocalized(desc any) bool { return isTrue(asObj(desc).V("localized")) }

func checkValue(desc any, value *any, path []any, issues *[]any) {
	d := asObj(desc)
	required := !isFalse(d.V("required"))
	issue := func(message string) {
		*issues = append(*issues, obj("path", append([]any{}, path...), "message", message))
	}
	if value == nil || *value == nil {
		if required {
			issue("required")
		}
		return
	}
	v := *value
	// Localized fields store {en: …, fr: …}; check each language against the inner type.
	if isLocalized(desc) {
		m := asObj(v)
		if m == nil {
			issue("expected object")
			return
		}
		inner := d.Clone()
		inner.Delete("localized")
		for _, locale := range m.Keys() {
			slot := m.V(locale)
			checkValue(inner, &slot, append(path, locale), issues)
		}
		return
	}
	if !typeOK(d, v) {
		expected, ok := asStr(d.V("type"))
		if !ok {
			expected = "value"
		}
		issue("expected " + expected)
		return
	}
	switch t := v.(type) {
	case string:
		switch {
		case t == "" && notEmpty(d) && textType(d):
			issue("required")
		case t == "": // an empty optional value is not checked against the pattern
		default:
			if msg := patternProblem(d, t); msg != "" {
				issue(msg)
			}
		}
	case *Obj:
		if d.V("type") == "union" {
			if variant := chosenVariant(d, t); variant != nil {
				checkObject(variant, t, path, issues)
			}
		} else {
			checkObject(d, t, path, issues)
		}
	case []any:
		if msg := countProblem(d, len(t)); msg != "" {
			issue(msg)
		}
		if items, ok := d.Get("items"); ok {
			for i, item := range t {
				item := item
				checkValue(items, &item, append(path, json.Number(strconv.Itoa(i))), issues)
			}
		}
	}
}

// notEmpty: required: true declared in orso.yml makes an empty value count as missing.
func notEmpty(d *Obj) bool { return !isFalse(d.V("required")) && isTrue(d.V("notEmpty")) }

func textType(d *Obj) bool {
	switch d.V("type") {
	case "string", "date", "image", "enum", "reference", "code", "uuid", "file", "color":
		return true
	}
	return false
}

func patternProblem(d *Obj, text string) string {
	pattern, ok := asStr(d.V("pattern"))
	if !ok {
		return ""
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return "pattern is not a valid regular expression"
	}
	if re.MatchString(text) {
		return ""
	}
	if m, ok := asStr(d.V("patternMessage")); ok {
		return m
	}
	return "does not match the pattern"
}

func countProblem(d *Obj, count int) string {
	plural := func(n uint64) string {
		if n == 1 {
			return "item"
		}
		return "items"
	}
	if min, ok := asU64(d.V("minItems")); ok && uint64(count) < min {
		return fmt.Sprintf("add at least %d %s", min, plural(min))
	}
	if max, ok := asU64(d.V("maxItems")); ok && uint64(count) > max {
		return fmt.Sprintf("use at most %d %s", max, plural(max))
	}
	return ""
}

// chosenVariant: the union variant whose discriminator literal matches the item's.
func chosenVariant(d *Obj, m *Obj) any {
	key, ok := asStr(d.V("discriminator"))
	if !ok {
		return nil
	}
	chosen, ok := m.Get(key)
	if !ok {
		return nil
	}
	variants, _ := asArr(d.V("variants"))
	for _, v := range variants {
		if values, ok := asArr(dig(v, "properties", key, "values")); ok && len(values) > 0 && jsonEqual(values[0], chosen) {
			return v
		}
	}
	return nil
}

// variantOf: the union variant value is an instance of, by any of its literal values.
func variantOf(desc any, value *any) any {
	key, ok := asStr(asObj(desc).V("discriminator"))
	if !ok || value == nil {
		return nil
	}
	tag, ok := asObj(*value).Get(key)
	if !ok {
		return nil
	}
	variants, _ := asArr(asObj(desc).V("variants"))
	for _, v := range variants {
		values, _ := asArr(dig(v, "properties", key, "values"))
		for _, x := range values {
			if jsonEqual(x, tag) {
				return v
			}
		}
	}
	return nil
}

func typeOK(d *Obj, v any) bool {
	t, ok := asStr(d.V("type"))
	if !ok {
		return true
	}
	switch t {
	case "string", "date", "image", "literal", "enum", "reference", "code", "uuid", "file", "color":
		_, ok = v.(string)
	case "number":
		_, ok = v.(json.Number)
	case "boolean":
		_, ok = v.(bool)
	case "array":
		_, ok = v.([]any)
	case "object", "union":
		ok = asObj(v) != nil
	default:
		ok = true
	}
	return ok
}

// checkReadonly refuses a save that changes a readonly field from its value on disk. A
// read-only object, list or union makes everything inside it read-only too.
func checkReadonly(schema, old, new any) error {
	var changed [][]string
	readonlyChanges(schema, &old, &new, nil, &changed)
	if len(changed) == 0 {
		return nil
	}
	names := make([]string, len(changed))
	issues := make([]any, len(changed))
	for i, p := range changed {
		names[i] = strings.Join(p, ".")
		list := make([]any, len(p))
		for j, s := range p {
			list[j] = s
		}
		issues[i] = obj("path", list, "message", "read-only")
	}
	verb := "are"
	if len(names) == 1 {
		verb = "is"
	}
	return platform.BadReq(strings.Join(names, ", ") + " " + verb + " read-only").WithReason("read_only").WithDetails(issues)
}

func child(value *any, name string) *any {
	if value == nil {
		return nil
	}
	v, ok := asObj(*value).Get(name)
	if !ok {
		return nil
	}
	return &v
}

func optEqual(a, b *any) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return jsonEqual(*a, *b)
}

func readonlyChanges(desc any, old, new *any, path []string, changed *[][]string) {
	d := asObj(desc)
	if isTrue(d.V("readonly")) {
		if !optEqual(old, new) {
			*changed = append(*changed, append([]string{}, path...))
		}
		return
	}
	props := asObj(d.V("properties"))
	for _, name := range props.Keys() {
		readonlyChanges(props.V(name), child(old, name), child(new, name), append(path, name), changed)
	}
	// A union item is checked against its own variant; switching variant drops the old
	// variant's fields, so it is refused while any of its read-only fields holds a value.
	if before := variantOf(desc, old); before != nil {
		if after := variantOf(desc, new); after != nil && asObj(after) == asObj(before) {
			readonlyChanges(before, old, new, path, changed)
		} else {
			heldReadonly(before, old, path, changed)
		}
	}
	// Items are matched by position.
	if items, ok := d.Get("items"); ok && old != nil {
		if before, ok := asArr(*old); ok {
			var after []any
			if new != nil {
				after, _ = asArr(*new)
			}
			for i, a := range before {
				a := a
				p := append(path, strconv.Itoa(i))
				if i < len(after) {
					b := after[i]
					readonlyChanges(items, &a, &b, p, changed)
				} else {
					heldReadonly(items, &a, p, changed)
				}
			}
		}
	}
}

// holdsValue: absent, null, "", [] and {} hold nothing.
func holdsValue(value *any) bool {
	if value == nil {
		return false
	}
	switch v := (*value).(type) {
	case nil:
		return false
	case string:
		return v != ""
	case []any:
		return len(v) > 0
	case *Obj:
		return v.Len() > 0
	}
	return true
}

func heldReadonly(desc any, value *any, path []string, changed *[][]string) {
	d := asObj(desc)
	if isTrue(d.V("readonly")) {
		if holdsValue(value) {
			*changed = append(*changed, append([]string{}, path...))
		}
		return
	}
	props := asObj(d.V("properties"))
	for _, name := range props.Keys() {
		heldReadonly(props.V(name), child(value, name), append(path, name), changed)
	}
	if variant := variantOf(desc, value); variant != nil {
		heldReadonly(variant, value, path, changed)
	}
	if items, ok := d.Get("items"); ok && value != nil {
		if list, ok := asArr(*value); ok {
			for i, item := range list {
				item := item
				heldReadonly(items, &item, append(path, strconv.Itoa(i)), changed)
			}
		}
	}
}

// retainSchema drops keys the schema does not define (contentMerge: false), keeping hiddenKeys.
func retainSchema(schema any, value any) {
	s := asObj(schema)
	if isLocalized(schema) {
		if m := asObj(value); m != nil {
			inner := s.Clone()
			inner.Delete("localized")
			for _, k := range m.Keys() {
				retainSchema(inner, m.V(k))
			}
		}
		return
	}
	kind := s.V("type")
	if kind == "union" {
		if m := asObj(value); m != nil {
			if variant := chosenVariant(s, m); variant != nil {
				retainSchema(variant, value)
			}
		}
		return
	}
	switch v := value.(type) {
	case *Obj:
		if kind != "object" {
			return
		}
		props := asObj(s.V("properties"))
		if props == nil {
			return
		}
		hidden, _ := asArr(s.V("hiddenKeys"))
		for _, key := range append([]string{}, v.Keys()...) {
			if containsAny(hidden, key) {
				continue
			}
			if c, ok := props.Get(key); ok {
				retainSchema(c, v.V(key))
			} else {
				v.Delete(key)
			}
		}
	case []any:
		if kind != "array" {
			return
		}
		if items, ok := s.Get("items"); ok {
			for _, it := range v {
				retainSchema(items, it)
			}
		}
	}
}

func containsAny(list []any, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
