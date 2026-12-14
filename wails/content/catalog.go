package content

// Project-scoped read-only content inventory (src/content/catalog.rs). Collection metadata comes
// from the settings file's `content` when set, otherwise `.astro/orso-content.json`.
//
// shortcut: no catalog or list-value cache (Rust caches per settings/manifest stamp); every call
// rereads. Add one if listing large collections gets slow.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

// manifestFile is written by the orso Astro integration during astro dev and astro sync.
const manifestFile = ".astro/orso-content.json"

const unsupportedReason = "Unsupported collection loader or schema; content is read-only"

type NavNode struct {
	Name     string     `json:"name"`
	Label    *string    `json:"label,omitempty"`
	Type     string     `json:"type"`
	Icon     *string    `json:"icon,omitempty"`
	Children []*NavNode `json:"children,omitempty"`
}

type ContentOps struct {
	Create bool `json:"create"`
	Rename bool `json:"rename"`
	Delete bool `json:"delete"`
}

// Collection is ContentCollection; the JSON field order matches serde's.
type Collection struct {
	Name                string          `json:"name"`
	Label               *string         `json:"label,omitempty"`
	Loader              any             `json:"loader"`
	Kind                string          `json:"kind"`
	Singleton           *string         `json:"singleton"`
	Editable            bool            `json:"editable"`
	SupportedForEditing bool            `json:"supportedForEditing"`
	Reason              *string         `json:"reason"`
	Hidden              bool            `json:"hidden"`
	HasPreviewPath      bool            `json:"hasPreviewPath"`
	Fields              any             `json:"fields"`
	View                *Obj            `json:"view,omitempty"`
	Filename            any             `json:"filename,omitempty"`
	Preview             *string         `json:"preview,omitempty"`
	Create              *Obj            `json:"create,omitempty"`
	Operations          *ContentOps     `json:"operations,omitempty"` // nil when every action is allowed
	List                bool            `json:"list,omitempty"`
	Subfolders          bool            `json:"subfolders,omitempty"`
	Format              *string         `json:"format,omitempty"`
	I18n                *CollectionI18n `json:"i18n,omitempty"`
	AllowCustomMessage  bool            `json:"allowCustomMessage,omitempty"`

	exclude      []string
	delimiters   *delimiters
	fromSettings bool
}

func (c *Collection) base() string    { s, _ := asStr(path2(c.Loader, "base")); return s }
func (c *Collection) pattern() string { s, _ := asStr(path2(c.Loader, "pattern")); return s }

func path2(v any, k string) any { return asObj(v).V(k) }

type EntrySummary struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Values     *Obj   `json:"values,omitempty"`
}

type Entry struct {
	Collection string `json:"collection"`
	ID         string `json:"id"`
	Path       string `json:"path"`
	Kind       string `json:"kind"`
	Source     string `json:"source"`
	Fields     any    `json:"fields"`
	Body       string `json:"body"`
	Branch     string `json:"branch"`
	Hash       string `json:"hash"`
	// In a translated collection: this file's language, and every language of the entry with
	// whether its file exists.
	Locale       *string       `json:"locale,omitempty"`
	Translations []Translation `json:"translations,omitempty"`
}

// Translation is one language of a translated entry.
type Translation struct {
	Locale string `json:"locale"`
	Exists bool   `json:"exists"`
}

func strp(s string) *string { return &s }

func opsResolve(nodeType string, ops *Obj) *ContentOps {
	file := nodeType == "file"
	get := func(k string, def bool) bool {
		if b, ok := asBool(ops.V(k)); ok {
			return b
		}
		return def
	}
	r := &ContentOps{get("create", true), get("rename", !file), get("delete", true)}
	if r.Create && r.Rename && r.Delete {
		return nil
	}
	return r
}

