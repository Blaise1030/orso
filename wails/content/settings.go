package content

// The content side of the project settings file (src/content/settings.rs), plus the few
// src/settings pieces the catalog needs (which file, its format, `root`).
//
// shortcut: src/settings validate also checks root-level keys this package doesn't own
// (installDir, dev, …); a bad one of those doesn't drop media/commit/contentMerge here the way
// settings::load failing does in Rust.

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Blaise1030/orso/wails/platform"
)

var settingsFiles = []string{"orso.yml", "orso.json"}

// settingsFile is the first settings file that exists, else orso.yml.
func settingsFile(project string) string {
	for _, name := range settingsFiles {
		if _, err := os.Lstat(filepath.Join(project, name)); err == nil {
			return name
		}
	}
	return settingsFiles[0]
}

func parseSettingsSource(file, text string) (any, error) {
	if strings.HasSuffix(file, ".yml") || strings.HasSuffix(file, ".yaml") {
		if strings.TrimSpace(text) == "" {
			return NewObj(), nil
		}
		v, err := parseYAML(text)
		if err != nil {
			return nil, errorf("invalid YAML: %v", err)
		}
		return v, nil
	}
	v, err := parseJSON([]byte(text))
	if err != nil {
		return nil, errorf("invalid JSON: %v", err)
	}
	return v, nil
}

type projectSettings struct {
	root         string
	content      []*Obj // validated content nodes, groups keep their children under items/content
	components   *Obj
	contentMerge bool
	i18n         *rootI18n
	media        []*MediaConfig // nil when `media` is unset
	commit       commitSettings
}

func (s *projectSettings) sitePrefix() string {
	if s.root == "." {
		return ""
	}
	return s.root + "/"
}

func (s *projectSettings) siteDir(project string) string {
	if s.root == "." {
		return project
	}
	return filepath.Join(project, s.root)
}

func defaultSettings() *projectSettings {
	return &projectSettings{root: ".", components: NewObj(), contentMerge: true}
}

func invalidSettings(msg string) *platform.Error {
	return platform.BadReq(msg).WithReason("invalid_settings")
}

// settingsForCatalog loads settings for the catalog. A present non-empty `content` that fails
// validation is an error (never a silent fall back to the Astro manifest).
func settingsForCatalog(project string) (*projectSettings, error) {
	file := settingsFile(project)
	b, err := os.ReadFile(filepath.Join(project, file))
	if errors.Is(err, fs.ErrNotExist) {
		return defaultSettings(), nil
	}
	if err != nil {
		return nil, invalidSettings(file + ": could not be read: " + err.Error())
	}
	raw, err := parseSettingsSource(file, string(b))
	if err != nil {
		return nil, invalidSettings(file + ": " + err.Error())
	}
	m := asObj(raw)
	if m == nil {
		return nil, invalidSettings(file + ": must be a map of settings")
	}
	items, _ := asArr(m.V("content"))
	hasContent := len(items) > 0
	s, errs := validateSettings(project, m)
	if len(errs) == 0 {
		return s, nil
	}
	if _, bad := errs["content"]; hasContent || bad {
		return nil, invalidSettings(describe(file, errs))
	}
	return defaultSettings(), nil
}

func describe(file string, errs map[string]string) string {
	keys := make([]string, 0, len(errs))
	for k := range errs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = k + " " + errs[k]
		if k == "_file" {
			parts[i] = errs[k]
		}
	}
	return file + ": " + strings.Join(parts, "; ")
}

func validateSettings(project string, raw *Obj) (*projectSettings, map[string]string) {
	errs := map[string]string{}
	s := defaultSettings()
	switch v := raw.V("root").(type) {
	case nil:
	case string:
		if v != "" {
			if root, msg := validateRoot(project, v); msg != "" {
				errs["root"] = msg
			} else {
				s.root = root
			}
		}
	default:
		errs["root"] = "must be a string"
	}
	s.components = componentsOf(raw, errs)
	s.content = contentOf(raw, s.components, errs)
	s.contentMerge = contentMergeOf(raw, errs)
	s.i18n = i18nOf(raw, s.content, errs)
	s.media = mediaOf(raw, errs)
	s.commit = commitOf(raw, errs)
	return s, errs
}

