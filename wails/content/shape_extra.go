package content

// The rest of src/content/shape.rs: filename templates, preview links, TOML documents and the
// helpers for fields stored per language (`localized: true`).

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

const (
	filenameHidden = "hidden"
	filenameCreate = "create"
	filenameAlways = "always"
)

type filenameSpec struct {
	template string
	field    string // filenameHidden, filenameCreate or filenameAlways
}

func filenameSpecOf(v any) (*filenameSpec, error) {
	switch t := v.(type) {
	case string:
		if t != "" && !strings.Contains(t, "\n") {
			if p := templateProblem(t); p != "" {
				return nil, errorf("%s", p)
			}
			return &filenameSpec{t, filenameHidden}, nil
		}
	case *Obj:
		template, ok := asStr(t.V("template"))
		if !ok || template == "" || strings.Contains(template, "\n") {
			return nil, errorf("filename.template must be a non-empty string")
		}
		if p := templateProblem(template); p != "" {
			return nil, errorf("%s", p)
		}
		field := filenameHidden
		switch f, present := t.Get("field"); {
		case !present || f == false:
		case f == true:
			field = filenameAlways
		case f == "create":
			field = filenameCreate
		default:
			return nil, errorf("filename.field must be false, true, or \"create\"")
		}
		return &filenameSpec{template, field}, nil
	}
	return nil, errorf("filename must be a template string or { template, field }")
}

// templateProblem: one leading / is allowed (start from the collection's root); every other
// segment must be a plain name.
func templateProblem(template string) string {
	if strings.HasPrefix(template, "//") {
		return "filename template starts with more than one /"
	}
	if strings.Contains(template, "\\") {
		return "filename template uses a backslash; use / between folders"
	}
	for _, seg := range strings.Split(strings.TrimPrefix(template, "/"), "/") {
		if seg == "" {
			return "filename template has an empty folder or file name"
		}
		if seg == "." || seg == ".." {
			return "filename template uses . or .. as a folder"
		}
	}
	return ""
}

func slugify(value string) string {
	var b strings.Builder
	hyphen := false
	for _, c := range value {
		switch {
		case c < 128 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'):
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			b.WriteRune(c)
			hyphen = false
		case !hyphen && b.Len() > 0:
			b.WriteByte('-')
			hyphen = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// fieldString: a field's text, number or boolean as written; anything else is "".
func fieldString(fields *Obj, key string) string {
	switch v := fields.V(key).(type) {
	case string:
		return v
	case json.Number:
		return v.String()
	case bool:
		return strconv.FormatBool(v)
	}
	return ""
}

func lookupKey(key string, fields *Obj) string {
	return fieldString(fields, strings.TrimPrefix(key, "fields."))
}

func renderTokens(template string, lookup func(string) string) string {
	var b strings.Builder
	rest := template
	for {
		start := strings.Index(rest, "{")
		if start < 0 {
			break
		}
		b.WriteString(rest[:start])
		rest = rest[start+1:]
		end := strings.Index(rest, "}")
		if end < 0 {
			b.WriteString("{" + rest)
			return b.String()
		}
		b.WriteString(lookup(rest[:end]))
		rest = rest[end+1:]
	}
	b.WriteString(rest)
	return b.String()
}

func clockToken(now time.Time, key string) (string, bool) {
	now = now.UTC()
	switch key {
	case "year":
		return strconv.Itoa(now.Year()), true
	case "month":
		return fmt.Sprintf("%02d", int(now.Month())), true
	case "day":
		return fmt.Sprintf("%02d", now.Day()), true
	case "hour":
		return fmt.Sprintf("%02d", now.Hour()), true
	case "minute":
		return fmt.Sprintf("%02d", now.Minute()), true
	case "second":
		return fmt.Sprintf("%02d", now.Second()), true
	}
	return "", false
}

// filenameID: the id (path without the pattern's extension) a filename template produces.
func filenameID(template, extension string, primaryKey *string, fallbackSlug string, fields *Obj, now time.Time) string {
	// A leading / means "from the collection's root"; the caller places other names in a folder.
	template = strings.TrimPrefix(template, "/")
	var primary string
	if primaryKey != nil {
		primary = slugify(fieldString(fields, *primaryKey))
	} else {
		// Without view.primary, the first of title, name and label that has a value.
		for _, k := range []string{"title", "name", "label"} {
			if primary = slugify(fieldString(fields, k)); primary != "" {
				break
			}
		}
	}
	if primary == "" {
		primary = fallbackSlug
	}
	rendered := renderTokens(template, func(key string) string {
		if key == "primary" || key == "slug" {
			return primary
		}
		if s, ok := clockToken(now, key); ok {
			return s
		}
		return slugify(lookupKey(key, fields))
	})
	// Empty segments are kept so validRelID refuses the name rather than hiding them.
	if stem, ok := strings.CutSuffix(rendered, extension); ok && extension != "" {
		return stem
	}
	return rendered
}

// previewLink: the site path for Open preview. Field tokens keep their stored text; {slug} and
// {id} are the entry id.
func previewLink(template, id string, primaryKey *string, fields *Obj, now time.Time) (string, error) {
	primary := id
	if primaryKey != nil {
		if s := fieldString(fields, *primaryKey); s != "" {
			primary = s
		}
	}
	rendered := strings.TrimSpace(renderTokens(template, func(key string) string {
		switch key {
		case "slug", "id":
			return id
		case "primary":
			return primary
		}
		if s, ok := clockToken(now, key); ok {
			return s
		}
		return lookupKey(key, fields)
	}))
	if rendered == "" {
		return "", errorf("preview template rendered an empty path")
	}
	if strings.Contains(rendered, "..") || strings.ContainsAny(rendered, "\\\n ") {
		return "", errorf("preview path must be a site path")
	}
	path := rendered
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if strings.HasPrefix(path, "//") {
		return "", errorf("preview path must be a site path")
	}
	return path, nil
}

// ---- TOML ----------------------------------------------------------------------------------

// parseTOML reads a TOML document; the Rust daemon's toml crate keeps tables sorted by key.
func parseTOMLErr(source string) (any, error) {
	var m map[string]any
	if _, err := toml.Decode(source, &m); err != nil {
		return nil, err
	}
	return fromTOML(m), nil
}

func fromTOML(v any) any {
	switch t := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		o := NewObj()
		for _, k := range keys {
			o.Set(k, fromTOML(t[k]))
		}
		return o
	case []map[string]any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = fromTOML(x)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = fromTOML(x)
		}
		return out
	case string, bool:
		return t
	case int64:
		return json.Number(strconv.FormatInt(t, 10))
	case float64:
		return floatNumber(t)
	case time.Time:
		// Datetimes become their TOML text, as the toml crate's Datetime prints them.
		switch t.Location().String() { // BurntSushi's zones for local values
		case "date-local":
			return t.Format("2006-01-02")
		case "time-local":
			return t.Format("15:04:05.999999999")
		case "datetime-local":
			return t.Format("2006-01-02T15:04:05.999999999")
		}
		return t.Format(time.RFC3339Nano)
	}
	return nil
}

func toTOMLValue(v any) (any, error) {
	switch t := v.(type) {
	case nil:
		return nil, errorf("TOML cannot store null")
	case bool, string:
		return t, nil
	case json.Number:
		if i, err := t.Int64(); err == nil {
			return i, nil
		}
		f, err := t.Float64()
		if err != nil || math.IsInf(f, 0) {
			return nil, errorf("TOML cannot store this number")
		}
		return f, nil
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			y, err := toTOMLValue(x)
			if err != nil {
				return nil, err
			}
			out[i] = y
		}
		return out, nil
	case *Obj:
		out := map[string]any{}
		for _, k := range t.Keys() {
			y, err := toTOMLValue(t.V(k))
			if err != nil {
				return nil, err
			}
			out[k] = y
		}
		return out, nil
	}
	return nil, errorf("TOML cannot store this value")
}