// manifestCollections reads the site's manifest; empty when missing, unreadable or invalid.
func manifestCollections(project, site, prefix string) []*Collection {
	rel, ok := within(project, site)
	if !ok {
		return nil
	}
	file := manifestFile
	if rel != "" {
		file = rel + "/" + manifestFile
	}
	text, utf8ok, err := readFile(project, file)
	if err != nil || !utf8ok {
		return nil
	}
	v, err := parseJSON([]byte(text))
	if err != nil {
		return nil
	}
	m := asObj(v)
	if n, ok := m.V("version").(json.Number); !ok || n.String() != "1" {
		return nil
	}
	items, ok := asArr(m.V("collections"))
	if !ok {
		return nil
	}
	var out []*Collection
	for _, item := range items {
		c, ok := manifestCollection(asObj(item))
		if !ok {
			return nil
		}
		// Bases are relative to the Astro root; make them repo-relative.
		if loader := asObj(c.Loader); loader != nil {
			if b, ok := asStr(loader.V("base")); ok {
				loader.Set("base", prefix+b)
			}
		}
		out = append(out, c)
	}
	return out
}

// manifestCollection deserialises one manifest collection the way serde would; ok is false
// for a shape serde would refuse (which empties the whole catalog).
func manifestCollection(o *Obj) (*Collection, bool) {
	if o == nil {
		return nil, false
	}
	name, ok1 := asStr(o.V("name"))
	kind, ok2 := asStr(o.V("kind"))
	if !ok1 || !ok2 {
		return nil, false
	}
	c := &Collection{Name: name, Kind: kind, Loader: o.V("loader"), Fields: o.V("fields")}
	good := true
	optStr := func(k string) *string {
		v := o.V(k)
		if v == nil {
			return nil
		}
		s, ok := asStr(v)
		good = good && ok
		return &s
	}
	optBool := func(k string) bool {
		v := o.V(k)
		if v == nil {
			good = good && !o.Has(k)
			return false
		}
		b, ok := asBool(v)
		good = good && ok
		return b
	}
	c.Label = optStr("label")
	c.Singleton = optStr("singleton")
	c.Reason = optStr("reason")
	c.Preview = optStr("preview")
	c.Format = optStr("format")
	c.Editable = optBool("editable")
	c.SupportedForEditing = optBool("supportedForEditing")
	c.Hidden = optBool("hidden")
	c.HasPreviewPath = optBool("hasPreviewPath")
	c.List = optBool("list")
	c.Subfolders = optBool("subfolders")
	// serde keeps any JSON value for view; only an object means anything to the editor.
	c.View = asObj(o.V("view"))
	c.Filename = o.V("filename")
	if v := o.V("create"); v != nil {
		cr := asObj(v)
		if cr == nil {
			return nil, false
		}
		c.Create = NewObj()
		if l := optStr2(cr, "label", &good); l != nil {
			c.Create.Set("label", *l)
		}
	}
	if v := o.V("operations"); v != nil {
		ops := asObj(v)
		var r ContentOps
		var okC, okR, okD bool
		r.Create, okC = asBool(ops.V("create"))
		r.Rename, okR = asBool(ops.V("rename"))
		r.Delete, okD = asBool(ops.V("delete"))
		if !okC || !okR || !okD {
			return nil, false
		}
		if !(r.Create && r.Rename && r.Delete) {
			c.Operations = &r
		}
	}
	if v := o.V("exclude"); v != nil {
		items, ok := asArr(v)
		if !ok {
			return nil, false
		}
		for _, it := range items {
			s, ok := asStr(it)
			if !ok {
				return nil, false
			}
			c.exclude = append(c.exclude, s)
		}
	}
	if v := o.V("delimiters"); v != nil {
		pair, ok := asArr(v)
		if !ok || len(pair) != 2 {
			return nil, false
		}
		open, ok1 := asStr(pair[0])
		closing, ok2 := asStr(pair[1])
		if !ok1 || !ok2 {
			return nil, false
		}
		c.delimiters = &delimiters{open, closing}
	}
	return c, good
}

func optStr2(o *Obj, k string, good *bool) *string {
	v := o.V(k)
	if v == nil {
		return nil
	}
	s, ok := asStr(v)
	*good = *good && ok
	return &s
}

