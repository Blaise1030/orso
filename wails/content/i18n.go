package content

// Translations: which locales a collection has and how they are stored (src/content/i18n.rs).
//
//   - scheme files: one file per language. An entry is named by its default-locale path
//     relative to the collection (about.md); pathFor maps it to any locale's file and classify
//     maps a file back to its entry and locale.
//   - scheme fields: language keys inside one file (title: {en, fr}); every locale shares the
//     same path.

import (
	"sort"
	"strings"
)

type rootI18n struct {
	Default string
	Locales []string
}

const (
	schemeFiles  = "files"
	schemeFields = "fields"
)

// pathRule: kind "filename" (position prefix|suffix, separator) or "folder" (position root|
// collection|parent|custom, template for custom).
type pathRule struct {
	kind      string
	position  string
	separator string
	template  string
}

// CollectionI18n is a collection's resolved translation settings; the wire shows
// {default, locales, scheme}.
type CollectionI18n struct {
	Default  string   `json:"default"`
	Locales  []string `json:"locales"`
	Scheme   string   `json:"scheme"`
	rule     pathRule
	explicit bool // the default locale's file carries the locale too (about.en.md)
}

func validLocale(code string) bool {
	parts := strings.FieldsFunc(code, func(r rune) bool { return r == '-' || r == '_' })
	if code == "" || strings.HasPrefix(code, "-") || strings.HasPrefix(code, "_") {
		return false
	}
	// FieldsFunc drops empty parts; Rust's split keeps them, so count separators too.
	if n := strings.Count(code, "-") + strings.Count(code, "_"); n != len(parts)-1 {
		return false
	}
	lang := parts[0]
	if len(lang) < 2 || len(lang) > 3 {
		return false
	}
	for _, b := range []byte(lang) {
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z') {
			return false
		}
	}
	for _, p := range parts[1:] {
		if len(p) < 1 || len(p) > 8 {
			return false
		}
		for _, b := range []byte(p) {
			if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9') {
				return false
			}
		}
	}
	return true
}

func localesOf(o *Obj) ([]string, bool, error) {
	v, ok := o.Get("locales")
	if !ok {
		return nil, false, nil
	}
	items, isArr := asArr(v)
	if !isArr || len(items) == 0 {
		return nil, false, errorf("i18n.locales must be a non-empty list of language codes")
	}
	var out []string
	for _, item := range items {
		code, isStr := asStr(item)
		if !isStr || !validLocale(code) {
			return nil, false, errorf("i18n.locales: %s is not a language code like en or pt-BR", toJSON(item, ""))
		}
		if contains(out, code) {
			return nil, false, errorf("i18n.locales lists %s twice", quote(code))
		}
		out = append(out, code)
	}
	return out, true, nil
}

func defaultOf(o *Obj, locales []string) (string, error) {
	v, ok := o.Get("default")
	if !ok {
		return locales[0], nil
	}
	code, isStr := asStr(v)
	if !isStr {
		return "", errorf("i18n.default must be a language code")
	}
	if !contains(locales, code) {
		return "", errorf("i18n.default %s is not one of i18n.locales", quote(code))
	}
	return code, nil
}

// rootConfig parses the root `i18n` setting.
func rootConfig(v any) (*rootI18n, error) {
	o := asObj(v)
	if o == nil {
		return nil, errorf("i18n must be an object with locales and default")
	}
	locales, ok, err := localesOf(o)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errorf("i18n needs locales")
	}
	def, err := defaultOf(o, locales)
	if err != nil {
		return nil, err
	}
	return &rootI18n{def, locales}, nil
}

func strKey(o *Obj, key string) (string, bool, error) {
	v, ok := o.Get(key)
	if !ok {
		return "", false, nil
	}
	s, isStr := asStr(v)
	if !isStr {
		return "", false, errorf("i18n.path.%s must be a string", key)
	}
	return s, true, nil
}

