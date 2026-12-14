package content

// The rest of the content section of the settings file (src/content/settings.rs): field-array
// checks, contentMerge, i18n, media libraries and commit settings (src/settings commit_of).

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// listAndOptionsOK checks `list: true | {min, max, default, collapsible}`, min/max/collapsible
// on an array, and `options: {values, multiple, …}`.
func listAndOptionsOK(f *Obj) error {
	var limits *Obj
	switch l := f.V("list").(type) {
	case nil, bool:
		if _, present := f.Get("list"); present && l == nil {
			return errorf("list must be true, false or an object")
		}
		if f.V("type") == "array" {
			limits = f
		}
	case *Obj:
		limits = l
	default:
		return errorf("list must be true, false or an object")
	}
	if limits != nil {
		count := func(key string) (*uint64, error) {
			v, ok := limits.Get(key)
			if !ok {
				return nil, nil
			}
			n, ok := asU64(v)
			if !ok {
				return nil, errorf("%s must be a whole number, 0 or more", key)
			}
			return &n, nil
		}
		min, err := count("min")
		if err != nil {
			return err
		}
		max, err := count("max")
		if err != nil {
			return err
		}
		if min != nil && max != nil && *min > *max {
			return errorf("min must not be more than max")
		}
		switch c := limits.V("collapsible").(type) {
		case bool:
		case *Obj:
			if v, ok := c.Get("collapsed"); ok {
				if _, isBool := asBool(v); !isBool {
					return errorf("collapsible.collapsed must be a boolean")
				}
			}
			if v, ok := c.Get("summary"); ok {
				if _, isStr := asStr(v); !isStr {
					return errorf("collapsible.summary must be a string")
				}
			}
		case nil:
			if limits.Has("collapsible") {
				return errorf("collapsible must be a boolean or an object")
			}
		default:
			return errorf("collapsible must be a boolean or an object")
		}
	}
	maps := []*Obj{f}
	if v, ok := f.Get("options"); ok {
		o := asObj(v)
		if o == nil {
			return errorf("options must be an object")
		}
		maps = append(maps, o)
	}
	for _, m := range maps {
		if v, ok := m.Get("values"); ok {
			if _, isArr := asArr(v); !isArr {
				return errorf("values must be a list")
			}
		}
		if v, ok := m.Get("multiple"); ok {
			if _, isBool := asBool(v); !isBool {
				return errorf("multiple must be a boolean")
			}
		}
	}
	return nil
}

func validateFieldsArray(owner string, fields any, components *Obj, stack []string) error {
	arr, ok := asArr(fields)
	if !ok {
		return errorf("%s fields must be an array", quote(owner))
	}
	for _, field := range arr {
		f := asObj(field)
		if f == nil {
			return errorf("%s fields entries must be objects", quote(owner))
		}
		fname := getStr(f, "name")
		_, hasType := asStr(f.V("type"))
		comp, hasComponent := asStr(f.V("component"))
		if hasType && hasComponent {
			return errorf("%s: field %s must not set both type and component", quote(owner), quote(fname))
		}
		if !hasType && !hasComponent {
			return errorf("%s: field %s needs a type or component", quote(owner), quote(fname))
		}
		if err := listAndOptionsOK(f); err != nil {
			return errorf("%s: field %s %v", quote(owner), quote(fname), err)
		}
		if getStr(f, "type") == "rich-text" && fname != "body" {
			return errorf("%s: rich-text is only allowed on the body field", quote(owner))
		}
		// Saves check `pattern` with RE2 (like Rust's regex crate), so a pattern it can't compile
		// would refuse every save of that field; refuse the config instead.
		var re string
		switch p := f.V("pattern").(type) {
		case string:
			re = p
		case *Obj:
			re = getStr(p, "regex")
		}
		if re != "" {
			if _, err := regexp.Compile(re); err != nil {
				return errorf("%s: field %s pattern %s is not a regular expression orso can check (lookaround and backreferences are not supported)", quote(owner), quote(fname), quote(re))
			}
		}
		if hasComponent {
			if contains(stack, comp) {
				return errorf("%s: component cycle involving %s", quote(owner), quote(comp))
			}
			def, ok := components.Get(comp)
			if !ok {
				return errorf("%s: unknown component %s", quote(owner), quote(comp))
			}
			d := asObj(def)
			if d == nil {
				return errorf("component %s must be an object", quote(comp))
			}
			if nested, ok := d.Get("fields"); ok {
				if err := validateFieldsArray(owner, nested, components, append(stack, comp)); err != nil {
					return err
				}
			}
		}
		if nested, ok := f.Get("fields"); ok {
			if err := validateFieldsArray(owner, nested, components, stack); err != nil {
				return err
			}
		}
		// An array's `items` is one more field (Repeatable writes nested fields there).
		if items := asObj(f.V("items")); items != nil && (items.Has("type") || items.Has("component")) {
			// Named after its list, so a problem names the field the author wrote.
			item := items.Clone()
			if fname != "" {
				item.SetDefault("name", fname)
			}
			if err := validateFieldsArray(owner, []any{item}, components, stack); err != nil {
				return err
			}
		}
		if blocks, ok := asArr(f.V("blocks")); ok {
			for _, b := range blocks {
				block := asObj(b)
				if block == nil {
					return errorf("%s blocks must be objects", quote(owner))
				}
				if getStr(block, "name") == "" {
					return errorf("%s each block needs a name", quote(owner))
				}
				if nested, ok := block.Get("fields"); ok {
					if err := validateFieldsArray(owner, nested, components, stack); err != nil {
						return err
					}
				}
			}
		}
	}
	return nil
}