// supported: the loader names a relative base and a pattern this daemon can list.
func supported(c *Collection) bool {
	base, ok1 := asStr(path2(c.Loader, "base"))
	pattern, ok2 := asStr(path2(c.Loader, "pattern"))
	if !ok1 || !ok2 || strings.ContainsRune(base, 0) || strings.HasPrefix(base, "/") {
		return false
	}
	for _, p := range strings.Split(base, "/") {
		if p == ".." {
			return false
		}
	}
	return patternOK(c.Kind, pattern, c.Subfolders)
}

func collectionFromConfig(cfg *Obj, prefix string, components *Obj) (*Collection, error) {
	p := getStr(cfg, "path")
	typ := nodeType(cfg)
	var kind string
	var kindp *string
	if k, ok := asStr(cfg.V("kind")); ok {
		kindp = &k
	}
	format, hasFormat := asStr(cfg.V("format"))
	switch {
	case hasFormat:
		k, err := kindForFormat(format, kindp)
		if err != nil {
			return nil, err
		}
		kind = k
	case kindp != nil:
		kind = *kindp
	case typ == "file":
		kind = inferKind(p)
	default:
		kind = inferKind(getStr(cfg, "pattern"))
	}
	var baseRel, pattern string
	if typ == "file" {
		dir, file := path.Split(p)
		baseRel = strings.TrimSuffix(dir, "/")
		if baseRel == "" {
			baseRel = "."
		}
		pattern = file
		if pattern == "" {
			pattern = p
		}
	} else {
		baseRel = strings.TrimPrefix(p, "./")
		pattern = defaultPattern(kind)
		if s, ok := asStr(cfg.V("pattern")); ok {
			pattern = s
		}
	}
	base := prefix + strings.TrimPrefix(baseRel, "./")
	fields := emptyDescriptor()
	if f, ok := cfg.Get("fields"); ok && f != nil {
		var err error
		if fields, err = fieldsToDescriptor(f, components); err != nil {
			return nil, err
		}
	}
	var singleton *string
	if typ == "file" {
		singleton = strp(fileSingletonID(p, getStr(cfg, "name")))
	} else if isTrue(cfg.V("singleton")) {
		singleton = strp(getStr(cfg, "name"))
	}
	var view *Obj
	if v, ok := cfg.Get("view"); ok && v != nil {
		view, _ = contentView(v)
	}
	dv, dok := cfg.Get("delimiters")
	delims, err := delimitersOf(dv, dok && dv != nil)
	if err != nil {
		return nil, err
	}
	var formatp *string
	if hasFormat {
		formatp = &format
	}
	preview, _ := asStr(cfg.V("preview"))
	c := &Collection{
		Name:                getStr(cfg, "name"),
		Loader:              obj("base", base, "pattern", pattern),
		Kind:                kind,
		Singleton:           singleton,
		SupportedForEditing: true,
		HasPreviewPath:      preview != "",
		Fields:              fields,
		View:                view,
		Filename:            cfg.V("filename"),
		Operations:          opsResolve(typ, asObj(cfg.V("operations"))),
		List:                isTrue(cfg.V("list")) || format == "datagrid" || kind == "datagrid",
		Format:              formatp,
		exclude:             nil,
		delimiters:          delims,
		fromSettings:        true,
	}
	if l, ok := asStr(cfg.V("label")); ok {
		c.Label = &l
	}
	if preview != "" {
		c.Preview = &preview
	}
	if cr := asObj(cfg.V("create")); cr != nil {
		c.Create = NewObj()
		if l, ok := asStr(cr.V("label")); ok {
			c.Create.Set("label", l)
		}
	}
	// A tree is browsed by folder, so it lists nested entries unless told not to.
	if b, ok := asBool(cfg.V("subfolders")); ok {
		c.Subfolders = b
	} else {
		c.Subfolders = getStr(asObj(cfg.V("view")), "layout") == "tree"
	}
	if ex, ok := asArr(cfg.V("exclude")); ok {
		for _, e := range ex {
			s, _ := asStr(e)
			c.exclude = append(c.exclude, s)
		}
	}
	return c, nil
}