func normalizeRel(raw string) string {
	var parts []string
	for _, p := range strings.Split(raw, "/") {
		switch p {
		case "", ".":
		case "..":
			if n := len(parts); n > 0 && parts[n-1] != ".." {
				parts = parts[:n-1]
			} else {
				parts = append(parts, p)
			}
		default:
			parts = append(parts, p)
		}
	}
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, "/")
}

// validateRoot is src/settings validate_dir for an explicit `root`.
func validateRoot(project, value string) (string, string) {
	if strings.HasPrefix(value, "/") || filepath.IsAbs(value) {
		return "", "must be a relative path"
	}
	normalized := normalizeRel(value)
	canonProject, err := filepath.EvalSymlinks(project)
	if err != nil {
		return "", "project does not exist: " + err.Error()
	}
	canon, err := filepath.EvalSymlinks(filepath.Join(project, normalized))
	if err != nil {
		return "", "does not exist"
	}
	if _, ok := within(canonProject, canon); !ok {
		return "", "must stay inside the project"
	}
	if meta, err := os.Stat(canon); err != nil || !meta.IsDir() {
		return "", "must be a directory"
	}
	entries, _ := os.ReadDir(canon)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "astro.config.") {
			if meta, err := os.Stat(filepath.Join(canon, e.Name())); err == nil && meta.Mode().IsRegular() {
				return normalized, ""
			}
		}
	}
	return "", "must contain an astro.config.* file"
}

func componentsOf(raw *Obj, errs map[string]string) *Obj {
	v, ok := raw.Get("components")
	if !ok {
		return NewObj()
	}
	o := asObj(v)
	if o == nil {
		errs["components"] = "must be an object of field definitions"
		return NewObj()
	}
	for _, name := range o.Keys() {
		if asObj(o.V(name)) == nil {
			errs["components"] = quote(name) + " must be an object field definition"
			return NewObj()
		}
	}
	return o
}

var contentKinds = []string{"markdown", "mdx", "json", "yaml", "toml", "datagrid", "code", "raw"}
var contentNodeTypes = []string{"collection", "file", "group"}
var groupKeys = []string{"items", "content"}
var collectionOnlyKeys = []string{"kind", "pattern", "format", "delimiters", "subfolders", "exclude",
	"filename", "list", "operations", "preview", "singleton", "view", "create", "i18n", "commit"}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func contentOf(raw *Obj, components *Obj, errs map[string]string) []*Obj {
	v, ok := raw.Get("content")
	if !ok {
		return nil
	}
	items, isArr := asArr(v)
	if !isArr {
		errs["content"] = "must be an array of collections"
		return nil
	}
	if len(items) == 0 {
		return nil
	}
	return parseContentNodes(items, map[string]bool{}, components, errs)
}

func nodeType(n *Obj) string {
	if t, ok := asStr(n.V("type")); ok {
		return t
	}
	return "collection"
}

// children: a group's entries, from items or content.
func children(n *Obj) []*Obj {
	for _, k := range groupKeys {
		if items, ok := asArr(n.V(k)); ok {
			out := make([]*Obj, len(items))
			for i, x := range items {
				out[i] = asObj(x)
			}
			return out
		}
	}
	return nil
}

// flattenContent: collections and files depth-first; groups give way to their entries.
func flattenContent(nodes []*Obj) []*Obj {
	var out []*Obj
	for _, n := range nodes {
		if nodeType(n) == "group" {
			out = append(out, flattenContent(children(n))...)
		} else {
			out = append(out, n)
		}
	}
	return out
}