func contentMergeOf(raw *Obj, errs map[string]string) bool {
	direct, hasDirect := raw.Get("contentMerge")
	nested, hasNested := asObj(dig(raw, "settings", "content")).Get("merge")
	d, dOK := asBool(direct)
	n, nOK := asBool(nested)
	switch {
	case !hasDirect && !hasNested:
		return true
	case hasDirect && !hasNested && dOK:
		return d
	case !hasDirect && hasNested && nOK:
		return n
	case dOK && nOK && d == n:
		return d
	case dOK && nOK:
		errs["contentMerge"] = "contentMerge and settings.content.merge disagree"
	default:
		errs["contentMerge"] = "must be a boolean (or settings.content.merge)"
	}
	return true
}

func i18nOf(raw *Obj, content []*Obj, errs map[string]string) *rootI18n {
	var root *rootI18n
	if v, ok := raw.Get("i18n"); ok {
		r, err := rootConfig(v)
		if err != nil {
			errs["i18n"] = err.Error()
			return nil
		}
		root = r
	}
	for _, node := range flattenContent(content) {
		v, ok := node.Get("i18n")
		if !ok || v == nil {
			continue
		}
		// Keep the first problem under `content`, which may be from contentOf.
		if _, bad := errs["content"]; bad {
			continue
		}
		name := quote(getStr(node, "name"))
		if nodeType(node) == "file" {
			errs["content"] = name + ": i18n is only supported on collections"
		} else if _, err := collectionConfig(root, v); err != nil {
			errs["content"] = name + " " + err.Error()
		}
	}
	return root
}

// MediaConfig is one media library (`media` in the settings file): uploads are written to
// `input`, a folder relative to the repository root (even when `root` is set), and entries
// store `output` + "/" + the file name.
type MediaConfig struct {
	Name       string
	Label      *string
	Input      string
	Output     string
	Categories []string
	Extensions []string // nil when unset; overrides Categories
	Rename     string   // renameKeep, renameSafe or renameRandom
}

func (m *MediaConfig) allowedExtensions() ([]string, error) {
	return allowedExtensions(m.Categories, m.Extensions)
}

// wire is the library as GET /api/content/collections shows it.
func (m *MediaConfig) wire(withLabel bool) *Obj {
	o := obj("name", m.Name)
	if withLabel {
		if m.Label != nil {
			o.Set("label", *m.Label)
		} else {
			o.Set("label", nil)
		}
	}
	cats := make([]any, len(m.Categories))
	for i, c := range m.Categories {
		cats[i] = c
	}
	o.Set("input", m.Input)
	o.Set("output", m.Output)
	o.Set("categories", cats)
	if exts, err := m.allowedExtensions(); err == nil {
		list := make([]any, len(exts))
		for i, e := range exts {
			list[i] = e
		}
		o.Set("extensions", list)
	} else {
		o.Set("extensions", nil)
	}
	o.Set("rename", renameWire(m.Rename))
	return o
}