func parsePathRule(v any, present bool) (pathRule, bool, error) {
	o := NewObj()
	if present {
		if o = asObj(v); o == nil {
			return pathRule{}, false, errorf("i18n.path must be an object")
		}
	}
	explicit := false
	switch d, ok, err := strKey(o, "default"); {
	case err != nil:
		return pathRule{}, false, err
	case !ok || d == "omit":
	case d == "explicit":
		explicit = true
	default:
		return pathRule{}, false, errorf("i18n.path.default %s must be omit or explicit", quote(d))
	}
	typ, hasType, err := strKey(o, "type")
	if err != nil {
		return pathRule{}, false, err
	}
	position, hasPos, err := strKey(o, "position")
	if err != nil {
		return pathRule{}, false, err
	}
	switch {
	case !hasType || typ == "filename":
		if !hasPos {
			position = "suffix"
		} else if position != "suffix" && position != "prefix" {
			return pathRule{}, false, errorf("i18n.path.position %s must be prefix or suffix", quote(position))
		}
		sep, hasSep, err := strKey(o, "separator")
		if err != nil {
			return pathRule{}, false, err
		}
		if !hasSep {
			sep = "."
		}
		if sep == "" || strings.ContainsAny(sep, "/\\\x00") {
			return pathRule{}, false, errorf("i18n.path.separator must be a short text like . or _")
		}
		return pathRule{kind: "filename", position: position, separator: sep}, explicit, nil
	case typ == "folder":
		if !hasPos {
			position = "collection"
		}
		r := pathRule{kind: "folder", position: position}
		switch position {
		case "collection", "root", "parent":
		case "custom":
			t, _, err := strKey(o, "template")
			if err != nil {
				return pathRule{}, false, err
			}
			t = strings.Trim(t, "/")
			good := strings.Contains(t, "{locale}")
			for _, p := range strings.Split(t, "/") {
				good = good && p != ".." && p != "" && !isVCS(p)
			}
			if !good {
				return pathRule{}, false, errorf("i18n.path.template must be a folder path containing {locale}")
			}
			r.template = t
		default:
			return pathRule{}, false, errorf("i18n.path.position %s must be root, collection, parent or custom", quote(position))
		}
		return r, explicit, nil
	}
	return pathRule{}, false, errorf("i18n.path.type %s must be filename or folder", quote(typ))
}

// collectionConfig resolves a collection's `i18n` against the root's; the collection's
// locales and default override the root's.
func collectionConfig(root *rootI18n, v any) (*CollectionI18n, error) {
	o := NewObj()
	switch t := v.(type) {
	case bool:
		if !t {
			return nil, errorf("i18n must be true or an object with scheme and path")
		}
	case *Obj:
		o = t
	default:
		return nil, errorf("i18n must be true or an object with scheme and path")
	}
	scheme := schemeFiles
	if s, ok := o.Get("scheme"); ok {
		switch s {
		case "files":
		case "fields":
			scheme = schemeFields
		default:
			return nil, errorf("i18n.scheme must be files or fields")
		}
	}
	locales, ok, err := localesOf(o)
	if err != nil {
		return nil, err
	}
	if !ok {
		if root == nil {
			return nil, errorf("i18n needs locales, here or in the root i18n")
		}
		locales = append([]string{}, root.Locales...)
	}
	var def string
	switch {
	case o.Has("default"):
		if def, err = defaultOf(o, locales); err != nil {
			return nil, err
		}
	case root != nil && contains(locales, root.Default):
		def = root.Default
	case root != nil:
		return nil, errorf("i18n.locales must include the default %s", quote(root.Default))
	default:
		def = locales[0]
	}
	c := &CollectionI18n{Default: def, Locales: locales, Scheme: scheme}
	if scheme == schemeFields {
		c.rule = pathRule{kind: "filename", position: "suffix", separator: "."}
		return c, nil
	}
	p, present := o.Get("path")
	if c.rule, c.explicit, err = parsePathRule(p, present); err != nil {
		return nil, err
	}
	return c, nil
}

func joinRel(parts ...string) string {
	var out []string
	for _, p := range parts {
		for _, s := range strings.Split(p, "/") {
			if s != "" && s != "." {
				out = append(out, s)
			}
		}
	}
	return strings.Join(out, "/")
}

// splitFile: dir/name.ext → (dir, name, .ext), the extension from the last dot.
func splitFile(rel string) (string, string, string) {
	dir, file := "", rel
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		dir, file = rel[:i], rel[i+1:]
	}
	if i := strings.LastIndex(file, "."); i > 0 {
		return dir, file[:i], file[i:]
	}
	return dir, file, ""
}

func (c *CollectionI18n) plain(locale string) bool { return locale == c.Default && !c.explicit }