func fileSingletonID(p, fallback string) string {
	name := path.Base(p)
	if p == "" || name == "." || name == "/" {
		return fallback
	}
	if at := strings.LastIndex(name, "."); at > 0 {
		name = name[:at]
	}
	if name == "" {
		return fallback
	}
	return name
}

// finish applies editability, keeping the manifest's read-only reason when it gives one.
func finish(collections []*Collection) []*Collection {
	for _, c := range collections {
		c.Editable = !c.Hidden && c.SupportedForEditing && supported(c) && c.Fields != nil && !requiredUnsupported(c.Fields)
		if c.Editable {
			c.Reason = nil
		} else if c.Reason == nil {
			c.Reason = strp(unsupportedReason)
		}
	}
	return collections
}

func navFromSettings(nodes []*Obj) []*NavNode {
	out := []*NavNode{}
	for _, n := range nodes {
		node := &NavNode{Name: getStr(n, "name"), Type: nodeType(n)}
		if l, ok := asStr(n.V("label")); ok {
			node.Label = &l
		}
		if i, ok := asStr(n.V("icon")); ok {
			node.Icon = &i
		}
		if node.Type == "group" {
			node.Children = navFromSettings(children(n))
		}
		out = append(out, node)
	}
	return out
}

func navFromCollections(collections []*Collection) []*NavNode {
	out := []*NavNode{}
	for _, c := range collections {
		t := "collection"
		if c.Singleton != nil {
			t = "file"
		}
		out = append(out, &NavNode{Name: c.Name, Label: c.Label, Type: t})
	}
	return out
}

// ListCatalog: collections plus sidebar nav.
func ListCatalog(project string) ([]*Collection, []*NavNode, error) {
	s, err := settingsForCatalog(project)
	if err != nil {
		return nil, nil, err
	}
	prefix := s.sitePrefix()
	if len(s.content) == 0 {
		collections := finish(manifestCollections(project, s.siteDir(project), prefix))
		return collections, navFromCollections(collections), nil
	}
	var collections []*Collection
	for _, node := range flattenContent(s.content) {
		c, err := collectionFromConfig(node, prefix, s.components)
		if err == nil {
			if v, ok := node.Get("i18n"); ok && v != nil {
				if c.I18n, err = collectionConfig(s.i18n, v); err != nil {
					err = errorf("%s %v", quote(c.Name), err)
				}
			}
		}
		if err != nil {
			return nil, nil, invalidSettings(settingsFile(project) + ": " + err.Error())
		}
		var nodeCommit *commitSettings
		if v, ok := node.Get("commit"); ok {
			if cs, err := parseCommitSettings(v); err == nil {
				nodeCommit = &cs
			}
		}
		c.AllowCustomMessage = mergeCommitSettings(s.commit, nodeCommit).allowsCustomMessage()
		collections = append(collections, c)
	}
	return finish(collections), navFromSettings(s.content), nil
}

func ListCollections(project string) ([]*Collection, error) {
	c, _, err := ListCatalog(project)
	return c, err
}

func collection(project, name string) (*Collection, error) {
	all, err := ListCollections(project)
	if err != nil {
		return nil, err
	}
	for _, c := range all {
		if c.Name == name {
			return c, nil
		}
	}
	return nil, platform.Enoent("no such content collection")
}

// viewPaths: the field paths a collection's list view shows, sorted and deduplicated.
func viewPaths(c *Collection) []string {
	if c.View == nil {
		return nil
	}
	var paths []string
	if fs, ok := asArr(c.View.V("fields")); ok {
		for _, f := range fs {
			if s, ok := asStr(f); ok {
				paths = append(paths, s)
			}
		}
	}
	for _, k := range []string{"primary", "sort", "search"} {
		switch v := c.View.V(k).(type) {
		case string:
			paths = append(paths, v)
		case []any:
			for _, it := range v {
				if s, ok := asStr(it); ok {
					paths = append(paths, s)
				}
			}
		}
	}
	if d := asObj(c.View.V("default")); d != nil {
		for _, k := range []string{"sort", "search"} {
			if s, ok := asStr(d.V(k)); ok {
				paths = append(paths, s)
			}
		}
	}
	sortStrings(paths)
	out := paths[:0]
	for i, p := range paths {
		if i == 0 || p != paths[i-1] {
			out = append(out, p)
		}
	}
	return out
}