// toTOML writes fields as a TOML document.
// shortcut: BurntSushi's layout (key order sorted like the toml crate, but spacing of nested
// tables and float text) may differ from the Rust daemon's bytes; the data round-trips.
func toTOML(fields any) (string, error) {
	v, err := toTOMLValue(fields)
	if err != nil {
		return "", err
	}
	if _, ok := v.(map[string]any); !ok {
		return "", errorf("TOML documents are tables")
	}
	var b bytes.Buffer
	enc := toml.NewEncoder(&b)
	enc.Indent = ""
	if err := enc.Encode(v); err != nil {
		return "", err
	}
	return b.String(), nil
}

// ---- Localized fields ---------------------------------------------------------------------

// projectLocale: stored fields as shown for locale; localized maps unwrap to that language's
// value, shared fields pass through.
func projectLocale(schema, stored any, locale string) any {
	if isLocalized(schema) {
		if m := asObj(stored); m != nil {
			return m.V(locale)
		}
		return clone(stored)
	}
	s := asObj(schema)
	switch st := stored.(type) {
	case *Obj:
		props := asObj(s.V("properties"))
		if s.V("type") != "object" || props == nil {
			return clone(stored)
		}
		out := NewObj()
		for _, k := range props.Keys() {
			if v, ok := st.Get(k); ok {
				if p := projectLocale(props.V(k), v, locale); p != nil {
					out.Set(k, p)
				}
			}
		}
		for _, k := range st.Keys() {
			if !props.Has(k) {
				out.Set(k, clone(st.V(k)))
			}
		}
		return out
	case []any:
		items, ok := s.Get("items")
		if s.V("type") != "array" || !ok {
			return clone(stored)
		}
		out := make([]any, len(st))
		for i, x := range st {
			out[i] = projectLocale(items, x, locale)
		}
		return out
	}
	return clone(stored)
}

