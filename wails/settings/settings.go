// Package settings ports src/settings: per-project settings from orso.yml (or the older
// orso.json) at the repo root, the /api/settings routes, and the app setup routes
// (/api/setup/*).
//
// The file and every field are optional. Missing fields fall back to the defaults, empty
// strings mean "unset", and validation reports per-field errors so the UI can point at the
// broken field.
package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode/utf8"
)

const (
	SettingsYAML      = "orso.yml"
	SettingsJSON      = "orso.json"
	YAMLSchemaComment = "# yaml-language-server: $schema=./schemas/orso.schema.json"
	SchemaPath        = "schemas/orso.schema.json"
	SchemaRef         = "./schemas/orso.schema.json"
	Host              = "127.0.0.1"
	DefaultInstall    = "npm install --no-audit --no-fund --no-progress"
	DefaultDev        = "npm run dev -- --port {port} --host {host} --ignore-lock"
	maxLabelChars     = 50
	notAMap           = "must be a map of settings (a JSON object)"
)

// SettingsFiles are the settings file names in the order they are looked for.
var SettingsFiles = []string{SettingsYAML, SettingsJSON}

// DefaultPRLabels are the labels on orso's pull requests when the file sets no prLabels.
var DefaultPRLabels = []string{"orso"}

// DefaultDevFor is the dev command for a site with no `dev` setting: Next.js and Nuxt name the
// host flag differently and reject --ignore-lock; any other site (or an unreadable package.json)
// gets DefaultDev.
func DefaultDevFor(packageJSON []byte) string {
	var pkg struct {
		Dependencies    map[string]any `json:"dependencies"`
		DevDependencies map[string]any `json:"devDependencies"`
	}
	if json.Unmarshal(packageJSON, &pkg) != nil {
		return DefaultDev
	}
	has := func(name string) bool {
		_, a := pkg.Dependencies[name]
		_, b := pkg.DevDependencies[name]
		return a || b
	}
	switch {
	case has("next"):
		return "npm run dev -- --port {port} --hostname {host}"
	case has("nuxt"):
		return "npm run dev -- --port {port} --host {host}"
	}
	return DefaultDev
}

// devFor is DefaultDevFor for the package.json in dir.
func devFor(dir string) string {
	b, _ := os.ReadFile(filepath.Join(dir, "package.json"))
	return DefaultDevFor(b)
}

// FieldErrors maps a field (or "_file") to its problem; JSON-encoded in key order like BTreeMap.
type FieldErrors map[string]string

// MergeMethod is how Publish merges a change's pull request: "squash" (default) or "merge".
type MergeMethod string

const (
	Squash MergeMethod = "squash"
	Merge  MergeMethod = "merge"
)

// CommitSettings is settings.commit (Pages CMS). identity is accepted and ignored.
type CommitSettings struct {
	Identity           *string          `json:"identity,omitempty"`
	AllowCustomMessage *bool            `json:"allowCustomMessage,omitempty"`
	Templates          *CommitTemplates `json:"templates,omitempty"`
}

func (c *CommitSettings) AllowsCustomMessage() bool {
	return c != nil && c.AllowCustomMessage != nil && *c.AllowCustomMessage
}

type CommitTemplates struct {
	Create *string `json:"create,omitempty"`
	Update *string `json:"update,omitempty"`
	Delete *string `json:"delete,omitempty"`
	Rename *string `json:"rename,omitempty"`
}

// ContentParser is the content module's section of the settings file (src/content/settings.rs
// parse_section): content, components, contentMerge, i18n and media. raw is the whole settings
// document as a JSON object; problems go into errors under content's keys.
type ContentParser interface {
	ParseSection(raw json.RawMessage, errors FieldErrors) ContentSection
}

// ContentSection holds content's parsed keys as JSON, for the wire and for content to reread.
type ContentSection struct {
	Content      json.RawMessage // nil when empty
	Components   json.RawMessage // nil when empty
	ContentMerge bool
	I18n         json.RawMessage // not sent on the wire
	Media        json.RawMessage // nil when unset
}

// ProjectSettings is the validated settings with defaults filled in. Field order is the wire's.
type ProjectSettings struct {
	Root         string          `json:"root"`
	InstallDir   string          `json:"installDir"`
	Install      string          `json:"install"`
	Dev          string          `json:"dev"`
	MergeMethod  MergeMethod     `json:"mergeMethod"`
	PRLabels     []string        `json:"prLabels"`
	Content      json.RawMessage `json:"content,omitempty"`
	Components   json.RawMessage `json:"components,omitempty"`
	ContentMerge bool            `json:"contentMerge"`
	I18n         json.RawMessage `json:"-"`
	Media        json.RawMessage `json:"media,omitempty"`
	Commit       *CommitSettings `json:"commit,omitempty"`
}