func projectValues(fields any, paths []string) *Obj {
	out := NewObj()
	for _, p := range paths {
		cur := fields
		found := true
		for _, part := range strings.Split(p, ".") {
			o := asObj(cur)
			v, ok := o.Get(part)
			if !ok {
				found = false
				break
			}
			cur = v
		}
		if found {
			out.Set(p, cur)
		}
	}
	return out
}

func listValues(project, rel string, c *Collection, paths []string) *Obj {
	if len(paths) == 0 {
		return nil
	}
	text, ok, err := readFile(project, rel)
	if err != nil || !ok {
		return nil
	}
	fields, _ := c.parse(text)
	// Invalid or empty parses still list the row; arrays (list files) have no columns.
	if asObj(fields) == nil {
		return nil
	}
	if v := projectValues(fields, paths); v.Len() > 0 {
		return v
	}
	return nil
}

func entries(project string, c *Collection) ([]EntrySummary, error) {
	out := []EntrySummary{}
	if !supported(c) {
		return out, nil
	}
	paths := viewPaths(c)
	var files [][2]string
	var err error
	if c.I18n != nil {
		files, err = translatedFiles(project, c.base(), c.pattern(), c.Subfolders, c.exclude, c.I18n)
	} else {
		files, err = collectFiles(project, c.base(), c.pattern(), c.Subfolders, c.exclude)
	}
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		out = append(out, EntrySummary{Collection: c.Name, ID: f[0], Path: f[1], Kind: c.Kind,
			Values: listValues(project, f[1], c, paths)})
	}
	return out, nil
}

// collectFiles walks base (depth-first, like the Rust stack) for files the pattern lists.
func collectFiles(project, base, pattern string, subfolders bool, exclude []string) ([][2]string, error) {
	var out [][2]string
	stack := []string{base}
	recursive := subfolders || strings.HasPrefix(pattern, "**/")
	first := true
	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		items, err := tree(project, dir)
		if err != nil {
			var e *platform.Error
			if first && asPlatform(err, &e) && e.Code == "ENOENT" {
				return nil, nil
			}
			return nil, err
		}
		first = false
		for _, it := range items {
			if it.dir {
				if recursive {
					stack = append(stack, it.path)
				}
				continue
			}
			rel := strings.TrimLeft(strings.TrimPrefix(it.path, base), "/")
			if listed(rel, pattern, subfolders, exclude) {
				out = append(out, [2]string{idOf(rel), it.path})
			}
		}
	}
	return out, nil
}

func ListEntries(project, name string) ([]EntrySummary, error) {
	c, err := collection(project, name)
	if err != nil {
		return nil, err
	}
	return entries(project, c)
}

func ReadEntry(project, collectionName, id string) (*Entry, error) {
	return ReadEntryIn(project, collectionName, id, nil)
}