func mediaOf(raw *Obj, errs map[string]string) []*MediaConfig {
	v, ok := raw.Get("media")
	if !ok {
		return nil
	}
	switch t := v.(type) {
	case string:
		if m := mediaFromParts("default", nil, t, nil, nil, nil, renameKeep, "media", errs); m != nil {
			return []*MediaConfig{m}
		}
		return nil
	case *Obj:
		if m := parseMediaObject(t, "default", "media", errs); m != nil {
			return []*MediaConfig{m}
		}
		return nil
	case []any:
		if len(t) == 0 {
			errs["media"] = "list at least one media library"
			return nil
		}
		var libs []*MediaConfig
		names := map[string]bool{}
		for i, item := range t {
			path := fmt.Sprintf("media[%d]", i)
			o := asObj(item)
			if o == nil {
				errs[path] = "each media library must be an object"
				continue
			}
			name, isStr := asStr(o.V("name"))
			if !isStr {
				errs[path] = "needs a unique name"
				continue
			}
			name = strings.TrimSpace(name)
			good := name != ""
			for _, c := range name {
				good = good && (c < 128 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') || c == '_' || c == '-')
			}
			if !good {
				errs[path] = "name must be letters, numbers, dashes or underscores"
				continue
			}
			if names[name] {
				errs[path] = "duplicate media library name " + quote(name)
				continue
			}
			names[name] = true
			if m := parseMediaObject(o, name, path, errs); m != nil {
				libs = append(libs, m)
			}
		}
		return libs
	}
	errs["media"] = "must be a folder name, { input, output }, or a list of named libraries"
	return nil
}

func parseMediaObject(o *Obj, defaultName, path string, errs map[string]string) *MediaConfig {
	name := defaultName
	if n, ok := asStr(o.V("name")); ok && strings.TrimSpace(n) != "" {
		name = strings.TrimSpace(n)
	}
	var label *string
	if l, ok := asStr(o.V("label")); ok {
		label = &l
	}
	input, ok1 := asStr(o.V("input"))
	output, ok2 := asStr(o.V("output"))
	if !ok1 || !ok2 {
		errs[path] = "needs input (a folder) and output (its public path), both strings"
		return nil
	}
	var categories []string
	if v, ok := o.Get("categories"); ok {
		items, isArr := asArr(v)
		if !isArr {
			errs[path+".categories"] = "must be a list of strings"
			return nil
		}
		for _, it := range items {
			if s, ok := asStr(it); ok {
				categories = append(categories, s)
			}
		}
	}
	if len(categories) > 0 {
		if _, err := extensionsForCategories(categories); err != nil {
			errs[path+".categories"] = err.Error()
			return nil
		}
	}
	var extensions []string
	if v, ok := o.Get("extensions"); ok {
		items, isArr := asArr(v)
		if !isArr {
			errs[path+".extensions"] = "must be a list of strings"
			return nil
		}
		extensions = []string{}
		for _, it := range items {
			if s, ok := asStr(it); ok {
				if e := strings.ToLower(strings.TrimLeft(s, ".")); e != "" {
					extensions = append(extensions, e)
				}
			}
		}
	}
	rename := renameKeep
	if v, ok := o.Get("rename"); ok {
		r, err := renameFromValue(v)
		if err != nil {
			errs[path+".rename"] = err.Error()
			return nil
		}
		rename = r
	}
	return mediaFromParts(name, label, input, &output, categories, extensions, rename, path, errs)
}

func mediaFromParts(name string, label *string, input string, output *string, categories, extensions []string, rename, path string, errs map[string]string) *MediaConfig {
	input = strings.Trim(input, "/")
	good := input != "" && !strings.ContainsAny(input, "\\\x00")
	for _, p := range strings.Split(input, "/") {
		good = good && p != "" && p != "." && p != ".." && !strings.EqualFold(p, ".git")
	}
	if !good {
		errs[path] = "input must be a folder inside the repository, like public/uploads"
		return nil
	}
	out := "/" + input
	if output != nil {
		out = strings.TrimRight(*output, "/")
	}
	return &MediaConfig{Name: name, Label: label, Input: input, Output: out,
		Categories: categories, Extensions: extensions, Rename: rename}
}

// mediaLibraries: the project's media libraries, nil when `media` is unset or the settings
// don't load.
func mediaLibraries(project string) []*MediaConfig {
	s, err := loadSettings(project)
	if err != nil {
		return nil
	}
	return s.media
}

// commitSettings is `settings.commit` (or a node's `commit`), as in Pages CMS. identity is
// accepted for compatibility and ignored: orso always commits as the signed-in user.
type commitSettings struct {
	identity           *string
	allowCustomMessage *bool
	templates          *commitTemplates
}

type commitTemplates struct {
	create, update, delete, rename *string
}

func (c commitSettings) allowsCustomMessage() bool {
	return c.allowCustomMessage != nil && *c.allowCustomMessage
}

func commitOf(raw *Obj, errs map[string]string) commitSettings {
	v, ok := asObj(raw.V("settings")).Get("commit")
	if !ok {
		if v, ok = raw.Get("commit"); !ok {
			return commitSettings{}
		}
	}
	c, err := parseCommitSettings(v)
	if err != nil {
		errs["settings.commit"] = err.Error()
		return commitSettings{}
	}
	return c
}

// parseCommitSettings reads a `commit` map (identity, allowCustomMessage, templates).
func parseCommitSettings(v any) (commitSettings, error) {
	var out commitSettings
	o := asObj(v)
	if o == nil {
		return out, errorf("must be a map")
	}
	if id, ok := o.Get("identity"); ok {
		s, _ := asStr(id)
		if s != "app" && s != "user" {
			return out, errorf("identity must be \"app\" or \"user\"")
		}
		out.identity = &s
	}
	if a, ok := o.Get("allowCustomMessage"); ok {
		b, isBool := asBool(a)
		if !isBool {
			return out, errorf("allowCustomMessage must be a boolean")
		}
		out.allowCustomMessage = &b
	}
	if t, ok := o.Get("templates"); ok {
		m := asObj(t)
		if m == nil {
			return out, errorf("templates must be a map")
		}
		out.templates = &commitTemplates{}
		for key, dst := range map[string]**string{"create": &out.templates.create, "update": &out.templates.update,
			"delete": &out.templates.delete, "rename": &out.templates.rename} {
			if x, ok := m.Get(key); ok {
				s, isStr := asStr(x)
				if !isStr {
					return out, errorf("templates.%s must be a string", key)
				}
				*dst = &s
			}
		}
	}
	return out, nil
}

// loadSettings is settings::load for the parts content owns: an invalid file is an error.
func loadSettings(project string) (*projectSettings, error) {
	file := settingsFile(project)
	text, err := readSettingsText(project, file)
	if err != nil {
		return nil, err
	}
	if text == nil {
		return defaultSettings(), nil
	}
	raw, err := parseSettingsSource(file, *text)
	if err != nil {
		return nil, invalidSettings(file + ": " + err.Error())
	}
	m := asObj(raw)
	if m == nil {
		return nil, invalidSettings(file + ": must be a map of settings")
	}
	s, errs := validateSettings(project, m)
	if len(errs) > 0 {
		return nil, invalidSettings(describe(file, errs))
	}
	return s, nil
}

// sitePrefix: settings::site_prefix, "" when the settings don't load.
func sitePrefix(project string) string {
	s, err := loadSettings(project)
	if err != nil {
		return ""
	}
	return s.sitePrefix()
}

// findNode: the content node called name, groups searched depth-first.
func findNode(nodes []*Obj, name string) *Obj {
	for _, n := range nodes {
		if getStr(n, "name") == name {
			return n
		}
		if found := findNode(children(n), name); found != nil {
			return found
		}
	}
	return nil
}

// readSettingsText: the settings file's text, nil when there is none.
func readSettingsText(project, file string) (*string, error) {
	b, err := os.ReadFile(filepath.Join(project, file))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, invalidSettings(file + ": could not be read: " + err.Error())
	}
	s := string(b)
	return &s, nil
}