func Defaults() *ProjectSettings {
	return &ProjectSettings{
		Root: ".", InstallDir: ".", Install: DefaultInstall, Dev: DefaultDev,
		MergeMethod: Squash, PRLabels: append([]string{}, DefaultPRLabels...), ContentMerge: true,
	}
}

func (s *ProjectSettings) SiteDir(project string) string     { return joinRel(project, s.Root) }
func (s *ProjectSettings) InstallPath(project string) string { return joinRel(project, s.InstallDir) }

func (s *ProjectSettings) DevCommand(port int) string {
	return strings.ReplaceAll(strings.ReplaceAll(s.Dev, "{port}", fmt.Sprint(port)), "{host}", Host)
}

func (s *ProjectSettings) SitePrefix() string {
	if s.Root == "." {
		return ""
	}
	return s.Root + "/"
}

// SettingsFile is the settings file this project uses: the first of SettingsFiles that exists,
// else orso.yml (where a new file goes).
func SettingsFile(project string) string {
	for _, name := range SettingsFiles {
		if _, err := os.Lstat(filepath.Join(project, name)); err == nil {
			return name
		}
	}
	return SettingsYAML
}

// HasSettingsFile reports whether the project has a settings file at all.
func HasSettingsFile(project string) bool {
	for _, name := range SettingsFiles {
		if meta, err := os.Stat(filepath.Join(project, name)); err == nil && meta.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func isYAML(file string) bool {
	return strings.HasSuffix(file, ".yml") || strings.HasSuffix(file, ".yaml")
}

// ParseSource parses a settings file's text as its format. The error is the message shown for
// the whole file, e.g. "invalid YAML: …".
func ParseSource(file, text string) (any, error) {
	if isYAML(file) {
		if strings.TrimSpace(text) == "" {
			return Object{}, nil
		}
		v, err := parseYAML(text)
		if err != nil {
			return nil, fmt.Errorf("invalid YAML: %v", err)
		}
		return v, nil
	}
	v, err := parseJSON(text)
	if err != nil {
		return nil, fmt.Errorf("invalid JSON: %v", err)
	}
	return v, nil
}

// RenderSource writes a settings document as text in file's format, ending in a newline.
func RenderSource(file string, v any) (string, error) {
	if isYAML(file) {
		body, err := renderYAML(v)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(body) == "{}" {
			return "{}\n", nil
		}
		return body, nil
	}
	b, err := encode(v)
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, b, "", "  "); err != nil {
		return "", err
	}
	return out.String() + "\n", nil
}

// rawSettings is the settings file as an object; nil when missing, unreadable or not an object.
func rawSettings(project string) (Object, bool) {
	file := SettingsFile(project)
	b, err := os.ReadFile(filepath.Join(project, file))
	if err != nil || !utf8.Valid(b) {
		return nil, false
	}
	v, err := ParseSource(file, string(b))
	o, ok := v.(Object)
	return o, err == nil && ok
}

func joinRel(project, rel string) string {
	if rel == "." {
		return project
	}
	return filepath.Join(project, rel)
}

// normalizeRel gives "." or "a/b": no "./", no trailing "/"; ".." pops a component when it can.
func normalizeRel(raw string) string {
	var parts []string
	for _, part := range strings.Split(raw, "/") {
		switch {
		case part == "" || part == ".":
		case part == ".." && len(parts) > 0 && parts[len(parts)-1] != "..":
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return "."
	}
	return strings.Join(parts, "/")
}

// stringField: missing or "" is unset (ok false); anything but a string is an error.
func stringField(raw Object, key string, errs FieldErrors) (string, bool) {
	v, present := raw.Get(key)
	if !present {
		return "", false
	}
	s, isString := v.(string)
	if !isString {
		errs[key] = "must be a string"
		return "", false
	}
	return s, s != ""
}

func canonical(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

// validateDir checks a directory field (root/installDir) and returns its normalized value, or
// records an error under key.
func validateDir(project, key, value string, errs FieldErrors) (string, bool) {
	if filepath.IsAbs(value) || strings.HasPrefix(value, "/") {
		errs[key] = "must be a relative path"
		return "", false
	}
	normalized := normalizeRel(value)
	canonProject, err := canonical(project)
	if err != nil {
		errs[key] = fmt.Sprintf("project does not exist: %v", err)
		return "", false
	}
	canon, err := canonical(joinRel(project, normalized))
	if err != nil {
		errs[key] = "does not exist"
		return "", false
	}
	if canon != canonProject && !strings.HasPrefix(canon, canonProject+string(filepath.Separator)) {
		errs[key] = "must stay inside the project"
		return "", false
	}
	if meta, err := os.Stat(canon); err != nil || !meta.IsDir() {
		errs[key] = "must be a directory"
		return "", false
	}
	return normalized, true
}

// Validate checks a settings document. content parses content's section; nil accepts it
// unchecked (shortcut: until wails/content exists, content/components/media/i18n aren't
// validated or carried; wire a ContentParser when it does).
func Validate(project string, raw Object, content ContentParser) (*ProjectSettings, FieldErrors) {
	d := Defaults()
	errs := FieldErrors{}
	out := Defaults()

	dir := func(key, def string) string {
		value, set := stringField(raw, key, errs)
		if !set {
			if _, bad := errs[key]; bad {
				return ""
			}
			value = def
		}
		v, _ := validateDir(project, key, value, errs)
		return v
	}
	out.Root = dir("root", d.Root)
	out.InstallDir = dir("installDir", d.InstallDir)
	if v, set := stringField(raw, "install", errs); set {
		out.Install = v
	}
	out.Dev = devFor(joinRel(project, out.Root))
	if v, set := stringField(raw, "dev", errs); set {
		if strings.Contains(v, "{port}") {
			out.Dev = v
		} else {
			errs["dev"] = "must contain {port}"
		}
	}

	if content != nil {
		b, _ := json.Marshal(raw)
		section := content.ParseSection(b, errs)
		out.Content, out.Components, out.ContentMerge = section.Content, section.Components, section.ContentMerge
		out.I18n, out.Media = section.I18n, section.Media
	} else if v, ok := raw.Get("contentMerge"); ok {
		if b, isBool := v.(bool); isBool {
			out.ContentMerge = b
		}
	}
	out.Commit = commitOf(raw, errs)

	if len(errs) > 0 {
		return nil, errs
	}
	out.MergeMethod = mergeMethodOf(raw)
	out.PRLabels = prLabelsOf(raw)
	return out, nil
}

// commitOf reads settings.commit (or a top-level commit). Unknown keys are ignored.
func commitOf(raw Object, errs FieldErrors) *CommitSettings {
	var value any
	found := false
	if s, ok := raw.Get("settings"); ok {
		if so, isObj := s.(Object); isObj {
			value, found = so.Get("commit")
		}
	}
	if !found {
		value, found = raw.Get("commit")
	}
	if !found {
		return nil
	}
	c, err := ParseCommitSettings(value)
	if err != nil {
		errs["settings.commit"] = err.Error()
		return nil
	}
	return c
}

// ParseCommitSettings parses a commit map (identity, allowCustomMessage, templates); nil when
// it sets none of them.
func ParseCommitSettings(value any) (*CommitSettings, error) {
	obj, ok := value.(Object)
	if !ok {
		return nil, errors.New("must be a map")
	}
	c := &CommitSettings{}
	if v, ok := obj.Get("identity"); ok {
		s, _ := v.(string)
		if s != "app" && s != "user" {
			return nil, errors.New(`identity must be "app" or "user"`)
		}
		c.Identity = &s
	}
	if v, ok := obj.Get("allowCustomMessage"); ok {
		b, isBool := v.(bool)
		if !isBool {
			return nil, errors.New("allowCustomMessage must be a boolean")
		}
		c.AllowCustomMessage = &b
	}
	if v, ok := obj.Get("templates"); ok {
		m, isObj := v.(Object)
		if !isObj {
			return nil, errors.New("templates must be a map")
		}
		t := &CommitTemplates{}
		for _, f := range []struct {
			key string
			dst **string
		}{{"create", &t.Create}, {"update", &t.Update}, {"delete", &t.Delete}, {"rename", &t.Rename}} {
			if v, ok := m.Get(f.key); ok {
				s, isString := v.(string)
				if !isString {
					return nil, fmt.Errorf("templates.%s must be a string", f.key)
				}
				*f.dst = &s
			}
		}
		c.Templates = t
	}
	if c.Identity == nil && c.AllowCustomMessage == nil && c.Templates == nil {
		return nil, nil
	}
	return c, nil
}

// PublishErrors reports bad publishing fields (mergeMethod, prLabels) for the settings form.
// Kept out of Validate: they are read leniently so a bad value never stops the dev server, but
// a save still refuses it.
func PublishErrors(raw Object) FieldErrors {
	errs := FieldErrors{}
	if v, ok := raw.Get("mergeMethod"); ok {
		if s, isString := v.(string); !isString || (s != "" && s != string(Squash) && s != string(Merge)) {
			errs["mergeMethod"] = `must be "squash" or "merge"`
		}
	}
	if v, ok := raw.Get("prLabels"); ok {
		items, isList := v.([]any)
		if !isList {
			errs["prLabels"] = "must be a list of label names"
		} else {
			for _, item := range items {
				if _, isString := item.(string); !isString {
					errs["prLabels"] = "must be a list of label names"
					return errs
				}
			}
			for _, item := range items {
				if utf8.RuneCountInString(strings.TrimSpace(item.(string))) > maxLabelChars {
					errs["prLabels"] = fmt.Sprintf("labels must be %d characters or fewer", maxLabelChars)
				}
			}
		}
	}
	return errs
}

// Load reads and validates the project's settings; a missing file gives the defaults.
func Load(project string, content ContentParser) (*ProjectSettings, FieldErrors) {
	file := SettingsFile(project)
	b, err := os.ReadFile(filepath.Join(project, file))
	if errors.Is(err, fs.ErrNotExist) {
		s := Defaults()
		s.Dev = devFor(project)
		return s, nil
	}
	if err == nil && !utf8.Valid(b) {
		err = errors.New("stream did not contain valid UTF-8")
	}
	if err != nil {
		return nil, FieldErrors{"_file": fmt.Sprintf("could not be read: %v", err)}
	}
	v, err := ParseSource(file, string(b))
	if err != nil {
		return nil, FieldErrors{"_file": err.Error()}
	}
	obj, ok := v.(Object)
	if !ok {
		return nil, FieldErrors{"_file": notAMap}
	}
	return Validate(project, obj, content)
}

// Describe is one line for a project's settings errors, named after its file, e.g.
// "orso.yml: dev must contain {port}".
func Describe(project string, errs FieldErrors) string {
	file := SettingsFile(project)
	if len(errs) == 0 {
		return file + ": invalid settings"
	}
	keys := make([]string, 0, len(errs))
	for k := range errs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	for i, k := range keys {
		if k == "_file" {
			parts[i] = errs[k]
		} else {
			parts[i] = k + " " + errs[k]
		}
	}
	return file + ": " + strings.Join(parts, "; ")
}

// InstallDirLenient is the configured installDir when that field validates on its own, else
// the project dir, for where the settings as a whole may be invalid (the dependency poll).
func InstallDirLenient(project string) string {
	raw, ok := rawSettings(project)
	if !ok {
		return project
	}
	errs := FieldErrors{}
	value, set := stringField(raw, "installDir", errs)
	if !set {
		return project
	}
	if normalized, ok := validateDir(project, "installDir", value, errs); ok {
		return joinRel(project, normalized)
	}
	return project
}

// PRLabels are the labels on orso's pull requests: prLabels, else DefaultPRLabels. Read
// leniently: a missing or bad file or a non-list gives the default, and entries GitHub would
// refuse (non-strings, blank, over 50 characters, repeats) are skipped. [] turns labels off.
func PRLabels(project string) []string {
	raw, ok := rawSettings(project)
	if !ok {
		return append([]string{}, DefaultPRLabels...)
	}
	return prLabelsOf(raw)
}

func prLabelsOf(raw Object) []string {
	v, _ := raw.Get("prLabels")
	items, ok := v.([]any)
	if !ok {
		return append([]string{}, DefaultPRLabels...)
	}
	labels := []string{}
next:
	for _, item := range items {
		s, isString := item.(string)
		label := strings.TrimSpace(s)
		if !isString || label == "" || utf8.RuneCountInString(label) > maxLabelChars {
			continue
		}
		for _, l := range labels {
			if l == label {
				continue next
			}
		}
		labels = append(labels, label)
	}
	return labels
}

// GetMergeMethod is how Publish merges: mergeMethod, else squash. Read leniently like PRLabels.
func GetMergeMethod(project string) MergeMethod {
	raw, _ := rawSettings(project)
	return mergeMethodOf(raw)
}

func mergeMethodOf(raw Object) MergeMethod {
	v, _ := raw.Get("mergeMethod")
	if s, _ := v.(string); s == string(Merge) {
		return Merge
	}
	return Squash
}

// SitePrefix is "" for a root site, else "root/"; "" when the settings don't load.
func SitePrefix(project string, content ContentParser) string {
	s, errs := Load(project, content)
	if errs != nil {
		return ""
	}
	return s.SitePrefix()
}