func parseContentNodes(items []any, names map[string]bool, components *Obj, errs map[string]string) []*Obj {
	fail := func(msg string) []*Obj { errs["content"] = msg; return nil }
	var out []*Obj
	for i, item := range items {
		o := asObj(item)
		if o == nil {
			return fail(errorf("entry %d must be an object", i).Error())
		}
		name, _ := asStr(o.V("name"))
		if name == "" {
			return fail(errorf("entry %d needs a name", i).Error())
		}
		if names[name] {
			return fail("duplicate name " + quote(name))
		}
		names[name] = true
		if t, ok := o.Get("type"); ok {
			if s, isStr := asStr(t); !isStr || !contains(contentNodeTypes, s) {
				return fail(quote(name) + " type must be one of " + strings.Join(contentNodeTypes, ", "))
			}
		}
		typ := nodeType(o)
		if typ == "group" {
			g := parseGroup(name, o, names, components, errs)
			if g == nil {
				return nil
			}
			out = append(out, g)
			continue
		}
		for _, k := range groupKeys {
			if o.Has(k) {
				return fail(quote(name) + " only a group can nest entries; set type: group")
			}
		}
		if p, _ := asStr(o.V("path")); p == "" {
			return fail(quote(name) + " needs a path")
		}
		var kind *string
		if k, ok := asStr(o.V("kind")); ok {
			if !contains(contentKinds, k) {
				return fail(quote(name) + " kind must be one of " + strings.Join(contentKinds, ", "))
			}
			kind = &k
		}
		if err := nodeExtras(name, o, kind); err != nil {
			return fail(err.Error())
		}
		if f, ok := o.Get("fields"); ok {
			if err := validateFieldsArray(name, f, components, nil); err != nil {
				return fail(err.Error())
			}
			if err := checkLocalizedFields(f); err != nil {
				return fail(quote(name) + ": " + err.Error())
			}
			if fieldsMarkLocalized(f) && getStr(asObj(o.V("i18n")), "scheme") != "fields" {
				return fail(quote(name) + ": localized fields need i18n.scheme: fields (one file per entry)")
			}
		}
		if c, ok := o.Get("commit"); ok {
			if _, err := parseCommitSettings(c); err != nil {
				return fail(quote(name) + " commit: " + err.Error())
			}
		}
		if err := nodeTypes(name, o); err != nil {
			return fail(err.Error())
		}
		out = append(out, o)
	}
	return out
}

// nodeTypes stands in for serde's typed deserialisation of a ContentNode.
func nodeTypes(name string, o *Obj) error {
	for _, k := range []string{"label", "path", "pattern", "kind", "preview", "format", "icon"} {
		if v, ok := o.Get(k); ok && v != nil {
			if _, isStr := asStr(v); !isStr {
				return errorf("%s: %s must be a string", quote(name), k)
			}
		}
	}
	for _, k := range []string{"singleton", "subfolders", "list"} {
		if v, ok := o.Get(k); ok && v != nil {
			if _, isBool := asBool(v); !isBool {
				return errorf("%s: %s must be a boolean", quote(name), k)
			}
		}
	}
	if v, ok := o.Get("view"); ok && v != nil {
		if _, err := contentView(v); err != nil {
			return errorf("%s: %v", quote(name), err)
		}
	}
	return nil
}

func parseGroup(name string, o *Obj, names map[string]bool, components *Obj, errs map[string]string) *Obj {
	fail := func(msg string) *Obj { errs["content"] = msg; return nil }
	if o.Has("path") {
		return fail(quote(name) + " group must not have a path")
	}
	if o.Has("fields") {
		return fail(quote(name) + " group must not have fields")
	}
	for _, k := range collectionOnlyKeys {
		if o.Has(k) {
			return fail(quote(name) + " group must not have " + k + ": a group is only a sidebar heading")
		}
	}
	if err := nodeDisplay(name, o); err != nil {
		return fail(err.Error())
	}
	var present []string
	for _, k := range groupKeys {
		if o.Has(k) {
			present = append(present, k)
		}
	}
	if len(present) > 1 {
		return fail(quote(name) + " group lists its entries under items or content, not both")
	}
	g := o.Clone()
	if len(present) == 1 {
		items, ok := asArr(o.V(present[0]))
		if !ok {
			return fail(quote(name) + " group " + present[0] + " must be a list")
		}
		kids := parseContentNodes(items, names, components, errs)
		if _, bad := errs["content"]; bad {
			return nil
		}
		list := make([]any, len(kids))
		for i, k := range kids {
			list[i] = k
		}
		g.Set(present[0], list)
	}
	if err := nodeTypes(name, g); err != nil {
		return fail(err.Error())
	}
	return g
}