// ReadEntryIn reads an entry in locale (the default when nil) for a translated collection.
func ReadEntryIn(project, collectionName, id string, locale *string) (*Entry, error) {
	c, err := collection(project, collectionName)
	if err != nil {
		return nil, err
	}
	if locale != nil && c.I18n == nil {
		return nil, platform.BadReq(c.Name + " is not translated")
	}
	list, err := entries(project, c)
	if err != nil {
		return nil, err
	}
	for _, e := range list {
		if e.ID != id {
			continue
		}
		if locale == nil && c.I18n != nil {
			locale = &c.I18n.Default
		}
		rel := entryRel(c, e.Path)
		p := e.Path
		if locale != nil {
			if p, err = localePath(c, rel, *locale); err != nil {
				return nil, err
			}
		}
		source, ok, err := readFile(project, p)
		if err != nil {
			var pe *platform.Error
			if asPlatform(err, &pe) && pe.Code == "ENOENT" {
				return nil, platform.Enoent("this entry has no translation in that language")
			}
			return nil, err
		}
		if !ok {
			return nil, platform.BadReq("content entry is not UTF-8")
		}
		entry := c.entry(e.ID, p, source, platform.CurrentBranch(project))
		if locale != nil {
			entry = withTranslations(project, c, rel, *locale, entry)
		}
		return entry, nil
	}
	return nil, platform.Enoent("no such content entry")
}

// translatedFiles: a translated collection's entries, its default-language files named as if
// untranslated.
func translatedFiles(project, base, pattern string, subfolders bool, exclude []string, i18n *CollectionI18n) ([][2]string, error) {
	var out [][2]string
	stack := []string{i18n.scanBase(base)}
	first := true
	for len(stack) > 0 {
		dir := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		items, err := tree(project, dir)
		if err != nil {
			var e *platform.Error
			if first && asPlatform(err, &e) && e.Code == "ENOENT" {
				return nil, nil
			}
			return nil, err
		}
		first = false
		for _, it := range items {
			if it.dir {
				stack = append(stack, it.path)
				continue
			}
			rel, locale, ok := i18n.classify(base, it.path)
			if ok && locale == i18n.Default && listed(rel, pattern, subfolders, exclude) {
				out = append(out, [2]string{idOf(rel), it.path})
			}
		}
	}
	return out, nil
}

// entryRel: the entry's path relative to the collection folder, untranslated (about.md), from
// its default-language file's path; "" for an untranslated collection.
func entryRel(c *Collection, defaultPath string) string {
	if c.I18n == nil {
		return ""
	}
	rel, _, _ := c.I18n.classify(c.base(), defaultPath)
	return rel
}

// localePath: the path of locale's file of the entry at rel. Refuses a language the
// collection doesn't have.
func localePath(c *Collection, rel, locale string) (string, error) {
	if c.I18n == nil {
		return "", platform.BadReq(c.Name + " is not translated")
	}
	if !contains(c.I18n.Locales, locale) {
		return "", platform.BadReq(c.Name + " has no language " + quote(locale)).WithReason("invalid_locale")
	}
	p := c.I18n.pathFor(c.base(), rel, locale)
	if hasVCS(p) {
		return "", unsafePath("content path enters version-control metadata")
	}
	return p, nil
}

// withTranslations marks entry as locale's file of the entry at rel and lists which languages
// exist.
func withTranslations(project string, c *Collection, rel, locale string, entry *Entry) *Entry {
	if c.I18n == nil {
		return entry
	}
	entry.Translations = []Translation{}
	for _, l := range c.I18n.Locales {
		meta, err := os.Lstat(filepath.Join(project, c.I18n.pathFor(c.base(), rel, l)))
		entry.Translations = append(entry.Translations, Translation{l, err == nil && meta.Mode().IsRegular()})
	}
	entry.Locale = &locale
	return entry
}

func hashOf(source string) string {
	sum := sha256.Sum256([]byte(source))
	return hex.EncodeToString(sum[:])
}

func (c *Collection) parse(source string) (any, string) {
	return parseDocument(c.Kind, c.Format, c.delimiters, source)
}

func (c *Collection) entry(id, path, source, branch string) *Entry {
	fields, body := c.parse(source)
	return &Entry{Collection: c.Name, ID: id, Path: path, Kind: c.Kind, Source: source,
		Fields: fields, Body: body, Branch: branch, Hash: hashOf(source)}
}

// buildEntry parses source by kind alone (src/content/catalog.rs build_entry).
func buildEntry(collection, id, path, kind, source, branch string) *Entry {
	c := &Collection{Name: collection, Kind: kind}
	return c.entry(id, path, source, branch)
}