// mergeLocale puts the form's values for locale back into the stored localized maps: shared
// fields take the edited value, localized fields update only that language's slot.
func mergeLocale(schema, stored, edited any, locale string) any {
	if isLocalized(schema) {
		m := NewObj()
		if o := asObj(stored); o != nil {
			m = o.Clone()
		}
		if edited == nil {
			m.Delete(locale)
		} else {
			m.Set(locale, clone(edited))
		}
		return m
	}
	s := asObj(schema)
	switch ed := edited.(type) {
	case *Obj:
		props := asObj(s.V("properties"))
		if s.V("type") != "object" || props == nil {
			return clone(edited)
		}
		st := asObj(stored)
		out := NewObj()
		for _, k := range props.Keys() {
			child := props.V(k)
			storedChild := st.V(k)
			e, ok := ed.Get(k)
			switch {
			case !ok && isLocalized(child):
				// The form omitted this locale's value; keep the other languages.
				if storedChild != nil {
					out.Set(k, clone(storedChild))
				}
			case !ok:
			default:
				out.Set(k, mergeLocale(child, storedChild, e, locale))
			}
		}
		for _, k := range st.Keys() {
			if !props.Has(k) {
				out.Set(k, clone(st.V(k)))
			}
		}
		for _, k := range ed.Keys() {
			if !props.Has(k) {
				out.Set(k, clone(ed.V(k)))
			}
		}
		return out
	case []any:
		items, ok := s.Get("items")
		if s.V("type") != "array" || !ok {
			return clone(edited)
		}
		storedItems, _ := asArr(stored)
		out := make([]any, len(ed))
		for i, x := range ed {
			var si any
			if i < len(storedItems) {
				si = storedItems[i]
			}
			out[i] = mergeLocale(items, si, x, locale)
		}
		return out
	}
	return clone(edited)
}

// checkLocalizedFields refuses `localized: true` nested under another (Pages CMS).
func checkLocalizedFields(fields any) error { return checkLocalizedArray(fields, false) }

// eachNested calls f with every nested fields array of a field: fields, a typed items, and
// each block's fields.
func eachNested(o *Obj, f func(any) bool) bool {
	if n, ok := o.Get("fields"); ok && f(n) {
		return true
	}
	if items := asObj(o.V("items")); items != nil && (items.Has("type") || items.Has("component")) {
		if f([]any{items}) {
			return true
		}
	}
	if blocks, ok := asArr(o.V("blocks")); ok {
		for _, b := range blocks {
			if n, ok := asObj(b).Get("fields"); ok && f(n) {
				return true
			}
		}
	}
	return false
}

// fieldsMarkLocalized: whether any field in a fields array sets `localized: true`.
func fieldsMarkLocalized(fields any) bool {
	arr, _ := asArr(fields)
	for _, f := range arr {
		o := asObj(f)
		if o == nil {
			continue
		}
		if isTrue(o.V("localized")) || eachNested(o, fieldsMarkLocalized) {
			return true
		}
	}
	return false
}

func checkLocalizedArray(fields any, under bool) error {
	arr, _ := asArr(fields)
	for _, f := range arr {
		o := asObj(f)
		if o == nil {
			continue
		}
		localized := isTrue(o.V("localized"))
		if localized && under {
			name, ok := asStr(o.V("name"))
			if !ok {
				name = "field"
			}
			return errorf("%s sets localized inside another localized field; mark only one level", quote(name))
		}
		var err error
		eachNested(o, func(n any) bool {
			err = checkLocalizedArray(n, under || localized)
			return err != nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// localizedRequiredIssues: a required localized field missing or empty in any of locales.
func localizedRequiredIssues(schema, fields any, locales []string) []any {
	issues := []any{}
	checkLocalizedRequired(schema, fields, true, locales, []any{}, &issues)
	return issues
}

func checkLocalizedRequired(schema, value any, present bool, locales []string, path []any, issues *[]any) {
	s := asObj(schema)
	if isLocalized(schema) {
		if isFalse(s.V("required")) {
			return
		}
		notEmpty := isTrue(s.V("notEmpty"))
		m := asObj(value)
		for _, l := range locales {
			slot, ok := m.Get(l)
			missing := !ok || slot == nil
			if !missing && notEmpty {
				switch t := slot.(type) {
				case string:
					missing = t == ""
				case []any:
					missing = len(t) == 0
				case *Obj:
					missing = t.Len() == 0
				}
			}
			if missing {
				*issues = append(*issues, obj("path", append([]any{}, path...), "message", "required"))
				return
			}
		}
		return
	}
	if !present {
		return
	}
	switch v := value.(type) {
	case *Obj:
		props := asObj(s.V("properties"))
		if s.V("type") != "object" || props == nil {
			return
		}
		for _, k := range props.Keys() {
			child, ok := v.Get(k)
			checkLocalizedRequired(props.V(k), child, ok, locales, append(path, k), issues)
		}
	case []any:
		items, ok := s.Get("items")
		if s.V("type") != "array" || !ok {
			return
		}
		for i, x := range v {
			checkLocalizedRequired(items, x, true, locales, append(path, jsonIndex(i)), issues)
		}
	}
}