// nodeDisplay checks icon and create, which every entry (groups included) may set.
func nodeDisplay(name string, o *Obj) error {
	if v, ok := o.Get("icon"); ok {
		if s, _ := asStr(v); s == "" {
			return errorf("%s icon must be a Hugeicons name", quote(name))
		}
	}
	if v, ok := o.Get("create"); ok {
		c := asObj(v)
		if c == nil {
			return errorf("%s create must be an object", quote(name))
		}
		if l, ok := c.Get("label"); ok {
			if s, _ := asStr(l); s == "" {
				return errorf("%s create.label must be text", quote(name))
			}
		}
	}
	return nil
}

func nodeExtras(name string, o *Obj, kind *string) error {
	var subfolders bool
	switch v := o.V("subfolders").(type) {
	case nil:
		if o.Has("subfolders") {
			return errorf("%s subfolders must be a boolean", quote(name))
		}
		subfolders = getStr(asObj(o.V("view")), "layout") == "tree"
	case bool:
		subfolders = v
	default:
		return errorf("%s subfolders must be a boolean", quote(name))
	}
	var format *string
	if v, ok := o.Get("format"); ok {
		s, isStr := asStr(v)
		if !isStr {
			return errorf("%s format must be a string", quote(name))
		}
		format = &s
	}
	effective := kind
	if format != nil {
		k, err := kindForFormat(*format, kind)
		if err != nil {
			return errorf("%s %v", quote(name), err)
		}
		effective = &k
	}
	if pattern, ok := asStr(o.V("pattern")); ok {
		k := inferKind(pattern)
		if effective != nil {
			k = *effective
		}
		if !patternOK(k, pattern, subfolders) {
			return errorf("%s pattern %s is not supported for kind %s", quote(name), quote(pattern), quote(k))
		}
	}
	if f, ok := o.Get("filename"); ok {
		if _, err := filenameSpecOf(f); err != nil {
			return errorf("%s %v", quote(name), err)
		}
	}
	if v, ok := o.Get("exclude"); ok {
		items, isArr := asArr(v)
		good := isArr
		for _, it := range items {
			s, isStr := asStr(it)
			good = good && isStr && s != "" && !strings.ContainsRune(s, 0) && !strings.Contains(s, "..")
		}
		if !good {
			return errorf("%s exclude must be a list of file names", quote(name))
		}
	}
	dv, dok := o.Get("delimiters")
	if _, err := delimitersOf(dv, dok); err != nil {
		return errorf("%s %v", quote(name), err)
	}
	list := false
	if v, ok := o.Get("list"); ok {
		b, isBool := asBool(v)
		if !isBool {
			return errorf("%s list must be a boolean", quote(name))
		}
		list = b
	}
	if list || (format != nil && *format == "datagrid") {
		k := ""
		if effective != nil {
			k = *effective
		}
		if !listFormatOK(k, format) {
			return errorf("%s list is only supported for JSON, YAML, and datagrid files", quote(name))
		}
	}
	if v, ok := o.Get("operations"); ok {
		ops := asObj(v)
		if ops == nil {
			return errorf("%s operations must be an object", quote(name))
		}
		for _, k := range []string{"create", "rename", "delete"} {
			if x, ok := ops.Get(k); ok {
				if _, isBool := asBool(x); !isBool {
					return errorf("%s operations.%s must be a boolean", quote(name), k)
				}
			}
		}
	}
	if v, ok := o.Get("preview"); ok {
		s, _ := asStr(v)
		if s == "" || strings.Contains(s, "\n") || strings.Contains(s, "..") {
			return errorf("%s preview must be a site path template", quote(name))
		}
	}
	if v, ok := o.Get("view"); ok {
		if err := viewLayout(v); err != nil {
			return errorf("%s %v", quote(name), err)
		}
	}
	return nodeDisplay(name, o)
}