// translations: the locales whose files carry their code, longest first so pt-BR is tried
// before pt.
func (c *CollectionI18n) translations() []string {
	var out []string
	for _, l := range c.Locales {
		if !c.plain(l) {
			out = append(out, l)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

// pathFor: the repo-relative path of locale's copy of the entry at entryRel (relative to
// base, the collection path).
func (c *CollectionI18n) pathFor(base, entryRel, locale string) string {
	if c.Scheme == schemeFields || c.plain(locale) {
		return joinRel(base, entryRel)
	}
	dir, stem, ext := splitFile(entryRel)
	r := c.rule
	if r.kind == "filename" {
		file := stem + r.separator + locale + ext
		if r.position == "prefix" {
			file = locale + r.separator + stem + ext
		}
		return joinRel(base, dir, file)
	}
	switch r.position {
	case "root":
		return joinRel(locale, base, entryRel)
	case "collection":
		return joinRel(base, locale, entryRel)
	case "parent":
		return joinRel(base, dir, locale, stem+ext)
	}
	return joinRel(strings.ReplaceAll(r.template, "{locale}", locale), entryRel)
}

// classify: the entry (relative to base) and locale a repo-relative path holds; ok is false
// when it isn't one of this collection's files.
func (c *CollectionI18n) classify(base, path string) (string, string, bool) {
	base = joinRel(base)
	under := func(root string) (string, bool) {
		root = joinRel(root)
		if root == "" {
			return path, true
		}
		rest, ok := strings.CutPrefix(path, root)
		if !ok {
			return "", false
		}
		rest, ok = strings.CutPrefix(rest, "/")
		return rest, ok && rest != ""
	}
	if c.Scheme == schemeFields {
		rel, ok := under(base)
		return rel, c.Default, ok
	}
	fallback := func(rel string) (string, string, bool) {
		if c.explicit {
			return "", "", false
		}
		return rel, c.Default, true
	}
	r := c.rule
	if r.kind == "filename" {
		rel, ok := under(base)
		if !ok {
			return "", "", false
		}
		dir, stem, ext := splitFile(rel)
		for _, locale := range c.translations() {
			var name string
			var found bool
			if r.position == "suffix" {
				if s, ok := strings.CutSuffix(stem, locale); ok {
					name, found = strings.CutSuffix(s, r.separator)
				}
			} else if s, ok := strings.CutPrefix(stem, locale); ok {
				name, found = strings.CutPrefix(s, r.separator)
			}
			if found && name != "" {
				return joinRel(dir, name+ext), locale, true
			}
		}
		return fallback(rel)
	}
	for _, locale := range c.translations() {
		var rel string
		var ok bool
		switch r.position {
		case "root":
			rel, ok = under(joinRel(locale, base))
		case "collection":
			rel, ok = under(joinRel(base, locale))
		case "custom":
			rel, ok = under(strings.ReplaceAll(r.template, "{locale}", locale))
		case "parent":
			if inner, in := under(base); in {
				if i := strings.LastIndex(inner, "/"); i >= 0 {
					dir, file := inner[:i], inner[i+1:]
					parent, last := "", dir
					if j := strings.LastIndex(dir, "/"); j >= 0 {
						parent, last = dir[:j], dir[j+1:]
					}
					if last == locale {
						rel, ok = joinRel(parent, file), true
					}
				}
			}
		}
		if ok {
			return rel, locale, true
		}
	}
	rel, ok := under(base)
	if !ok {
		return "", "", false
	}
	// A plain default file never sits inside a locale folder of its collection.
	inside := false
	switch r.position {
	case "collection":
		if i := strings.Index(rel, "/"); i >= 0 {
			inside = contains(c.Locales, rel[:i])
		}
	case "parent":
		if i := strings.LastIndex(rel, "/"); i >= 0 {
			dir := rel[:i]
			inside = contains(c.Locales, dir[strings.LastIndex(dir, "/")+1:])
		}
	}
	if inside {
		return "", "", false
	}
	return fallback(rel)
}

// scanBase: the folder to list to find every default-locale file.
func (c *CollectionI18n) scanBase(base string) string {
	if !c.explicit || c.rule.kind == "filename" {
		return joinRel(base)
	}
	switch c.rule.position {
	case "root":
		return joinRel(c.Default, base)
	case "collection":
		return joinRel(base, c.Default)
	case "parent":
		return joinRel(base)
	}
	return joinRel(strings.ReplaceAll(c.rule.template, "{locale}", c.Default))
}

// reserved: a new entry name that would read as a translation (or not as this collection's
// default file at all), like about.fr.md with suffix names or fr/intro.md with locale folders.
func (c *CollectionI18n) reserved(base, entryRel string) bool {
	rel, locale, ok := c.classify(base, c.pathFor(base, entryRel, c.Default))
	return !(ok && rel == entryRel && locale == c.Default)
}