func viewLayout(view any) error {
	v := asObj(view)
	if l, ok := v.Get("layout"); ok {
		if s, _ := asStr(l); s != "list" && s != "tree" {
			return errorf("view.layout must be list or tree")
		}
	}
	plainFile := func(x any) bool {
		s, ok := asStr(x)
		return ok && s != "" && !strings.ContainsAny(s, "/\\\x00") && s != "." && s != ".."
	}
	if n, ok := v.Get("node"); ok {
		switch node := n.(type) {
		case string:
			if !plainFile(node) {
				return errorf("view.node must be a file name such as index.md, or { filename, hideDirs }")
			}
		case *Obj:
			if !plainFile(node.V("filename")) {
				return errorf("view.node.filename must be a file name such as index.md")
			}
			if h, ok := node.Get("hideDirs"); ok {
				if s, _ := asStr(h); s != "nodes" && s != "others" && s != "all" {
					return errorf("view.node.hideDirs must be nodes, others or all")
				}
			}
		default:
			return errorf("view.node must be a file name such as index.md, or { filename, hideDirs }")
		}
	}
	if f, ok := v.Get("foldersFirst"); ok {
		if _, isBool := asBool(f); !isBool {
			return errorf("view.foldersFirst must be true or false")
		}
	}
	return nil
}

// contentView re-serialises a view the way serde writes ContentView: known keys only, in
// struct order, fields always present.
func contentView(v any) (*Obj, error) {
	o := asObj(v)
	if o == nil {
		return nil, errorf("view must be an object")
	}
	strList := func(key string) ([]any, error) {
		items, ok := asArr(o.V(key))
		if !ok {
			return nil, errorf("view.%s must be a list of strings", key)
		}
		for _, it := range items {
			if _, isStr := asStr(it); !isStr {
				return nil, errorf("view.%s must be a list of strings", key)
			}
		}
		return items, nil
	}
	optStr := func(src *Obj, key string, dst *Obj) error {
		if x, ok := src.Get(key); ok && x != nil {
			if _, isStr := asStr(x); !isStr {
				return errorf("view.%s must be a string", key)
			}
			dst.Set(key, x)
		}
		return nil
	}
	out := NewObj()
	fields := []any{}
	if x, ok := o.Get("fields"); ok && x != nil {
		var err error
		if fields, err = strList("fields"); err != nil {
			return nil, err
		}
	}
	out.Set("fields", fields)
	if err := optStr(o, "primary", out); err != nil {
		return nil, err
	}
	for _, k := range []string{"sort", "search"} {
		if x, ok := o.Get(k); ok && x != nil {
			items, err := strList(k)
			if err != nil {
				return nil, err
			}
			out.Set(k, items)
		}
	}
	if x, ok := o.Get("default"); ok && x != nil {
		d := asObj(x)
		if d == nil {
			return nil, errorf("view.default must be an object")
		}
		def := NewObj()
		for _, k := range []string{"sort", "order", "search"} {
			if err := optStr(d, k, def); err != nil {
				return nil, err
			}
		}
		out.Set("default", def)
	}
	if err := optStr(o, "layout", out); err != nil {
		return nil, err
	}
	if x, ok := o.Get("node"); ok && x != nil {
		out.Set("node", x)
	}
	if x, ok := o.Get("foldersFirst"); ok && x != nil {
		out.Set("foldersFirst", x)
	}
	return out, nil
}
